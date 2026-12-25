<p align="center"><img src="docs/logo.png" width="120" alt="Howl's AI logo"></p>

# howls-ai — `howl`

`howl` là một lệnh duy nhất để chạy nhiều account song song cho các CLI coding agent, xem quota và sửa config của chúng. Repo kèm app menu bar Howl's AI cho macOS.

`howl` thay cho ba lệnh cũ `hcc` (howls-claude), `hcx` (howls-codex) và `hag` (howls-agy). Thuật ngữ được định nghĩa trong [GLOSSARY.md](GLOSSARY.md), các quyết định thiết kế nằm trong [docs/adr](docs/adr).

<p align="center">
  <img src="docs/screenshots/dashboard.png" width="420" alt="Dashboard Howl's AI: quota theo provider và account">
  <img src="docs/screenshots/popover.png" width="300" alt="Popover trên menu bar">
</p>

## Provider hỗ trợ

| Provider | CLI | Main | Account khác | Cách tách credential |
|---|---|---|---|---|
| `claude` | claude | `~/.claude` (không set `CLAUDE_CONFIG_DIR`) | `~/.claude-<name>` | `CLAUDE_CONFIG_DIR` + keychain hash theo thư mục |
| `gpt` (= `codex`) | codex | `~/.codex` | `~/.codex-<name>` | `CODEX_HOME` (`auth.json`) |
| `agy` | agy | HOME thật | `~/.agy-<name>` (HOME giả) | HOME giả không có keychain nên dùng token file |
| `muse` | muse | `~/.config/muse` | chưa hỗ trợ | — |

Mỗi account khác symlink các shared item từ main (skill, plugin, lịch sử, config). Nếu ở vị trí đó đã có file hoặc thư mục thật, `howl` đổi tên nó thành `.howl-bak-<unix>` chứ không xoá.

## Cài đặt

Cần Go để build CLI. App cần macOS 14 trở lên và Swift (Command Line Tools là đủ).

```sh
go build -o ~/.local/bin/howl .
app/build.sh                       # cài ~/Applications/Howl's AI.app, ký ad-hoc
```

### Linux và Windows

CLI chạy được trên Linux và Windows; app Howl's AI vẫn chỉ có bản macOS. Có thể build ngay trên máy đó hoặc cross-compile từ máy Mac:

```sh
GOOS=linux GOARCH=amd64 go build -o howl .
GOOS=windows GOARCH=amd64 go build -o howl.exe .
```

Một số điểm khác so với macOS:

- Credential của claude nằm ở `<thư mục account>/.credentials.json` thay cho keychain; token refresh xong được ghi lại vào file này.
- Trên Windows, `env` và `alias` in cú pháp PowerShell. Dùng `howl claude env work | Invoke-Expression` để chuyển shell hiện tại sang account, còn `alias add` ghi function vào `~/.config/howl/aliases.ps1` và thêm dòng nạp file đó vào `$PROFILE` của Windows PowerShell và pwsh (nếu có).
- Trên Linux, `alias add` thêm dòng nạp alias vào `~/.bashrc` khi `$SHELL` là bash, còn lại vào `~/.zshrc`.
- Trên Windows, `agy` chỉ có account `main`: agy lưu token trong Credential Manager, không đi theo HOME nên không tách account được. `howl agy quota` đọc token đó, nhưng chỉ đọc được trong phiên đăng nhập trực tiếp, không đọc được qua SSH.
- Windows không có quyền file kiểu Unix nên các file nhạy cảm không được giới hạn `0600` như trên macOS và Linux.

## Cách dùng

```sh
howl claude add work               # tạo hoặc đồng bộ account
howl claude work -c                # chạy claude bằng account work, các args còn lại chuyển thẳng cho claude
howl gpt -c                        # args bắt đầu bằng - thì chạy default account
howl agy default backup1           # đặt default account (lưu ở ~/.config/howl/config.json); bỏ tên để xem
howl claude list                   # * đánh dấu account đang active
howl providers                     # liệt kê tên các provider
eval "$(howl claude env work)"     # chuyển shell hiện tại sang account work
eval "$(howl claude alias)"        # tạo alias claude, claude-<name> kèm flags
howl gpt flags "--full-auto"       # đặt flags gắn vào alias (chặn ký tự shell)
howl claude add-api or             # API account: nhập key (ẩn) và base URL, lưu overlay hcc-settings.json (0600)
howl claude add-api or --openrouter   # chỉ hỏi key; base URL và model tự điền theo tài liệu OpenRouter
howl claude add-api ds --deepseek  # như trên với DeepSeek
howl quota                         # quota mọi provider; howl <provider> quota [name] cho một provider
howl agy status                    # JSON cho dashboard
howl claude config get             # JSON {path, sha256, format, content} của settings.json
howl claude config set --sha <sha> < settings.json   # validate, backup, ghi qua symlink, giữ mode
howl gpt config fields             # JSON các key phổ biến (app hiện thành toggle hoặc ô điền)
howl gpt config put <key> [value]  # đặt một key; bỏ value thì key về mặc định
howl claude overlay get|set <name> # overlay của account claude, secret hiện thành ********
howl claude alias add claude-w work   # alias tuỳ ý, ghi vào ~/.config/howl/aliases.zsh (tự thêm dòng source vào ~/.zshrc)
howl claude alias rm claude-w      # xoá alias đã tạo
howl gpt rm work                   # xoá account: thư mục vào ~/.Trash, dọn default/alias/claude-mem, xoá keychain (claude)
howl claude mem work               # ghim account claude-mem dùng để tóm tắt; mem để xem, mem auto để dùng account launch sau cùng
```

