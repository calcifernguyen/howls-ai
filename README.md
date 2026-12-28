<p align="center"><img src="docs/logo.png" width="120" alt="Logo của howl"></p>

# howls-ai — `howl`

`howl` là một lệnh duy nhất để chạy nhiều account song song cho các CLI coding agent, xem quota và sửa config của chúng.

`howl` thay cho ba lệnh cũ `hcc` (howls-claude), `hcx` (howls-codex) và `hag` (howls-agy). Thuật ngữ được định nghĩa trong [GLOSSARY.md](GLOSSARY.md), các quyết định thiết kế nằm trong [docs/adr](docs/adr).

## Provider hỗ trợ

| Provider | CLI | Main | Account khác | Cách tách credential |
|---|---|---|---|---|
| `claude` | claude | `~/.claude` (không set `CLAUDE_CONFIG_DIR`) | `~/.claude-<name>` | `CLAUDE_CONFIG_DIR` + keychain hash theo thư mục |
| `gpt` (= `codex`) | codex | `~/.codex` | `~/.codex-<name>` | `CODEX_HOME` (`auth.json`) |
| `agy` | agy | HOME thật | `~/.agy-<name>` (HOME giả) | HOME giả không có keychain nên dùng token file |
| `muse` | muse | `~/.config/muse` | chưa hỗ trợ | — |

Mỗi account khác symlink các shared item từ main (skill, plugin, lịch sử, config). Nếu ở vị trí đó đã có file hoặc thư mục thật, `howl` đổi tên nó thành `.howl-bak-<unix>` chứ không xoá.

## Cài đặt

Cần Go để build.

```sh
go build -o ~/.local/bin/howl .
```

### Linux và Windows

`howl` chạy được trên Linux và Windows. Có thể build ngay trên máy đó hoặc cross-compile từ máy Mac:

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
howl gpt add-api era               # API account cho codex: nhập key (ẩn) và base URL, lưu profile howl-api (0600)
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

### API account cho codex

`howl gpt add-api <name>` hỏi key và base URL, rồi lưu cả hai vào `~/.codex-<name>/howl-api.config.toml` với mode `0600`. Khi chạy `howl gpt <name>`, `howl` thêm `--profile howl-api` để codex dùng API đó. File `config.toml` vẫn dùng chung với `main` và không bị sửa.

- Bên cung cấp phải có API kiểu OpenAI Responses (`/v1/responses`), vì codex không còn nhận chat completions.
- Model lấy theo `config.toml` chung. Muốn đặt model riêng thì thêm dòng `model = "..."` vào đầu file profile; chạy lại `add-api` không làm mất dòng này.
- `howl gpt env <name>` chỉ đặt `CODEX_HOME`, nên chạy thẳng `codex` sau đó phải tự thêm `--profile howl-api`.
- Một số lệnh của codex như `login` và `app-server` không nhận `--profile` và sẽ báo lỗi.

### Tự refresh token

Khi lấy quota, `howl` tự refresh token đã hết hạn. Việc này chạy cả ở CLI lẫn khi Howl Island đọc quota (5 phút một lần), chỉ khi token thực sự hết hạn, và có khoá file theo account ở `~/.config/howl/locks/`.

- `claude`: refresh qua OAuth của Claude Code rồi ghi credential mới lại vào keychain. Refresh token xoay vòng, nên nếu không ghi lại thì claude sẽ bị logout.
- `gpt`: refresh qua OAuth của codex rồi ghi lại `auth.json`, giữ nguyên mode và các field khác.
- `agy`: OAuth client được lấy tự động từ binary agy. `howl` thử lần lượt các cặp client và lưu cặp đúng vào `agyOAuth` trong `~/.config/howl/config.json`. Biến môi trường `HOWL_AGY_OAUTH_CLIENT_ID` và `HOWL_AGY_OAUTH_CLIENT_SECRET` được ưu tiên nếu có. Token mới không cần ghi lại vì refresh token của Google không đổi.
  Với account `main`, `howl` ưu tiên token trong mục keychain `antigravity-unified` mà agy mới dùng, sau đó mới tới token file và mục `antigravity` của agy cũ. Từ agy 1.1.11, `howl` lấy quota bằng lệnh `agy -p "/usage"`, vì Google từ chối cho `howl` tự đọc quota của một số tài khoản. Lệnh này không gọi model nên không tốn quota. Phần token và OAuth client chỉ còn dùng cho agy cũ hơn.

## Giao diện

Repo này chỉ có lệnh `howl`. Trên macOS, tab Tài khoản của app [Howl Island](https://github.com/calcifernguyen/howl-island) hiện quota, quản lý account và sửa config bằng cách gọi `howl`. App menu bar Howl's AI trước đây đã được gỡ bỏ, lý do nằm trong [ADR 0004](docs/adr/0004-giao-dien-o-howl-island.md).

## Test

```sh
go vet ./... && go test ./...
```
