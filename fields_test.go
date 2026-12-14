package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigPutJSONNestedAndEnv(t *testing.T) {
	h := setupClaude(t)
	f := filepath.Join(h, ".claude", "settings.json")
	os.WriteFile(f, []byte(`{"model":"opus","hooks":{"x":1}}`), 0o644)
	mustRun(t, "claude", "config", "put", "permissions.defaultMode", "plan")
	mustRun(t, "claude", "config", "put", "env.ENABLE_TOOL_SEARCH", "true")
	mustRun(t, "claude", "config", "put", "cleanupPeriodDays", "7")
	mustRun(t, "claude", "config", "put", "model")
	var m map[string]any
	b, _ := os.ReadFile(f)
	json.Unmarshal(b, &m)
	if m["model"] != nil || m["hooks"] == nil || m["cleanupPeriodDays"] != 7.0 ||
		m["permissions"].(map[string]any)["defaultMode"] != "plan" || m["env"].(map[string]any)["ENABLE_TOOL_SEARCH"] != "1" {
		t.Fatalf("settings = %s", b)
	}
	mustRun(t, "claude", "config", "put", "env.ENABLE_TOOL_SEARCH", "false")
	b, _ = os.ReadFile(f)
	if strings.Contains(string(b), `"env"`) {
		t.Errorf("tắt env bool phải xoá biến (và env rỗng): %s", b)
	}
	var fs []field
	json.Unmarshal([]byte(mustRun(t, "claude", "config", "fields")), &fs)
	got := map[string]string{}
	for _, x := range fs {
		got[x.Key] = x.Value
	}
	if got["permissions.defaultMode"] != "plan" || got["cleanupPeriodDays"] != "7" || got["env.ENABLE_TOOL_SEARCH"] != "" || got["model"] != "" {
		t.Errorf("fields = %v", got)
	}
	for _, bad := range [][]string{{"permissions.defaultMode", "lol"}, {"cleanupPeriodDays", "x"}, {"hooks", "1"}} {
		if _, _, code := runCLI(t, "", append([]string{"claude", "config", "put"}, bad...)...); code == 0 {
			t.Errorf("put %v phải lỗi", bad)
		}
	}
}

func TestConfigPutTOMLKeepsTablesAndComments(t *testing.T) {
	h := tempHome(t)
	f := filepath.Join(h, ".codex", "config.toml")
	os.MkdirAll(filepath.Dir(f), 0o755)
	os.WriteFile(f, []byte("# note\nmodel = \"a\"\n\n[projects.\"/x\"]\nmodel = \"keep\"\n"), 0o600)
	mustRun(t, "gpt", "config", "put", "model", "b")
	mustRun(t, "gpt", "config", "put", "approval_policy", "never")
	mustRun(t, "gpt", "config", "put", "hide_agent_reasoning", "true")
	b, _ := os.ReadFile(f)
	want := "hide_agent_reasoning = true\napproval_policy = \"never\"\n# note\nmodel = \"b\"\n\n[projects.\"/x\"]\nmodel = \"keep\"\n"
	if string(b) != want {
		t.Errorf("toml =\n%s", b)
	}
	mustRun(t, "gpt", "config", "put", "approval_policy")
	if b, _ := os.ReadFile(f); strings.Contains(string(b), "approval_policy") {
		t.Errorf("xoá key: %s", b)
	}
	if fi, _ := os.Stat(f); fi.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v", fi.Mode())
	}
}

func TestAliasAddRmWritesFileAndSourcesOnce(t *testing.T) {
	h := setupClaude(t)
	rc := filepath.Join(h, ".zshrc")
	os.WriteFile(rc, []byte("alias vi='nvim'"), 0o644)
	mustRun(t, "claude", "add", "work")
	mustRun(t, "claude", "alias", "add", "claude-w", "work")
	mustRun(t, "claude", "alias", "add", "cw2", "work")
	b, _ := os.ReadFile(filepath.Join(h, ".config", "howl", "aliases.zsh"))
	if !strings.Contains(string(b), "alias claude-w='howl claude work --dangerously-skip-permissions'\n") {
		t.Errorf("aliases.zsh = %s", b)
	}
	if r, _ := os.ReadFile(rc); strings.Count(string(r), sourceLine) != 1 || !strings.HasPrefix(string(r), "alias vi='nvim'\n[ -f") {
		t.Errorf("zshrc = %s", r)
	}
	mustRun(t, "claude", "flags", "-c")
	if b, _ := os.ReadFile(filepath.Join(h, ".config", "howl", "aliases.zsh")); !strings.Contains(string(b), "alias claude-w='howl claude work -c'") {
		t.Errorf("đổi flags phải sinh lại alias: %s", b)
	}
	var st struct{ Aliases map[string]string }
	json.Unmarshal([]byte(mustRun(t, "claude", "status")), &st)
	if st.Aliases["claude-w"] != "work" {
		t.Errorf("status aliases = %v", st.Aliases)
	}
	mustRun(t, "claude", "alias", "rm", "claude-w")
	if b, _ := os.ReadFile(filepath.Join(h, ".config", "howl", "aliases.zsh")); strings.Contains(string(b), "claude-w") {
		t.Errorf("rm: %s", b)
	}
	for _, bad := range [][]string{{"add", "x'y", "work"}, {"add", "ok", "nope"}, {"rm", "nope"}} {
		if _, _, code := runCLI(t, "", append([]string{"claude", "alias"}, bad...)...); code == 0 {
			t.Errorf("alias %v phải lỗi", bad)
		}
	}
}
