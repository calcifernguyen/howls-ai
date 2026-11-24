# Một file config cho howl, kể cả OAuth client agy

Default account, flags và OAuth client agy nằm trong `~/.config/howl/config.json` (0600) thay vì file `.h*-default` rải rác và env shell, vì app menu bar không nhận env của zsh. Env `HOWL_AGY_OAUTH_CLIENT_ID/SECRET` vẫn được ưu tiên nếu có.
