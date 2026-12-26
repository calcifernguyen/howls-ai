package main

// agy: Antigravity CLI. agy lưu token vào login keychain với key cố định nên không tách theo thư mục được.
// Keychain search list đi theo $HOME: dưới HOME giả không có keychain nên agy lưu token vào
// $HOME/.gemini/antigravity-cli/antigravity-oauth-token => mỗi account = 1 HOME giả ~/.agy-<name>.

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

type agy struct{}

// Item trong ~/.gemini symlink sang account phụ.
var agyShared = []string{
	"config", "GEMINI.md", "settings.json",
	"antigravity-cli/settings.json", "antigravity-cli/history.jsonl", "antigravity-cli/conversations",
	"antigravity-cli/conversation_summaries.db", "antigravity-cli/jetbox_summaries_proto.pb",
	"antigravity-cli/brain", "antigravity-cli/annotations", "antigravity-cli/knowledge", "antigravity-cli/implicit",
	"antigravity-cli/plugin_data", "antigravity-cli/mcp", "antigravity-cli/scratch",
}

var agySharedDirs = map[string]bool{
	"config": true, "antigravity-cli/conversations": true, "antigravity-cli/brain": true,
	"antigravity-cli/annotations": true, "antigravity-cli/knowledge": true, "antigravity-cli/implicit": true,
	"antigravity-cli/plugin_data": true, "antigravity-cli/mcp": true, "antigravity-cli/scratch": true,
}

// Entry của HOME thật không symlink sang HOME giả. Library kéo theo Keychains => lộ keychain => chung token.
var agyHomeSkip = map[string]bool{".gemini": true, "Library": true}

const agyTokenFile = ".gemini/antigravity-cli/antigravity-oauth-token"

func (agy) name() string                                     { return "agy" }
func (agy) bin() string                                      { return "agy" }
func (agy) prefix() string                                   { return ".agy-" }
func (agy) homeVar() string                                  { return "HOME" }
func (agy) drop() []string                                   { return []string{"HOME", "AGY_ACCOUNT"} }
func (agy) defaultFlags() string                             { return "--dangerously-skip-permissions" }
func (agy) launch(_ string, args []string) ([]string, error) { return args, nil }
func (a agy) dir(acct string) string                         { return accountDir(a, home(), acct) }
func (a agy) vars(acct string) []string {
	return []string{"HOME=" + a.dir(acct), "AGY_ACCOUNT=" + acct}
}

// isAccount: đã login (token file) hoặc tạo bởi howl (.gemini/config là symlink).
func (agy) isAccount(d string) bool {
	return exists(filepath.Join(d, agyTokenFile)) || isSymlink(filepath.Join(d, ".gemini", "config"))
}

func (a agy) add(acct string, out io.Writer) error {
	if runtime.GOOS == "windows" { // Credential Manager không theo HOME nên mọi account sẽ chung một token
		return fmt.Errorf("agy chỉ hỗ trợ account main trên Windows")
	}
	h := a.dir(acct)
	if err := os.MkdirAll(filepath.Join(h, ".gemini"), 0o700); err != nil {
		return err
	}
	entries, err := os.ReadDir(home())
	if err != nil {
		return err
	}
	for _, e := range entries {
		if agyHomeSkip[e.Name()] || strings.HasPrefix(e.Name(), ".agy-") {
			continue
		}
		if err := link(filepath.Join(home(), e.Name()), filepath.Join(h, e.Name()), out); err != nil {
			return fmt.Errorf("%s: %w", e.Name(), err)
		}
	}
	// file nguồn chưa có thì bỏ qua: file rỗng có thể làm agy lỗi parse
	return linkShared(filepath.Join(home(), ".gemini"), filepath.Join(h, ".gemini"), agyShared, agySharedDirs, false, out)
}

var agyEmailRe = regexp.MustCompile(`applyAuthResult: email=([^,\s]+)`)

