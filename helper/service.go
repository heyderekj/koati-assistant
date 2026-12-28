package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"go.laravel.com/console"
	"go.laravel.com/process"
)

// Label names the background service to launchd.
const Label = "app.koati.helper"

func plistPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "LaunchAgents", Label+".plist")
}

func domain() string { return fmt.Sprintf("gui/%d", os.Getuid()) }

// Install starts the helper at login and keeps it running.
type Install struct{}

func (*Install) Name() string        { return "install" }
func (*Install) Description() string { return "Start the helper now and each time you log in" }

func (*Install) Run(ctx context.Context, c *console.Console) error {
	if _, err := Load(); err != nil {
		return err
	}
	if err := installService(ctx, c); err != nil {
		return err
	}
	// A server has no browser to say yes in: `connect` is there for later.
	if runtime.GOOS != "darwin" {
		return nil
	}
	return connectAll(ctx, c)
}

func installService(ctx context.Context, c *console.Console) error {
	program, err := os.Executable()
	if err != nil {
		return err
	}
	program, _ = filepath.EvalSymlinks(program)
	switch runtime.GOOS {
	case "darwin":
		if program, err = macBundle(ctx, program); err != nil {
			return err
		}
	case "linux":
		return installLinux(ctx, c, program)
	default:
		return errors.New("the Koati helper runs on a Mac or Linux for now")
	}

	// Through SMAppService only once the app is signed with a developer's ID
	// (see loginItemReady). Until then a plain launchd file runs Koati.app's
	// program, so Login Items reads "Koati", with a generic icon.
	if !loginItemReady {
		// Nothing to register.
	} else if state, err := registerMac(ctx); err == nil {
		if state == "requires-approval" {
			c.Warn("Switch Koati on in System Settings → General → Login Items, and the helper starts.")
			_, _ = process.Quietly().Run(ctx, launcherPath(), "settings")
			return nil
		}
		c.Success("Koati's helper is running. It starts your assistant when you leave Koati a card.")
		return nil
	} else {
		c.Warn("The Mac didn't take Koati as a login item (" + err.Error() + "), so the helper runs from a launchd file instead.")
	}

	if err := os.MkdirAll(filepath.Dir(plistPath()), 0o755); err != nil {
		return err
	}
	// Replace one that's already there, so installing again updates it.
	_, _ = process.Quietly().Run(ctx, "launchctl", "bootout", domain()+"/"+Label)
	if err := os.WriteFile(plistPath(), []byte(agentPlist("Program", launcherPath())), 0o644); err != nil {
		return err
	}
	if _, err := process.EnsureSuccessful().Run(ctx, "launchctl", "bootstrap", domain(), plistPath()); err != nil {
		return err
	}
	c.Success("Koati's helper is running. It starts your assistant when you leave Koati a card.")
	return nil
}

// Uninstall stops the helper and takes it out of login.
type Uninstall struct{}

func (*Uninstall) Name() string        { return "uninstall" }
func (*Uninstall) Description() string { return "Stop the helper and don't start it at login" }

