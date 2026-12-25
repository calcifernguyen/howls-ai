# Giao diện nằm ở Howl Island

App menu bar Howl's AI bị gỡ bỏ ngày 25/12/2026, thư mục `app/` cũng bị xoá khỏi repo. Tab Tài khoản của Howl Island thay thế app này, vì chủ dự án muốn quản lý mọi thứ trong một app với một giao diện thống nhất. ADR 0001 vẫn giữ nguyên hiệu lực: `howl` giữ toàn bộ logic, còn Howl Island chỉ chạy `howl` rồi hiển thị kết quả. Vì hai repo tách nhau, JSON của `howl <provider> status` là giao ước chung, nên khi thêm trường mới thì không được đổi hoặc bỏ trường cũ.
