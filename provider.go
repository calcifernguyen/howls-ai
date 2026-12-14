package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// provider: phần riêng của từng CLI. Lệnh chung (list, env, alias, default, run) viết trên interface này.
type provider interface {
	name() string            // tên trong lệnh howl: claude, gpt, agy, muse
	bin() string             // tên binary CLI, cũng là tên alias
	dir(acct string) string  // thư mục của account (agy: HOME giả)
	prefix() string          // tiền tố thư mục account phụ trong HOME, rỗng = chỉ có main
	isAccount(d string) bool // thư mục khớp prefix có phải account không
	homeVar() string         // env trỏ tới thư mục account đang active, rỗng = luôn main
	email(acct string) string
	add(acct string, out io.Writer) error
	vars(acct string) []string                           // env K=V của account khi chạy / env
	drop() []string                                      // env bỏ khỏi shell cha; kết thúc "_" = tiền tố
	launch(acct string, args []string) ([]string, error) // args cho CLI, có thể thêm cờ / làm việc trước khi chạy
	quota(acct string) (quotaResult, error)
	configFile() string   // provider config của main, sửa được qua howl config
	defaultFlags() string // cờ alias khi user chưa đặt
}

// providerOrder: thứ tự hiển thị.
var providerOrder = []string{"claude", "gpt", "agy", "muse"}

var providers = map[string]provider{"gpt": gpt{}, "codex": gpt{}, "agy": agy{}, "claude": claude{}, "muse": muse{}}

// home: HOME thật. Gọi lồng trong account agy (HOME=~/.agy-x) vẫn ra HOME thật.
func home() string {
	h, err := os.UserHomeDir()
	if err != nil {
		panic(err)
	}
	if strings.HasPrefix(filepath.Base(h), ".agy-") {
		return filepath.Dir(h)
	}
	return h
}

// accountDir: main = mainDir, account khác = ~/<prefix><name>.
func accountDir(p provider, mainDir, acct string) string {
	if acct == "main" {
		return mainDir
	}
	return filepath.Join(home(), p.prefix()+acct)
}

func accounts(p provider) []string {
	names := []string{"main"}
	if p.prefix() == "" {
		return names
	}
	matches, _ := filepath.Glob(filepath.Join(home(), p.prefix()+"*"))
	for _, m := range matches {
		// tên lạ (dấu nháy, $...) bỏ qua: tên đi vào output được eval
		if n := strings.TrimPrefix(filepath.Base(m), p.prefix()); validName(n) && p.isAccount(m) {
			names = append(names, n)
		}
	}
	return names
}

// activeAccount: account có thư mục = $homeVar; biến trống = main.
func activeAccount(p provider) string {
	v := ""
	if p.homeVar() != "" {
		v = os.Getenv(p.homeVar())
	}
	if v == "" {
		return "main"
	}
	for _, a := range accounts(p) {
		if p.dir(a) == filepath.Clean(v) {
			return a
		}
	}
	return ""
}

func isSymlink(p string) bool {
	fi, err := os.Lstat(p)
	return err == nil && fi.Mode()&os.ModeSymlink != 0
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// linkShared: dst/item -> src/item. Nguồn chưa có: dirs[item] thì tạo thư mục,
// còn lại tạo file rỗng nếu emptyFile, không thì bỏ qua.
func linkShared(src, dst string, items []string, dirs map[string]bool, emptyFile bool, out io.Writer) error {
	for _, item := range items {
		s := filepath.Join(src, item)
		if _, err := os.Lstat(s); os.IsNotExist(err) {
			switch {
			case dirs[item]:
				err = os.MkdirAll(s, 0o755)
			case emptyFile:
				err = os.WriteFile(s, nil, 0o644)
			default:
				continue
			}
			if err != nil {
				return fmt.Errorf("%s: %w", item, err)
			}
		}
		d := filepath.Join(dst, item)
		if err := os.MkdirAll(filepath.Dir(d), 0o755); err != nil {
			return err
		}
		if err := link(s, d, out); err != nil {
			return fmt.Errorf("%s: %w", item, err)
		}
	}
	return nil
}

// link: dst -> src. Idempotent; item thật ở dst bị rename sang .howl-bak-<unix>, không xoá.
func link(src, dst string, out io.Writer) error {
	if cur, err := os.Readlink(dst); err == nil && cur == src {
		return nil
	}
	if _, err := os.Lstat(dst); err == nil {
		bak := bakName(dst)
		if err := os.Rename(dst, bak); err != nil {
			return err
		}
		fmt.Fprintf(out, "backup: %s -> %s\n", dst, bak)
	}
	return os.Symlink(src, dst)
}

// bakName: tên backup, không bao giờ xoá bản cũ.
func bakName(p string) string { return fmt.Sprintf("%s.howl-bak-%d", p, time.Now().Unix()) }

// keychain: mật khẩu generic password trong login keychain macOS.
// Biến để test thay.
var keychain = func(service, account string) ([]byte, error) {
	return exec.Command("security", "find-generic-password", "-s", service, "-a", account, "-w").Output()
}

// keychainDel: xoá generic password; không có item thì bỏ qua. Biến để test thay.
var keychainDel = func(service, account string) error {
	out, err := exec.Command("security", "delete-generic-password", "-s", service, "-a", account).CombinedOutput()
	if err != nil && !strings.Contains(string(out), "could not be found") {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
