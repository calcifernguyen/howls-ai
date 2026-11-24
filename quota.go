package main

import (
	"fmt"
	"io"
	"math"
	"os"
	"strings"
	"time"
)

// window: một quota window, Used = % đã dùng.
type window struct {
	Group    string    `json:"group,omitempty"`
	Label    string    `json:"label"`
	Used     float64   `json:"usedPercent"`
	ResetsAt time.Time `json:"resetsAt,omitzero"`
}

type quotaResult struct {
	Plan    string   `json:"plan,omitempty"`
	Note    string   `json:"note,omitempty"` // vd account không có rate limit / API key
	Windows []window `json:"windows,omitempty"`
}

const barWidth = 20

// bar: thanh 20 ô lấp fill%, màu theo used% (xanh < 50, vàng < 80, đỏ >= 80), phần trống xám.
func bar(fill, used float64, color bool) string {
	n := min(max(int(math.Round(fill/100*barWidth)), 0), barWidth)
	full, empty := strings.Repeat("█", n), strings.Repeat("░", barWidth-n)
	if !color {
		return full + empty
	}
	c := "32"
	if used >= 80 {
		c = "31"
	} else if used >= 50 {
		c = "33"
	}
	return "\x1b[" + c + "m" + full + "\x1b[90m" + empty + "\x1b[0m"
}

// remainingStyle: provider in quota theo % còn lại, nhóm theo group (agy, format của hag).
type remainingStyle interface{ remaining() }

// renderQuota: text quota của một account. pane.sh parse format này.
func renderQuota(w io.Writer, p provider, name, email string, r quotaResult, err error, color bool) {
	if _, ok := p.(remainingStyle); ok {
		renderRemaining(w, name, email, r, err, color)
		return
	}
	plan := ""
	if r.Plan != "" {
		plan = " [" + r.Plan + "]"
	}
	fmt.Fprintf(w, "%-10s %s%s\n", name, email, plan)
	switch {
	case err != nil:
		fmt.Fprintf(w, "  lỗi: %v\n", err)
		return
	case r.Note != "":
		fmt.Fprintf(w, "  %s\n", r.Note)
	}
	for _, win := range r.Windows {
		l := fmt.Sprintf("  %-10s %s %3.0f%%", win.Label, bar(win.Used, win.Used, color), win.Used)
		if !win.ResetsAt.IsZero() {
			l += "  reset " + win.ResetsAt.Local().Format("Mon 15:04")
		}
		fmt.Fprintln(w, l)
	}
}

// useColor: chỉ tô màu khi stdout là terminal và không set NO_COLOR.
func useColor(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok || os.Getenv("NO_COLOR") != "" {
		return false
	}
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

func cmdQuota(p provider, names []string, out io.Writer) error {
	if len(names) == 0 {
		names = accounts(p)
	}
	for _, n := range names {
		if err := resolve(p, n); err != nil {
			return err
		}
	}
	color := useColor(out)
	for _, n := range names {
		r, err := p.quota(n)
		renderQuota(out, p, n, p.email(n), r, err, color)
	}
	return nil
}

// renderRemaining: format hag: header, dòng group thụt 2, dòng window thụt 4 với % còn lại.
func renderRemaining(w io.Writer, name, email string, r quotaResult, err error, color bool) {
	head := name + " " + email
	if color {
		head = "\x1b[1m" + head + "\x1b[0m"
	}
	fmt.Fprintln(w, head)
	if err != nil {
		fmt.Fprintf(w, "  lỗi: %v\n", err)
		return
	}
	group := ""
	for i, win := range r.Windows {
		if i == 0 || win.Group != group {
			group = win.Group
			fmt.Fprintln(w, "  "+group)
		}
		left := 100 - win.Used
		fmt.Fprintf(w, "    %-7s %s %4.0f%%  reset %s\n", win.Label, bar(left, win.Used, color), left, win.ResetsAt.Local().Format("01-02 15:04"))
	}
}
