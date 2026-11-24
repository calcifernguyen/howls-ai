package main

// Sửa flags, provider config và overlay claude từ CLI / dashboard.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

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
	if len(args) > 1 || unsafeFlag.MatchString(f) {
		return fmt.Errorf("flags không hợp lệ (một chuỗi, không chứa ' \" \\ ` $ ; | & < > ( ) xuống dòng): %q", args[0])
	}
	return updateConfig(func(c *config) {
		if c.Flags == nil {
			c.Flags = map[string]string{}
		}
		c.Flags[p.name()] = f
	})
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

// writeKeepingFile: ghi vào target thật nếu path là symlink, giữ mode, backup bản cũ .howl-bak-<unix>.
func writeKeepingFile(path string, b []byte) error {
	target, err := filepath.EvalSymlinks(path)
	if os.IsNotExist(err) {
		target = path
	} else if err != nil {
		return err
	}
	mode := os.FileMode(0o644)
	if fi, err := os.Stat(target); err == nil {
		mode = fi.Mode().Perm()
		old, err := os.ReadFile(target)
		if err != nil {
			return err
		}
		if err := os.WriteFile(fmt.Sprintf("%s.howl-bak-%d", target, time.Now().Unix()), old, mode); err != nil {
			return err
		}
	}
	return writeAtomic(target, b, mode)
}

const secretMask = "********"

var secretKey = regexp.MustCompile(`(?i)KEY|TOKEN|SECRET`)

// cmdOverlay: overlay claude; get che secret, set với giá trị che thì giữ secret cũ.
func cmdOverlay(p provider, args []string, in io.Reader, out io.Writer) error {
	if _, ok := p.(claude); !ok || len(args) != 2 || (args[0] != "get" && args[0] != "set") {
		return fmt.Errorf("usage: howl claude overlay get|set <account>")
	}
	if err := resolve(p, args[1]); err != nil {
		return err
	}
	dir := p.dir(args[1])
	cur := readOverlay(dir)
	curEnv, _ := cur["env"].(map[string]any)
	if args[0] == "get" {
		if curEnv != nil {
			for k := range curEnv {
				if secretKey.MatchString(k) {
					curEnv[k] = secretMask
				}
			}
		}
		b, err := json.MarshalIndent(cur, "", "  ")
		if err == nil {
			fmt.Fprintf(out, "%s\n", b)
		}
		return err
	}
	var m map[string]any
	if err := json.NewDecoder(in).Decode(&m); err != nil || m == nil {
		return fmt.Errorf("overlay phải là JSON object: %v", err)
	}
	if env, ok := m["env"].(map[string]any); ok {
		for k, v := range env {
			if v == secretMask {
				if old, ok := curEnv[k]; ok {
					env[k] = old
				} else {
					delete(env, k)
				}
			}
		}
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(overlayFile(dir), append(b, '\n'), 0o600)
}
