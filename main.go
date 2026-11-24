// howl: chạy nhiều account của các CLI coding agent (claude, gpt, agy, muse) song song,
// xem quota và chỉnh config. Mỗi provider là một adapter của interface provider.
package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
)

const usage = `howl — account switcher cho claude, gpt (codex), agy, muse

  howl <provider> add <name>        tạo/đồng bộ account, symlink shared item từ main
  howl claude add-api <name>        như add, loại API account: nhập key (ẩn) + base URL, lưu overlay 0600
  howl <provider> list              liệt kê account (* = đang active)
  howl <provider> env <name>        in lệnh export, dùng: eval "$(howl <provider> env <name>)"
  howl <provider> alias [name]      in alias zsh gợi ý (kèm flags), dùng: eval "$(howl <provider> alias)"
  howl <provider> quota [name]      quota từng window + giờ reset (không name = mọi account)
  howl <provider> status [--json]   JSON account + default + flags + quota (cho dashboard)
  howl <provider> flags [value]     xem/đặt cờ gắn vào alias (chặn ký tự shell)
  howl <provider> config get        JSON {path, sha256, format, content} của provider config
  howl <provider> config set --sha <sha256>   ghi nội dung từ stdin (validate, backup, giữ symlink/mode)
  howl claude overlay get|set <name>          overlay của account claude, secret bị che
  howl quota                        quota mọi provider
  howl <provider> default [name]    set/xem default account (chưa set = main)
  howl <provider> <name> [args...]  chạy provider với account <name>
  howl <provider> [args...]         chạy với default account (args bắt đầu bằng -)

provider: claude, gpt (= codex), agy, muse`

// commands: tên lệnh, không dùng làm tên account.
var commands = []string{"add", "add-api", "list", "ls", "env", "alias", "quota", "default", "status", "flags", "config", "overlay", "help"}

// execve: thay process bằng CLI của provider. Biến để test thay được.
var execve = syscall.Exec

func main() { os.Exit(cli(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)) }

// cli: toàn bộ howl, trả exit code. Seam test chính.
func cli(args []string, in io.Reader, out, errw io.Writer) int {
	if err := dispatch(args, in, out); err != nil {
		fmt.Fprintln(errw, "howl:", err)
		return 1
	}
	return 0
}

func dispatch(args []string, in io.Reader, out io.Writer) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprintln(out, usage)
		return nil
	}
	if args[0] == "quota" { // mọi provider
		for _, name := range providerOrder {
			fmt.Fprintf(out, "== %s\n", name)
			if err := cmdQuota(providers[name], nil, out); err != nil {
				fmt.Fprintf(out, "  lỗi: %v\n", err)
			}
		}
		return nil
	}
	p, ok := providers[args[0]]
	if !ok {
		return fmt.Errorf("provider không hợp lệ: %q\n%s", args[0], usage)
	}
	args = args[1:]
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		name, err := defaultAccount(p)
		if err != nil {
			return err
		}
		return run(p, name, args)
	}
	switch args[0] {
	case "add":
		if len(args) != 2 {
			return fmt.Errorf("usage: howl %s add <name>", p.name())
		}
		return cmdAdd(p, args[1], out)
	case "add-api":
		a, ok := p.(interface {
			addAPI(name string, in io.Reader, out io.Writer) error
		})
		if !ok || len(args) != 2 {
			return fmt.Errorf("usage: howl claude add-api <name>")
		}
		if err := cmdAdd(p, args[1], out); err != nil {
			return err
		}
		return a.addAPI(args[1], in, out)
	case "list", "ls":
		return cmdList(p, out)
	case "env":
		if len(args) != 2 {
			return fmt.Errorf("usage: howl %s env <name>", p.name())
		}
		return cmdEnv(p, args[1], out)
	case "alias":
		if len(args) > 2 {
			return fmt.Errorf("usage: howl %s alias [name]", p.name())
		}
		return cmdAlias(p, args[1:], out)
	case "quota":
		return cmdQuota(p, args[1:], out)
	case "flags":
		return cmdFlags(p, args[1:], out)
	case "config":
		return cmdConfig(p, args[1:], in, out)
	case "overlay":
		return cmdOverlay(p, args[1:], in, out)
	case "status":
		return cmdStatus(p, out)
	case "default":
		if len(args) > 2 {
			return fmt.Errorf("usage: howl %s default [name]", p.name())
		}
		return cmdDefault(p, args[1:], out)
	}
	return run(p, args[0], args[1:])
}

