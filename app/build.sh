#!/bin/sh
# Build "Howl's AI.app" (cửa sổ dashboard + menu bar), ký ad-hoc, cài vào ~/Applications.
set -eu
cd "$(dirname "$0")"
swift build -c release
app="$HOME/Applications/Howl's AI.app"
rm -rf "$app" "$HOME/Applications/HowlDash.app" # HowlDash.app: tên cũ
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
cp .build/release/HowlDash "$app/Contents/MacOS/HowlDash"
# Icon: vẽ PNG bằng icon.swift, ra iconset, đóng .icns
tmp=$(mktemp -d); set=$tmp/AppIcon.iconset; mkdir "$set"
swift icon.swift ../docs/logo.png "$tmp/icon.png"
for s in 16 32 128 256 512; do
  sips -z $s $s "$tmp/icon.png" --out "$set/icon_${s}x${s}.png" >/dev/null
  sips -z $((s*2)) $((s*2)) "$tmp/icon.png" --out "$set/icon_${s}x${s}@2x.png" >/dev/null
done
iconutil -c icns "$set" -o "$app/Contents/Resources/AppIcon.icns"
rm -rf "$tmp"
cat > "$app/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>CFBundleName</key><string>Howl's AI</string>
  <key>CFBundleDisplayName</key><string>Howl's AI</string>
  <key>CFBundleIdentifier</key><string>local.howl.dash</string>
  <key>CFBundleIconFile</key><string>AppIcon</string>
  <key>CFBundleExecutable</key><string>HowlDash</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>0.1.0</string>
  <key>LSMinimumSystemVersion</key><string>14.0</string>
</dict></plist>
PLIST
codesign --force -s - "$app"
echo "OK: $app"