// email: token không có id_token nên lấy từ log agy (dòng applyAuthResult mới nhất).
func (a agy) email(acct string) string {
	logs, _ := filepath.Glob(filepath.Join(a.dir(acct), ".gemini", "antigravity-cli", "log", "cli-*.log"))
	slices.Reverse(logs) // cli-YYYYMMDD_HHMMSS.log => mới nhất trước
	for _, l := range logs {
		b, err := os.ReadFile(l)
		if err != nil {
			continue
		}
		if m := agyEmailRe.FindAllSubmatch(b, -1); len(m) > 0 {
			return string(m[len(m)-1][1])
		}
	}
	return "(không rõ)"
}

var agyTokenURL = "https://oauth2.googleapis.com/token"

const cloudcodeURL = "https://daily-cloudcode-pa.googleapis.com/v1internal:"

// Server nhận diện client theo User-Agent: khác "antigravity/..." => UNSUPPORTED_CLIENT / 403.
// ponytail: version hard-code, đổi theo `agy --version` nếu server bắt đúng version.
var agyUserAgent = "antigravity/1.2.10 " + runtime.GOOS + "/" + runtime.GOARCH

type agyToken struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	Expiry       time.Time `json:"expiry"`
}

// readToken: main thử keychain "antigravity-unified" (agy mới), token file, rồi keychain "antigravity" (agy cũ):
// agy mới không cập nhật hai chỗ sau, nên token ở đó có thể của tài khoản đã thôi dùng. Account phụ chỉ có token file.
func (a agy) readToken(acct string) (agyToken, error) {
	var b []byte
	err := os.ErrNotExist
	if acct == "main" {
		b, err = agyKeychain("antigravity-unified")
	}
	if err != nil {
		b, err = os.ReadFile(filepath.Join(a.dir(acct), agyTokenFile))
	}
	if os.IsNotExist(err) && acct == "main" {
		b, err = agyKeychain("antigravity")
	}
	if err != nil {
		return agyToken{}, fmt.Errorf("chưa login (%v)", err)
	}
	var f struct {
		Token agyToken `json:"token"`
	}
	if err := json.Unmarshal(b, &f); err != nil {
		return agyToken{}, fmt.Errorf("token lỗi format: %w", err)
	}
	return f.Token, nil
}

// agyKeychain: giá trị mục keychain của agy, bỏ lớp mã hoá của go-keyring ("go-keyring-base64:<json>").
func agyKeychain(account string) ([]byte, error) {
	out, err := keychain("gemini", account)
	if err != nil {
		return nil, err
	}
	s := strings.TrimSpace(string(out))
	if raw, ok := strings.CutPrefix(s, "go-keyring-base64:"); ok {
		return base64.StdEncoding.DecodeString(raw)
	}
	return []byte(s), nil
}

// agyOAuthClients: cặp OAuth client có thể dùng: env, config howl, rồi mọi cặp tìm được trong binary agy.
func agyOAuthClients() [][2]string {
	var out [][2]string
	if id, secret := os.Getenv("HOWL_AGY_OAUTH_CLIENT_ID"), os.Getenv("HOWL_AGY_OAUTH_CLIENT_SECRET"); id != "" && secret != "" {
		out = append(out, [2]string{id, secret})
	}
	if c, _ := loadConfig(); c.AgyOAuth.ClientID != "" && c.AgyOAuth.ClientSecret != "" {
		out = append(out, [2]string{c.AgyOAuth.ClientID, c.AgyOAuth.ClientSecret})
	}
	return append(out, discoverAgyClients()...)
}

