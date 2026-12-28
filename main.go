// howl: chạy nhiều account của các CLI coding agent (claude, gpt, agy, muse) song song,
// xem quota và chỉnh config. Mỗi provider là một adapter của interface provider.
package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

const usage = `howl — account switcher cho claude, gpt (codex), agy, muse

  howl <provider> add <name>        tạo/đồng bộ account, symlink shared item từ main
  howl <provider> rm <name>         xoá account: thư mục vào ~/.Trash, dọn default/alias/claude-mem/keychain
  howl claude add-api <name>        như add, loại API account: nhập key (ẩn) + base URL, lưu overlay 0600
         [--openrouter|--deepseek]  dùng mẫu: chỉ hỏi key, tự điền base URL và model; quota hiện số dư
  howl gpt add-api <name>           như trên cho codex (API kiểu OpenAI Responses), lưu profile howl-api 0600
  howl <provider> list              liệt kê account (* = đang active)
  howl <provider> env <name>        in lệnh export, dùng: eval "$(howl <provider> env <name>)"
                                    PowerShell: howl <provider> env <name> | Invoke-Expression
  howl <provider> alias [name]      in alias gợi ý (kèm flags), dùng: eval "$(howl <provider> alias)"
                                    PowerShell: howl <provider> alias | Out-String | Invoke-Expression
  howl <provider> alias add <alias> <name>   tạo alias tuỳ ý cho account vào ~/.config/howl/aliases.zsh|.ps1 (tự nạp từ rc / $PROFILE)
  howl <provider> alias rm <alias>           xoá alias đã tạo
  howl <provider> quota [name]      quota từng window + giờ reset (không name = mọi account)
  howl <provider> status            JSON account + default + flags + quota + capabilities (cho dashboard)
  howl providers                    tên các provider
  howl <provider> flags [value]     xem/đặt cờ gắn vào alias (chặn ký tự shell)
  howl <provider> config get        JSON {path, sha256, format, content} của provider config
  howl <provider> config set --sha <sha256>   ghi nội dung từ stdin (validate, backup, giữ symlink/mode)
  howl <provider> config fields               JSON các key phổ biến (kiểu, lựa chọn, mô tả, giá trị)
  howl <provider> config put <key> [value]    đặt một key (không value = xoá, về mặc định)
  howl claude overlay get|set <name>          overlay của account claude, secret bị che
  howl claude mem [name|auto]       xem/ghim account claude-mem dùng để tóm tắt (auto = account launch sau cùng)
  howl quota                        quota mọi provider
  howl <provider> default [name]    set/xem default account (chưa set = main)
  howl <provider> <name> [args...]  chạy provider với account <name>
  howl <provider> [args...]         chạy với default account (args bắt đầu bằng -)

provider: claude, gpt (= codex), agy, muse`

