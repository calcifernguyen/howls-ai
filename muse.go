package main

// muse: Meta muse CLI. Credential nằm trong keychain dùng chung nên chỉ có account main.
// ponytail: nhiều account cần kiểm chứng tách keychain (HOME giả như agy hoặc MUSE_AUTH_PATH).

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type muse struct{}

func (muse) name() string                                     { return "muse" }
func (muse) bin() string                                      { return "muse" }
func (muse) prefix() string                                   { return "" }
func (muse) homeVar() string                                  { return "" }
func (muse) isAccount(string) bool                            { return false }
func (muse) vars(string) []string                             { return nil }
func (muse) drop() []string                                   { return nil }
func (muse) defaultFlags() string                             { return "" }
func (muse) launch(_ string, args []string) ([]string, error) { return args, nil }
func (m muse) dir(acct string) string {
	return accountDir(m, filepath.Join(home(), ".config", "muse"), acct)
}

func (muse) add(string, io.Writer) error {
	return fmt.Errorf("muse chỉ hỗ trợ account main")
}

func (m muse) email(acct string) string {
	var a struct {
		Providers struct {
			Meta struct {
				Email string `json:"user_email"`
			} `json:"meta"`
		} `json:"providers"`
	}
	b, err := os.ReadFile(filepath.Join(m.dir(acct), "auth.json"))
	if err != nil || json.Unmarshal(b, &a) != nil || a.Providers.Meta.Email == "" {
		return "(chưa login)"
	}
	return a.Providers.Meta.Email
}

func (muse) quota(string) (quotaResult, error) {
	var stderr bytes.Buffer
	cmd := exec.Command("muse", "usage", "--json")
	cmd.Stderr = &stderr
	cmd.Env = append(os.Environ(), "MUSE_NO_AUTO_UPDATE=1")
	out, err := cmd.Output()
	if err != nil {
		if s := strings.TrimSpace(stderr.String()); s != "" {
			return quotaResult{}, fmt.Errorf("%s (chạy: muse login)", s)
		}
		return quotaResult{}, err
	}
	return parseMuseUsage(out)
}

// parseMuseUsage: SubscriptionUsage trong MSP schema (`muse schema`), trần hoặc bọc {usage}.
func parseMuseUsage(body []byte) (quotaResult, error) {
	type win struct {
		UsedPercent        float64 `json:"usedPercent"`
		WindowDurationMins int64   `json:"windowDurationMins"`
		ResetsAtMs         int64   `json:"resetsAtMs"`
	}
	type usage struct {
		Tier   string `json:"tier"`
		Window *win   `json:"window"`
		Weekly *win   `json:"weekly"`
	}
	// `muse usage --json`: {allowance, reason}; MSP usage/read: {usage}; hoặc SubscriptionUsage trần.
	var u struct {
		usage
		Usage     *usage `json:"usage"`
		Allowance *usage `json:"allowance"`
		Reason    string `json:"reason"`
	}
	if err := json.Unmarshal(body, &u); err != nil {
		return quotaResult{}, err
	}
	x := u.usage
	for _, v := range []*usage{u.Usage, u.Allowance} {
		if v != nil {
			x = *v
		}
	}
	r := quotaResult{Plan: x.Tier}
	if x.Weekly != nil {
		x.Weekly.WindowDurationMins = 7 * 1440
	}
	for _, w := range []*win{x.Window, x.Weekly} {
		if w == nil {
			continue
		}
		x := window{Label: windowLabel(w.WindowDurationMins * 60), Used: w.UsedPercent}
		if w.ResetsAtMs > 0 {
			x.ResetsAt = time.UnixMilli(w.ResetsAtMs)
		}
		r.Windows = append(r.Windows, x)
	}
	switch {
	case len(r.Windows) > 0:
	case u.Reason != "":
		r.Note = "không có allowance (" + u.Reason + ")"
	default:
		r.Note = "(chưa có số liệu usage)"
	}
	return r, nil
}

func (muse) configFile() string { return filepath.Join(home(), ".config", "muse", "settings.json") }
