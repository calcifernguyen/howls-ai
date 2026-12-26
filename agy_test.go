package main

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestAgyAddLinksHomeAndSharedGemini(t *testing.T) {
	skipWindows(t)
	h := tempHome(t)
	g := filepath.Join(h, ".gemini")
	os.MkdirAll(filepath.Join(g, "config"), 0o755)
	os.MkdirAll(filepath.Join(g, "antigravity-cli"), 0o755)
	os.WriteFile(filepath.Join(g, "antigravity-cli", "settings.json"), []byte("{}"), 0o600)
	os.MkdirAll(filepath.Join(h, "Library", "Keychains"), 0o755)
	os.WriteFile(filepath.Join(h, ".gitconfig"), []byte("x"), 0o644)
	acc := filepath.Join(h, ".agy-work")
	old := filepath.Join(acc, ".gemini", "antigravity-cli", "settings.json")
	os.MkdirAll(filepath.Dir(old), 0o755)
	os.WriteFile(old, []byte("old"), 0o600)

	mustRun(t, "agy", "add", "work")
	mustRun(t, "agy", "add", "work")

	for _, item := range []string{"config", "antigravity-cli/settings.json", "antigravity-cli/brain"} {
		if got, err := os.Readlink(filepath.Join(acc, ".gemini", item)); err != nil || got != filepath.Join(g, item) {
			t.Errorf("%s: link=%q err=%v", item, got, err)
		}
	}
	if _, err := os.Lstat(filepath.Join(acc, ".gemini", "GEMINI.md")); err == nil {
		t.Error("file nguồn chưa có không được tạo link")
	}
	if got, _ := os.Readlink(filepath.Join(acc, ".gitconfig")); got != filepath.Join(h, ".gitconfig") {
		t.Errorf(".gitconfig link = %q", got)
	}
	for _, p := range []string{"Library", ".gemini", ".agy-work"} {
		if isSymlink(filepath.Join(acc, p)) {
			t.Errorf("%s không được symlink (Library kéo keychain vào, làm chung token)", p)
		}
	}
	if baks, _ := filepath.Glob(old + ".howl-bak-*"); len(baks) != 1 {
		t.Errorf("want 1 backup, got %v", baks)
	}
}

func TestAgyListInsideFakeHomeUsesRealHome(t *testing.T) {
	skipWindows(t)
	h := tempHome(t)
	os.MkdirAll(filepath.Join(h, ".gemini"), 0o755)
	mustRun(t, "agy", "add", "w")
	logs := filepath.Join(h, ".agy-w", ".gemini", "antigravity-cli", "log")
	os.MkdirAll(logs, 0o755)
	os.WriteFile(filepath.Join(logs, "cli-20260101_000000.log"), []byte("applyAuthResult: email=old@x.com, authMethod=consumer\n"), 0o644)
	os.WriteFile(filepath.Join(logs, "cli-20260201_000000.log"), []byte(
		"applyAuthResult: email=a@x.com, x\napplyAuthResult: email=b@x.com, x\n"), 0o644)
	os.WriteFile(filepath.Join(logs, "cli-20260301_000000.log"), []byte("not logged in\n"), 0o644)

	t.Setenv("HOME", filepath.Join(h, ".agy-w")) // đang trong session account w
	out := mustRun(t, "agy", "list")
	want := []string{
		"main|(không|rõ)|" + h,
		"*|w|b@x.com|" + filepath.Join(h, ".agy-w"),
	}
	for i, l := range strings.Split(strings.TrimSpace(out), "\n") {
		if got := strings.Join(strings.Fields(l), "|"); i >= len(want) || got != want[i] {
			t.Errorf("dòng %d = %q", i, l)
		}
	}
	if got := mustRun(t, "agy", "env", "w"); got != `export HOME="`+filepath.Join(h, ".agy-w")+`" AGY_ACCOUNT="w"`+"\n" {
		t.Errorf("env = %q", got)
	}
}

func TestAgyQuotaTextMatchesHag(t *testing.T) {
	summary := `{"groups":[{"displayName":"Claude and GPT models","buckets":[
		{"window":"5h","resetTime":"2026-09-24T14:49:20Z","remainingFraction":0.25},
		{"window":"weekly","resetTime":"2026-10-01T09:49:20Z"}]}]}`
	models := `{"models":{
		"a":{"displayName":"Gemini 3 Flash","modelProvider":"MODEL_PROVIDER_GOOGLE","quotaInfo":{"remainingFraction":0.85,"resetTime":"2026-11-20T05:41:47Z"}},
		"b":{"displayName":"Gemini 2.5 Pro","modelProvider":"MODEL_PROVIDER_GOOGLE","quotaInfo":{"remainingFraction":0.85,"resetTime":"2026-11-20T05:41:47Z"}},
		"c":{"modelProvider":"MODEL_PROVIDER_GOOGLE","quotaInfo":{"remainingFraction":1}},
		"d":{"displayName":"Claude Opus","modelProvider":"MODEL_PROVIDER_ANTHROPIC","quotaInfo":{"resetTime":"2026-11-25T03:56:36Z"}}}}`
	r, err := parseAgyQuota([]byte(summary), []byte(models))
	want := "main a@x.com\n" +
		"  Claude and GPT models\n" +
		"    5h      █████░░░░░░░░░░░░░░░   25%  reset 09-24 14:49\n" +
		"    weekly  ░░░░░░░░░░░░░░░░░░░░    0%  reset 10-01 09:49\n" + // remainingFraction vắng (proto3 bỏ số 0) = 0%
		"  Gemini models\n" +
		"    quota   █████████████████░░░   85%  reset 11-20 05:41\n"
	if got := quotaText(t, agy{}, "main", "a@x.com", r, err); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if r.Windows[0].Used != 75 {
		t.Errorf("status JSON phải dùng %% đã dùng, got %v", r.Windows[0].Used)
	}
	if got := quotaText(t, agy{}, "w", "(không rõ)", quotaResult{}, os.ErrNotExist); got != "w (không rõ)\n  lỗi: file does not exist\n" {
		t.Errorf("lỗi: %q", got)
	}
}

