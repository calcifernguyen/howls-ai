package main

// config: ~/.config/howl/config.json (0600): default account, flags, OAuth client agy.

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type config struct {
	Default  map[string]string `json:"default,omitempty"`
	Flags    map[string]string `json:"flags,omitempty"`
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

// updateConfig: đọc, sửa, ghi atomic 0600.
func updateConfig(f func(*config)) error {
	c, err := loadConfig()
	if err != nil {
		return err
	}
	f(&c)
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(configFile(), append(b, '\n'), 0o600)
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
