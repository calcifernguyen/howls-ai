package main

// aliasfile: alias tên tuỳ ý cho account (vd claude-w), lưu trong config howl,
// sinh ra ~/.config/howl/aliases.zsh (Windows: aliases.ps1); rc file của shell nạp file này (howl tự thêm 1 dòng lần đầu).

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

type aliasTarget struct {
	Provider string `json:"provider"`
	Account  string `json:"account"`
}

// aliasRe: tên alias đi vào file được source nên chỉ cho chữ, số, _ . -
var aliasRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`)

// writeAliases: sinh lại file alias từ config (flags hiện tại của provider).
func writeAliases(c config) error {
	names := make([]string, 0, len(c.Aliases))
	for n := range c.Aliases {
		names = append(names, n)
	}
	sort.Strings(names)
	var b strings.Builder
	b.WriteString("# Sinh bởi howl (howl <provider> alias add|rm). Đừng sửa tay.\n")
	for _, n := range names {
		t := c.Aliases[n]
		p, ok := providers[t.Provider]
		if !ok {
			continue
		}
		line := strings.TrimSpace(fmt.Sprintf("howl %s %s %s", p.name(), t.Account, c.flags(p)))
		b.WriteString(aliasDef(n, line) + "\n")
	}
	return writeAtomic(aliasesFile(), []byte(b.String()), 0o644)
}

// ensureSourced: thêm dòng nạp file alias vào rc file của shell nếu chưa có (không sửa gì khác).
func ensureSourced(out io.Writer) error {
	for _, rc := range rcFiles() {
		if err := appendSource(rc, out); err != nil {
			return err
		}
	}
	return nil
}

func appendSource(rc string, out io.Writer) error {
	b, err := os.ReadFile(rc)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if strings.Contains(string(b), filepath.Base(aliasesFile())) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(rc), 0o755); err != nil { // $PROFILE: thư mục có thể chưa có
		return err
	}
	f, err := os.OpenFile(rc, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	pre := ""
	if len(b) > 0 && !strings.HasSuffix(string(b), "\n") {
		pre = "\n"
	}
	if _, err := f.WriteString(pre + sourceLine() + "\n"); err != nil {
		return err
	}
	fmt.Fprintf(out, "đã thêm vào %s: %s\n", rc, sourceLine())
	return nil
}

// cmdAliasEdit: alias add <alias> <account> | alias rm <alias>.
func cmdAliasEdit(p provider, args []string, out io.Writer) error {
	add := args[0] == "add" && len(args) == 3
	if !add && !(args[0] == "rm" && len(args) == 2) {
		return fmt.Errorf("usage: howl %s alias add <alias> <account> | alias rm <alias>", p.name())
	}
	name := args[1]
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	if add {
		if !aliasRe.MatchString(name) || slices.Contains([]string{"howl", p.bin()}, name) {
			return fmt.Errorf("tên alias không hợp lệ: %q", name)
		}
		if err := resolve(p, args[2]); err != nil {
			return err
		}
		if t, ok := cfg.Aliases[name]; ok && t.Provider != p.name() {
			return fmt.Errorf("alias %q đang dùng cho %s %s", name, t.Provider, t.Account)
		}
	} else if t, ok := cfg.Aliases[name]; !ok || t.Provider != p.name() {
		return fmt.Errorf("không có alias %q của %s", name, p.name())
	}
	if err := updateConfig(func(c *config) {
		if !add {
			delete(c.Aliases, name)
			return
		}
		if c.Aliases == nil {
			c.Aliases = map[string]aliasTarget{}
		}
		c.Aliases[name] = aliasTarget{p.name(), args[2]}
	}); err != nil {
		return err
	}
	if cfg, err = loadConfig(); err != nil {
		return err
	}
	if err := writeAliases(cfg); err != nil {
		return err
	}
	if add {
		if err := ensureSourced(out); err != nil {
			return err
		}
		load := "source"
		if powershell {
			load = "."
		}
		fmt.Fprintf(out, "alias %s => howl %s %s (mở shell mới hoặc: %s %s)\n", name, p.name(), args[2], load, aliasesFile())
	}
	return nil
}

// aliasesOf: alias đã tạo của provider, alias -> account.
func aliasesOf(c config, p provider) map[string]string {
	m := map[string]string{}
	for n, t := range c.Aliases {
		if t.Provider == p.name() {
			m[n] = t.Account
		}
	}
	return m
}
