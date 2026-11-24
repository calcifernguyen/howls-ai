package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"
)

// Seam phụ: JSON trả về từ API quota -> text howl in ra.
func quotaText(t *testing.T, p provider, name, email string, r quotaResult, err error) string {
	t.Helper()
	old := time.Local
	time.Local = time.UTC
	t.Cleanup(func() { time.Local = old })
	var b bytes.Buffer
	renderQuota(&b, p, name, email, r, err, false)
	return b.String()
}

func TestGptQuotaTextMatchesHcx(t *testing.T) {
	body := `{"plan_type":"plus","rate_limit":{"allowed":true,` +
		`"primary_window":{"used_percent":12,"limit_window_seconds":18000,"reset_at":0},` +
		`"secondary_window":{"used_percent":40,"limit_window_seconds":604800,"reset_at":1790586000}}}`
	r, err := parseCodexUsage([]byte(body))
	want := "main       a@x.com [plus]\n" +
		"  5h         ██░░░░░░░░░░░░░░░░░░  12%\n" +
		"  7d         ████████░░░░░░░░░░░░  40%  reset Mon 09:00\n"
	if got := quotaText(t, gpt{}, "main", "a@x.com", r, err); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestGptQuotaWithoutRateLimitOrWithError(t *testing.T) {
	r, err := parseCodexUsage([]byte(`{"plan_type":"free"}`))
	if got := quotaText(t, gpt{}, "w", "b@x.com", r, err); got != "w          b@x.com [free]\n  (không có rate limit)\n" {
		t.Errorf("không rate limit: %q", got)
	}
	got := quotaText(t, gpt{}, "w", "(chưa login)", quotaResult{}, errors.New("chưa login, chạy: howl gpt w"))
	if got != "w          (chưa login)\n  lỗi: chưa login, chạy: howl gpt w\n" {
		t.Errorf("lỗi: %q", got)
	}
}

func TestBarFillAndColor(t *testing.T) {
	for pct, n := range map[float64]int{0: 0, -5: 0, 100: 20, 150: 20, 12.4: 2} {
		if got := bar(pct, pct, false); got != strings.Repeat("█", n)+strings.Repeat("░", 20-n) {
			t.Errorf("bar(%v) = %q", pct, got)
		}
	}
	for used, code := range map[float64]string{10: "32", 60: "33", 90: "31"} {
		if b := bar(used, used, true); !strings.HasPrefix(b, "\x1b["+code+"m") || !strings.HasSuffix(b, "\x1b[0m") {
			t.Errorf("used %v: %q", used, b)
		}
	}
}

func TestGptQuotaRejectsExpiredOrMissingToken(t *testing.T) {
	h := setupGpt(t)
	_ = h
	if _, err := (gpt{}).quota("work"); err == nil || !strings.Contains(err.Error(), "chưa login") {
		t.Errorf("chưa login: %v", err)
	}
}
