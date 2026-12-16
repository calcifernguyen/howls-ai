package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPowerShellEnvAndAliases(t *testing.T) {
	h := setupGpt(t)
	powershell = true
	profile := filepath.Join(h, "Documents", "PowerShell", "profile.ps1")
	old := rcFiles
	rcFiles = func() []string { return []string{profile} }
	t.Cleanup(func() { rcFiles = old })

	if got := mustRun(t, "gpt", "env", "work"); got != "$env:CODEX_HOME='"+filepath.Join(h, ".codex-work")+"'; $env:CODEX_ACCOUNT='work'\n" {
		t.Errorf("env = %q", got)
	}
	if got := mustRun(t, "gpt", "alias", "work"); got != "function codex-work { howl gpt work --sandbox workspace-write --ask-for-approval on-request @args }\n" {
		t.Errorf("alias = %q", got)
	}
	mustRun(t, "gpt", "alias", "add", "cw", "work")
	mustRun(t, "gpt", "alias", "add", "cw2", "work") // lần 2 không thêm dòng nạp nữa
	b, _ := os.ReadFile(filepath.Join(h, ".config", "howl", "aliases.ps1"))
	if !strings.Contains(string(b), "function cw { howl gpt work --sandbox workspace-write --ask-for-approval on-request @args }") {
		t.Errorf("aliases.ps1 = %s", b)
	}
	if r, _ := os.ReadFile(profile); strings.Count(string(r), "aliases.ps1") != 2 || strings.Count(string(r), "# howl") != 1 {
		t.Errorf("profile = %s", r)
	}
}

func TestPsQuoteEscapesSingleQuote(t *testing.T) {
	if got := psQuote("C:\\Users\\o'brien"); got != "'C:\\Users\\o''brien'" {
		t.Errorf("psQuote = %s", got)
	}
}
