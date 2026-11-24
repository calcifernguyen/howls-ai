package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Test hồi quy từ code review.

func TestAccountNamesCannotInjectShell(t *testing.T) {
	h := setupGpt(t)
	for _, name := range []string{"a'b", "$(id)", "a`b", `a"b`, "a;b", "a$b"} {
		if _, _, code := runCLI(t, "", "gpt", "add", name); code == 0 {
			t.Errorf("add %q phải bị từ chối", name)
		}
	}
	bad := filepath.Join(h, ".codex-x'$(id)")
	os.MkdirAll(bad, 0o755)
	os.Symlink(filepath.Join(h, ".codex", "config.toml"), filepath.Join(bad, "config.toml"))
	for _, cmd := range []string{"list", "alias"} {
		if out := mustRun(t, "gpt", cmd); strings.Contains(out, "$(id)") {
			t.Errorf("%s in account tên nguy hiểm: %q", cmd, out)
		}
	}
}

func TestEnvUnsetsInheritedPrefixVars(t *testing.T) {
	setupClaude(t)
	mustRun(t, "claude", "add", "work")
	t.Setenv("ANTHROPIC_API_KEY", "leak")
	t.Setenv("ANTHROPIC_BASE_URL", "https://other")
	got := mustRun(t, "claude", "env", "work")
	unset, _, _ := strings.Cut(got, ";")
	for _, k := range []string{"ANTHROPIC_API_KEY", "ANTHROPIC_BASE_URL", "CLAUDE_CODE_SUBAGENT_MODEL"} {
		if !strings.Contains(unset, " "+k) {
			t.Errorf("env phải unset %s: %q", k, got)
		}
	}
}

func TestCorruptOverlayIsNeverOverwritten(t *testing.T) {
	h := setupClaude(t)
	mustRun(t, "claude", "add", "x")
	f := filepath.Join(h, ".claude-x", "hcc-settings.json")
	os.WriteFile(f, []byte(`{"model":"opus",`), 0o600)
	if _, _, code := runCLI(t, "k\n\n", "claude", "add-api", "x"); code == 0 {
		t.Error("overlay hỏng: add-api phải lỗi")
	}
	if _, _, code := runCLI(t, `{"a":1}`, "claude", "overlay", "set", "x"); code == 0 {
		t.Error("overlay hỏng: overlay set phải lỗi (không biết secret cũ)")
	}
	if b, _ := os.ReadFile(f); string(b) != `{"model":"opus",` {
		t.Errorf("file bị ghi đè: %q", b)
	}
}

func TestOverlayMasksSecretsByName(t *testing.T) {
	h := setupClaude(t)
	mustRun(t, "claude", "add", "x")
	f := filepath.Join(h, ".claude-x", "hcc-settings.json")
	os.WriteFile(f, []byte(`{"apiKeyHelper":"echo sk-h","env":{"ANTHROPIC_CUSTOM_HEADERS":"x-api-key: sk-c","CLAUDE_CODE_MAX_OUTPUT_TOKENS":"8000","ANTHROPIC_API_KEY":"sk-a"}}`), 0o600)
	got := mustRun(t, "claude", "overlay", "get", "x")
	if strings.Contains(got, "sk-") || !strings.Contains(got, `"8000"`) {
		t.Fatalf("get = %s", got)
	}
	mustRunIn(t, got, "claude", "overlay", "set", "x")
	if b, _ := os.ReadFile(f); !strings.Contains(string(b), "sk-h") || !strings.Contains(string(b), "sk-c") || !strings.Contains(string(b), "sk-a") {
		t.Errorf("set lại bản đã che phải giữ mọi secret: %s", b)
	}
}

func TestFlagsMustBeFlags(t *testing.T) {
	setupGpt(t)
	for _, bad := range []string{"foo", "--a foo"} {
		if _, _, code := runCLI(t, "", "gpt", "flags", bad); code == 0 {
			t.Errorf("flags %q: từ không bắt đầu bằng - sẽ bị hiểu là tên account", bad)
		}
	}
	mustRun(t, "gpt", "flags", "--a --b=x -c")
}

func TestConfigSetWritesThroughDanglingSymlink(t *testing.T) {
	h := setupGpt(t)
	real := filepath.Join(h, "dotfiles", "config.toml")
	os.MkdirAll(filepath.Dir(real), 0o755)
	link := filepath.Join(h, ".codex", "config.toml")
	os.Remove(link)
	os.Symlink(real, link) // đích chưa tồn tại
	mustRunIn(t, "a = 1\n", "gpt", "config", "set", "--sha", shaOf(""))
	if b, _ := os.ReadFile(real); string(b) != "a = 1\n" || !isSymlink(link) {
		t.Errorf("target = %q, link giữ = %v", b, isSymlink(link))
	}
}

func TestClaudeMemSyncKeepsSymlinkAndMode(t *testing.T) {
	h := setupClaude(t)
	fakeBin(t, "claude")
	fakeExec(t)
	real := filepath.Join(h, "dotfiles", "mem.json")
	os.MkdirAll(filepath.Dir(real), 0o755)
	os.WriteFile(real, []byte(`{"CLAUDE_MEM_MODEL":"m"}`), 0o644)
	os.MkdirAll(filepath.Join(h, ".claude-mem"), 0o755)
	link := filepath.Join(h, ".claude-mem", "settings.json")
	os.Symlink(real, link)
	mustRun(t, "claude", "main")
	b, _ := os.ReadFile(real)
	fi, _ := os.Stat(real)
	if !isSymlink(link) || !strings.Contains(string(b), "CLAUDE_MEM_CLAUDE_CONFIG_DIR") || fi.Mode().Perm() != 0o644 {
		t.Errorf("link=%v mode=%v content=%s", isSymlink(link), fi.Mode(), b)
	}
}

func TestMuseZeroResetIsOmitted(t *testing.T) {
	r, err := parseMuseUsage([]byte(`{"tier":"pro","window":{"usedPercent":5,"windowDurationMins":300,"resetsAtMs":0}}`))
	if err != nil || len(r.Windows) != 1 || !r.Windows[0].ResetsAt.IsZero() {
		t.Errorf("r = %+v", r)
	}
}

func TestStatusReportsCapabilities(t *testing.T) {
	setupGpt(t)
	if s := mustRun(t, "gpt", "status"); !strings.Contains(s, `"add": true`) || !strings.Contains(s, `"api": false`) {
		t.Errorf("status = %s", s)
	}
	if got := mustRun(t, "providers"); got != "claude\ngpt\nagy\nmuse\n" {
		t.Errorf("providers = %q", got)
	}
}

func TestAgyConfigIsAntigravitySettings(t *testing.T) {
	h := tempHome(t)
	if got := getConfig(t, "agy").Path; got != filepath.Join(h, ".gemini", "antigravity-cli", "settings.json") {
		t.Errorf("path = %q", got)
	}
}
