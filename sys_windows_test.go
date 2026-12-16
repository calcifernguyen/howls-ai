package main

import (
	"errors"
	"os"
	"os/exec"
	"testing"
)

// Test binary tự gọi lại chính nó: tiến trình con chạy execve, cha kiểm tra exit code truyền ra.
func TestExecvePropagatesExitCode(t *testing.T) {
	if os.Getenv("HOWL_TEST_EXECVE") == "1" {
		execve(os.Getenv("ComSpec"), []string{"cmd", "/c", "exit 7"}, os.Environ())
		os.Exit(0)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(self, "-test.run=TestExecvePropagatesExitCode")
	cmd.Env = append(os.Environ(), "HOWL_TEST_EXECVE=1")
	var ee *exec.ExitError
	if err := cmd.Run(); !errors.As(err, &ee) || ee.ExitCode() != 7 {
		t.Errorf("exit = %v, want 7", err)
	}
}
