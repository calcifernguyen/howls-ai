package main

// fields: các key phổ biến của provider config, để dashboard hiện thành toggle / input thay vì sửa raw.
// Key JSON dạng "a.b" = lồng; "env.X" luôn là string. Key TOML chỉ ở cấp trên (trước bảng [..] đầu tiên).

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
)

type field struct {
	Key     string   `json:"key"`
	Label   string   `json:"label"`
	Type    string   `json:"type"` // bool | enum | text | number
	Options []string `json:"options,omitempty"`
	Info    string   `json:"info"`
	Value   string   `json:"value"` // rỗng = chưa đặt (provider dùng mặc định)
}

var effort = []string{"minimal", "low", "medium", "high", "xhigh"}

var fieldSpecs = map[string][]field{
	"claude": {
		{Key: "model", Label: "Model", Type: "text", Info: "Model mặc định khi mở claude: alias (opus, sonnet, haiku) hoặc model id đầy đủ. Đổi trong session bằng /model."},
		{Key: "permissions.defaultMode", Label: "Permission mode", Type: "enum", Options: []string{"default", "acceptEdits", "plan", "auto", "bypassPermissions"}, Info: "Chế độ quyền lúc mở session. default: hỏi trước khi sửa/chạy lệnh; acceptEdits: tự nhận sửa file; plan: chỉ đọc và lập kế hoạch; auto: classifier tự duyệt; bypassPermissions: không hỏi gì."},
		{Key: "alwaysThinkingEnabled", Label: "Luôn bật thinking", Type: "bool", Info: "Bật extended thinking mặc định cho mọi session."},
		{Key: "cleanupPeriodDays", Label: "Giữ transcript (ngày)", Type: "number", Info: "Số ngày giữ lịch sử session trên máy trước khi tự xoá (mặc định 30)."},
		{Key: "env.ENABLE_TOOL_SEARCH", Label: "Tool search", Type: "bool", Info: "Env ENABLE_TOOL_SEARCH: tool MCP chỉ nạp schema khi cần, đỡ tốn context."},
		{Key: "env.CLAUDE_CODE_EXPERIMENTAL_AGENT_TEAMS", Label: "Agent teams (thử nghiệm)", Type: "bool", Info: "Env CLAUDE_CODE_EXPERIMENTAL_AGENT_TEAMS: cho phép nhiều agent phối hợp thành team."},
		{Key: "env.CLAUDE_CODE_EXPERIMENTAL_CODE_MODE", Label: "Code mode (thử nghiệm)", Type: "bool", Info: "Env CLAUDE_CODE_EXPERIMENTAL_CODE_MODE: bật code mode cho phiên mới. Chỉ có hiệu lực ở ~/.claude/settings.json, cấp project bị bỏ qua."},
		{Key: "env.DISABLE_AUTOUPDATER", Label: "Tắt tự cập nhật", Type: "bool", Info: "Env DISABLE_AUTOUPDATER: claude không tự cập nhật phiên bản."},
		{Key: "env.CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC", Label: "Tắt traffic không cần thiết", Type: "bool", Info: "Env CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC: tắt telemetry, báo lỗi, tự cập nhật."},
	},
	"gpt": {
		{Key: "model", Label: "Model", Type: "text", Info: "Model mặc định của codex (vd gpt-5.6-sol). Đổi trong session bằng /model."},
		{Key: "model_reasoning_effort", Label: "Reasoning effort", Type: "enum", Options: effort, Info: "Mức suy luận của model: cao hơn = kỹ hơn nhưng chậm và tốn quota hơn."},
		{Key: "plan_mode_reasoning_effort", Label: "Reasoning effort (plan mode)", Type: "enum", Options: effort, Info: "Mức suy luận riêng khi ở plan mode."},
		{Key: "model_reasoning_summary", Label: "Reasoning summary", Type: "enum", Options: []string{"auto", "concise", "detailed", "none"}, Info: "Mức tóm tắt phần suy luận hiển thị."},
		{Key: "approval_policy", Label: "Approval policy", Type: "enum", Options: []string{"untrusted", "on-failure", "on-request", "never"}, Info: "Khi nào codex hỏi trước khi chạy lệnh. untrusted: hỏi mọi lệnh lạ; on-request: model tự xin khi cần; never: không bao giờ hỏi."},
		{Key: "sandbox_mode", Label: "Sandbox", Type: "enum", Options: []string{"read-only", "workspace-write", "danger-full-access"}, Info: "Phạm vi lệnh được ghi: read-only; workspace-write: chỉ thư mục làm việc; danger-full-access: không sandbox."},
		{Key: "personality", Label: "Personality", Type: "text", Info: "Phong cách trả lời của codex (vd pragmatic, friendly)."},
		{Key: "hide_agent_reasoning", Label: "Ẩn suy luận", Type: "bool", Info: "Không hiện phần suy luận của model trong TUI."},
	},
	"agy": {
		{Key: "colorScheme", Label: "Color scheme", Type: "text", Info: "Theme màu của agy (vd dark, colorblind-friendly dark)."},
	},
	"muse": {
		{Key: "model", Label: "Model", Type: "text", Info: "Model mặc định của muse."},
		{Key: "provider", Label: "Provider", Type: "text", Info: "Backend model của muse (vd meta)."},
	},
}

