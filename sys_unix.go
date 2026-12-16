//go:build !windows

package main

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

// execve: thay process bằng CLI của provider. Biến để test thay được.
var execve = syscall.Exec

// lockFile: khoá độc quyền, chờ tới khi lấy được; nhả khi đóng file.
func lockFile(f *os.File) error { return syscall.Flock(int(f.Fd()), syscall.LOCK_EX) }

// setEcho: bật/tắt echo của terminal f (nhập API key). Trả false nếu f không phải terminal.
func setEcho(f *os.File, on bool) bool {
	arg := "-echo"
	if on {
		arg = "echo"
	}
	stty := exec.Command("stty", arg)
	stty.Stdin = f // stty đọc terminal từ stdin
	return stty.Run() == nil
}

// osKeyring: keyring hệ điều hành ngoài keychain macOS. Linux (Secret Service) chưa hỗ trợ.
func osKeyring(_, _ string) ([]byte, error) {
	return nil, errors.New("không đọc được keyring hệ điều hành")
}
