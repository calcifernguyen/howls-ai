# howls-ai — `howl`

Một lệnh chạy nhiều account song song cho các CLI coding agent, xem quota và sửa config; kèm app menu bar HowlDash.
Thay cho `hcc` (howls-claude), `hcx` (howls-codex), `hag` (howls-agy). Thuật ngữ: [GLOSSARY.md](GLOSSARY.md), quyết định: [docs/adr](docs/adr).

| Provider | CLI | main | account khác | tách credential bằng |
|---|---|---|---|---|
| `claude` | claude | `~/.claude` (không set `CLAUDE_CONFIG_DIR`) | `~/.claude-<name>` | `CLAUDE_CONFIG_DIR` + keychain hash theo thư mục |
| `gpt` (= `codex`) | codex | `~/.codex` | `~/.codex-<name>` | `CODEX_HOME` (`auth.json`) |
| `agy` | agy | HOME thật | `~/.agy-<name>` (HOME giả) | HOME giả không có keychain => token file |
| `muse` | muse | `~/.config/muse` | chưa hỗ trợ | — |

Account khác symlink shared item từ main (skill, plugin, lịch sử, config). Item thật bị thay được đổi tên `.howl-bak-<unix>`, không xoá.

## Cài

```sh
go build -o ~/.local/bin/howl .
app/build.sh                       # ~/Applications/HowlDash.app (ký ad-hoc), cần Swift (Command Line Tools đủ)
```

## Dùng

```sh
howl claude add work               # tạo/đồng bộ account
howl claude work -c                # chạy claude bằng account work, args còn lại chuyển thẳng
howl gpt -c                        # args bắt đầu bằng - => default account
howl agy default backup1           # đặt default account (lưu ~/.config/howl/config.json)
howl claude list                   # * = account đang active
eval "$(howl claude env work)"     # chuyển shell hiện tại sang account
eval "$(howl claude alias)"        # alias claude, claude-<name> kèm flags
howl gpt flags "--full-auto"       # flags gắn vào alias (chặn ký tự shell)
howl claude add-api or             # API account: nhập key (ẩn) + base URL -> overlay hcc-settings.json (0600)
howl quota                         # quota mọi provider; howl <provider> quota [name]
howl agy status                    # JSON cho dashboard
howl claude config get             # JSON {path, sha256, format, content} của settings.json
howl claude config set --sha <sha> < settings.json   # validate, backup, ghi qua symlink, giữ mode
howl claude overlay get|set <name> # overlay account claude, secret hiện ********
```

Text `howl agy quota` (% còn lại theo group) và `howl gpt quota` (% đã dùng) giữ format của `hag` / `hcx` vì `pm-orca/scripts/pane.sh` parse nó.

Quota agy khi token hết hạn cần OAuth client installed-app của agy, đặt trong `~/.config/howl/config.json`:

```json
{ "agyOAuth": { "clientId": "...apps.googleusercontent.com", "clientSecret": "GOCSPX-..." } }
```

(tìm trong binary agy: `grep -aoE 'GOCSPX-[A-Za-z0-9_-]{28}|[0-9]+-[a-z0-9]{32}\.apps\.googleusercontent\.com' "$(command -v agy)"`), hoặc env `HOWL_AGY_OAUTH_CLIENT_ID/SECRET`.

## HowlDash

Cửa sổ dashboard mở khi chạy app (đóng rồi bấm icon Dock để mở lại). Menu bar: % cao nhất trong các window của default account; popover liệt kê mọi provider/account, refresh 5 phút, lỗi thì giữ số cũ ("cũ từ HH:mm").
Màn quota: đặt account mặc định, thêm account / API account. Settings: flags, provider config, overlay claude. App chỉ gọi `howl` (tìm ở `~/.local/bin`, `/opt/homebrew/bin`, `/usr/local/bin`).
Kiểm tra không cần UI: `~/Applications/HowlDash.app/Contents/MacOS/HowlDash --check`.

## Test

```sh
go vet ./... && go test ./...
```
