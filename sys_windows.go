package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"unsafe"
)

// execve: Windows không thay được process nên chạy CLI làm tiến trình con rồi thoát với đúng exit code của nó.
var execve = func(bin string, argv, env []string) error {
	signal.Ignore(os.Interrupt) // Ctrl+C để CLI con tự xử lý
	cmd := exec.Command(bin, argv[1:]...)
	cmd.Env = env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	err := cmd.Run()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		os.Exit(ee.ExitCode())
	}
	return err
}

var procLockFileEx = kernel32.NewProc("LockFileEx")

// lockFile: khoá độc quyền, chờ tới khi lấy được; nhả khi đóng file.
func lockFile(f *os.File) error {
	const exclusive = 2 // LOCKFILE_EXCLUSIVE_LOCK
	var ol syscall.Overlapped
	if r, _, err := procLockFileEx.Call(f.Fd(), exclusive, 0, 1, 0, uintptr(unsafe.Pointer(&ol))); r == 0 {
		return err
	}
	return nil
}

var (
	kernel32           = syscall.NewLazyDLL("kernel32.dll")
	procGetConsoleMode = kernel32.NewProc("GetConsoleMode")
	procSetConsoleMode = kernel32.NewProc("SetConsoleMode")
	advapi32           = syscall.NewLazyDLL("advapi32.dll")
	procCredRead       = advapi32.NewProc("CredReadW")
	procCredFree       = advapi32.NewProc("CredFree")
)

// setEcho: bật/tắt echo của console f (nhập API key). Trả false nếu f không phải console.
func setEcho(f *os.File, on bool) bool {
	const echoInput = 0x4 // ENABLE_ECHO_INPUT
	var mode uint32
	if r, _, _ := procGetConsoleMode.Call(f.Fd(), uintptr(unsafe.Pointer(&mode))); r == 0 {
		return false
	}
	if on {
		mode |= echoInput
	} else {
		mode &^= echoInput
	}
	r, _, _ := procSetConsoleMode.Call(f.Fd(), uintptr(mode))
	return r != 0
}

// credential: struct CREDENTIALW của wincred.h.
type credential struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        syscall.Filetime
	CredentialBlobSize uint32
	CredentialBlob     *byte
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

// osKeyring: generic credential trong Credential Manager, target "<service>:<user>" theo quy ước go-keyring (agy dùng).
// Phiên SSH (network logon) không thấy credential của user, chỉ phiên đăng nhập trực tiếp mới đọc được.
func osKeyring(service, user string) ([]byte, error) {
	target, err := syscall.UTF16PtrFromString(service + ":" + user)
	if err != nil {
		return nil, err
	}
	var c *credential
	const generic = 1 // CRED_TYPE_GENERIC
	if r, _, err := procCredRead.Call(uintptr(unsafe.Pointer(target)), generic, 0, uintptr(unsafe.Pointer(&c))); r == 0 {
		return nil, err
	}
	defer procCredFree.Call(uintptr(unsafe.Pointer(c)))
	return bytes.Clone(unsafe.Slice(c.CredentialBlob, c.CredentialBlobSize)), nil
}
