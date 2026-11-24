package main

import (
	"encoding/json"
	"strings"
	"testing"
)

type statusJSON struct {
	Provider string `json:"provider"`
	Default  string `json:"default"`
	Active   string `json:"active"`
	Flags    string `json:"flags"`
	Accounts []struct {
		Name  string       `json:"name"`
		Email string       `json:"email"`
		Dir   string       `json:"dir"`
		Type  string       `json:"type"`
		Quota *quotaResult `json:"quota"`
		Error string       `json:"error"`
	} `json:"accounts"`
}

func status(t *testing.T, args ...string) statusJSON {
	t.Helper()
	var s statusJSON
	out := mustRun(t, args...)
	if err := json.Unmarshal([]byte(out), &s); err != nil {
		t.Fatalf("JSON lỗi: %v\n%s", err, out)
	}
	return s
}

func TestGptStatusJSONReportsErrorsPerAccount(t *testing.T) {
	setupGpt(t)
	mustRun(t, "gpt", "default", "work")
	s := status(t, "gpt", "status", "--json")
	if s.Provider != "gpt" || s.Default != "work" || s.Active != "main" || s.Flags != "--sandbox workspace-write --ask-for-approval on-request" {
		t.Errorf("status = %+v", s)
	}
	if len(s.Accounts) != 2 || s.Accounts[1].Name != "work" || s.Accounts[1].Type != "subscription" {
		t.Fatalf("accounts = %+v", s.Accounts)
	}
	for _, a := range s.Accounts {
		if !strings.Contains(a.Error, "chưa login") || a.Quota != nil {
			t.Errorf("%s: error=%q quota=%v", a.Name, a.Error, a.Quota)
		}
	}
}

func TestClaudeStatusMarksAPIAccounts(t *testing.T) {
	setupClaude(t)
	t.Setenv("USER", "howl-test-nobody") // keychain không có credential cho user này
	runCLI(t, "k\n\n", "claude", "add-api", "x")
	s := status(t, "claude", "status")
	if len(s.Accounts) != 2 {
		t.Fatalf("accounts = %+v", s.Accounts)
	}
	main, x := s.Accounts[0], s.Accounts[1]
	if main.Type != "subscription" || !strings.Contains(main.Error, "chưa login") {
		t.Errorf("main = %+v", main)
	}
	if x.Type != "api" || x.Error != "" || x.Quota == nil || x.Quota.Note == "" {
		t.Errorf("x = %+v", x)
	}
}
