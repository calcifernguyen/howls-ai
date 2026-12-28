# howl

Một lệnh để chạy nhiều tài khoản của các CLI coding agent song song, xem quota và chỉnh config của chúng.

## Ngôn ngữ

**Provider**:
Một CLI coding agent mà howl quản lý: `claude`, `gpt`, `agy`, `muse`.
_Avoid_: tool, candidate, vendor

**Account**:
Một danh tính đăng nhập của một provider, có thư mục dữ liệu riêng. Tên do người dùng đặt.
_Avoid_: profile, user

**Main**:
Account dùng thư mục gốc của provider (vd `~/.claude`); luôn tồn tại.
_Avoid_: primary, root

**Default account**:
Account được chạy khi lệnh không nêu tên account. Chưa đặt thì là main.

**Shared item**:
File hoặc thư mục của main mà mọi account khác dùng chung qua symlink (skill, plugin, lịch sử).

**API account**:
Account claude hoặc gpt xác thực bằng API key hoặc token bên thứ ba thay vì đăng nhập subscription.
_Avoid_: key account

**Overlay**:
Setting riêng của một account claude, chồng lên setting dùng chung.

**Flags**:
Cờ dòng lệnh mặc định của một provider, chỉ được gắn vào alias gợi ý.

**Quota window**:
Một khoảng giới hạn sử dụng (5h, 7d, weekly...) với phần trăm đã dùng và thời điểm reset.
_Avoid_: limit, bucket

**Provider config**:
File cấu hình gốc của provider (settings.json, config.toml) mà howl cho phép sửa.

**Dashboard**:
Tab Tài khoản của app Howl Island, nơi hiển thị quota và chỉnh config. Mọi thao tác đi qua lệnh `howl`.
