package main

import (
	"context"
	_ "embed"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.laravel.com/process"
)

// The Koati app icon, so the Mac shows Koati, not a blank program, in Login
// Items and its notices: the woven K on linen from 128 px up, the plain K
// (drawn for small sizes) below. Drawn by icon/render.mjs from koati's tiles.
//
//go:embed icon/AppIcon.icns
var appIcon []byte

// Koati.app's own program (launcher/main.swift, built by launcher/build.sh):
// it registers the login item through SMAppService and, at login, hands over
// to this helper. It's the same from version to version on purpose; see
// launcher/main.swift.
//
//go:embed launcher/Koati
var launcher []byte

// BundleName is what the Mac shows beside the icon.
const BundleName = "Koati"

func bundlePath() string { return filepath.Join(Home(), BundleName+".app") }

// launcherPath is Koati.app's program.
func launcherPath() string { return filepath.Join(bundlePath(), "Contents", "MacOS", BundleName) }

// helperPath is where the helper itself lives on a Mac, beside the bundle.
func helperPath() string { return filepath.Join(Home(), "koati-helper") }

// The bundle's Info.plist carries no version, so the bundle and its seal are
// the same bytes at every install.
var infoPlist = fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleIdentifier</key><string>%s</string>
	<key>CFBundleName</key><string>%s</string>
	<key>CFBundleDisplayName</key><string>%s</string>
	<key>CFBundleExecutable</key><string>%s</string>
	<key>CFBundleIconFile</key><string>AppIcon</string>
	<key>CFBundlePackageType</key><string>APPL</string>
	<key>CFBundleShortVersionString</key><string>1</string>
	<key>CFBundleVersion</key><string>1</string>
	<key>LSUIElement</key><true/>
	<key>LSBackgroundOnly</key><true/>
</dict>
</plist>
`, Label, BundleName, BundleName, BundleName)

// macBundle puts the helper at ~/.koati/koati-helper and builds Koati.app
// around the launcher, with Koati's icon and the login item's job. It returns
// the helper's path, for a plain launchd file if the Mac won't take the app.
func macBundle(ctx context.Context, program string) (string, error) {
	if program != helperPath() {
		if err := copyProgram(program, helperPath()); err != nil {
			return "", err
		}
	}

	root := bundlePath()
	contents := filepath.Join(root, "Contents")
	agents := filepath.Join(contents, "Library", "LaunchAgents")
	for _, dir := range []string{filepath.Join(contents, "MacOS"), filepath.Join(contents, "Resources"), agents} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
	}
	files := []struct {
		path string
		body []byte
		mode os.FileMode
	}{
		{filepath.Join(contents, "Info.plist"), []byte(infoPlist), 0o644},
		{filepath.Join(contents, "Resources", "AppIcon.icns"), appIcon, 0o644},
		{filepath.Join(agents, Label+".plist"), []byte(agentPlist("BundleProgram", "Contents/MacOS/"+BundleName)), 0o644},
		{launcherPath(), launcher, 0o755},
	}
	for _, f := range files {
		if err := writeFile(f.path, f.body, f.mode); err != nil {
			return "", err
		}
	}
	// Seal it the way Go seals its programs (ad hoc), as app.koati.helper:
	// SMAppService refuses (Operation not permitted) a caller that isn't the
	// app. Then tell the Mac it's there, so it picks up the name and icon.
	_, _ = process.Quietly().Run(ctx, "codesign", "--force", "--sign", "-", "--identifier", Label, root)
	_, _ = process.Quietly().Run(ctx, lsregister, "-f", root)
	return helperPath(), nil
}

// loginItemReady turns on registering Koati.app through SMAppService, which
// shows Koati's icon in Login Items. Off until the app is signed with
// Testament Made's Developer ID: signed ad hoc, the Mac accepts the item but
// then refuses to start it (Launch Constraint Violation), and the refusal
// sticks to the item across reinstalls (tested 2026-12-05).
const loginItemReady = false

const lsregister = "/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister"

// registerMac registers the job inside Koati.app as a login item and says
// what the Mac made of it: enabled, or requires-approval when the person has
// switched Koati off in Login Items. A plain launchd file from an older
// install goes first, so there's one job, not two. Registering again restarts
// the job, so it runs the helper just copied in.
func registerMac(ctx context.Context) (string, error) {
	_, _ = process.Quietly().Run(ctx, "launchctl", "bootout", domain()+"/"+Label)
	_ = os.Remove(plistPath())
	_, _ = process.Quietly().Run(ctx, launcherPath(), "unregister")

	// Once more after a pause if refused: right after a new seal, the Mac
	// sometimes refuses the first try and takes the second.
	var result *process.Result
	var err error
	for try := 0; try < 2; try++ {
		if try > 0 {
			time.Sleep(2 * time.Second)
		}
		if result, err = process.Timeout(30*time.Second).Run(ctx, launcherPath(), "register"); err != nil {
			return "", err
		}
		if result.Successful() {
			break
		}
	}
	state, _, _ := strings.Cut(strings.TrimSpace(result.Output), "\n")
	if !result.Successful() && state != "requires-approval" {
		return "", fmt.Errorf("%s", strings.TrimSpace(result.ErrorOutput))
	}
	return state, nil
}

// unregisterMac takes the login item and Koati.app away.
func unregisterMac(ctx context.Context) error {
	if _, err := os.Stat(launcherPath()); err == nil {
		_, _ = process.Quietly().Run(ctx, launcherPath(), "unregister")
		_, _ = process.Quietly().Run(ctx, lsregister, "-u", bundlePath())
	}
	if err := os.RemoveAll(bundlePath()); err != nil {
		return err
	}
	return os.RemoveAll(helperPath())
}

// writeFile writes through a new file, so a running program is never
// written over.
func writeFile(to string, body []byte, mode os.FileMode) error {
	tmp := to + ".new"
	if err := os.WriteFile(tmp, body, mode); err != nil {
		return err
	}
	return os.Rename(tmp, to)
}

// copyProgram writes the helper to its place through a new file, so a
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
