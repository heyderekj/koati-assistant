// Koati's helper: a small program on the person's own computer that starts
// their own Claude Code or Codex when they leave Koati a card, the way T3 Code drives
// the agents a person already has. It holds no steps of its own: Koati says
// which one to start and what to tell it, and the helper only runs it and says
// how it went.
//
// Built on Laravel Go for its console, HTTP client and process runner. No web
// server, no database, no queue.
package main

import (
	"os"
	"os/user"

	laravel "go.laravel.com"
	"go.laravel.com/config"
)

// Version is set at build time: -ldflags "-X main.Version=0.1.0".
var Version = "dev"

func main() {
	// A background service can start with no USER or LOGNAME, and Claude Code
	// then can't find its sign-in in the keychain and says it's signed out.
	if me, err := user.Current(); err == nil {
		for _, name := range []string{"USER", "LOGNAME"} {
			if os.Getenv(name) == "" {
				_ = os.Setenv(name, me.Username)
			}
		}
	}
	laravel.Run(options())
}

// options is the whole program, for main and for its tests.
func options() laravel.Options {
	return laravel.Options{
		// Its own settings, never a .env: run from inside a Laravel project,
		// Laravel Go would read that project's .env and ask for its database.
		Env: config.NewEnv(map[string]string{
			"APP_NAME":         "Koati helper",
			"LOG_CHANNEL":      "stderr",
			"CACHE_STORE":      "memory",
			"QUEUE_CONNECTION": "sync",
		}),
		Commands: []laravel.Command{
			&Watch{},
			&Install{},
			&Connect{},
			&Uninstall{},
			&Status{},
		},
	}
}