// commands: tên lệnh, không dùng làm tên account.
var commands = []string{"add", "add-api", "list", "ls", "env", "alias", "quota", "default", "status", "flags", "config", "overlay", "mem", "rm", "help"}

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
	if args[0] == "providers" {
		fmt.Fprintln(out, strings.Join(providerOrder, "\n"))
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
	case "rm":
		if len(args) != 2 {
			return fmt.Errorf("usage: howl %s rm <name>", p.name())
		}
		return cmdRm(p, args[1], out)
	case "add-api":
		c, ok := p.(apiProvider)
		if !ok {
			return fmt.Errorf("add-api chỉ có ở claude và gpt")
		}
		name, pre, err := parseAddAPI(args[1:])
		if _, isGpt := p.(gpt); isGpt && (err != nil || pre != nil) { // mẫu chỉ dành cho claude
			return fmt.Errorf("usage: howl gpt add-api <name>")
		}
		if err != nil {
			return err
		}
		if email := p.email(name); validName(name) && !c.isAPI(name) && email != notLoggedIn {
			return fmt.Errorf("%q đang đăng nhập bằng %s, chọn tên khác cho API account", name, email)
		}
		if err := cmdAdd(p, name, out); err != nil {
			return err
		}
		return c.addAPI(name, pre, in, out)
	case "list", "ls":
		return cmdList(p, out)
	case "env":
		if len(args) != 2 {
			return fmt.Errorf("usage: howl %s env <name>", p.name())
		}
		return cmdEnv(p, args[1], out)
	case "alias":
		if len(args) > 1 && (args[1] == "add" || args[1] == "rm") {
			return cmdAliasEdit(p, args[1:], out)
		}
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
	case "mem":
		c, ok := p.(claude)
		if !ok {
			return fmt.Errorf("usage: howl claude mem [name|auto]")
		}
		return c.cmdMem(args[1:], out)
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

// nameRe: tên account đi vào output được eval (env, alias) nên chỉ cho chữ, số, _ và -.
var nameRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_-]*$`)

func validName(name string) bool {
	return nameRe.MatchString(name) && !slices.Contains(commands, name)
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

// cmdRm: chuyển thư mục account vào ~/.Trash (khôi phục được), xoá credential keychain riêng (claude),
// dọn config trỏ tới account: default, claude-mem ghim, alias.
func cmdRm(p provider, name string, out io.Writer) error {
	if name == "main" {
		return fmt.Errorf("không xoá được account main")
	}
	if err := resolve(p, name); err != nil {
		return err
	}
	dir := p.dir(name)
	trash := filepath.Join(home(), ".Trash", fmt.Sprintf("%s-%d", filepath.Base(dir), time.Now().Unix()))
	if err := os.MkdirAll(filepath.Dir(trash), 0o700); err != nil {
		return err
	}
	if err := os.Rename(dir, trash); err != nil {
		return err
	}
	if _, ok := p.(claude); ok {
		if err := keychainDel(keychainService(dir, true), os.Getenv("USER")); err != nil {
			fmt.Fprintln(out, "bỏ qua xoá keychain:", err)
		}
	}
	if err := updateConfig(func(c *config) {
		if c.Default[p.name()] == name {
			delete(c.Default, p.name())
		}
		if _, ok := p.(claude); ok && c.MemAccount == name {
			c.MemAccount = ""
		}
		for n, t := range c.Aliases {
			if t.Provider == p.name() && t.Account == name {
				delete(c.Aliases, n)
			}
		}
	}); err != nil {
		return err
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	if exists(aliasesFile()) {
		if err := writeAliases(cfg); err != nil {
			return err
		}
	}
	fmt.Fprintf(out, "đã xoá %s (thùng rác: %s)\n", name, trash)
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

// dropped: phần tử drop kết thúc bằng "_" là tiền tố, còn lại là tên biến.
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
	var unset []string
	var exports [][2]string
	set := map[string]bool{}
	for _, kv := range p.vars(name) {
		k, v, _ := strings.Cut(kv, "=")
		set[k] = true
		exports = append(exports, [2]string{k, v})
	}
	for _, d := range p.drop() {
		if !strings.HasSuffix(d, "_") {
			if !set[d] {
				unset = append(unset, d)
			}
			continue
		}
		var inherited []string // biến theo tiền tố đang có trong shell
		for _, kv := range os.Environ() {
			if k, _, _ := strings.Cut(kv, "="); strings.HasPrefix(k, d) && !set[k] {
				inherited = append(inherited, k)
			}
		}
		sort.Strings(inherited)
		unset = append(unset, inherited...)
	}
	if len(exports) == 0 && len(unset) == 0 {
		return nil // `export` trần sẽ in mọi biến khi eval
	}
	fmt.Fprintln(out, envLine(exports, unset))
	return nil
}

func aliasLine(p provider, name, flags string) string {
	if name == "main" { // alias chính chạy default account
		return aliasDef(p.bin(), strings.TrimSpace("howl "+p.name()+" "+flags))
	}
	return aliasDef(p.bin()+"-"+name, strings.TrimSpace(fmt.Sprintf("howl %s %s %s", p.name(), name, flags)))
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
