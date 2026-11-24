#!/bin/sh
# Build HowlDash.app (menu bar, LSUIElement), ký ad-hoc, cài vào ~/Applications.
set -eu
cd "$(dirname "$0")"
swift build -c release
app="$HOME/Applications/HowlDash.app"
rm -rf "$app"
mkdir -p "$app/Contents/MacOS"
cp .build/release/HowlDash "$app/Contents/MacOS/HowlDash"
cat > "$app/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>CFBundleName</key><string>HowlDash</string>
  <key>CFBundleIdentifier</key><string>local.howl.dash</string>
  <key>CFBundleExecutable</key><string>HowlDash</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>0.1.0</string>
  <key>LSMinimumSystemVersion</key><string>14.0</string>
  <key>LSUIElement</key><true/>
</dict></plist>
PLIST
codesign --force -s - "$app"
echo "OK: $app"
