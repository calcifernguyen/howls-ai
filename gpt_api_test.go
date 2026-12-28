package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
)

func gptAddAPI(t *testing.T, stdin, name string) {
	t.Helper()
	if _, errs, code := runCLI(t, stdin, "gpt", "add-api", name); code != 0 {
		t.Fatalf("add-api %s: %s", name, errs)
	}
}

type gptOverlay struct {
	Model         string `toml:"model"`
	ModelProvider string `toml:"model_provider"`
	Providers     map[string]struct {
		Name    string            `toml:"name"`
		BaseURL string            `toml:"base_url"`
		WireAPI string            `toml:"wire_api"`
		Headers map[string]string `toml:"http_headers"`
	} `toml:"model_providers"`
}

func TestGptAddAPIWritesPrivateProfile(t *testing.T) {
	h := setupGpt(t)
	f := filepath.Join(h, ".codex-era", "howl-api.config.toml")
	gptAddAPI(t, " sk-1 \nhttps://eraapi.app/v1/\n", "era")
	if fi, err := os.Stat(f); err != nil || !modeOK(fi, 0o600) {
		t.Fatalf("profile: %v %v", fi, err)
	}
	var o gptOverlay
	if _, err := toml.DecodeFile(f, &o); err != nil {
		t.Fatal(err)
	}
	p := o.Providers["howl-api"]
	if o.ModelProvider != "howl-api" || p.Name != "eraapi.app" || p.BaseURL != "https://eraapi.app/v1" || p.WireAPI != "responses" || p.Headers["Authorization"] != "Bearer sk-1" {
		t.Errorf("profile = %+v", o)
	}
	if b, _ := os.ReadFile(filepath.Join(h, ".codex", "config.toml")); strings.Contains(string(b), "howl-api") {
		t.Errorf("config chung không được đổi: %s", b)
	}
	if !isSymlink(filepath.Join(h, ".codex-era", "config.toml")) {
		t.Error("config.toml phải là symlink từ main")
	}
}

func TestGptAddAPIAgainReplacesKeyKeepsModel(t *testing.T) {
	h := setupGpt(t)
	f := filepath.Join(h, ".codex-era", "howl-api.config.toml")
	gptAddAPI(t, "sk-1\nhttps://a.example/v1\n", "era")
	b, _ := os.ReadFile(f)
	os.WriteFile(f, append([]byte("model = \"gpt-6-sol\"\n"), b...), 0o644)
	gptAddAPI(t, "sk-2\nhttps://b.example/v1\n", "era")
	b, _ = os.ReadFile(f)
	if s := string(b); strings.Contains(s, "sk-1") || strings.Contains(s, "a.example") || !strings.Contains(s, "sk-2") || !strings.Contains(s, "gpt-6-sol") {
		t.Errorf("profile = %s", s)
	}
	if fi, _ := os.Stat(f); !modeOK(fi, 0o600) {
		t.Errorf("mode = %v (file cũ 0644 phải bị siết)", fi.Mode())
	}
}

func TestGptAddAPIRejectsBadInput(t *testing.T) {
	h := setupGpt(t)
	for _, c := range []struct {
		stdin string
		args  []string
	}{
		{"\n", []string{"era"}},                            // key rỗng
		{"sk-1\n\n", []string{"era"}},                      // thiếu base URL
		{"sk-1\neraapi.app/v1\n", []string{"era"}},         // thiếu scheme
		{"sk-1\nftp://a.example/v1\n", []string{"era"}},    // sai scheme
		{"sk-1\nhttps://a.example/v1\n", []string{"main"}}, // main không phải API account
		{"sk-1\nhttps://a.example/v1\n", []string{"era", "--openrouter"}},
		{"sk-1\nhttps://a.example/v1\n", nil},
	} {
		if _, _, code := runCLI(t, c.stdin, append([]string{"gpt", "add-api"}, c.args...)...); code == 0 {
			t.Errorf("%q %v phải lỗi", c.stdin, c.args)
		}
	}
	if exists(filepath.Join(h, ".codex-era", "howl-api.config.toml")) || exists(filepath.Join(h, ".codex", "howl-api.config.toml")) {
		t.Error("lệnh sai không được ghi profile")
	}
}

func TestGptAddAPIRefusesSubscription(t *testing.T) {
	h := setupGpt(t)
	dir := filepath.Join(h, ".codex-work")
	// payload: {"email":"a@x.com"}
	os.WriteFile(filepath.Join(dir, "auth.json"), []byte(`{"tokens":{"id_token":"e30.eyJlbWFpbCI6ImFAeC5jb20ifQ.x"}}`), 0o600)
	if _, errs, code := runCLI(t, "sk-1\nhttps://a.example/v1\n", "gpt", "add-api", "work"); code == 0 || !strings.Contains(errs, "a@x.com") {
		t.Errorf("exit %d %q", code, errs)
	}
	if exists(filepath.Join(dir, "howl-api.config.toml")) {
		t.Error("profile không được tạo")
	}
}

func TestGptRunPassesProfileOnlyForAPIAccount(t *testing.T) {
	skipWindows(t)
	setupGpt(t)
	got := fakeExec(t)
	fakeBin(t, "codex")
	gptAddAPI(t, "sk-1\nhttps://eraapi.app/v1\n", "era")
	mustRun(t, "gpt", "era", "exec", "hi")
	if s := strings.Join(*got, " "); !strings.Contains(s, " codex --profile howl-api exec hi --env-- ") || strings.Contains(s, "sk-1") {
		t.Errorf("era = %.300s", s)
	}
	mustRun(t, "gpt", "work", "exec", "hi")
	if s := strings.Join(*got, " "); !strings.Contains(s, " codex exec hi --env-- ") {
		t.Errorf("work = %.300s", s)
	}
}

func TestGptAPIAccountInListQuotaStatus(t *testing.T) {
	setupGpt(t)
	gptAddAPI(t, "sk-1\nhttps://eraapi.app/v1\n", "era")
	if out := mustRun(t, "gpt", "quota", "era"); out != "era        (api eraapi.app)\n  api key: không có quota ChatGPT\n" {
		t.Errorf("quota = %q", out)
	}
	for _, a := range status(t, "gpt", "status").Accounts {
		want := "subscription"
		if a.Name == "era" {
			want = "api"
		}
		if a.Type != want {
			t.Errorf("%s: type = %q, want %q", a.Name, a.Type, want)
		}
	}
}
