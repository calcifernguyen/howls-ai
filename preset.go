package main

// preset: mẫu API account cho bên trả tiền theo lượng dùng (base URL, model) và cách đọc số dư.
// Giá trị env lấy từ tài liệu Claude Code của OpenRouter và DeepSeek, đọc ngày 25/12/2026.

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

type preset struct {
	name  string // cờ của add-api và tên trong capabilities.apiPresets
	title string
	host  string // khớp hoàn toàn với host của ANTHROPIC_BASE_URL
	base  string
	env   map[string]string
	read  func(key string) (quotaResult, error)
}

var presets = []preset{
	{
		name: "openrouter", title: "OpenRouter", host: "openrouter.ai", base: "https://openrouter.ai/api",
		env: map[string]string{
			"ANTHROPIC_API_KEY":              "", // bắt buộc có và rỗng, không thì claude hỏi đăng nhập
			"ANTHROPIC_DEFAULT_OPUS_MODEL":   "~anthropic/claude-opus-latest[1m]",
			"ANTHROPIC_DEFAULT_SONNET_MODEL": "~anthropic/claude-sonnet-latest[1m]",
			"ANTHROPIC_DEFAULT_HAIKU_MODEL":  "~anthropic/claude-haiku-latest",
		},
		read: openRouterBalance,
	},
	{
		name: "deepseek", title: "DeepSeek", host: "api.deepseek.com", base: "https://api.deepseek.com/anthropic",
		env: map[string]string{ // không đặt model thì claude-opus thành deepseek-v4-pro, giá cao hơn 3-4 lần
			"ANTHROPIC_MODEL":                 "deepseek-flash[1m]",
			"ANTHROPIC_DEFAULT_OPUS_MODEL":    "deepseek-flash[1m]",
			"ANTHROPIC_DEFAULT_SONNET_MODEL":  "deepseek-flash[1m]",
			"ANTHROPIC_DEFAULT_HAIKU_MODEL":   "deepseek-flash",
			"CLAUDE_CODE_SUBAGENT_MODEL":      "deepseek-flash",
			"CLAUDE_CODE_EFFORT_LEVEL":        "max",
			"CLAUDE_CODE_AUTO_COMPACT_WINDOW": "786432",
		},
		read: deepSeekBalance,
	},
}

func presetNames() []string {
	var names []string
	for _, p := range presets {
		names = append(names, p.name)
	}
	return names
}

// presetOf: bên mà base URL trỏ tới. Phải là HTTPS và trùng khớp host, vì key sẽ được gửi tới bên đó để đọc số dư.
func presetOf(base string) *preset {
	u, err := url.Parse(base)
	if err != nil || u.Scheme != "https" {
		return nil
	}
	if i := slices.IndexFunc(presets, func(p preset) bool { return p.host == u.Host }); i >= 0 {
		return &presets[i]
	}
	return nil
}

// parseAddAPI: `<name>` kèm nhiều nhất một cờ mẫu, thứ tự tuỳ ý.
func parseAddAPI(args []string) (name string, p *preset, err error) {
	err = fmt.Errorf("usage: howl claude add-api <name> [--%s]", strings.Join(presetNames(), " | --"))
	for _, a := range args {
		i := slices.IndexFunc(presets, func(p preset) bool { return "--"+p.name == a })
		switch {
		case i >= 0 && p == nil:
			p = &presets[i]
		case !strings.HasPrefix(a, "-") && name == "":
			name = a
		default:
			return "", nil, err
		}
	}
	if name == "" {
		return "", nil, err
	}
	return name, p, nil
}

// setAPIEnv: ghi key và base URL vào env của overlay. Cùng base URL thì thay key và điền biến còn thiếu của mẫu,
// giữ model user đã đổi; khác base URL thì bỏ mọi biến mà mẫu nào cũng có thể đã đặt rồi mới ghi biến mới.
func setAPIEnv(env map[string]any, key, base string, p *preset) {
	old, _ := env["ANTHROPIC_BASE_URL"].(string)
	if old != base {
		for _, x := range presets {
			for k := range x.env {
				delete(env, k)
			}
		}
		delete(env, "ANTHROPIC_BASE_URL")
	}
	if k, _ := env["ANTHROPIC_API_KEY"].(string); k != "" {
		delete(env, "ANTHROPIC_API_KEY")
	}
	delete(env, "ANTHROPIC_AUTH_TOKEN")
	if base == "" {
		env["ANTHROPIC_API_KEY"] = key
		return
	}
	env["ANTHROPIC_BASE_URL"] = base // endpoint bên thứ 3 dùng Bearer token
	env["ANTHROPIC_AUTH_TOKEN"] = key
	if p != nil {
		for k, v := range p.env {
			if _, ok := env[k]; !ok {
				env[k] = v
			}
		}
	}
}

