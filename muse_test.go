package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMuseHasOnlyMainAccount(t *testing.T) {
	h := tempHome(t)
	d := filepath.Join(h, ".config", "muse")
	os.MkdirAll(d, 0o700)
	os.WriteFile(filepath.Join(d, "auth.json"), []byte(`{"providers":{"meta":{"user_email":"m@x.com"}}}`), 0o600)

	if got := strings.Fields(mustRun(t, "muse", "list")); strings.Join(got, "|") != "*|main|m@x.com|"+d {
		t.Errorf("list = %v", got)
	}
	if _, errs, code := runCLI(t, "", "muse", "add", "work"); code == 0 || !strings.Contains(errs, "main") {
		t.Errorf("add: %d %q", code, errs)
	}
	if got := mustRun(t, "muse", "env", "main"); got != "" {
		t.Errorf("env không có biến nào thì không in gì (eval \"export\" sẽ in mọi biến): %q", got)
	}
	if got := mustRun(t, "muse", "alias"); got != "alias muse='howl muse'\n" {
		t.Errorf("alias = %q", got)
	}
}

func TestMuseQuotaText(t *testing.T) {
	for _, body := range []string{
		`{"observedAtMs":1,"tier":"pro","window":{"usedPercent":30,"windowDurationMins":300,"resetsAtMs":1790586000000},"weekly":{"usedPercent":120,"resetsAtMs":1790586000000}}`,
		`{"usage":{"observedAtMs":1,"tier":"pro","window":{"usedPercent":30,"windowDurationMins":300,"resetsAtMs":1790586000000},"weekly":{"usedPercent":120,"resetsAtMs":1790586000000}}}`,
	} {
		r, err := parseMuseUsage([]byte(body))
		want := "main       m@x.com [pro]\n" +
			"  5h         ██████░░░░░░░░░░░░░░  30%  reset Mon 09:00\n" +
			"  7d         ████████████████████ 120%  reset Mon 09:00\n"
		if got := quotaText(t, muse{}, "main", "m@x.com", r, err); got != want {
			t.Errorf("got\n%s\nwant\n%s", got, want)
		}
	}
	r, err := parseMuseUsage([]byte(`{}`))
	if got := quotaText(t, muse{}, "main", "m@x.com", r, err); got != "main       m@x.com\n  (chưa có số liệu usage)\n" {
		t.Errorf("rỗng: %q", got)
	}
}

func TestMuseUsageCLIShape(t *testing.T) {
	r, err := parseMuseUsage([]byte(`{"schemaVersion":1,"allowance":null,"reason":"no_allowance","hint":null}`))
	if err != nil || r.Note != "không có allowance (no_allowance)" || len(r.Windows) != 0 {
		t.Errorf("r = %+v err = %v", r, err)
	}
	r, _ = parseMuseUsage([]byte(`{"schemaVersion":1,"allowance":{"tier":"pro","window":{"usedPercent":30,"windowDurationMins":300,"resetsAtMs":1790586000000}}}`))
	if r.Plan != "pro" || len(r.Windows) != 1 || r.Windows[0].Used != 30 {
		t.Errorf("allowance: %+v", r)
	}
}
