package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func addAPIOK(t *testing.T, stdin string, args ...string) {
	t.Helper()
	if _, errs, code := runCLI(t, stdin, append([]string{"claude", "add-api"}, args...)...); code != 0 {
		t.Fatalf("add-api %v: %s", args, errs)
	}
}

// presetEnv: env trong overlay của account, kể cả biến rỗng.
func presetEnv(t *testing.T, h, acct string) map[string]string {
	t.Helper()
	return overlayEnv(filepath.Join(h, ".claude-"+acct))
}

func sameEnv(t *testing.T, got, want map[string]string) {
	t.Helper()
	for k, v := range want {
		if g, ok := got[k]; !ok || g != v {
			t.Errorf("%s = %q (có: %v), want %q", k, g, ok, v)
		}
	}
	for k := range got {
		if _, ok := want[k]; !ok {
			t.Errorf("thừa %s", k)
		}
	}
}

func openRouterEnv(key string) map[string]string {
	return map[string]string{
		"ANTHROPIC_BASE_URL": "https://openrouter.ai/api", "ANTHROPIC_AUTH_TOKEN": key, "ANTHROPIC_API_KEY": "",
		"ANTHROPIC_DEFAULT_OPUS_MODEL":   "~anthropic/claude-opus-latest[1m]",
		"ANTHROPIC_DEFAULT_SONNET_MODEL": "~anthropic/claude-sonnet-latest[1m]",
		"ANTHROPIC_DEFAULT_HAIKU_MODEL":  "~anthropic/claude-haiku-latest",
	}
}

func deepSeekEnv(key string) map[string]string {
	return map[string]string{
		"ANTHROPIC_BASE_URL": "https://api.deepseek.com/anthropic", "ANTHROPIC_AUTH_TOKEN": key,
		"ANTHROPIC_MODEL": "deepseek-flash[1m]", "ANTHROPIC_DEFAULT_OPUS_MODEL": "deepseek-flash[1m]",
		"ANTHROPIC_DEFAULT_SONNET_MODEL": "deepseek-flash[1m]", "ANTHROPIC_DEFAULT_HAIKU_MODEL": "deepseek-flash",
		"CLAUDE_CODE_SUBAGENT_MODEL": "deepseek-flash", "CLAUDE_CODE_EFFORT_LEVEL": "max", "CLAUDE_CODE_AUTO_COMPACT_WINDOW": "786432",
	}
}

func TestPresetOverlay(t *testing.T) {
	h := setupClaude(t)
	addAPIOK(t, " sk-or \n", "or", "--openrouter")
	addAPIOK(t, "sk-ds\n", "--deepseek", "ds")
	sameEnv(t, presetEnv(t, h, "or"), openRouterEnv("sk-or"))
	sameEnv(t, presetEnv(t, h, "ds"), deepSeekEnv("sk-ds"))
	out := mustRun(t, "claude", "list")
	if !strings.Contains(out, "(OpenRouter)") || !strings.Contains(out, "(DeepSeek)") {
		t.Errorf("list = %q", out)
	}
}

func TestAddAPIAgainKeepsModels(t *testing.T) {
	h := setupClaude(t)
	addAPIOK(t, "k1\n", "ds", "--deepseek")
	f := filepath.Join(h, ".claude-ds", "hcc-settings.json")
	b, _ := os.ReadFile(f)
	os.WriteFile(f, []byte(strings.Replace(string(b), `"ANTHROPIC_MODEL": "deepseek-flash[1m]"`, `"ANTHROPIC_MODEL": "deepseek-v4-pro"`, 1)), 0o600)
	addAPIOK(t, "k2\n", "ds", "--deepseek")
	want := deepSeekEnv("k2")
	want["ANTHROPIC_MODEL"] = "deepseek-v4-pro"
	sameEnv(t, presetEnv(t, h, "ds"), want)
}

// Account trỏ sẵn tới bên đó từ base URL tự gõ: thêm cờ mẫu thì điền biến còn thiếu, giữ biến đã đặt.
func TestAddAPIFillsMissingPresetEnv(t *testing.T) {
	h := setupClaude(t)
	addAPIOK(t, "k1\nhttps://api.deepseek.com/anthropic\n", "ds")
	f := filepath.Join(h, ".claude-ds", "hcc-settings.json")
	b, _ := os.ReadFile(f)
	os.WriteFile(f, []byte(strings.Replace(string(b), `"env": {`, `"env": { "ANTHROPIC_MODEL": "deepseek-v4-pro",`, 1)), 0o600)
	addAPIOK(t, "k2\n", "ds", "--deepseek")
	want := deepSeekEnv("k2")
	want["ANTHROPIC_MODEL"] = "deepseek-v4-pro"
	sameEnv(t, presetEnv(t, h, "ds"), want)

	addAPIOK(t, "k1\nhttps://openrouter.ai/api\n", "or")
	addAPIOK(t, "k2\n", "or", "--openrouter")
	sameEnv(t, presetEnv(t, h, "or"), openRouterEnv("k2"))
}