// accessToken: còn hạn thì dùng luôn, hết hạn thì refresh (refresh token Google không xoay vòng nên không ghi lại).
// Cặp client đúng (không phải từ env) được lưu vào config howl để lần sau không thử lại.
func (agy) accessToken(t agyToken) (string, error) {
	if time.Until(t.Expiry) > time.Minute {
		return t.AccessToken, nil
	}
	clients := agyOAuthClients()
	if len(clients) == 0 {
		return "", fmt.Errorf("token hết hạn; không tìm được OAuth client trong binary agy, đặt agyOAuth trong %s hoặc env HOWL_AGY_OAUTH_CLIENT_ID/SECRET", configFile())
	}
	var lastErr error
	for _, c := range clients {
		tok, err := agyRefresh(c[0], c[1], t.RefreshToken)
		if err == nil {
			if os.Getenv("HOWL_AGY_OAUTH_CLIENT_ID") != c[0] {
				updateConfig(func(cfg *config) { cfg.AgyOAuth.ClientID, cfg.AgyOAuth.ClientSecret = c[0], c[1] })
			}
			return tok, nil
		}
		lastErr = err
		if !strings.Contains(err.Error(), "_client") { // lỗi không phải do sai client (vd invalid_grant): thử cặp khác vô ích
			break
		}
	}
	return "", lastErr
}

func agyRefresh(id, secret, refresh string) (string, error) {
	resp, err := httpClient.PostForm(agyTokenURL, url.Values{
		"grant_type": {"refresh_token"}, "client_id": {id}, "client_secret": {secret}, "refresh_token": {refresh},
	})
	if err != nil {
		return "", err
	}
	b, err := readBody(resp)
	if err != nil {
		return "", fmt.Errorf("refresh token: %w", err)
	}
	var r struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(b, &r); err != nil || r.AccessToken == "" {
		return "", fmt.Errorf("refresh token: không có access_token (%v)", err)
	}
	return r.AccessToken, nil
}

func cloudcode(method, tok string, body any) ([]byte, error) {
	b, _ := json.Marshal(body)
	req, err := http.NewRequest("POST", cloudcodeURL+method, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", agyUserAgent)
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	out, err := readBody(resp)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", method, err)
	}
	return out, nil
}

// canAskUsage: `agy -p "/usage"` có từ 1.1.11. Bản cũ hơn gửi "/usage" cho model như một câu hỏi, tốn quota.
func canAskUsage(bin string) bool {
	out, err := exec.Command(bin, "--version").Output()
	var v [3]int
	if n, _ := fmt.Sscanf(string(out), "%d.%d.%d", &v[0], &v[1], &v[2]); err != nil || n != 3 {
		return false
	}
	return slices.Compare(v[:], []int{1, 1, 11}) >= 0
}

// usage: hỏi chính agy, vì Google từ chối cho client khác đọc quota của một số tài khoản.
// Lệnh này không gọi model và không tạo hội thoại. Mỗi dòng: nhóm, tên hạn mức, % còn lại hoặc "disabled", giờ đặt lại (UTC).
func (a agy) usage(bin, acct string) (quotaResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "-p", "/usage")
	cmd.Env = childEnv(a, acct, os.Environ())
	cmd.Dir = os.TempDir()
	cmd.WaitDelay = time.Second
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return quotaResult{}, fmt.Errorf("agy /usage: %w %.200s", err, strings.TrimSpace(stderr.String()))
	}
	var r quotaResult
	for l := range strings.Lines(string(out)) {
		f := strings.Split(strings.TrimRight(l, "\r\n"), "\t")
		if len(f) != 4 {
			continue
		}
		left, err := strconv.ParseFloat(strings.TrimSuffix(f[2], "%"), 64)
		if err != nil { // "disabled": hạn mức không áp dụng
			continue
		}
		label := strings.TrimSuffix(f[1], " Limit Remaining")
		if s, ok := map[string]string{"Weekly": "weekly", "Five Hour": "5h"}[label]; ok {
			label = s
		}
		reset, _ := time.Parse(time.RFC3339, f[3])
		r.Windows = append(r.Windows, window{Group: f[0], Label: label, Used: 100 - left, ResetsAt: reset})
	}
	if r.Windows == nil {
		return r, fmt.Errorf("agy /usage trả dữ liệu lạ: %.100q", out)
	}
	return r, nil
}

