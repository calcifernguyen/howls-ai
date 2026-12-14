# howls-ai — `howl`

Một lệnh chạy nhiều account song song cho các CLI coding agent, xem quota và sửa config; kèm app menu bar Howl's AI.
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
app/build.sh                       # ~/Applications/Howl's AI.app (ký ad-hoc), cần Swift (Command Line Tools đủ)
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
howl claude alias add claude-w work   # alias tuỳ ý -> ~/.config/howl/aliases.zsh (tự thêm dòng source vào ~/.zshrc); alias rm <alias>
howl gpt rm work                   # xoá account: thư mục vào ~/.Trash, dọn default/alias/claude-mem, xoá keychain (claude)
howl gpt config fields             # JSON key phổ biến (toggle/input trong app); config put <key> [value], không value = về mặc định
howl claude mem work               # ghim account claude-mem dùng để tóm tắt; `mem` = xem, `mem auto` = account launch sau cùng
```

Text `howl agy quota` (% còn lại theo group) và `howl gpt quota` (% đã dùng) giữ format của `hag` / `hcx` vì `pm-orca/scripts/pane.sh` parse nó.

Token hết hạn được tự refresh khi lấy quota (CLI và HowlDash mỗi 5 phút), chỉ khi đã hết hạn, có khoá file theo account (`~/.config/howl/locks/`):

- `claude`: refresh qua OAuth của Claude Code, ghi credential mới lại keychain (refresh token xoay vòng, không ghi lại thì claude bị logout).
- `gpt`: refresh qua OAuth của codex, ghi lại `auth.json` (giữ mode, field khác).
- `agy`: OAuth client lấy tự động từ binary agy (thử các cặp, cặp đúng lưu vào `agyOAuth` trong `~/.config/howl/config.json`); env `HOWL_AGY_OAUTH_CLIENT_ID/SECRET` được ưu tiên. Token mới không ghi lại (refresh token Google không đổi).

## Howl's AI

Cửa sổ dashboard mở khi chạy app (đóng rồi bấm icon Dock để mở lại). Menu bar: % cao nhất trong các window của default account; popover liệt kê mọi provider/account, refresh 5 phút, lỗi thì giữ số cũ ("cũ từ HH:mm").
Màn quota: đặt account mặc định, thêm account / API account. Settings: mỗi setting là toggle / ô điền kèm nút i giải thích; raw config trong "Nâng cao"; overlay claude. Mỗi account có nút `+ alias`. App chỉ gọi `howl` (tìm ở `~/.local/bin`, `/opt/homebrew/bin`, `/usr/local/bin`).
Kiểm tra không cần UI: `~/Applications/"Howl's AI.app"/Contents/MacOS/HowlDash --check`.

## Test

```sh
go vet ./... && go test ./...
```
