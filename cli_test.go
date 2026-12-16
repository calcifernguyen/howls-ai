package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// runCLI chạy howl trong process: seam chính (argv + stdin -> stdout/stderr + exit code).
func runCLI(t *testing.T, stdin string, args ...string) (string, string, int) {
	t.Helper()
	var out, errb bytes.Buffer
	code := cli(args, strings.NewReader(stdin), &out, &errb)
	return out.String(), errb.String(), code
}

// tempHome: HOME tạm, xoá env account của shell đang chạy test.
func tempHome(t *testing.T) string {
	t.Helper()
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h) // Windows: UserHomeDir đọc biến này, không đọc HOME
	t.Setenv("SHELL", "/bin/zsh")
	old := powershell
	powershell = false // test mặc định cú pháp zsh; test PowerShell tự bật
	t.Cleanup(func() { powershell = old })
	for _, k := range []string{"CODEX_HOME", "CODEX_ACCOUNT", "CLAUDE_CONFIG_DIR", "CLAUDE_ACCOUNT", "AGY_ACCOUNT", "NO_COLOR"} {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
	return h
}

// modeOK: Windows không có quyền Unix nên không kiểm tra mode.
func modeOK(fi os.FileInfo, want os.FileMode) bool {
	return runtime.GOOS == "windows" || fi.Mode().Perm() == want
}

// skipWindows: test dựa vào script #!/bin/sh, PATH phân cách ":" hoặc HOME giả của agy.
func skipWindows(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("chỉ chạy trên Unix")
	}
}

func mustRun(t *testing.T, args ...string) string {
	t.Helper()
	out, errs, code := runCLI(t, "", args...)
	if code != 0 {
		t.Fatalf("howl %v: exit %d, stderr %q", args, code, errs)
	}
	return out
}

func TestGptAddLinksSharedItemsIdempotently(t *testing.T) {
	h := tempHome(t)
	os.MkdirAll(filepath.Join(h, ".codex", "skills"), 0o755)
	os.WriteFile(filepath.Join(h, ".codex", "config.toml"), []byte("x"), 0o644)
	acc := filepath.Join(h, ".codex-work")
	os.MkdirAll(acc, 0o755)
	os.WriteFile(filepath.Join(acc, "config.toml"), []byte("old"), 0o644) // file thật phải bị backup

	mustRun(t, "gpt", "add", "work")
	mustRun(t, "codex", "add", "work") // alias codex, chạy lại không đổi gì

	for _, item := range []string{"AGENTS.md", "config.toml", "hooks.json", "skills", "rules", "plugins", "prompts", "history.jsonl", "sessions"} {
		got, err := os.Readlink(filepath.Join(acc, item))
		if want := filepath.Join(h, ".codex", item); err != nil || got != want {
			t.Errorf("%s: link=%q err=%v, want %q", item, got, err, want)
		}
	}
	if fi, err := os.Stat(filepath.Join(h, ".codex", "rules")); err != nil || !fi.IsDir() {
		t.Error("thư mục shared chưa có phải được tạo")
	}
	if baks, _ := filepath.Glob(filepath.Join(acc, "config.toml.howl-bak-*")); len(baks) != 1 {
		t.Errorf("want 1 backup, got %v", baks)
	}
	if b, _ := os.ReadFile(filepath.Join(h, ".codex", "config.toml")); string(b) != "x" {
		t.Error("file của main không được đổi")
	}
}

func TestGptListShowsMainAndAddedAccountsOnly(t *testing.T) {
	h := tempHome(t)
	os.MkdirAll(filepath.Join(h, ".codex"), 0o755)
	mustRun(t, "gpt", "add", "work")
	os.MkdirAll(filepath.Join(h, ".codex-other"), 0o755) // không auth.json, không symlink: không phải account

	lines := strings.Split(strings.TrimRight(mustRun(t, "gpt", "list"), "\n"), "\n")
	want := [][]string{
		{"*", "main", "(chưa", "login)", filepath.Join(h, ".codex")}, // CODEX_HOME trống = main active
		{"work", "(chưa", "login)", filepath.Join(h, ".codex-work")},
	}
	if len(lines) != len(want) {
		t.Fatalf("list = %q", lines)
	}
	for i, l := range lines {
		if got := strings.Fields(l); strings.Join(got, "|") != strings.Join(want[i], "|") {
			t.Errorf("dòng %d = %q", i, l)
		}
	}
	if !strings.HasPrefix(lines[1], "  work       ") {
		t.Errorf("cột tên phải rộng 10: %q", lines[1])
	}

	t.Setenv("CODEX_HOME", filepath.Join(h, ".codex-work"))
	if out := mustRun(t, "gpt", "ls"); !strings.Contains(out, "* work") || strings.Contains(out, "* main") {
		t.Errorf("CODEX_HOME=work: %q", out)
	}
}

func TestAddRejectsBadNames(t *testing.T) {
	tempHome(t)
	for _, name := range []string{"main", "../x", "a.b", "-x", "list", "quota", "default"} {
		if _, errs, code := runCLI(t, "", "gpt", "add", name); code == 0 || !strings.Contains(errs, "howl:") {
			t.Errorf("add %q: exit %d stderr %q", name, code, errs)
		}
	}
}

func TestUnknownProvider(t *testing.T) {
	tempHome(t)
	if _, errs, code := runCLI(t, "", "nope", "list"); code == 0 || !strings.Contains(errs, "provider") {
		t.Errorf("exit %d stderr %q", code, errs)
	}
}