func specOf(p provider, key string) (field, bool) {
	i := slices.IndexFunc(fieldSpecs[p.name()], func(f field) bool { return f.Key == key })
	if i < 0 {
		return field{}, false
	}
	return fieldSpecs[p.name()][i], true
}

// readConfigMap: provider config thành map; chưa có file = rỗng.
func readConfigMap(path string) (map[string]any, []byte, error) {
	m := map[string]any{}
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return m, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	if configFormat(path) == "toml" {
		_, err = toml.Decode(string(b), &m)
	} else if len(strings.TrimSpace(string(b))) > 0 {
		err = json.Unmarshal(b, &m)
	}
	if err != nil || m == nil {
		return nil, nil, fmt.Errorf("%s hỏng, sửa raw trước: %v", path, err)
	}
	return m, b, nil
}

// lookup: giá trị key "a.b" dạng chuỗi; bool env "1"/"true" => "true".
func lookup(m map[string]any, f field) string {
	parts := strings.Split(f.Key, ".")
	var v any = m
	for _, k := range parts {
		mm, ok := v.(map[string]any)
		if !ok {
			return ""
		}
		v = mm[k]
	}
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		if f.Type == "bool" {
			return strconv.FormatBool(x == "1" || strings.EqualFold(x, "true"))
		}
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	default:
		return fmt.Sprint(x)
	}
}

func cmdFields(p provider, out io.Writer) error {
	m, _, err := readConfigMap(p.configFile())
	if err != nil {
		return err
	}
	fs := slices.Clone(fieldSpecs[p.name()])
	for i := range fs {
		fs[i].Value = lookup(m, fs[i])
	}
	if fs == nil {
		fs = []field{}
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(fs)
}

// typed: kiểm value theo kiểu field, trả giá trị để ghi (nil = xoá key).
func typed(f field, value string) (any, error) {
	if value == "" {
		return nil, nil
	}
	switch f.Type {
	case "bool":
		on, err := strconv.ParseBool(value)
		if err != nil {
			return nil, fmt.Errorf("%s: cần true/false", f.Key)
		}
		if strings.HasPrefix(f.Key, "env.") { // env chỉ nhận string; tắt = xoá biến
			if !on {
				return nil, nil
			}
			return "1", nil
		}
		return on, nil
	case "number":
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("%s: cần số nguyên", f.Key)
		}
		return n, nil
	case "enum":
		if !slices.Contains(f.Options, value) {
			return nil, fmt.Errorf("%s: chọn một trong %s", f.Key, strings.Join(f.Options, ", "))
		}
	}
	if strings.ContainsAny(value, "\n\r") {
		return nil, fmt.Errorf("%s: không được xuống dòng", f.Key)
	}
	return value, nil
}

// cmdPut: đặt một key của provider config; value rỗng = xoá key (về mặc định). Không backup (sửa 1 key, đã validate).
func cmdPut(p provider, key, value string, out io.Writer) error {
	f, ok := specOf(p, key)
	if !ok {
		return fmt.Errorf("key không hỗ trợ: %q (sửa raw bằng howl %s config set)", key, p.name())
	}
	v, err := typed(f, value)
	if err != nil {
		return err
	}
	path := p.configFile()
	m, raw, err := readConfigMap(path)
	if err != nil {
		return err
	}
	var b []byte
	if configFormat(path) == "toml" {
		b, err = putTOML(raw, key, v)
	} else {
		putJSON(m, strings.Split(key, "."), v)
		// ponytail: map JSON ghi lại theo thứ tự key a-z; giữ thứ tự gốc cần ordered decoder.
		b, err = json.MarshalIndent(m, "", "  ")
		b = append(b, '\n')
	}
	if err != nil {
		return err
	}
	if err := validate(configFormat(path), b); err != nil {
		return err
	}
	if err := writeResolved(path, b, 0o644, true); err != nil {
		return err
	}
	fmt.Fprintf(out, "%s = %s\n", key, lookup(mustMap(path), f))
	return nil
}

func mustMap(path string) map[string]any { m, _, _ := readConfigMap(path); return m }

func putJSON(m map[string]any, path []string, v any) {
	if len(path) == 1 {
		if v == nil {
			delete(m, path[0])
		} else {
			m[path[0]] = v
		}
		return
	}
	sub, ok := m[path[0]].(map[string]any)
	if !ok {
		if v == nil {
			return
		}
		sub = map[string]any{}
		m[path[0]] = sub
	}
	putJSON(sub, path[1:], v)
	if len(sub) == 0 {
		delete(m, path[0])
	}
}

// putTOML: sửa dòng `key = ...` cấp trên (trước bảng đầu tiên), giữ nguyên phần còn lại và comment.
func putTOML(raw []byte, key string, v any) ([]byte, error) {
	lines := strings.Split(string(raw), "\n")
	re := regexp.MustCompile(`^\s*` + regexp.QuoteMeta(key) + `\s*=`)
	at := -1
	for i, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "[") {
			break
		}
		if re.MatchString(l) {
			at = i
			break
		}
	}
	var line string
	switch x := v.(type) {
	case nil:
	case string:
		line = key + " = " + strconv.Quote(x)
	default:
		line = fmt.Sprintf("%s = %v", key, x)
	}
	switch {
	case at >= 0 && v == nil:
		lines = slices.Delete(lines, at, at+1)
	case at >= 0:
		lines[at] = line
	case v != nil:
		lines = slices.Insert(lines, 0, line)
	}
	return []byte(strings.Join(lines, "\n")), nil
}