`howl quota` in quota theo từng window kèm giờ reset:

<p align="center"><img src="docs/screenshots/cli-quota.png" width="560" alt="Output của howl quota"></p>

Output text của `howl agy quota` (phần trăm còn lại theo group) và `howl gpt quota` (phần trăm đã dùng) giữ nguyên format của `hag` và `hcx`, vì `pm-orca/scripts/pane.sh` parse output này.

### OpenRouter và DeepSeek

`add-api` kèm `--openrouter` hoặc `--deepseek` tạo một API account chỉ từ tên và key. `howl` nhận ra hai bên này qua base URL trong overlay, nên `howl claude quota` và `howl claude status` hiện được số tiền còn lại.

- OpenRouter hiện số dư, số đã tiêu hôm nay và tháng này theo giờ UTC. Key không được xem số dư thì chỉ hiện số đã tiêu. Key có hạn mức thì có thêm window `key`.
- DeepSeek hiện số dư theo từng loại tiền. Mẫu đặt mọi cỡ model là `deepseek-flash`, vì nếu để trống thì Opus thành `deepseek-v4-pro`, giá cao hơn khoảng 3 đến 4 lần.
- Chạy lại `add-api` với cùng một bên thì `howl` thay key và giữ model bạn đã đổi trong overlay. Nếu lệnh có `--openrouter` hoặc `--deepseek`, `howl` điền thêm các biến còn thiếu của mẫu. Đổi sang bên khác thì các biến của mẫu cũ bị xóa.
- `add-api` từ chối tên của tài khoản đang đăng nhập bằng gói thuê bao.
- Key chỉ được gửi tới `openrouter.ai` hoặc `api.deepseek.com` qua HTTPS, khi base URL trùng khớp hoàn toàn tên máy chủ đó.

### Tự refresh token

Khi lấy quota, `howl` tự refresh token đã hết hạn. Việc này chạy cả ở CLI lẫn trong Howl's AI (5 phút một lần), chỉ khi token thực sự hết hạn, và có khoá file theo account ở `~/.config/howl/locks/`.

- `claude`: refresh qua OAuth của Claude Code rồi ghi credential mới lại vào keychain. Refresh token xoay vòng, nên nếu không ghi lại thì claude sẽ bị logout.
- `gpt`: refresh qua OAuth của codex rồi ghi lại `auth.json`, giữ nguyên mode và các field khác.
- `agy`: OAuth client được lấy tự động từ binary agy. `howl` thử lần lượt các cặp client và lưu cặp đúng vào `agyOAuth` trong `~/.config/howl/config.json`. Biến môi trường `HOWL_AGY_OAUTH_CLIENT_ID` và `HOWL_AGY_OAUTH_CLIENT_SECRET` được ưu tiên nếu có. Token mới không cần ghi lại vì refresh token của Google không đổi.

## Howl's AI

Howl's AI là app macOS gồm một cửa sổ dashboard và một icon trên menu bar. App không tự đọc credential mà chỉ gọi `howl`, tìm ở `~/.local/bin`, `/opt/homebrew/bin` và `/usr/local/bin`.

- **Dashboard** mở ra khi chạy app. Sau khi đóng, bấm icon trên Dock để mở lại.
- **Menu bar** hiện phần trăm cao nhất trong các window của default account. Popover liệt kê mọi provider và account, refresh 5 phút một lần. Khi refresh lỗi, app giữ số cũ và ghi rõ "số cũ từ HH:mm".
- **Màn quota** cho phép đặt default account, thêm account hoặc API account. Mỗi account có nút `+ alias` để tạo alias.
- **Settings** hiện mỗi setting thành một toggle hoặc ô điền, kèm nút i giải thích. Raw config nằm trong mục "Nâng cao"; account claude có thêm phần overlay.

<p align="center"><img src="docs/screenshots/settings.png" width="720" alt="Màn Settings của provider claude"></p>

Để kiểm tra app mà không cần mở UI, chạy:

```sh
~/Applications/"Howl's AI.app"/Contents/MacOS/HowlDash --check
```

## Test

```sh
go vet ./... && go test ./...
```
