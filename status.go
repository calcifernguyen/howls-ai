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
	Provider     string            `json:"provider"`
	Default      string            `json:"default"`
	Active       string            `json:"active"`
	Flags        string            `json:"flags"`
	Capabilities capabilities      `json:"capabilities"`
	MemAccount   string            `json:"memAccount,omitempty"` // claude: account claude-mem đang tóm tắt
	MemPinned    bool              `json:"memPinned,omitempty"`
	Aliases      map[string]string `json:"aliases"` // alias tuỳ ý -> account
	Accounts     []accountStatus   `json:"accounts"`
}

// accountType: subscription | api.
func accountType(p provider, acct string) string {
	if a, ok := p.(apiProvider); ok && a.isAPI(acct) {
		return "api"
	}
	return "subscription"
}

// capabilities: lệnh provider hỗ trợ, để app không phải biết riêng từng provider (ADR 0001).
type capabilities struct {
	Add     bool `json:"add"`
	API     bool `json:"api"`
	Overlay bool `json:"overlay"`
	Mem     bool `json:"mem"`
	// APIPresets: mẫu mà add-api nhận dưới dạng cờ --<tên>.
	APIPresets []string `json:"apiPresets,omitempty"`
}

// API chỉ bật cho claude: form thêm khoá của Howl Island hiện chỉ có lựa chọn kiểu Anthropic.
func capsOf(p provider) capabilities {
	_, isClaude := p.(claude)
	_, isMuse := p.(muse)
	c := capabilities{Add: !isMuse, API: isClaude, Overlay: isClaude, Mem: isClaude}
	if isClaude {
		c.APIPresets = presetNames()
	}
	return c
}

// cmdStatus: JSON cho dashboard. Quota mọi account lấy song song; lỗi từng account nằm trong account đó.
func cmdStatus(p provider, out io.Writer) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	def, _ := defaultAccount(p)
	s := providerStatus{Provider: p.name(), Default: def, Active: activeAccount(p), Flags: cfg.flags(p), Capabilities: capsOf(p), Aliases: aliasesOf(cfg, p)}
	if c, ok := p.(claude); ok && exists(claudeMemFile()) {
		s.MemAccount, s.MemPinned = c.memAccount(), cfg.MemAccount != ""
	}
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
