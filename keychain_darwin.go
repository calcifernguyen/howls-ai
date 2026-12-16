package main

import (
	"encoding/hex"
	"fmt"
	"os/exec"
	"strings"
)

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

// keychainSet: ghi generic password rồi đọc lại so byte. Biến để test thay.
// Không dùng `security -i`: dòng stdin bị cắt ~4KB hex => credential > ~2KB hỏng (claude-mem mất login).
// ponytail: secret nằm trong argv vài ms (thấy qua ps); cần kín hơn thì gọi Security.framework qua cgo.
var keychainSet = func(service, account string, value []byte) error {
	if out, err := exec.Command("security", "add-generic-password", "-U", "-a", account, "-s", service, "-X", hex.EncodeToString(value)).CombinedOutput(); err != nil {
		return fmt.Errorf("ghi keychain %s: %v %s", service, err, out)
	}
	got, err := keychain(service, account)
	if err != nil || strings.TrimSuffix(string(got), "\n") != string(value) {
		return fmt.Errorf("ghi keychain %s: đọc lại không khớp (%d/%d byte)", service, len(got), len(value))
	}
	return nil
}
