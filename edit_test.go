package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFlagsAreValidatedAndUsedByAlias(t *testing.T) {
	setupGpt(t)
	mustRun(t, "gpt", "flags", "--full-auto")
	if got := mustRun(t, "gpt", "flags"); got != "--full-auto\n" {
		t.Errorf("flags = %q", got)
	}
	if got := mustRun(t, "gpt", "alias", "main"); got != "alias codex='howl gpt --full-auto'\n" {
		t.Errorf("alias = %q", got)
	}
	for _, bad := range []string{"x'; rm -rf ~; '", "a\nb", "$(id)", "`id`", "a;b", "a|b", "a&b", "a>b", `a\b`} {
		if _, _, code := runCLI(t, "", "gpt", "flags", bad); code == 0 {
			t.Errorf("flags %q phải bị từ chối (alias được eval)", bad)
		}
	}
	mustRun(t, "gpt", "flags", "")
	if got := mustRun(t, "gpt", "alias", "main"); got != "alias codex='howl gpt'\n" {
		t.Errorf("flags rỗng: %q", got)
	}
}

type configJSON struct {
	Path    string `json:"path"`
	SHA     string `json:"sha256"`
	Format  string `json:"format"`
	Content string `json:"content"`
}

func getConfig(t *testing.T, p string) configJSON {
	t.Helper()
	var c configJSON
	if err := json.Unmarshal([]byte(mustRun(t, p, "config", "get")), &c); err != nil {
		t.Fatal(err)
	}
	return c
}

func shaOf(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }

func TestGptConfigSetGuardsAgainstBadWrites(t *testing.T) {
	h := setupGpt(t)
	real := filepath.Join(h, "dotfiles", "config.toml") // config.toml của main là symlink tới dotfiles
	os.MkdirAll(filepath.Dir(real), 0o755)
	os.WriteFile(real, []byte("model = \"a\"\n"), 0o640)
	link := filepath.Join(h, ".codex", "config.toml")
	os.Remove(link)
	os.Symlink(real, link)

	c := getConfig(t, "gpt")
	if c.Path != link || c.Format != "toml" || c.Content != "model = \"a\"\n" || c.SHA != shaOf("model = \"a\"\n") {
		t.Fatalf("get = %+v", c)
	}
	if _, errs, code := runCLI(t, "model = \"b\"\n", "gpt", "config", "set", "--sha", shaOf("khác")); code == 0 || !strings.Contains(errs, "đã bị đổi") {
		t.Errorf("sai sha: %d %q", code, errs)
	}
	if _, errs, code := runCLI(t, "model = = b\n", "gpt", "config", "set", "--sha", c.SHA); code == 0 || !strings.Contains(errs, "toml") {
		t.Errorf("TOML hỏng: %d %q", code, errs)
	}
	if b, _ := os.ReadFile(real); string(b) != "model = \"a\"\n" {
		t.Fatal("ghi bị từ chối thì file không được đổi")
	}

	out, errs, code := runCLI(t, "model = \"b\"\n", "gpt", "config", "set", "--sha", c.SHA)
	if code != 0 || strings.TrimSpace(out) != shaOf("model = \"b\"\n") {
		t.Fatalf("set: %d %q %q", code, out, errs)
	}
	if b, _ := os.ReadFile(real); string(b) != "model = \"b\"\n" {
		t.Errorf("target = %q", b)
	}
	if !isSymlink(link) {
		t.Error("symlink phải giữ nguyên")
	}
	if fi, _ := os.Stat(real); fi.Mode().Perm() != 0o640 {
		t.Errorf("mode = %v", fi.Mode())
	}
	if baks, _ := filepath.Glob(real + ".howl-bak-*"); len(baks) != 1 {
		t.Errorf("backup = %v", baks)
	}
}

func TestClaudeConfigRejectsInvalidJSONAndCreatesMissingFile(t *testing.T) {
	h := setupClaude(t)
	c := getConfig(t, "claude")
	if c.Content != "" || c.SHA != shaOf("") || c.Format != "json" {
		t.Fatalf("file chưa có: %+v", c)
	}
	if _, _, code := runCLI(t, "{nope", "claude", "config", "set", "--sha", c.SHA); code == 0 {
		t.Error("JSON hỏng phải bị từ chối")
	}
	if _, errs, code := runCLI(t, `{"model":"opus"}`, "claude", "config", "set"); code == 0 || !strings.Contains(errs, "--sha") {
		t.Errorf("thiếu --sha: %q", errs)
	}
	mustRunIn(t, `{"model":"opus"}`, "claude", "config", "set", "--sha", c.SHA)
	if b, _ := os.ReadFile(filepath.Join(h, ".claude", "settings.json")); string(b) != `{"model":"opus"}` {
		t.Errorf("settings = %q", b)
	}
}

func mustRunIn(t *testing.T, stdin string, args ...string) string {
	t.Helper()
	out, errs, code := runCLI(t, stdin, args...)
	if code != 0 {
		t.Fatalf("howl %v: exit %d, stderr %q", args, code, errs)
	}
	return out
}

func TestClaudeOverlayNeverShowsSecrets(t *testing.T) {
	h := setupClaude(t)
	runCLI(t, "sk-secret\nhttps://api.z.ai\n", "claude", "add-api", "x")
	got := mustRun(t, "claude", "overlay", "get", "x")
	if strings.Contains(got, "sk-secret") || !strings.Contains(got, `"ANTHROPIC_AUTH_TOKEN": "********"`) || !strings.Contains(got, "https://api.z.ai") {
		t.Fatalf("get = %s", got)
	}
	var m map[string]any
	json.Unmarshal([]byte(got), &m)
	m["model"] = "opus"
	b, _ := json.Marshal(m)
	mustRunIn(t, string(b), "claude", "overlay", "set", "x")

	f := filepath.Join(h, ".claude-x", "hcc-settings.json")
	raw, _ := os.ReadFile(f)
	if !strings.Contains(string(raw), `"ANTHROPIC_AUTH_TOKEN": "sk-secret"`) || !strings.Contains(string(raw), `"model": "opus"`) {
		t.Errorf("placeholder phải giữ key cũ: %s", raw)
	}
	if fi, _ := os.Stat(f); fi.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v", fi.Mode())
	}
	mustRunIn(t, `{"env":{"ANTHROPIC_AUTH_TOKEN":"sk-new"}}`, "claude", "overlay", "set", "x")
	if raw, _ := os.ReadFile(f); !strings.Contains(string(raw), "sk-new") {
		t.Errorf("key mới phải được ghi: %s", raw)
	}
	if _, _, code := runCLI(t, `[1]`, "claude", "overlay", "set", "x"); code == 0 {
		t.Error("overlay phải là object")
	}
	if _, _, code := runCLI(t, "", "gpt", "overlay", "get", "main"); code == 0 {
		t.Error("overlay chỉ có ở claude")
	}
}
