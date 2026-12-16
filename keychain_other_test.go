//go:build !darwin

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCredentialFilePerAccount(t *testing.T) {
	h := tempHome(t)
	work := filepath.Join(h, ".claude-work")
	os.MkdirAll(filepath.Join(h, ".claude"), 0o755)
	os.MkdirAll(work, 0o755)
	mainSvc, workSvc := keychainService("", false), keychainService(work, true)
	if err := keychainSet(mainSvc, "", []byte("main")); err != nil {
		t.Fatal(err)
	}
	if err := keychainSet(workSvc, "", []byte("work")); err != nil {
		t.Fatal(err)
	}
	for svc, want := range map[string]string{mainSvc: "main", workSvc: "work"} {
		if b, err := keychain(svc, ""); err != nil || string(b) != want {
			t.Errorf("%s = %q %v, want %q", svc, b, err, want)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(work, ".credentials.json")); string(b) != "work" {
		t.Errorf("file của work = %q", b)
	}
	if _, err := keychain("gemini", "antigravity"); err == nil {
		t.Error("service lạ phải lỗi")
	}
}
