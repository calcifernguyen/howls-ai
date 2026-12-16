package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func fakeBin(t *testing.T, name string) string {
	t.Helper()
	d := t.TempDir()
	t.Setenv("PATH", d+":"+os.Getenv("PATH"))
	p := filepath.Join(d, name)
	os.WriteFile(p, []byte("#!/bin/sh\n"), 0o755)
	return p
}

func setupClaude(t *testing.T) string {
	h := tempHome(t)
	os.MkdirAll(filepath.Join(h, ".claude"), 0o755)
	return h
}

func TestClaudeEnvMainUsesNoConfigDir(t *testing.T) {
	h := setupClaude(t)
	if got := mustRun(t, "claude", "env", "main"); got != `unset CLAUDE_CONFIG_DIR CLAUDE_CODE_SUBAGENT_MODEL; export CLAUDE_ACCOUNT="main"`+"\n" {
		t.Errorf("main = %q", got)
	}
	mustRun(t, "claude", "add", "work")
	want := `unset CLAUDE_CODE_SUBAGENT_MODEL; export CLAUDE_CONFIG_DIR=` + strconv.Quote(filepath.Join(h, ".claude-work")) + ` CLAUDE_ACCOUNT="work"` + "\n"
	if got := mustRun(t, "claude", "env", "work"); got != want {
		t.Errorf("work = %q", got)
	}
}

func TestClaudeAddAPIStoresOverlayPrivately(t *testing.T) {
	h := setupClaude(t)
	f := filepath.Join(h, ".claude-x", "hcc-settings.json")
	if _, _, code := runCLI(t, "\n", "claude", "add-api", "x"); code == 0 {
		t.Error("key rỗng phải lỗi")
	}
	if _, errs, code := runCLI(t, "sk-1\n\n", "claude", "add-api", "x"); code != 0 {
		t.Fatal(errs)
	}
	if fi, err := os.Stat(f); err != nil || !modeOK(fi, 0o600) {
		t.Fatalf("overlay: %v %v", fi, err)
	}
	if b, _ := os.ReadFile(f); !strings.Contains(string(b), `"ANTHROPIC_API_KEY": "sk-1"`) {
		t.Errorf("overlay = %s", b)
	}
	if out := mustRun(t, "claude", "list"); !strings.Contains(out, "x          (api) ") {
		t.Errorf("list = %q", out)
	}

	os.WriteFile(f, []byte(`{"model":"opus","env":{"ANTHROPIC_API_KEY":"sk-1","FOO":"1"}}`), 0o644)
	if _, errs, code := runCLI(t, "tok\nhttps://api.z.ai/anthropic\n", "claude", "add-api", "x"); code != 0 {
		t.Fatal(errs)
	}
	b, _ := os.ReadFile(f)
	for _, want := range []string{`"model": "opus"`, `"FOO": "1"`, `"ANTHROPIC_AUTH_TOKEN": "tok"`, `"ANTHROPIC_BASE_URL": "https://api.z.ai/anthropic"`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("thiếu %s trong %s", want, b)
		}
	}
	if strings.Contains(string(b), "ANTHROPIC_API_KEY") {
		t.Error("key cũ phải bị bỏ")
	}
	if fi, _ := os.Stat(f); !modeOK(fi, 0o600) {
		t.Errorf("mode = %v (file cũ 0644 phải bị siết)", fi.Mode())
	}
	out := mustRun(t, "claude", "quota", "x")
	if out != "x          (api api.z.ai)\n  api key: không có quota OAuth\n" {
		t.Errorf("quota api = %q", out)
	}
}

