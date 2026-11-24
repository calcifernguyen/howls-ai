# Bỏ hẳn hcc, hcx, hag

`howl` thay thế ba lệnh cũ, không giữ symlink tương thích; caller (howls-skills `pane.sh`, `~/.zshrc`) được sửa sang `howl <provider>`. Text output của `list` và `quota` cho agy/gpt giữ nguyên format vì `pane.sh` parse nó. Thư mục account (`~/.claude-*`, `~/.codex-*`, `~/.agy-*`) giữ nguyên nên không phải login lại.
