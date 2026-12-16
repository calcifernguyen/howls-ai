//go:build !windows

package main

import (
	"os"
	"syscall"
)

// execve: thay process bằng CLI của provider. Biến để test thay được.
var execve = syscall.Exec

// lockFile: khoá độc quyền, chờ tới khi lấy được; nhả khi đóng file.
func lockFile(f *os.File) error { return syscall.Flock(int(f.Fd()), syscall.LOCK_EX) }
