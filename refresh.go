package main

// refresh: tự refresh OAuth token hết hạn khi lấy quota, ghi token mới về đúng chỗ CLI gốc đọc
// (claude: keychain, codex: auth.json) vì refresh token xoay vòng: không ghi lại = CLI gốc bị logout.
// Chỉ refresh khi đã hết hạn: CLI đang chạy tự refresh trước hạn, nên hết hạn = account đang nghỉ, ít tranh chấp.

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
)

var (
	claudeTokenURL = "https://platform.claude.com/v1/oauth/token"
	codexTokenURL  = "https://auth.openai.com/oauth/token"
)

const (
	claudeClientID = "9d1c250a-e61b-44d9-88ed-5944d1962f5e" // client OAuth của Claude Code
	codexClientID  = "app_EMoamEEZ73f0CkXaXp7hrann"         // client OAuth của codex CLI
)

// withLock: khoá file theo account để CLI và HowlDash không refresh cùng lúc (refresh token chỉ dùng được 1 lần).
func withLock(name string, f func() error) error {
	p := filepath.Join(home(), ".config", "howl", "locks", name+".lock")
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	fd, err := os.OpenFile(p, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer fd.Close()
	if err := syscall.Flock(int(fd.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer syscall.Flock(int(fd.Fd()), syscall.LOCK_UN)
	return f()
}

// postToken: POST JSON tới token endpoint, trả map response.
func postToken(url string, body map[string]string) (map[string]any, error) {
	b, _ := json.Marshal(body)
	req, err := http.NewRequest("POST", url, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	out, err := readBody(resp)
	if err != nil {
		return nil, fmt.Errorf("refresh token: %w", err)
	}
	var r map[string]any
	if err := json.Unmarshal(out, &r); err != nil {
		return nil, fmt.Errorf("refresh token: %w", err)
	}
	if s, _ := r["access_token"].(string); s == "" {
		return nil, fmt.Errorf("refresh token: không có access_token")
	}
	return r, nil
}

// keychainSet: ghi generic password rồi đọc lại so byte. Biến để test thay.
// Không dùng `security -i`: dòng stdin bị cắt ~4KB hex => credential > ~2KB hỏng (claude-mem mất login).
// ponytail: secret nằm trong argv vài ms (thấy qua ps); cần kín hơn thì gọi Security.framework qua cgo.
var keychainSet = func(service, account string, value []byte) error {
	if out, err := exec.Command("security", "add-generic-password", "-U", "-a", account, "-s", service, "-X", hex.EncodeToString(value)).CombinedOutput(); err != nil {
		return fmt.Errorf("ghi keychain %s: %v %s", service, err, out)
	}
	got, err := keychain(service, account)
	if err != nil || strings.TrimSuffix(string(got), "\n") != string(value) {
		return fmt.Errorf("ghi keychain %s: đọc lại không khớp (%d/%d byte)", service, len(got), len(value))
	}
	return nil
}

// refreshClaudeCred: credential JSON keychain -> credential mới (giữ mọi field khác).
func refreshClaudeCred(raw []byte) ([]byte, error) {
	var cred map[string]any
	if err := json.Unmarshal(raw, &cred); err != nil {
		return nil, err
	}
	o, _ := cred["claudeAiOauth"].(map[string]any)
	rt, _ := o["refreshToken"].(string)
	if rt == "" {
		return nil, fmt.Errorf("không có refresh token")
	}
	r, err := postToken(claudeTokenURL, map[string]string{"grant_type": "refresh_token", "refresh_token": rt, "client_id": claudeClientID})
	if err != nil {
		return nil, err
	}
	exp, _ := r["expires_in"].(float64)
	o["accessToken"] = r["access_token"]
	o["expiresAt"] = time.Now().UnixMilli() + int64(exp*1000)
	if s, _ := r["refresh_token"].(string); s != "" {
		o["refreshToken"] = s
	}
	if s, _ := r["scope"].(string); s != "" {
		o["scopes"] = strings.Fields(s)
	}
	return json.Marshal(cred)
}

// refreshCodexAuth: auth.json hết hạn -> refresh, ghi lại atomic (giữ mode và field khác).
func refreshCodexAuth(dir string) error {
	path := filepath.Join(dir, "auth.json")
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var a map[string]any
	if err := json.Unmarshal(b, &a); err != nil {
		return err
	}
	tok, _ := a["tokens"].(map[string]any)
	rt, _ := tok["refresh_token"].(string)
	if rt == "" {
		return fmt.Errorf("không có refresh token")
	}
	r, err := postToken(codexTokenURL, map[string]string{"client_id": codexClientID, "grant_type": "refresh_token", "refresh_token": rt, "scope": "openid profile email"})
	if err != nil {
		return err
	}
	for _, k := range []string{"id_token", "access_token", "refresh_token"} {
		if s, _ := r[k].(string); s != "" {
			tok[k] = s
		}
	}
	a["last_refresh"] = time.Now().UTC().Format(time.RFC3339Nano)
	return writeJSON(path, a, 0o600, true)
}

// agyClientRe: OAuth client installed-app nhúng trong binary agy.
var agyClientRe = regexp.MustCompile(`[0-9]+-[a-z0-9]{32}\.apps\.googleusercontent\.com|GOCSPX-[A-Za-z0-9_-]{28}`)

// discoverAgyClients: mọi cặp (id, secret) nhúng trong binary agy; binary có nhiều client, không biết cặp nào đi với nhau.
func discoverAgyClients() [][2]string {
	bin, err := exec.LookPath("agy")
	if err != nil {
		return nil
	}
	if r, err := filepath.EvalSymlinks(bin); err == nil {
		bin = r
	}
	b, err := os.ReadFile(bin)
	if err != nil {
		return nil
	}
	var ids, secrets []string
	for _, m := range agyClientRe.FindAll(b, -1) {
		if s := string(m); strings.HasPrefix(s, "GOCSPX-") {
			secrets = append(secrets, s)
		} else {
			ids = append(ids, s)
		}
	}
	var out [][2]string
	for _, id := range ids {
		for _, sec := range secrets {
			out = append(out, [2]string{id, sec})
		}
	}
	return out
}