func TestAddAPISwitchClearsPreset(t *testing.T) {
	h := setupClaude(t)
	addAPIOK(t, "k1\n", "x", "--deepseek")
	f := filepath.Join(h, ".claude-x", "hcc-settings.json")
	b, _ := os.ReadFile(f)
	os.WriteFile(f, []byte(strings.Replace(string(b), `"env": {`, `"model": "opus", "env": { "FOO": "1",`, 1)), 0o600)

	addAPIOK(t, "k2\n", "x", "--openrouter")
	want := openRouterEnv("k2")
	want["FOO"] = "1"
	sameEnv(t, presetEnv(t, h, "x"), want)

	addAPIOK(t, "k3\nhttps://api.z.ai/anthropic\n", "x")
	sameEnv(t, presetEnv(t, h, "x"), map[string]string{"FOO": "1", "ANTHROPIC_BASE_URL": "https://api.z.ai/anthropic", "ANTHROPIC_AUTH_TOKEN": "k3"})

	addAPIOK(t, "k4\n\n", "x")
	sameEnv(t, presetEnv(t, h, "x"), map[string]string{"FOO": "1", "ANTHROPIC_API_KEY": "k4"})
	if m, _ := readOverlay(filepath.Join(h, ".claude-x")); m["model"] != "opus" {
		t.Errorf("mục khác của overlay phải giữ: %v", m)
	}
}

func TestAddAPIRefusesSubscription(t *testing.T) {
	h := setupClaude(t)
	mustRun(t, "claude", "add", "work")
	dir := filepath.Join(h, ".claude-work")
	os.WriteFile(filepath.Join(dir, ".claude.json"), []byte(`{"oauthAccount":{"emailAddress":"a@x.com"}}`), 0o600)
	for _, args := range [][]string{{"work"}, {"work", "--openrouter"}, {"work", "--deepseek"}} {
		if _, errs, code := runCLI(t, "k\n\n", append([]string{"claude", "add-api"}, args...)...); code == 0 || !strings.Contains(errs, "a@x.com") {
			t.Errorf("%v: exit %d %q", args, code, errs)
		}
	}
	if exists(overlayFile(dir)) {
		t.Error("overlay không được tạo")
	}
}

func TestAddAPIRejectsUnknownFlag(t *testing.T) {
	h := setupClaude(t)
	for _, args := range [][]string{{"x", "--foo"}, {"x", "--openrouter", "--deepseek"}, {"--openrouter"}, {"x", "y"}} {
		if _, _, code := runCLI(t, "k\n\n", append([]string{"claude", "add-api"}, args...)...); code == 0 {
			t.Errorf("%v phải lỗi", args)
		}
	}
	if exists(filepath.Join(h, ".claude-x")) {
		t.Error("không được tạo thư mục khi lệnh sai")
	}
}

// balanceServer: giả cả hai bên, ghi lại Authorization của từng lần gọi.
func balanceServer(t *testing.T, replies map[string]string) *[]string {
	t.Helper()
	seen := new([]string)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*seen = append(*seen, r.URL.Path+" "+r.Header.Get("Authorization"))
		body := replies[r.URL.Path]
		switch body {
		case "403":
			w.WriteHeader(403)
		case "", "500":
			w.WriteHeader(500)
		default:
			w.Write([]byte(body))
		}
	}))
	t.Cleanup(srv.Close)
	or, ds := openRouterAPI, deepSeekAPI
	openRouterAPI, deepSeekAPI = srv.URL, srv.URL
	t.Cleanup(func() { openRouterAPI, deepSeekAPI = or, ds })
	return seen
}

func TestOpenRouterBalance(t *testing.T) {
	setupClaude(t)
	addAPIOK(t, "sk-or\n", "or", "--openrouter")
	free := `{"data":{"limit":null,"limit_remaining":null,"usage":25.5,"usage_daily":1.2,"usage_monthly":18.4}}`
	capped := `{"data":{"limit":20,"limit_remaining":5,"usage_daily":1.2,"usage_monthly":18.4}}`
	zero := `{"data":{"limit":0,"limit_remaining":0,"usage_daily":0,"usage_monthly":0}}`
	credits := `{"data":{"total_credits":100.25,"total_usage":25.5}}`
	for _, c := range []struct{ name, key, credits, want string }{
		{"không hạn mức", free, credits, "  Còn $74.75 · hôm nay $1.20 · tháng này $18.40\n"},
		{"có hạn mức", capped, credits, "  Còn $74.75 · hôm nay $1.20 · tháng này $18.40\n  key        ███████████████░░░░░  75%\n"},
		{"hạn mức 0", zero, credits, "  Còn $74.75 · hôm nay $0.00 · tháng này $0.00\n  key        ████████████████████ 100%\n"},
		{"tiêu quá số dư", free, `{"data":{"total_credits":1,"total_usage":1.5}}`, "  Còn -$0.50 · hôm nay $1.20 · tháng này $18.40\n"},
		{"credits bị từ chối", free, "403", "  Hôm nay $1.20 · tháng này $18.40\n"},
		{"credits lỗi máy chủ", free, "500", "  lỗi: HTTP 500: \n"},
		{"key lỗi", "403", credits, "  lỗi: HTTP 403: \n"},
		{"JSON lạ", `{"x":1}`, credits, "  lỗi: OpenRouter trả dữ liệu lạ\n"},
	} {
		seen := balanceServer(t, map[string]string{"/key": c.key, "/credits": c.credits})
		if got := mustRun(t, "claude", "quota", "or"); got != "or         (OpenRouter)\n"+c.want {
			t.Errorf("%s: %q", c.name, got)
		}
		for _, s := range *seen {
			if !strings.HasSuffix(s, " Bearer sk-or") {
				t.Errorf("%s: header %q", c.name, s)
			}
		}
	}
}