// Địa chỉ đọc số dư cố định, không suy từ base URL. Biến để test thay.
var (
	openRouterAPI = "https://openrouter.ai/api/v1"
	deepSeekAPI   = "https://api.deepseek.com"
)

func getBearer(url, key string, v any) error {
	b, err := httpGet(url, map[string]string{"Authorization": "Bearer " + key})
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func money(currency string, v float64) string {
	sign := ""
	if v = math.Round(v*100) / 100; v < 0 {
		sign, v = "-", -v
	}
	switch currency {
	case "USD":
		return fmt.Sprintf("%s$%.2f", sign, v)
	case "CNY":
		return fmt.Sprintf("%s¥%.2f", sign, v)
	}
	return fmt.Sprintf("%s%.2f %s", sign, v, currency)
}

func openRouterBalance(key string) (quotaResult, error) {
	var k struct {
		Data *struct {
			Limit     *float64 `json:"limit"`
			Remaining *float64 `json:"limit_remaining"`
			Daily     float64  `json:"usage_daily"`
			Monthly   float64  `json:"usage_monthly"`
		} `json:"data"`
	}
	if err := getBearer(openRouterAPI+"/key", key, &k); err != nil {
		return quotaResult{}, err
	}
	if k.Data == nil {
		return quotaResult{}, errors.New("OpenRouter trả dữ liệu lạ")
	}
	r := quotaResult{Note: "Hôm nay " + money("USD", k.Data.Daily) + " · tháng này " + money("USD", k.Data.Monthly)}
	if l, left := k.Data.Limit, k.Data.Remaining; l != nil && left != nil {
		used := 100.0 // hạn mức 0 = không tiêu được nữa
		if *l > 0 {
			used = max((*l-*left) / *l * 100, 0)
		}
		r.Windows = []window{{Label: "key", Used: used}}
	}
	var c struct {
		Data *struct {
			Credits float64 `json:"total_credits"`
			Usage   float64 `json:"total_usage"`
		} `json:"data"`
	}
	err := getBearer(openRouterAPI+"/credits", key, &c)
	var he httpError
	if errors.As(err, &he) && (he.code == 401 || he.code == 403) { // loại key này không được xem số dư
		return r, nil
	}
	if err != nil {
		return quotaResult{}, err
	}
	if c.Data == nil {
		return quotaResult{}, errors.New("OpenRouter trả dữ liệu lạ")
	}
	r.Note = "Còn " + money("USD", c.Data.Credits-c.Data.Usage) + " · h" + strings.TrimPrefix(r.Note, "H")
	return r, nil
}

func deepSeekBalance(key string) (quotaResult, error) {
	var b struct {
		Available *bool `json:"is_available"`
		Infos     []struct {
			Currency string `json:"currency"`
			Total    string `json:"total_balance"`
		} `json:"balance_infos"`
	}
	if err := getBearer(deepSeekAPI+"/user/balance", key, &b); err != nil {
		return quotaResult{}, err
	}
	odd := errors.New("DeepSeek trả dữ liệu lạ")
	if b.Available == nil {
		return quotaResult{}, odd
	}
	if !*b.Available {
		return quotaResult{Note: "Hết tiền"}, nil
	}
	var parts []string
	for _, i := range b.Infos {
		v, err := strconv.ParseFloat(i.Total, 64)
		if err != nil {
			return quotaResult{}, odd
		}
		parts = append(parts, money(i.Currency, v))
	}
	if parts == nil {
		return quotaResult{}, odd
	}
	return quotaResult{Note: "Còn " + strings.Join(parts, " · ")}, nil
}
