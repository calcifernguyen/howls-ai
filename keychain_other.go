//go:build !darwin

package main

// Ngoài macOS claude lưu credential trong <config dir>/.credentials.json, không dùng keychain.
// Giữ nguyên chữ ký keychain*(service, account): tên service suy ngược ra thư mục account.

import (
	"fmt"
	"os"
	"path/filepath"
)

// credFile: file credential của service; service lạ (vd "gemini" của agy) = lỗi.
func credFile(service string) (string, error) {
	main := filepath.Join(home(), ".claude")
	if service == keychainService(main, false) || service == keychainService(main, true) {
		return filepath.Join(main, ".credentials.json"), nil
	}
	dirs, _ := filepath.Glob(filepath.Join(home(), ".claude-*"))
	for _, d := range dirs {
		if service == keychainService(d, true) {
			return filepath.Join(d, ".credentials.json"), nil
		}
	}
	return "", fmt.Errorf("không có file credential cho %q", service)
}

// keychain: service của claude => file credential; service khác (agy: "gemini") => keyring hệ điều hành.
var keychain = func(service, account string) ([]byte, error) {
	p, err := credFile(service)
	if err != nil {
		if b, kerr := osKeyring(service, account); kerr == nil {
			return b, nil
		}
		return nil, err
	}
	return os.ReadFile(p)
}

// keychainDel: credential nằm trong thư mục account, đã đi theo thư mục vào thùng rác.
var keychainDel = func(_, _ string) error { return nil }

var keychainSet = func(service, _ string, value []byte) error {
	p, err := credFile(service)
	if err != nil {
		return err
	}
	return writeAtomic(p, value, 0o600)
}