// fakeExec thay syscall.Exec, ghi lại lệnh sẽ chạy.
func fakeExec(t *testing.T) *[]string {
	t.Helper()
	var got []string
	old := execve
	execve = func(bin string, argv, env []string) error {
		got = append(append([]string{bin}, argv...), append([]string{"--env--"}, env...)...)
		return nil
	}
	t.Cleanup(func() { execve = old })
	return &got
}

func setupGpt(t *testing.T) string {
	h := tempHome(t)
	os.MkdirAll(filepath.Join(h, ".codex"), 0o755)
	mustRun(t, "gpt", "add", "work")
	return h
}

func TestGptEnvPrintsExports(t *testing.T) {
	h := setupGpt(t)
	want := `export CODEX_HOME=` + strconv.Quote(filepath.Join(h, ".codex-work")) + ` CODEX_ACCOUNT="work"` + "\n"
	if got := mustRun(t, "gpt", "env", "work"); got != want {
		t.Errorf("env = %q, want %q", got, want)
	}
	if _, errs, code := runCLI(t, "", "gpt", "env", "nope"); code == 0 || !strings.Contains(errs, "howl gpt add nope") {
		t.Errorf("account chưa có: exit %d %q", code, errs)
	}
}

func TestDefaultAccountIsStoredInHowlConfig(t *testing.T) {
	h := setupGpt(t)
	if got := mustRun(t, "gpt", "default"); got != "main\n" {
		t.Errorf("chưa set = %q", got)
	}
	if _, errs, code := runCLI(t, "", "gpt", "default", "nope"); code == 0 || !strings.Contains(errs, "chưa có") {
		t.Errorf("default nope: %d %q", code, errs)
	}
	mustRun(t, "gpt", "default", "work")
	if got := mustRun(t, "codex", "default"); got != "work\n" {
		t.Errorf("sau khi set = %q", got)
	}
	fi, err := os.Stat(filepath.Join(h, ".config", "howl", "config.json"))
	if err != nil || !modeOK(fi, 0o600) {
		t.Errorf("config.json: %v %v", fi, err)
	}
}

func TestGptAliasUsesDefaultFlags(t *testing.T) {
	setupGpt(t)
	want := "alias codex='howl gpt --sandbox workspace-write --ask-for-approval on-request'\n" +
		"alias codex-work='howl gpt work --sandbox workspace-write --ask-for-approval on-request'\n"
	if got := mustRun(t, "gpt", "alias"); got != want {
		t.Errorf("alias = %q", got)
	}
	if got := mustRun(t, "gpt", "alias", "work"); !strings.HasPrefix(got, "alias codex-work=") || strings.Count(got, "\n") != 1 {
		t.Errorf("alias work = %q", got)
	}
}

func TestGptRunExecsCodexWithAccountEnv(t *testing.T) {
	skipWindows(t)
	h := setupGpt(t)
	got := fakeExec(t)
	t.Setenv("CODEX_HOME", "/stale")
	t.Setenv("PATH", t.TempDir()+":"+os.Getenv("PATH"))
	bin := filepath.Join(strings.Split(os.Getenv("PATH"), ":")[0], "codex")
	os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755)

	mustRun(t, "gpt", "work", "resume", "--last")
	s := strings.Join(*got, " ")
	if !strings.HasPrefix(s, bin+" codex resume --last --env-- CODEX_HOME="+filepath.Join(h, ".codex-work")+" CODEX_ACCOUNT=work ") ||
		strings.Contains(s, "/stale") {
		t.Errorf("exec = %.300s", s)
	}

	mustRun(t, "gpt", "default", "work")
	mustRun(t, "gpt", "-c")
	if s := strings.Join(*got, " "); !strings.Contains(s, " codex -c --env-- CODEX_HOME="+filepath.Join(h, ".codex-work")) {
		t.Errorf("default run = %.300s", s)
	}
}

func TestRmMovesToTrashAndCleansConfig(t *testing.T) {
	h := tempHome(t)
	var delSvc string
	old := keychainDel
	keychainDel = func(s, _ string) error { delSvc = s; return nil }
	t.Cleanup(func() { keychainDel = old })
	os.MkdirAll(filepath.Join(h, ".claude"), 0o755)
	mustRun(t, "claude", "add", "work")
	mustRun(t, "claude", "default", "work")
	mustRun(t, "claude", "alias", "add", "cw", "work")
	dir := filepath.Join(h, ".claude-work")

	mustRun(t, "claude", "rm", "work")

	if exists(dir) {
		t.Fatal("thư mục account còn")
	}
	if m, _ := filepath.Glob(filepath.Join(h, ".Trash", ".claude-work-*")); len(m) != 1 {
		t.Fatalf("trash: %v", m)
	}
	if delSvc != keychainService(dir, true) {
		t.Errorf("keychain service %q", delSvc)
	}
	cfg, _ := loadConfig()
	if cfg.Default["claude"] != "" || len(cfg.Aliases) != 0 {
		t.Errorf("config chưa dọn: %+v", cfg)
	}
	if b, _ := os.ReadFile(aliasesFile()); strings.Contains(string(b), "cw") {
		t.Error("aliases.zsh còn alias cw")
	}
	for _, args := range [][]string{{"claude", "rm", "main"}, {"claude", "rm", "nope"}, {"claude", "rm"}} {
		if _, _, code := runCLI(t, "", args...); code == 0 {
			t.Errorf("%v phải lỗi", args)
		}
	}
}