func TestDeepSeekBalance(t *testing.T) {
	setupClaude(t)
	addAPIOK(t, "sk-ds\n", "ds", "--deepseek")
	for _, c := range []struct{ body, want string }{
		{`{"is_available":true,"balance_infos":[{"currency":"USD","total_balance":"12.40"}]}`, "Còn $12.40"},
		{`{"is_available":true,"balance_infos":[{"currency":"USD","total_balance":"12.40"},{"currency":"CNY","total_balance":"5"}]}`, "Còn $12.40 · ¥5.00"},
		{`{"is_available":false,"balance_infos":[{"currency":"USD","total_balance":"0.00"}]}`, "Hết tiền"},
		{`{"is_available":true,"balance_infos":[]}`, "lỗi: DeepSeek trả dữ liệu lạ"},
		{`{}`, "lỗi: DeepSeek trả dữ liệu lạ"},
	} {
		seen := balanceServer(t, map[string]string{"/user/balance": c.body})
		if got := mustRun(t, "claude", "quota", "ds"); got != "ds         (DeepSeek)\n  "+c.want+"\n" {
			t.Errorf("%s: %q", c.body, got)
		}
		if len(*seen) != 1 || (*seen)[0] != "/user/balance Bearer sk-ds" {
			t.Errorf("seen = %q", *seen)
		}
	}
}

func TestKeyNeverSentToLookalikeHost(t *testing.T) {
	setupClaude(t)
	seen := balanceServer(t, map[string]string{})
	for _, base := range []string{
		"https://openrouter.ai.example.com/api", "http://openrouter.ai/api", "https://openrouter.ai@example.com/api",
		"https://openrouter.ai:8443/api", "https://example.com/openrouter.ai", "https://api.deepseek.com.example.com/anthropic",
		"http://api.deepseek.com/anthropic",
	} {
		addAPIOK(t, "sk\n"+base+"\n", "x")
		if got := mustRun(t, "claude", "quota", "x"); !strings.HasSuffix(got, "  api key: không có quota OAuth\n") || strings.Contains(got, "(OpenRouter)") {
			t.Errorf("%s: %q", base, got)
		}
	}
	if len(*seen) != 0 {
		t.Errorf("khóa bị gửi: %q", *seen)
	}
}

func TestStatusReportsPresets(t *testing.T) {
	setupClaude(t)
	presetsOf := func(p string) []string {
		var s struct {
			Capabilities struct {
				APIPresets []string `json:"apiPresets"`
			} `json:"capabilities"`
		}
		json.Unmarshal([]byte(mustRun(t, p, "status")), &s)
		return s.Capabilities.APIPresets
	}
	if got := strings.Join(presetsOf("claude"), ","); got != "openrouter,deepseek" {
		t.Errorf("claude = %q", got)
	}
	if got := presetsOf("gpt"); got != nil {
		t.Errorf("gpt = %q", got)
	}
}

func TestOverlaySetNeverMovesKeyToAnotherHost(t *testing.T) {
	h := setupClaude(t)
	addAPIOK(t, "sk-or\n", "or", "--openrouter")
	masked := mustRun(t, "claude", "overlay", "get", "or")
	moved := strings.Replace(masked, "https://openrouter.ai/api", "https://api.deepseek.com/anthropic", 1)
	if _, errs, code := runCLI(t, moved, "claude", "overlay", "set", "or"); code == 0 || !strings.Contains(errs, "ANTHROPIC_AUTH_TOKEN") {
		t.Errorf("key cũ sang máy chủ khác phải bị từ chối: %d %q", code, errs)
	}
	sameEnv(t, presetEnv(t, h, "or"), openRouterEnv("sk-or"))

	mustRunIn(t, strings.Replace(masked, "openrouter.ai/api", "openrouter.ai/api/v2", 1), "claude", "overlay", "set", "or") // cùng máy chủ
	mustRunIn(t, strings.Replace(moved, `"ANTHROPIC_AUTH_TOKEN": "********"`, `"ANTHROPIC_AUTH_TOKEN": "sk-ds"`, 1), "claude", "overlay", "set", "or")
	if got := presetEnv(t, h, "or")["ANTHROPIC_AUTH_TOKEN"]; got != "sk-ds" {
		t.Errorf("key mới = %q", got)
	}
}