func (a agy) quota(acct string) (quotaResult, error) {
	t, err := a.readToken(acct) // chưa login thì dừng ở đây, để agy không mở trang đăng nhập
	if err != nil {
		return quotaResult{}, err
	}
	if bin, err := exec.LookPath("agy"); err == nil && canAskUsage(bin) {
		return a.usage(bin, acct)
	}
	tok, err := a.accessToken(t)
	if err != nil {
		return quotaResult{}, err
	}
	b, err := cloudcode("loadCodeAssist", tok, map[string]any{"metadata": map[string]string{"ideType": "ANTIGRAVITY", "pluginType": "GEMINI"}})
	if err != nil {
		return quotaResult{}, err
	}
	var lca struct {
		Project json.RawMessage `json:"cloudaicompanionProject"` // string hoặc {id}, có thể rỗng
	}
	json.Unmarshal(b, &lca)
	var project string
	if json.Unmarshal(lca.Project, &project) != nil {
		var p struct{ ID string }
		json.Unmarshal(lca.Project, &p)
		project = p.ID
	}
	body := map[string]string{"project": project}
	summary, err := cloudcode("retrieveUserQuotaSummary", tok, body)
	if err != nil {
		return quotaResult{}, err
	}
	models, _ := cloudcode("fetchAvailableModels", tok, body) // lỗi thì bỏ qua Gemini, vẫn có Claude/GPT
	return parseAgyQuota(summary, models)
}

// parseAgyQuota: retrieveUserQuotaSummary (group Claude/GPT) + fetchAvailableModels (quota Gemini, chỉ có ở đây).
func parseAgyQuota(summary, models []byte) (quotaResult, error) {
	var q struct {
		Groups []struct {
			DisplayName string `json:"displayName"`
			Buckets     []struct {
				Window            string    `json:"window"`
				ResetTime         time.Time `json:"resetTime"`
				RemainingFraction float64   `json:"remainingFraction"`
			} `json:"buckets"`
		} `json:"groups"`
	}
	if err := json.Unmarshal(summary, &q); err != nil {
		return quotaResult{}, err
	}
	var r quotaResult
	for _, g := range q.Groups {
		for _, b := range g.Buckets {
			r.Windows = append(r.Windows, window{Group: g.DisplayName, Label: b.Window, Used: (1 - b.RemainingFraction) * 100, ResetsAt: b.ResetTime})
		}
	}
	var m struct {
		Models map[string]struct {
			DisplayName   string `json:"displayName"`
			ModelProvider string `json:"modelProvider"`
			QuotaInfo     *struct {
				RemainingFraction *float64  `json:"remainingFraction"`
				ResetTime         time.Time `json:"resetTime"`
			} `json:"quotaInfo"`
		} `json:"models"`
	}
	if json.Unmarshal(models, &m) != nil {
		return r, nil
	}
	// model Google gom theo (fraction, reset): thường chung một quota
	seen := map[window]bool{}
	keys := slices.Sorted(func(yield func(string) bool) {
		for k := range m.Models {
			if !yield(k) {
				return
			}
		}
	})
	for _, k := range keys {
		md := m.Models[k]
		if md.ModelProvider != "MODEL_PROVIDER_GOOGLE" || md.DisplayName == "" || md.QuotaInfo == nil || md.QuotaInfo.RemainingFraction == nil {
			continue
		}
		w := window{Group: "Gemini models", Label: "quota", Used: (1 - *md.QuotaInfo.RemainingFraction) * 100, ResetsAt: md.QuotaInfo.ResetTime}
		if !seen[w] {
			seen[w] = true
			r.Windows = append(r.Windows, w)
		}
	}
	return r, nil
}

func (agy) configFile() string {
	return filepath.Join(home(), ".gemini", "antigravity-cli", "settings.json")
}
