package main

// shell: cú pháp env/alias theo shell của máy. Windows dùng PowerShell, còn lại zsh/bash.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// powershell: in env/alias cho PowerShell. Biến để test thay.
var powershell = runtime.GOOS == "windows"

func psQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// envLine: một dòng đặt env (exports K=V) và bỏ biến thừa (unset) để eval / Invoke-Expression.
func envLine(exports [][2]string, unset []string) string {
	var parts []string
	if powershell {
		for _, k := range unset {
			parts = append(parts, "Remove-Item Env:"+k+" -ErrorAction SilentlyContinue")
		}
		for _, kv := range exports {
			parts = append(parts, "$env:"+kv[0]+"="+psQuote(kv[1]))
		}
		return strings.Join(parts, "; ")
	}
	for _, kv := range exports {
		parts = append(parts, fmt.Sprintf("%s=%q", kv[0], kv[1]))
	}
	line := "export " + strings.Join(parts, " ")
	if len(unset) > 0 {
		line = "unset " + strings.Join(unset, " ") + "; " + line
	}
	return line
}

// aliasDef: alias name chạy lệnh howl cmd (đã chặn ký tự shell); PowerShell dùng function để nhận thêm args.
func aliasDef(name, cmd string) string {
	if powershell {
		return fmt.Sprintf("function %s { %s @args }", name, cmd)
	}
	return fmt.Sprintf("alias %s='%s'", name, cmd)
}

func aliasesFile() string {
	name := "aliases.zsh"
	if powershell {
		name = "aliases.ps1"
	}
	return filepath.Join(home(), ".config", "howl", name)
}

// sourceLine: dòng thêm vào rc file để nạp file alias.
func sourceLine() string {
	if powershell {
		return `if (Test-Path "$HOME\.config\howl\aliases.ps1") { . "$HOME\.config\howl\aliases.ps1" } # howl`
	}
	return `[ -f ~/.config/howl/aliases.zsh ] && source ~/.config/howl/aliases.zsh # howl`
}

// rcFiles: file khởi động shell cần nạp alias. PowerShell: $PROFILE của Windows PowerShell và pwsh (nếu có).
var rcFiles = func() []string {
	if !powershell {
		rc := ".zshrc"
		if strings.HasSuffix(os.Getenv("SHELL"), "bash") {
			rc = ".bashrc"
		}
		return []string{filepath.Join(home(), rc)}
	}
	var files []string
	for _, sh := range []string{"powershell", "pwsh"} {
		if b, err := exec.Command(sh, "-NoProfile", "-Command", "$PROFILE").Output(); err == nil {
			if p := strings.TrimSpace(string(b)); p != "" {
				files = append(files, p)
			}
		}
	}
	return files
}
