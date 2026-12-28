package main

// gpt: Codex CLI. Mỗi account = 1 CODEX_HOME; credential trong <dir>/auth.json nên tự tách theo thư mục.

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type gpt struct{}

var gptShared = []string{"AGENTS.md", "config.toml", "hooks.json", "skills", "rules", "plugins", "prompts", "history.jsonl", "sessions"}
var gptSharedDirs = map[string]bool{"skills": true, "rules": true, "plugins": true, "prompts": true, "sessions": true}

func (gpt) name() string    { return "gpt" }
func (gpt) prefix() string  { return ".codex-" }
func (gpt) homeVar() string { return "CODEX_HOME" }
func (gpt) bin() string     { return "codex" }
func (gpt) drop() []string  { return []string{"CODEX_HOME", "CODEX_ACCOUNT"} }
func (gpt) defaultFlags() string {
	return "--sandbox workspace-write --ask-for-approval on-request"
}
func (g gpt) vars(acct string) []string {
	return []string{"CODEX_HOME=" + g.dir(acct), "CODEX_ACCOUNT=" + acct}
}

// launch: API account chạy kèm profile riêng; lệnh codex không nhận --profile (login, app-server) thì codex tự báo lỗi.
func (g gpt) launch(acct string, args []string) ([]string, error) {
	if g.isAPI(acct) {
		return append([]string{"--profile", gptProfile}, args...), nil
	}
	return args, nil
}
func (g gpt) dir(acct string) string {
	return accountDir(g, filepath.Join(home(), ".codex"), acct)
}

// isAccount: đã login (auth.json) hoặc tạo bởi howl (config.toml là symlink).
func (gpt) isAccount(d string) bool {
	return exists(filepath.Join(d, "auth.json")) || isSymlink(filepath.Join(d, "config.toml"))
}

func (g gpt) add(acct string, out io.Writer) error {
	if err := os.MkdirAll(g.dir(acct), 0o755); err != nil {
		return err
	}
	return linkShared(g.dir("main"), g.dir(acct), gptShared, gptSharedDirs, true, out)
}

type codexTokens struct {
	IDToken     string `json:"id_token"`
	AccessToken string `json:"access_token"`
	AccountID   string `json:"account_id"`
}

func readCodexAuth(dir string) (codexTokens, error) {
	var a struct {
		Tokens codexTokens `json:"tokens"`
	}
	b, err := os.ReadFile(filepath.Join(dir, "auth.json"))
	if err == nil {
		err = json.Unmarshal(b, &a)
	}
	return a.Tokens, err
}

// jwtClaims: decode payload JWT (không verify chữ ký, chỉ để đọc).
func jwtClaims(tok string, v any) error {
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return fmt.Errorf("JWT không hợp lệ")
	}
	b, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func (g gpt) email(acct string) string {
	if g.isAPI(acct) {
		return g.apiName(acct)
	}
	t, err := readCodexAuth(g.dir(acct))
	var c struct {
		Email string `json:"email"`
	}
	if err != nil || jwtClaims(t.IDToken, &c) != nil || c.Email == "" {
		return "(chưa login)"
	}
	return c.Email
}

// token: access token từ auth.json; hết hạn thì refresh và ghi lại auth.json.
func (g gpt) token(acct string) (codexTokens, error) {
	dir := g.dir(acct)
	t, err := readCodexAuth(dir)
	if err != nil || t.AccessToken == "" {
		return t, fmt.Errorf("chưa login, chạy: howl gpt %s", acct)
	}
	expired := func(t codexTokens) bool {
		var c struct {
			Exp int64 `json:"exp"`
		}
		return jwtClaims(t.AccessToken, &c) == nil && c.Exp < time.Now().Unix()
	}
	if !expired(t) {
		return t, nil
	}
	err = withLock("gpt-"+acct, func() error {
		if t, err = readCodexAuth(dir); err != nil || !expired(t) { // process khác có thể vừa refresh
			return err
		}
		if err := refreshCodexAuth(dir); err != nil {
			return err
		}
		t, err = readCodexAuth(dir)
		return err
	})
	if err != nil {
		return t, fmt.Errorf("token hết hạn, refresh lỗi (%v); chạy: howl gpt %s", err, acct)
	}
	return t, nil
}

func (g gpt) quota(acct string) (quotaResult, error) {
	if g.isAPI(acct) {
		return quotaResult{Note: "api key: không có quota ChatGPT"}, nil
	}
	t, err := g.token(acct)
	if err != nil {
		return quotaResult{}, err
	}
	body, err := httpGet("https://chatgpt.com/backend-api/wham/usage", map[string]string{
		"Authorization": "Bearer " + t.AccessToken, "ChatGPT-Account-Id": t.AccountID, "User-Agent": "codex",
	})
	if err != nil {
		return quotaResult{}, err
	}
	return parseCodexUsage(body)
}

// windowLabel: 18000s -> 5h, 604800s -> 7d.
func windowLabel(sec int64) string {
	m := sec / 60
	switch {
	case m > 0 && m%1440 == 0:
		return fmt.Sprintf("%dd", m/1440)
	case m > 0 && m%60 == 0:
		return fmt.Sprintf("%dh", m/60)
	}
	return fmt.Sprintf("%dm", m)
}

// parseCodexUsage: schema RateLimitStatusPayload của codex.
func parseCodexUsage(body []byte) (quotaResult, error) {
	type win struct {
		UsedPercent        float64 `json:"used_percent"`
		LimitWindowSeconds int64   `json:"limit_window_seconds"`
		ResetAt            int64   `json:"reset_at"`
	}
	var u struct {
		PlanType  string `json:"plan_type"`
		RateLimit *struct {
			Primary   *win `json:"primary_window"`
			Secondary *win `json:"secondary_window"`
		} `json:"rate_limit"`
	}
	if err := json.Unmarshal(body, &u); err != nil {
		return quotaResult{}, err
	}
	r := quotaResult{Plan: u.PlanType}
	if u.RateLimit == nil {
		r.Note = "(không có rate limit)"
		return r, nil
	}
	for _, w := range []*win{u.RateLimit.Primary, u.RateLimit.Secondary} {
		if w == nil {
			continue
		}
		x := window{Label: windowLabel(w.LimitWindowSeconds), Used: w.UsedPercent}
		if w.ResetAt > 0 {
			x.ResetsAt = time.Unix(w.ResetAt, 0)
		}
		r.Windows = append(r.Windows, x)
	}
	return r, nil
}

func (gpt) configFile() string { return filepath.Join(home(), ".codex", "config.toml") }
