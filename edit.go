package main

// Sửa flags, provider config và overlay claude từ CLI / dashboard.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"regexp"
	"strings"

	"github.com/BurntSushi/toml"
)

// unsafeFlag: ký tự shell trong flags. Alias được eval nên chặn để không chạy lệnh lạ.
var unsafeFlag = regexp.MustCompile("['\"\\\\`$;|&<>()\\n\\r]")

func cmdFlags(p provider, args []string, out io.Writer) error {
	if len(args) == 0 {
		cfg, err := loadConfig()
		if err == nil {
			fmt.Fprintln(out, cfg.flags(p))
		}
		return err
	}
	f := strings.TrimSpace(args[0])
	bad := len(args) > 1 || unsafeFlag.MatchString(f)
	for _, w := range strings.Fields(f) {
		bad = bad || !strings.HasPrefix(w, "-") // từ không có - sẽ bị hiểu là tên account
	}
	if bad {
		return fmt.Errorf("flags không hợp lệ (một chuỗi, mỗi từ bắt đầu bằng -, không chứa ' \" \\ ` $ ; | & < > ( ) xuống dòng): %q", args[0])
	}
	if err := updateConfig(func(c *config) {
		if c.Flags == nil {
			c.Flags = map[string]string{}
		}
		c.Flags[p.name()] = f
	}); err != nil {
		return err
	}
	cfg, err := loadConfig()
	if err != nil || len(cfg.Aliases) == 0 {
		return err
	}
	return writeAliases(cfg) // alias đã tạo mang flags mới

}

func sha(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

func configFormat(path string) string {
	if strings.HasSuffix(path, ".toml") {
		return "toml"
	}
	return "json"
}

func validate(format string, b []byte) error {
	if format == "toml" {
		var v map[string]any
		if _, err := toml.Decode(string(b), &v); err != nil {
			return fmt.Errorf("toml không hợp lệ: %w", err)
		}
		return nil
	}
	var v map[string]any
	if err := json.Unmarshal(b, &v); err != nil {
		return fmt.Errorf("json không hợp lệ (phải là object): %w", err)
	}
	return nil
}

func cmdConfig(p provider, args []string, in io.Reader, out io.Writer) error {
	path := p.configFile()
	cur, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	switch {
	case len(args) == 1 && args[0] == "get":
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(map[string]string{"path": path, "sha256": sha(cur), "format": configFormat(path), "content": string(cur)})
	case len(args) == 3 && args[0] == "set" && args[1] == "--sha":
	case len(args) == 1 && args[0] == "fields":
		return cmdFields(p, out)
	case (len(args) == 2 || len(args) == 3) && args[0] == "put":
		return cmdPut(p, args[1], strings.Join(args[2:], ""), out)
	default:
		return fmt.Errorf("usage: howl %s config get | config set --sha <sha256 lúc get> < nội dung mới", p.name())
	}
	if args[2] != sha(cur) {
		return fmt.Errorf("%s đã bị đổi từ lúc đọc, get lại rồi sửa", path)
	}
	b, err := io.ReadAll(in)
	if err != nil {
		return err
	}
	if err := validate(configFormat(path), b); err != nil {
		return err
	}
	if err := writeKeepingFile(path, b); err != nil {
		return err
	}
	fmt.Fprintln(out, sha(b))
	return nil
}

// writeKeepingFile: backup bản cũ .howl-bak-<unix>, rồi ghi vào file thật (qua symlink), giữ mode.
func writeKeepingFile(path string, b []byte) error {
	target, err := resolveLink(path)
	if err != nil {
		return err
	}
	if fi, err := os.Stat(target); err == nil {
		old, err := os.ReadFile(target)
		if err != nil {
			return err
		}
		if err := os.WriteFile(bakName(target), old, fi.Mode().Perm()); err != nil {
			return err
		}
	}
	return writeResolved(target, b, 0o644, true)
}

const secretMask = "********"

// secretKey: tên key có thể chứa secret (ANTHROPIC_API_KEY, AUTH_TOKEN, CUSTOM_HEADERS, apiKeyHelper...).
// MAX_OUTPUT_TOKENS không khớp vì kết thúc bằng TOKENS.
var secretKey = regexp.MustCompile(`(?i)(KEY|_TOKEN|SECRET|PASSWORD|HEADERS|HELPER)$`)

// maskSecrets / unmask: áp lên key cấp trên và trong env.
func secretMaps(m map[string]any) []map[string]any {
	maps := []map[string]any{m}
	if env, ok := m["env"].(map[string]any); ok {
		maps = append(maps, env)
	}
	return maps
}

// keyStaysHome: đổi ANTHROPIC_BASE_URL sang máy chủ khác thì phải nhập lại secret đang che, để key của bên này không gửi sang bên kia.
func keyStaysHome(cur, next map[string]any) error {
	was, _ := cur["env"].(map[string]any)
	now, _ := next["env"].(map[string]any)
	host := func(env map[string]any) string {
		s, _ := env["ANTHROPIC_BASE_URL"].(string)
		u, err := url.Parse(s)
		if err != nil {
			return s
		}
		return u.Scheme + "://" + u.Host
	}
	if host(was) == host(now) {
		return nil
	}
	for k, v := range now {
		if old, _ := was[k].(string); v == secretMask && old != "" {
			return fmt.Errorf("đổi ANTHROPIC_BASE_URL sang máy chủ khác thì phải nhập lại %s, vì giá trị cũ là của bên kia", k)
		}
	}
	return nil
}

// cmdOverlay: overlay claude; get che secret, set với giá trị che thì giữ secret cũ.
func cmdOverlay(p provider, args []string, in io.Reader, out io.Writer) error {
	if _, ok := p.(claude); !ok || len(args) != 2 || (args[0] != "get" && args[0] != "set") {
		return fmt.Errorf("usage: howl claude overlay get|set <account>")
	}
	if err := resolve(p, args[1]); err != nil {
		return err
	}
	dir := p.dir(args[1])
	cur, err := readOverlay(dir)
	if err != nil {
		return err
	}
	if args[0] == "get" {
		masked, _ := readOverlay(dir)
		for _, mm := range secretMaps(masked) {
			for k, v := range mm {
				if _, isStr := v.(string); isStr && secretKey.MatchString(k) {
					mm[k] = secretMask
				}
			}
		}
		b, err := json.MarshalIndent(masked, "", "  ")
		if err == nil {
			fmt.Fprintf(out, "%s\n", b)
		}
		return err
	}
	var m map[string]any
	if err := json.NewDecoder(in).Decode(&m); err != nil || m == nil {
		return fmt.Errorf("overlay phải là JSON object: %v", err)
	}
	if err := keyStaysHome(cur, m); err != nil {
		return err
	}
	olds := secretMaps(cur)
	for i, mm := range secretMaps(m) {
		for k, v := range mm {
			if v != secretMask {
				continue
			}
			if i < len(olds) && olds[i][k] != nil {
				mm[k] = olds[i][k] // giá trị che = giữ secret cũ
			} else {
				delete(mm, k)
			}
		}
	}
	return writeJSON(overlayFile(dir), m, 0o600, false)
}
