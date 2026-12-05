package main

import (
	"context"
	_ "embed"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"go.laravel.com/process"
)

// The Koati app icon, so the Mac shows Koati, not a blank program, in Login
// Items and its notices: the woven K on linen from 128 px up, the plain K
// (drawn for small sizes) below. Drawn by icon/render.mjs from koati's tiles.
//
//go:embed icon/AppIcon.icns
var appIcon []byte

// BundleName is what the Mac shows beside the icon.
const BundleName = "Koati"

func bundlePath() string { return filepath.Join(Home(), BundleName+".app") }

// macBundle wraps the helper in a small app bundle with Koati's icon and
// returns the program inside it, which launchd then runs. The Mac shows an
// item's name and icon from the bundle around its program.
func macBundle(ctx context.Context, program string) (string, error) {
	root := bundlePath()
	contents := filepath.Join(root, "Contents")
	inside := filepath.Join(contents, "MacOS", BundleName)
	for _, dir := range []string{filepath.Dir(inside), filepath.Join(contents, "Resources")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
	}
	info := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleIdentifier</key><string>%s</string>
	<key>CFBundleName</key><string>%s</string>
	<key>CFBundleDisplayName</key><string>%s</string>
	<key>CFBundleExecutable</key><string>%s</string>
	<key>CFBundleIconFile</key><string>AppIcon</string>
	<key>CFBundlePackageType</key><string>APPL</string>
	<key>CFBundleShortVersionString</key><string>%s</string>
	<key>CFBundleVersion</key><string>%s</string>
	<key>LSUIElement</key><true/>
	<key>LSBackgroundOnly</key><true/>
</dict>
</plist>
`, Label, BundleName, BundleName, BundleName, xmlEscape(Version), xmlEscape(Version))
	if err := os.WriteFile(filepath.Join(contents, "Info.plist"), []byte(info), 0o644); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(contents, "Resources", "AppIcon.icns"), appIcon, 0o644); err != nil {
		return "", err
	}
	if program != inside {
		if err := copyProgram(program, inside); err != nil {
			return "", err
		}
	}
	// Seal the bundle the way Go seals its programs (ad hoc), and tell the Mac
	// it's there so it picks up the name and icon. Neither is needed to run.
	_, _ = process.Quietly().Run(ctx, "codesign", "--force", "--sign", "-", root)
	_, _ = process.Quietly().Run(ctx, "/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister", "-f", root)
	return inside, nil
}

// copyProgram writes the helper into the bundle through a new file, so a
// running copy is never written over.
func copyProgram(from, to string) error {
	src, err := os.Open(from)
	if err != nil {
		return err
	}
	defer src.Close()
	tmp := to + ".new"
	dst, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(dst, src); err != nil {
		dst.Close()
		return err
	}
	if err := dst.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, to)
}
