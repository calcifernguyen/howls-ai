package main

import (
	"encoding/json"
	"io"
	"sync"
)

type accountStatus struct {
	Name  string       `json:"name"`
	Email string       `json:"email"`
	Dir   string       `json:"dir"`
	Type  string       `json:"type"` // subscription | api
	Quota *quotaResult `json:"quota,omitempty"`
	Error string       `json:"error,omitempty"`
}

type providerStatus struct {
	Provider string          `json:"provider"`
	Default  string          `json:"default"`
	Active   string          `json:"active"`
	Flags    string          `json:"flags"`
	Accounts []accountStatus `json:"accounts"`
}

// accountType: provider có API account (claude) tự trả loại, còn lại là subscription.
func accountType(p provider, acct string) string {
	if t, ok := p.(interface{ accountType(string) string }); ok {
		return t.accountType(acct)
	}
	return "subscription"
}

// cmdStatus: JSON cho dashboard. Quota mọi account lấy song song; lỗi từng account nằm trong account đó.
func cmdStatus(p provider, out io.Writer) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	def, _ := defaultAccount(p)
	s := providerStatus{Provider: p.name(), Default: def, Active: activeAccount(p), Flags: cfg.flags(p)}
	names := accounts(p)
	s.Accounts = make([]accountStatus, len(names))
	var wg sync.WaitGroup
	for i, n := range names {
		s.Accounts[i] = accountStatus{Name: n, Email: p.email(n), Dir: p.dir(n), Type: accountType(p, n)}
		wg.Go(func() {
			if q, err := p.quota(n); err != nil {
				s.Accounts[i].Error = err.Error()
			} else {
				s.Accounts[i].Quota = &q
			}
		})
	}
	wg.Wait()
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(s)
}
