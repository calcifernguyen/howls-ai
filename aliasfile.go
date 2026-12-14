package main

// aliasfile: alias tên tuỳ ý cho account (vd claude-w), lưu trong config howl,
// sinh ra ~/.config/howl/aliases.zsh; ~/.zshrc source file này (howl tự thêm 1 dòng lần đầu).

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

func aliasesFile() string { return filepath.Join(home(), ".config", "howl", "aliases.zsh") }

const sourceLine = `[ -f ~/.config/howl/aliases.zsh ] && source ~/.config/howl/aliases.zsh # howl`

// writeAliases: sinh lại aliases.zsh từ config (flags hiện tại của provider).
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
		fmt.Fprintf(&b, "alias %s='%s'\n", n, line)
	}
	return writeAtomic(aliasesFile(), []byte(b.String()), 0o644)
}

// ensureSourced: thêm dòng source vào ~/.zshrc nếu chưa có (không sửa gì khác).
func ensureSourced(out io.Writer) error {
	rc := filepath.Join(home(), ".zshrc")
	b, err := os.ReadFile(rc)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if strings.Contains(string(b), "howl/aliases.zsh") {
		return nil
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
	if _, err := f.WriteString(pre + sourceLine + "\n"); err != nil {
		return err
	}
	fmt.Fprintf(out, "đã thêm vào %s: %s\n", rc, sourceLine)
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
		fmt.Fprintf(out, "alias %s => howl %s %s (mở shell mới hoặc: source %s)\n", name, p.name(), args[2], aliasesFile())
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
