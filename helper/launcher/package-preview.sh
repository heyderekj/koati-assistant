#!/bin/sh
# Package a localhost test app or a versioned Koati Timer preview for release.
set -eu
if [ "$#" -lt 2 ] || [ "$#" -gt 3 ]; then
    echo "Usage: $0 OUTPUT_DIRECTORY KOATI_URL [VERSION]" >&2
    exit 2
fi

mkdir -p "$1"
output=$(cd "$1" && pwd)
cd "$(dirname "$0")"
name="Koati Timer Preview"
identifier=app.koati.helper.timer-preview
version=1.0.0
archive="$name"
if [ "$#" -eq 3 ]; then
    if ! printf '%s\n' "$3" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$'; then
        echo "Use a version such as 0.1.0." >&2
        exit 2
    fi
    name="Koati Timer"
    identifier=app.koati.timer
    version=$3
    archive="Koati-Timer-$version-preview"
fi

app="$output/$name.app"
if [ -e "$app" ]; then
    echo "Choose an output directory without $name.app." >&2
    exit 1
fi

mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
cp Koati "$app/Contents/MacOS/Koati"
cp ../icon/AppIcon.icns "$app/Contents/Resources/AppIcon.icns"
cat > "$app/Contents/Info.plist" <<'PLIST'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>CFBundleExecutable</key><string>Koati</string>
    <key>CFBundleIconFile</key><string>AppIcon</string>
    <key>CFBundlePackageType</key><string>APPL</string>
    <key>CFBundleVersion</key><string>1</string>
    <key>LSMinimumSystemVersion</key><string>13.0</string>
    <key>LSUIElement</key><true/>
</dict>
</plist>
PLIST
plutil -insert CFBundleName -string "$name" "$app/Contents/Info.plist"
plutil -insert CFBundleIdentifier -string "$identifier" "$app/Contents/Info.plist"
plutil -insert CFBundleShortVersionString -string "$version" "$app/Contents/Info.plist"
plutil -insert KoatiTimerURL -string "$2" "$app/Contents/Info.plist"
codesign --force --sign - "$app"
codesign --verify --strict "$app"
ditto -c -k --keepParent "$app" "$output/$archive.zip"
printf '%s\n' "$output/$archive.zip"

if [ "$#" -eq 3 ]; then
    staging=$(mktemp -d)
    trap 'rm -rf "$staging"' EXIT
    ditto "$app" "$staging/$name.app"
    ln -s /Applications "$staging/Applications"
    hdiutil create -volname "$name" -srcfolder "$staging" -format UDZO "$output/$archive.dmg"
    (
        cd "$output"
        shasum -a 256 "$archive.dmg" "$archive.zip" > SHA256SUMS
    )
    printf '%s\n' "$output/$archive.dmg" "$output/SHA256SUMS"
fi
