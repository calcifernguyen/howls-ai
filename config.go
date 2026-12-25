package main

// config: ~/.config/howl/config.json (0600): default account, flags, OAuth client agy.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

type config struct {
	Default map[string]string `json:"default,omitempty"`
	Flags   map[string]string `json:"flags,omitempty"`
	// MemAccount: account claude ghim cho claude-mem tóm tắt; rỗng = account launch sau cùng.
	MemAccount string `json:"memAccount,omitempty"`
	// Aliases: alias tuỳ ý -> account, sinh ra ~/.config/howl/aliases.zsh.
	Aliases  map[string]aliasTarget `json:"aliases,omitempty"`
	AgyOAuth struct {
		ClientID     string `json:"clientId,omitempty"`
		ClientSecret string `json:"clientSecret,omitempty"`
	} `json:"agyOAuth,omitzero"`
}

func configFile() string { return filepath.Join(home(), ".config", "howl", "config.json") }

func loadConfig() (config, error) {
	var c config
	b, err := os.ReadFile(configFile())
	if os.IsNotExist(err) {
		return c, nil
	}
	if err == nil {
		err = json.Unmarshal(b, &c)
	}
	return c, err
}

// updateConfig: đọc, sửa, ghi atomic 0600. Khoá cả ba bước: status chạy nền cũng ghi file này (OAuth client agy).
// f không được gọi updateConfig (tự khoá mình).
func updateConfig(f func(*config)) error {
	return withLock("config", func() error {
		c, err := loadConfig()
		if err != nil {
			return err
		}
		f(&c)
		return writeJSON(configFile(), c, 0o600, false)
	})
}

// flags: cờ alias user đã đặt (kể cả rỗng), chưa đặt thì mặc định của provider.
func (c config) flags(p provider) string {
	if f, ok := c.Flags[p.name()]; ok {
		return f
	}
	return p.defaultFlags()
}

// writeAtomic: ghi file tạm cùng thư mục rồi rename.
func writeAtomic(path string, b []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".howl-tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// resolveLink: đường dẫn thật sau mọi symlink, kể cả symlink trỏ tới file chưa có.
func resolveLink(path string) (string, error) {
	for range 40 {
		fi, err := os.Lstat(path)
		if os.IsNotExist(err) || (err == nil && fi.Mode()&os.ModeSymlink == 0) {
			return path, nil
		}
		if err != nil {
			return "", err
		}
		t, err := os.Readlink(path)
		if err != nil {
			return "", err
		}
		if !filepath.IsAbs(t) {
			t = filepath.Join(filepath.Dir(path), t)
		}
		path = t
	}
	return "", fmt.Errorf("%s: vòng symlink", path)
}

// writeResolved: ghi atomic vào file thật (symlink giữ nguyên); keepMode giữ mode hiện có, không thì ép mode.
func writeResolved(path string, b []byte, mode os.FileMode, keepMode bool) error {
	target, err := resolveLink(path)
	if err != nil {
		return err
	}
	if fi, err := os.Stat(target); err == nil && keepMode {
		mode = fi.Mode().Perm()
	}
	return writeAtomic(target, b, mode)
}

// writeJSON: JSON thụt 2 + xuống dòng cuối.
func writeJSON(path string, v any, mode os.FileMode, keepMode bool) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return writeResolved(path, append(b, '\n'), mode, keepMode)
}
