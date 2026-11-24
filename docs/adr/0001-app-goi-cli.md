# App menu bar chỉ gọi CLI `howl`

Toàn bộ logic (đọc credential, gọi API quota, ghi config) nằm trong binary Go `howl`; app SwiftUI chỉ chạy `howl ... --json` và render. Chọn vậy để không viết lại logic hai lần bằng hai ngôn ngữ và không cần daemon hay server local; đổi lại mỗi lần refresh là vài tiến trình con, chấp nhận được với chu kỳ 5 phút.