func validName(name string) bool {
	return name != "" && !strings.ContainsAny(name, `/\. `) && !strings.HasPrefix(name, "-") && !slices.Contains(commands, name)
}

func cmdAdd(p provider, name string, out io.Writer) error {
	if !validName(name) || name == "main" {
		return fmt.Errorf("tên không hợp lệ: %q", name)
	}
	if err := p.add(name, out); err != nil {
		return err
	}
	fmt.Fprintf(out, "OK: %s. Login: howl %s %s\n", p.dir(name), p.name(), name)
	return nil
}

func cmdList(p provider, out io.Writer) error {
	active := activeAccount(p)
	for _, name := range accounts(p) {
		mark := " "
		if name == active {
			mark = "*"
		}
		fmt.Fprintf(out, "%s %-10s %-30s %s\n", mark, name, p.email(name), p.dir(name))
	}
	return nil
}

// resolve: account hợp lệ và đã tạo.
func resolve(p provider, name string) error {
	if !validName(name) && name != "main" {
		return fmt.Errorf("tên không hợp lệ: %q", name)
	}
	if !exists(p.dir(name)) {
		return fmt.Errorf("account %q chưa có, chạy: howl %s add %s", name, p.name(), name)
	}
	return nil
}

// isPrefix: phần tử drop kết thúc bằng "_" là tiền tố, còn lại là tên biến.
func dropped(p provider, key string) bool {
	for _, d := range p.drop() {
		if key == d || strings.HasSuffix(d, "_") && strings.HasPrefix(key, d) {
			return true
		}
	}
	return false
}

// childEnv: env của account trước, rồi env hiện tại bỏ biến account/auth thừa hưởng để account không lẫn nhau.
func childEnv(p provider, name string, environ []string) []string {
	env := p.vars(name)
	for _, kv := range environ {
		if k, _, _ := strings.Cut(kv, "="); !dropped(p, k) {
			env = append(env, kv)
		}
	}
	return env
}

func run(p provider, name string, args []string) error {
	if err := resolve(p, name); err != nil {
		return err
	}
	bin, err := exec.LookPath(p.bin())
	if err != nil {
		return err
	}
	argv, err := p.launch(name, args)
	if err != nil {
		return err
	}
	return execve(bin, append([]string{p.bin()}, argv...), childEnv(p, name, os.Environ()))
}

func cmdEnv(p provider, name string, out io.Writer) error {
	if err := resolve(p, name); err != nil {
		return err
	}
	var unset, exports []string
	set := map[string]bool{}
	for _, kv := range p.vars(name) {
		k, v, _ := strings.Cut(kv, "=")
		set[k] = true
		exports = append(exports, fmt.Sprintf("%s=%q", k, v))
	}
	for _, d := range p.drop() {
		if !set[d] && !strings.HasSuffix(d, "_") {
			unset = append(unset, d)
		}
	}
	if len(exports) == 0 && len(unset) == 0 {
		return nil // `export` trần sẽ in mọi biến khi eval
	}
	line := "export " + strings.Join(exports, " ")
	if len(unset) > 0 {
		line = "unset " + strings.Join(unset, " ") + "; " + line
	}
	fmt.Fprintln(out, line)
	return nil
}

func aliasLine(p provider, name, flags string) string {
	if name == "main" { // alias chính chạy default account
		return strings.TrimSpace(fmt.Sprintf("alias %s='howl %s %s", p.bin(), p.name(), flags)) + "'"
	}
	return strings.TrimSpace(fmt.Sprintf("alias %s-%s='howl %s %s %s", p.bin(), name, p.name(), name, flags)) + "'"
}

func cmdAlias(p provider, names []string, out io.Writer) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	flags := cfg.flags(p)
	if len(names) == 0 {
		names = accounts(p)
	} else if err := resolve(p, names[0]); err != nil {
		return err
	}
	for _, n := range names {
		fmt.Fprintln(out, aliasLine(p, n, flags))
	}
	return nil
}

func defaultAccount(p provider) (string, error) {
	cfg, err := loadConfig()
	if err != nil {
		return "", err
	}
	if n := cfg.Default[p.name()]; n != "" {
		return n, nil
	}
	return "main", nil
}

func cmdDefault(p provider, names []string, out io.Writer) error {
	if len(names) == 0 {
		n, err := defaultAccount(p)
		if err == nil {
			fmt.Fprintln(out, n)
		}
		return err
	}
	if err := resolve(p, names[0]); err != nil {
		return err
	}
	return updateConfig(func(c *config) {
		if c.Default == nil {
			c.Default = map[string]string{}
		}
		c.Default[p.name()] = names[0]
	})
}