func TestAgyExpiredTokenNeedsOAuthClient(t *testing.T) {
	h := tempHome(t)
	t.Setenv("HOWL_AGY_OAUTH_CLIENT_ID", "")
	t.Setenv("HOWL_AGY_OAUTH_CLIENT_SECRET", "")
	t.Setenv("PATH", t.TempDir()) // không có binary agy để quét client
	p := filepath.Join(h, ".agy-w", agyTokenFile)
	os.MkdirAll(filepath.Dir(p), 0o700)
	tok, _ := json.Marshal(map[string]any{"token": map[string]any{"access_token": "a", "refresh_token": "r", "expiry": time.Now().Add(-time.Hour)}})
	os.WriteFile(p, tok, 0o600)
	if _, err := (agy{}).quota("w"); err == nil || !strings.Contains(err.Error(), "agyOAuth") {
		t.Errorf("err = %v", err)
	}
}

// agy mới lưu token đang dùng ở keychain "antigravity-unified"; token file và mục "antigravity" có thể còn của tài khoản cũ.
func TestAgyMainPrefersUnifiedKeychainToken(t *testing.T) {
	h := tempHome(t)
	tok := func(s string) []byte { return []byte(`{"token":{"access_token":"` + s + `"}}`) }
	items := map[string][]byte{
		"antigravity-unified": []byte("go-keyring-base64:" + base64.StdEncoding.EncodeToString(tok("unified"))),
		"antigravity":         tok("legacy"),
	}
	old := keychain
	keychain = func(_, a string) ([]byte, error) {
		if b, ok := items[a]; ok {
			return b, nil
		}
		return nil, os.ErrNotExist
	}
	defer func() { keychain = old }()
	for _, d := range []string{h, filepath.Join(h, ".agy-w")} {
		p := filepath.Join(d, agyTokenFile)
		os.MkdirAll(filepath.Dir(p), 0o700)
		os.WriteFile(p, tok("file"), 0o600)
	}
	check := func(acct, want string) {
		t.Helper()
		if got, err := (agy{}).readToken(acct); err != nil || got.AccessToken != want {
			t.Errorf("%s = %q, %v; want %q", acct, got.AccessToken, err, want)
		}
	}
	check("main", "unified")
	check("w", "file") // account phụ không được lấy token của main
	delete(items, "antigravity-unified")
	check("main", "file")
	os.Remove(filepath.Join(h, agyTokenFile))
	check("main", "legacy")
}

func TestAgyQuotaAsksAgy(t *testing.T) {
	skipWindows(t)
	h := tempHome(t)
	for _, d := range []string{h, filepath.Join(h, ".agy-w")} {
		p := filepath.Join(d, agyTokenFile)
		os.MkdirAll(filepath.Dir(p), 0o700)
		os.WriteFile(p, []byte(`{"token":{"access_token":"a"}}`), 0o600)
	}
	old := keychain
	keychain = func(_, _ string) ([]byte, error) { return nil, os.ErrNotExist }
	defer func() { keychain = old }()
	bin := t.TempDir()
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	fake := func(version, usage string) {
		os.WriteFile(filepath.Join(bin, "agy"), []byte("#!/bin/sh\n[ \"$1\" = --version ] && { echo "+version+"; exit; }\n[ \"$*\" = '-p /usage' ] || exit 9\n"+usage), 0o755)
	}

	fake("1.6.4", `echo "$HOME" > "$0.home"; printf 'Gemini Models\tWeekly Limit Remaining\t49%%\t2026-12-29T03:19:01Z\nGemini Models\tFive Hour Limit Remaining\t2%%\t\nClaude and GPT models\tFive Hour Limit Remaining\tdisabled\t\n'`)
	r, err := (agy{}).quota("w")
	want := []window{
		{Group: "Gemini Models", Label: "weekly", Used: 51, ResetsAt: time.Date(2026, 12, 29, 3, 19, 1, 0, time.UTC)},
		{Group: "Gemini Models", Label: "5h", Used: 98},
	}
	if err != nil || !slices.Equal(r.Windows, want) {
		t.Errorf("windows = %+v, %v", r.Windows, err)
	}
	if b, _ := os.ReadFile(filepath.Join(bin, "agy.home")); strings.TrimSpace(string(b)) != filepath.Join(h, ".agy-w") {
		t.Errorf("phải hỏi đúng account, HOME = %s", b)
	}

	fake("1.6.4", "echo hỏng >&2; exit 1")
	if _, err := (agy{}).quota("main"); err == nil || !strings.Contains(err.Error(), "hỏng") {
		t.Errorf("agy lỗi: %v", err)
	}
	fake("1.6.4", "echo Xin chào")
	if _, err := (agy{}).quota("main"); err == nil {
		t.Error("đầu ra lạ phải báo lỗi, không được coi là 0%")
	}
	// Bản cũ coi /usage là câu hỏi gửi cho model nên không được gọi.
	fake("1.1.10", `touch "$0.called"`)
	if canAskUsage(filepath.Join(bin, "agy")) || !func() bool { fake("1.1.11", ""); return canAskUsage(filepath.Join(bin, "agy")) }() {
		t.Error("chỉ gọi /usage từ agy 1.1.11")
	}
}
