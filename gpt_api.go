package main

// API account của gpt: một profile codex riêng trong CODEX_HOME của account, chạy kèm --profile.
// config.toml vẫn dùng chung với main nên không ghi provider hay key vào đó.

import (
	"bytes"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

const gptProfile = "howl-api" // tên profile và model provider

func gptProfileFile(dir string) string { return filepath.Join(dir, gptProfile+".config.toml") }

// readGptProfile: chưa có = rỗng; TOML hỏng = lỗi, để không ghi đè mất setting.
func readGptProfile(dir string) (map[string]any, error) {
	m := map[string]any{}
	_, err := toml.DecodeFile(gptProfileFile(dir), &m)
	if os.IsNotExist(err) {
		return m, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s hỏng, sửa tay trước: %v", gptProfileFile(dir), err)
	}
	return m, nil
}

func (g gpt) isAPI(acct string) bool { return acct != "main" && exists(gptProfileFile(g.dir(acct))) }

// apiName: nhãn thay email, vd "(api eraapi.app)".
func (g gpt) apiName(acct string) string {
	m, _ := readGptProfile(g.dir(acct))
	ps, _ := m["model_providers"].(map[string]any)
	p, _ := ps[gptProfile].(map[string]any)
	if name, _ := p["name"].(string); name != "" {
		return "(api " + name + ")"
	}
	return "(api)"
}

// addAPI: nhập key (ẩn nếu tty) + base URL, ghi profile 0600, giữ setting khác user đã thêm (vd model).
func (g gpt) addAPI(acct string, _ *preset, in io.Reader, out io.Writer) error {
	key, r, err := askKey(in, out)
	if err != nil {
		return err
	}
	fmt.Fprint(out, "Base URL (API kiểu OpenAI Responses, thường kết thúc bằng /v1): ")
	base, _ := r.ReadString('\n')
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return fmt.Errorf("base URL không hợp lệ: %q", base)
	}
	m, err := readGptProfile(g.dir(acct))
	if err != nil {
		return err
	}
	m["model_provider"] = gptProfile
	m["model_providers"] = map[string]any{gptProfile: map[string]any{
		"name": u.Host, "base_url": base, "wire_api": "responses", // codex bỏ wire_api chat
		"http_headers": map[string]any{"Authorization": "Bearer " + key},
	}}
	var b bytes.Buffer
	if err := toml.NewEncoder(&b).Encode(m); err != nil {
		return err
	}
	f := gptProfileFile(g.dir(acct))
	if err := writeResolved(f, b.Bytes(), 0o600, false); err != nil {
		return err
	}
	fmt.Fprintf(out, "OK: %s (api)\n", f)
	return nil
}
