package main

// claude: Claude Code. Mỗi account = 1 CLAUDE_CONFIG_DIR, keychain macOS tự tách credential theo thư mục.
// main chạy không set CLAUDE_CONFIG_DIR để dùng ~/.claude.json + keychain không hash như claude gốc.

import (
	"bufio"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type claude struct{}

var claudeShared = []string{"CLAUDE.md", "settings.json", "skills", "agents", "commands", "plugins", "history.jsonl", "projects"}
var claudeSharedDirs = map[string]bool{"skills": true, "agents": true, "commands": true, "plugins": true, "projects": true}

func (claude) name() string         { return "claude" }
func (claude) bin() string          { return "claude" }
func (claude) prefix() string       { return ".claude-" }
func (claude) homeVar() string      { return "CLAUDE_CONFIG_DIR" }
func (claude) defaultFlags() string { return "--dangerously-skip-permissions" }
func (c claude) dir(acct string) string {
	return accountDir(c, filepath.Join(home(), ".claude"), acct)
}

// drop: auth/model thừa hưởng từ shell cha (vd shell mở trong session account api) làm lẫn account.
func (claude) drop() []string {
	return []string{"CLAUDE_CONFIG_DIR", "CLAUDE_ACCOUNT", "CLAUDE_CODE_SUBAGENT_MODEL", "ANTHROPIC_"}
}

func (c claude) vars(acct string) []string {
	if acct == "main" {
		return []string{"CLAUDE_ACCOUNT=main"}
	}
	return []string{"CLAUDE_CONFIG_DIR=" + c.dir(acct), "CLAUDE_ACCOUNT=" + acct}
}

// isAccount: đã login (.claude.json) hoặc tạo bởi howl (settings.json là symlink); loại ~/.claude-mem...
func (claude) isAccount(d string) bool {
	return exists(filepath.Join(d, ".claude.json")) || isSymlink(filepath.Join(d, "settings.json"))
}

func (c claude) add(acct string, out io.Writer) error {
	if err := os.MkdirAll(c.dir(acct), 0o755); err != nil {
		return err
	}
	return linkShared(c.dir("main"), c.dir(acct), claudeShared, claudeSharedDirs, true, out)
}

// launch: chưa ghim account claude-mem thì sync về account này (trừ API account), có overlay thì thêm --settings.
func (c claude) launch(acct string, args []string) ([]string, error) {
	if cfg, err := loadConfig(); err == nil && cfg.MemAccount == "" && !isAPI(c.dir(acct)) {
		if err := syncClaudeMem(c.memDir(acct)); err != nil {
			fmt.Fprintln(os.Stderr, "howl: bỏ qua sync claude-mem:", err)
		}
	}
	if f := overlayFile(c.dir(acct)); exists(f) {
		return append([]string{"--settings", f}, args...), nil
	}
	return args, nil
}

// memDir: giá trị CLAUDE_MEM_CLAUDE_CONFIG_DIR. main = rỗng: set ~/.claude sẽ dùng keychain hash, không phải credential main.
func (c claude) memDir(acct string) string {
	if acct == "main" {
		return ""
	}
	return c.dir(acct)
}

func claudeMemFile() string { return filepath.Join(home(), ".claude-mem", "settings.json") }

// memAccount: account claude-mem đang dùng để tóm tắt; không khớp account nào thì trả dir thô.
func (c claude) memAccount() string {
	b, err := os.ReadFile(claudeMemFile())
	if err != nil {
		return ""
	}
	var cfg map[string]any
	json.Unmarshal(b, &cfg)
	d, _ := cfg["CLAUDE_MEM_CLAUDE_CONFIG_DIR"].(string)
	if d == "" {
		return "main"
	}
	for _, a := range accounts(c) {
		if c.dir(a) == filepath.Clean(d) {
			return a
		}
	}
	return d
}

// cmdMem: xem / ghim account claude-mem dùng để tóm tắt; auto = account launch sau cùng thắng.
func (c claude) cmdMem(args []string, out io.Writer) error {
	if len(args) > 1 {
		return fmt.Errorf("usage: howl claude mem [name|auto]")
	}
	if len(args) == 0 {
		cfg, err := loadConfig()
		if err != nil {
			return err
		}
		mode := "auto"
		if cfg.MemAccount != "" {
			mode = "ghim"
		}
		fmt.Fprintf(out, "%s (%s)\n", c.memAccount(), mode)
		return nil
	}
	name := args[0]
	if name == "auto" {
		return updateConfig(func(cfg *config) { cfg.MemAccount = "" })
	}
	if err := resolve(c, name); err != nil {
		return err
	}
	if isAPI(c.dir(name)) {
		return fmt.Errorf("%q là API account: claude-mem không đọc overlay, chọn account subscription", name)
	}
	if !exists(claudeMemFile()) {
		return fmt.Errorf("chưa cài claude-mem (%s)", claudeMemFile())
	}
	if err := updateConfig(func(cfg *config) { cfg.MemAccount = name }); err != nil {
		return err
	}
	if err := syncClaudeMem(c.memDir(name)); err != nil {
		return err
	}
	fmt.Fprintf(out, "claude-mem tóm tắt bằng %s (ghim)\n", name)
	return nil
}

// syncClaudeMem: worker claude-mem dùng chung đọc CLAUDE_MEM_CLAUDE_CONFIG_DIR mỗi lần spawn => trỏ về account vừa chạy.
// ponytail: account launch sau cùng thắng; theo từng session cần patch claude-mem.
func syncClaudeMem(dir string) error {
	p := claudeMemFile()
	b, err := os.ReadFile(p)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var cfg map[string]any
	if err := json.Unmarshal(b, &cfg); err != nil {
		return err
	}
	if cfg["CLAUDE_MEM_CLAUDE_CONFIG_DIR"] == dir {
		return nil
	}
	cfg["CLAUDE_MEM_CLAUDE_CONFIG_DIR"] = dir
	return writeJSON(p, cfg, 0o600, true)
}

// overlayFile: setting riêng của account, truyền cho claude qua --settings (ghi đè settings.json chung).
func overlayFile(dir string) string { return filepath.Join(dir, "hcc-settings.json") }

// readOverlay: chưa có = rỗng; JSON hỏng = lỗi, không bao giờ coi là rỗng (ghi đè sẽ mất setting).
func readOverlay(dir string) (map[string]any, error) {
	m := map[string]any{}
	b, err := os.ReadFile(overlayFile(dir))
	if os.IsNotExist(err) {
		return m, nil
	}
	if err == nil {
		err = json.Unmarshal(b, &m)
	}
	if err != nil || m == nil {
		return nil, fmt.Errorf("%s hỏng, sửa tay trước: %v", overlayFile(dir), err)
	}
	return m, nil
}

// overlayEnv: env string trong overlay; overlay hỏng = rỗng (quota báo lỗi riêng).
func overlayEnv(dir string) map[string]string {
	env := map[string]string{}
	m, _ := readOverlay(dir)
	raw, _ := m["env"].(map[string]any)
	for k, v := range raw {
		if s, ok := v.(string); ok {
			env[k] = s
		}
	}
	return env
}

// isAPI: API account = overlay có API key / auth token.
func isAPI(dir string) bool {
	env := overlayEnv(dir)
	return env["ANTHROPIC_API_KEY"] != "" || env["ANTHROPIC_AUTH_TOKEN"] != ""
}

func (c claude) isAPI(acct string) bool { return isAPI(c.dir(acct)) }

// askKey: hỏi API key, ẩn khi gõ nếu là tty. Reader trả về để đọc tiếp các câu trả lời sau.
func askKey(in io.Reader, out io.Writer) (string, *bufio.Reader, error) {
	r := bufio.NewReader(in)
	fmt.Fprint(out, "API key: ")
	tty := false
	f, isFile := in.(*os.File)
	if isFile {
		if fi, err := f.Stat(); err == nil && fi.Mode()&os.ModeCharDevice != 0 {
			tty = setEcho(f, false)
		}
	}
	key, _ := r.ReadString('\n')
	if tty {
		setEcho(f, true)
		fmt.Fprintln(out)
	}
	if key = strings.TrimSpace(key); key == "" {
		return "", nil, fmt.Errorf("API key rỗng")
	}
	return key, r, nil
}

// addAPI: nhập key (ẩn nếu tty) + base URL tuỳ chọn (có mẫu thì không hỏi), ghi vào overlay 0600, giữ key overlay khác.
func (c claude) addAPI(acct string, pre *preset, in io.Reader, out io.Writer) error {
	key, r, err := askKey(in, out)
	if err != nil {
		return err
	}
	var base string
	if pre != nil {
		base = pre.base
	} else {
		fmt.Fprint(out, "Base URL (Enter = Anthropic): ")
		base, _ = r.ReadString('\n')
		base = strings.TrimSpace(base)
	}

	dir := c.dir(acct)
	m, err := readOverlay(dir)
	if err != nil {
		return err
	}
	env, _ := m["env"].(map[string]any)
	if env == nil {
		env = map[string]any{}
	}
	setAPIEnv(env, key, base, pre)
	m["env"] = env
	if err := writeJSON(overlayFile(dir), m, 0o600, false); err != nil {
		return err
	}
	fmt.Fprintf(out, "OK: %s (api)\n", overlayFile(dir))
	return nil
}

const notLoggedIn = "(chưa login)"

func (c claude) email(acct string) string {
	dir := c.dir(acct)
	if isAPI(dir) {
		base := overlayEnv(dir)["ANTHROPIC_BASE_URL"]
		if p := presetOf(base); p != nil {
			return "(" + p.title + ")"
		}
		if u, err := url.Parse(base); err == nil && u.Host != "" {
			return "(api " + u.Host + ")"
		}
		return "(api)"
	}
	f := filepath.Join(dir, ".claude.json")
	if acct == "main" {
		f = filepath.Join(home(), ".claude.json") // main không set CLAUDE_CONFIG_DIR => claude dùng ~/.claude.json
		if !exists(f) {
			f = filepath.Join(dir, ".claude.json")
		}
	}
	b, err := os.ReadFile(f)
	var cfg struct {
		OauthAccount struct {
			EmailAddress string `json:"emailAddress"`
		} `json:"oauthAccount"`
	}
	if err != nil || json.Unmarshal(b, &cfg) != nil || cfg.OauthAccount.EmailAddress == "" {
		return notLoggedIn
	}
	return cfg.OauthAccount.EmailAddress
}

// keychainService: tên service claude lưu credential; có CLAUDE_CONFIG_DIR thì thêm 8 hex đầu sha256(dir).
func keychainService(dir string, hashed bool) string {
	if !hashed {
		return "Claude Code-credentials"
	}
	sum := sha256.Sum256([]byte(dir))
	return "Claude Code-credentials-" + hex.EncodeToString(sum[:])[:8]
}

// token: OAuth access token từ keychain; hết hạn thì refresh và ghi lại keychain.
func (c claude) token(acct string) (string, error) {
	dir := c.dir(acct)
	user := os.Getenv("USER")
	service := keychainService(dir, acct != "main")
	out, err := keychain(service, user)
	if err != nil && acct == "main" { // entry hash của main là của hcc bản cũ
		service = keychainService(dir, true)
		out, err = keychain(service, user)
	}
	if err != nil {
		return "", fmt.Errorf("chưa login, chạy: howl claude %s", acct)
	}
	tok, exp, err := claudeAccess(out)
	if err != nil || exp > time.Now().UnixMilli() {
		return tok, err
	}
	err = withLock("claude-"+acct, func() error {
		if out, err = keychain(service, user); err != nil { // đọc lại: process khác có thể vừa refresh
			return err
		}
		if tok, exp, err = claudeAccess(out); err != nil || exp > time.Now().UnixMilli() {
			return err
		}
		fresh, err := refreshClaudeCred(out)
		if err != nil {
			return err
		}
		if err := keychainSet(service, user, fresh); err != nil {
			return err
		}
		tok, _, err = claudeAccess(fresh)
		return err
	})
	if err != nil {
		return "", fmt.Errorf("token hết hạn, refresh lỗi (%v); chạy: howl claude %s", err, acct)
	}
	return tok, nil
}

func claudeAccess(raw []byte) (string, int64, error) {
	var cred struct {
		ClaudeAiOauth struct {
			AccessToken string `json:"accessToken"`
			ExpiresAt   int64  `json:"expiresAt"`
		} `json:"claudeAiOauth"`
	}
	if err := json.Unmarshal(raw, &cred); err != nil {
		return "", 0, fmt.Errorf("credential không đọc được")
	}
	if cred.ClaudeAiOauth.AccessToken == "" { // claude xoá token khi logout / hết phiên
		return "", 0, fmt.Errorf("đã logout, chạy claude để login lại")
	}
	return cred.ClaudeAiOauth.AccessToken, cred.ClaudeAiOauth.ExpiresAt, nil
}

func (c claude) quota(acct string) (quotaResult, error) {
	if _, err := readOverlay(c.dir(acct)); err != nil {
		return quotaResult{}, err
	}
	if isAPI(c.dir(acct)) {
		env := overlayEnv(c.dir(acct))
		if p := presetOf(env["ANTHROPIC_BASE_URL"]); p != nil {
			return p.read(cmp.Or(env["ANTHROPIC_AUTH_TOKEN"], env["ANTHROPIC_API_KEY"]))
		}
		return quotaResult{Note: "api key: không có quota OAuth"}, nil
	}
	tok, err := c.token(acct)
	if err != nil {
		return quotaResult{}, err
	}
	body, err := httpGet("https://api.anthropic.com/api/oauth/usage", map[string]string{
		"Authorization": "Bearer " + tok, "anthropic-beta": "oauth-2025-04-20",
	})
	if err != nil {
		return quotaResult{}, err
	}
	return parseClaudeUsage(body)
}

func parseClaudeUsage(body []byte) (quotaResult, error) {
	type win struct {
		Utilization float64    `json:"utilization"`
		ResetsAt    *time.Time `json:"resets_at"`
	}
	var u struct {
		FiveHour       *win `json:"five_hour"`
		SevenDay       *win `json:"seven_day"`
		SevenDayOpus   *win `json:"seven_day_opus"`
		SevenDaySonnet *win `json:"seven_day_sonnet"`
	}
	if err := json.Unmarshal(body, &u); err != nil {
		return quotaResult{}, err
	}
	var r quotaResult
	for _, w := range []struct {
		label string
		w     *win
	}{{"5h", u.FiveHour}, {"7d", u.SevenDay}, {"7d-opus", u.SevenDayOpus}, {"7d-sonnet", u.SevenDaySonnet}} {
		if w.w == nil {
			continue
		}
		x := window{Label: w.label, Used: w.w.Utilization}
		if w.w.ResetsAt != nil {
			x.ResetsAt = *w.w.ResetsAt
		}
		r.Windows = append(r.Windows, x)
	}
	return r, nil
}

func (claude) configFile() string { return filepath.Join(home(), ".claude", "settings.json") }