func (*Uninstall) Run(ctx context.Context, c *console.Console) error {
	if runtime.GOOS == "linux" {
		if err := uninstallLinux(ctx); err != nil {
			return err
		}
	} else {
		_, _ = process.Quietly().Run(ctx, "launchctl", "bootout", domain()+"/"+Label)
		if err := os.Remove(plistPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err := unregisterMac(ctx); err != nil {
			return err
		}
	}
	c.Success("Koati's helper is stopped and won't start at login. Its key stays in " + filepath.Join(Home(), "helper.env") + " until you remove it.")
	return nil
}

// Status says whether the helper is running and whether Koati answers.
type Status struct{}

func (*Status) Name() string        { return "status" }
func (*Status) Description() string { return "Say whether the helper is running and can reach Koati" }

func (*Status) Run(ctx context.Context, c *console.Console) error {
	if runtime.GOOS == "linux" {
		if runningOnLinux(ctx) {
			c.Success("Running in the background.")
		} else {
			c.Warn("Not running as a background service.")
		}
		return statusRest(ctx, c)
	}
	result, _ := process.Run(ctx, "launchctl", "print", domain()+"/"+Label)
	switch {
	case result != nil && result.Successful() && strings.Contains(result.Output, "state = running"):
		c.Success("Running in the background.")
	case result != nil && result.Successful():
		c.Warn("Installed, but not running right now.")
	default:
		c.Warn("Not installed as a background service.")
	}
	return statusRest(ctx, c)
}

// statusRest is the part of status that's the same on a Mac and Linux.
func statusRest(ctx context.Context, c *console.Console) error {
	settings, err := Load()
	if err != nil {
		c.Warn(err.Error())
		return nil
	}
	for _, a := range Assistants {
		switch a.look(ctx, settings) {
		case Ready:
			c.Success(a.Tool + " is ready.")
		case Missing:
			c.Info(a.Tool + " isn't on this computer's PATH.")
		case SignedOut:
			c.Warn(a.Tool + " is signed out. Run `" + a.SignIn + "` in a terminal.")
		case Outdated:
			c.Warn(a.Tool + " is too old for Koati to start. Update it, then try again.")
		case "":
			c.Warn("Couldn't tell whether " + a.Tool + " reaches Koati. Is this computer online?")
		case NotConnected:
			c.Warn(a.Tool + " isn't connected to Koati. Run `koati-helper connect` in a terminal.")
		}
	}
	// No check from here: a check is what claims a card, and status must never start one.
	c.Info("Set up for " + settings.URL + ". The log is " + filepath.Join(Home(), "helper.log") + ".")
	return nil
}

// Connect signs an assistant on this computer in to Koati, where that takes a
// step of its own.
type Connect struct{}

func (*Connect) Name() string { return "connect" }
func (*Connect) Description() string {
	return "Connect ChatGPT's Codex on this computer to Koati"
}

func (*Connect) Run(ctx context.Context, c *console.Console) error { return connectAll(ctx, c) }

// connectAll adds Koati to each assistant that hasn't got it, and opens the
// browser for the person to say yes. Adding a server to Codex signs in to it
// too, so only one already there is signed in to by itself. Adding it to Codex's settings puts it in
// ChatGPT's app too: they share them. A no, or no Codex, leaves the rest on.
func connectAll(ctx context.Context, c *console.Console) error {
	settings, err := Load()
	if err != nil {
		return err
	}
	for _, a := range Assistants {
		if a.connected == nil || a.look(ctx, settings) != NotConnected {
			continue
		}
		c.Info("Koati opens in your browser, to connect ChatGPT on this computer. Say yes there.")
		result, err := process.Timeout(5*time.Minute).
			Env("KOATI_MCP", settings.MCP()).
			Stdout(os.Stdout).
			Stderr(os.Stderr).
			Run(ctx, loginShell(), "-l", "-c", withPath(`sh -c 'if codex mcp get koati >/dev/null 2>&1; then codex -c "mcp_servers.koati.url=$KOATI_MCP" mcp login koati; else codex mcp add koati --url "$KOATI_MCP"; fi' </dev/null`))
		if err != nil || result == nil || !result.Successful() {
			c.Warn(a.Tool + " isn't connected to Koati yet. Run `koati-helper connect` to try again.")
			continue
		}
		c.Success(a.Tool + " is connected to Koati.")
	}
	return nil
}

// agentPlist is the launchd job: key is Program for a plain launchd file, or
// BundleProgram (a path inside Koati.app) for one registered from the app.
func agentPlist(key, program string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key><string>%s</string>
	<key>%s</key><string>%s</string>
	<key>ProgramArguments</key>
	<array><string>%s</string><string>watch</string></array>
	<key>RunAtLoad</key><true/>
	<key>KeepAlive</key><true/>
	<key>ThrottleInterval</key><integer>30</integer>
	<key>ProcessType</key><string>Standard</string>
	<key>AssociatedBundleIdentifiers</key><string>%s</string>
	<key>StandardOutPath</key><string>%s</string>
	<key>StandardErrorPath</key><string>%s</string>
</dict>
</plist>
`, Label, key, xmlEscape(program), BundleName, Label, xmlEscape(filepath.Join(Home(), "helper.log")), xmlEscape(filepath.Join(Home(), "helper.log")))
}

func xmlEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}