func TestClaudeRunIsolatesAccounts(t *testing.T) {
	skipWindows(t)
	h := setupClaude(t)
	bin := fakeBin(t, "claude")
	got := fakeExec(t)
	runCLI(t, "tok\nhttps://api.meta.ai\n", "claude", "add-api", "muse")
	mem := filepath.Join(h, ".claude-mem", "settings.json")
	os.MkdirAll(filepath.Dir(mem), 0o700)
	os.WriteFile(mem, []byte(`{"CLAUDE_MEM_MODEL":"m","CLAUDE_MEM_CLAUDE_CONFIG_DIR":"/old"}`), 0o600)
	// shell cha đang ở trong session account api khác
	t.Setenv("ANTHROPIC_BASE_URL", "https://other")
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "leak")
	t.Setenv("CLAUDE_CODE_SUBAGENT_MODEL", "m")
	t.Setenv("CLAUDE_CONFIG_DIR", "/stale")
	t.Setenv("CLAUDE_CODE_EFFORT", "high")

	mustRun(t, "claude", "muse", "-c")
	dir := filepath.Join(h, ".claude-muse")
	s := strings.Join(*got, " ")
	if !strings.HasPrefix(s, bin+" claude --settings "+filepath.Join(dir, "hcc-settings.json")+" -c --env-- CLAUDE_CONFIG_DIR="+dir+" CLAUDE_ACCOUNT=muse ") {
		t.Errorf("exec = %.300s", s)
	}
	for _, leak := range []string{" ANTHROPIC_", "/stale", " CLAUDE_CODE_SUBAGENT_MODEL="} {
		if strings.Contains(s, leak) {
			t.Errorf("env con còn %s", leak)
		}
	}
	if !strings.Contains(s, "CLAUDE_CODE_EFFORT=high") {
		t.Error("env khác phải giữ")
	}
	if b, _ := os.ReadFile(mem); !strings.Contains(string(b), `"/old"`) {
		t.Errorf("API account không được ghi vào claude-mem (không đọc overlay): %s", b)
	}

	*got = nil
	mustRun(t, "claude", "main")
	if s := strings.Join(*got, " "); !strings.Contains(s, "--env-- CLAUDE_ACCOUNT=main ") || strings.Contains(s, " CLAUDE_CONFIG_DIR=") || strings.Contains(s, "--settings") {
		t.Errorf("main exec = %.200s", s)
	}
}

func TestClaudeQuotaTextMatchesHcc(t *testing.T) {
	r, err := parseClaudeUsage([]byte(`{"five_hour":{"utilization":12.4,"resets_at":null},"seven_day":{"utilization":40,"resets_at":"2026-09-28T09:00:00Z"},"seven_day_opus":null}`))
	want := "main       a@x.com\n" +
		"  5h         ██░░░░░░░░░░░░░░░░░░  12%\n" +
		"  7d         ████████░░░░░░░░░░░░  40%  reset Mon 09:00\n"
	if got := quotaText(t, claude{}, "main", "a@x.com", r, err); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestClaudeMemPinAndAuto(t *testing.T) {
	h := setupClaude(t)
	fakeBin(t, "claude")
	fakeExec(t)
	mem := filepath.Join(h, ".claude-mem", "settings.json")
	os.MkdirAll(filepath.Dir(mem), 0o700)
	os.WriteFile(mem, []byte(`{"CLAUDE_MEM_MODEL":"m","CLAUDE_MEM_CLAUDE_CONFIG_DIR":"/old"}`), 0o600)
	memDir := func() string {
		b, _ := os.ReadFile(mem)
		var m map[string]any
		json.Unmarshal(b, &m)
		d, _ := m["CLAUDE_MEM_CLAUDE_CONFIG_DIR"].(string)
		return d
	}
	mustRun(t, "claude", "add", "work")
	mustRun(t, "claude", "add", "other")
	runCLI(t, "tok\n\n", "claude", "add-api", "api")
	work := filepath.Join(h, ".claude-work")

	mustRun(t, "claude", "mem", "work")
	if memDir() != work {
		t.Fatalf("mem work = %q", memDir())
	}
	mustRun(t, "claude", "other")
	if memDir() != work {
		t.Errorf("đã ghim, launch account khác không được đổi: %q", memDir())
	}
	if got := mustRun(t, "claude", "mem"); got != "work (ghim)\n" {
		t.Errorf("mem = %q", got)
	}
	var st struct {
		MemAccount   string `json:"memAccount"`
		MemPinned    bool   `json:"memPinned"`
		Capabilities struct{ Mem bool }
	}
	json.Unmarshal([]byte(mustRun(t, "claude", "status")), &st)
	if st.MemAccount != "work" || !st.MemPinned || !st.Capabilities.Mem {
		t.Errorf("status = %+v", st)
	}

	mustRun(t, "claude", "mem", "main")
	if memDir() != "" {
		t.Errorf("main phải rỗng (keychain không hash): %q", memDir())
	}
	if _, _, code := runCLI(t, "", "claude", "mem", "api"); code == 0 {
		t.Error("API account phải bị từ chối")
	}

	mustRun(t, "claude", "mem", "auto")
	mustRun(t, "claude", "other")
	if memDir() != filepath.Join(h, ".claude-other") {
		t.Errorf("auto: launch phải ghi đè: %q", memDir())
	}
	if got := mustRun(t, "claude", "mem"); got != "other (auto)\n" {
		t.Errorf("mem auto = %q", got)
	}
}
