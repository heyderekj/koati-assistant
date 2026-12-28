package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"go.laravel.com/console"
	"go.laravel.com/process"
)

// unitPath is the systemd user service that runs the helper on Linux.
func unitPath() string {
	config := os.Getenv("XDG_CONFIG_HOME")
	if config == "" {
		home, _ := os.UserHomeDir()
		config = filepath.Join(home, ".config")
	}
	return filepath.Join(config, "systemd", "user", "koati-helper.service")
}

// installLinux starts the helper as a systemd user service: now, and at each login.
func installLinux(ctx context.Context, c *console.Console, program string) error {
	if _, err := process.Quietly().Run(ctx, "systemctl", "--user", "--version"); err != nil {
		return errors.New("this computer has no systemd user services; run `" + program + " watch` from your own service manager")
	}
	unit := "[Unit]\nDescription=Koati helper\n\n[Service]\nExecStart=" + program + " watch\nRestart=always\nRestartSec=30\n\n[Install]\nWantedBy=default.target\n"
	if err := os.MkdirAll(filepath.Dir(unitPath()), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(unitPath(), []byte(unit), 0o644); err != nil {
		return err
	}
	if _, err := process.EnsureSuccessful().Run(ctx, "systemctl", "--user", "daemon-reload"); err != nil {
		return err
	}
	if _, err := process.EnsureSuccessful().Run(ctx, "systemctl", "--user", "enable", "koati-helper.service"); err != nil {
		return err
	}
	// Restart, not start: a new install has a new program and a new key.
	if _, err := process.EnsureSuccessful().Run(ctx, "systemctl", "--user", "restart", "koati-helper.service"); err != nil {
		return err
	}
	c.Success("Koati's helper is running. It starts your assistant when you leave Koati a card.")
	return nil
}

func uninstallLinux(ctx context.Context) error {
	_, _ = process.Quietly().Run(ctx, "systemctl", "--user", "disable", "--now", "koati-helper.service")
	if err := os.Remove(unitPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	_, _ = process.Quietly().Run(ctx, "systemctl", "--user", "daemon-reload")
	return nil
}

func runningOnLinux(ctx context.Context) bool {
	result, err := process.Run(ctx, "systemctl", "--user", "is-active", "koati-helper.service")
	return err == nil && result != nil && result.Successful()
}
