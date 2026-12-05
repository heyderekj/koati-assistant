package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"go.laravel.com/console"
	"go.laravel.com/httpclient"
	"go.laravel.com/process"
)

// RunLimit is the longest one card's run may take before it's stopped.
const RunLimit = 45 * time.Minute

// A run that fails sooner than this may be a sign-in that ran out.
const quickFailure = 60 * time.Second

// While signed out, look for a working sign-in this often, not every check.
const signInEvery = 60 * time.Second

// SignedOut is the line Koati shows while Claude Code needs signing in again.
const SignedOut = "Sign in to Claude Code again."

// Check is what the helper tells Koati each time it looks.
type Check struct {
	Device    string    `json:"device"`
	Version   string    `json:"version"`
	Assistant string    `json:"assistant"`
	State     string    `json:"state"`
	Detail    string    `json:"detail,omitempty"`
	Finished  *Finished `json:"finished,omitempty"`
}

// Finished goes once, on the first check after a run ends.
type Finished struct {
	OK      bool `json:"ok"`
	Seconds int  `json:"seconds"`
}

// Answer is what Koati says back.
type Answer struct {
	Start  bool    `json:"start"`
	Cards  int     `json:"cards"`
	Prompt *string `json:"prompt"`
	Every  int     `json:"every"`
}

// Watch is the long-running loop the background service runs: check in with
// Koati, start Claude when Koati says so, one run at a time.
type Watch struct{}

func (*Watch) Name() string { return "watch" }
func (*Watch) Description() string {
	return "Check in with Koati and start Claude when a card is waiting"
}
func (*Watch) LongRunning() bool { return true }

func (*Watch) Run(ctx context.Context, c *console.Console) error {
	settings, err := Load()
	if err != nil {
		return err
	}
	log, err := openLog()
	if err != nil {
		return err
	}
	defer log.Close()

	device := deviceName(ctx)
	say := func(format string, args ...any) {
		fmt.Fprintf(log, "%s %s\n", time.Now().Format(time.RFC3339), fmt.Sprintf(format, args...))
	}
	say("helper %s watching %s", Version, settings.URL)

	var running *process.Running
	var started time.Time
	var finished *Finished
	every := 5 * time.Second
	signedIn := signedInToClaude(ctx)
	lookedAt := time.Now()

	for {
		state, detail := "ready", ""
		if running != nil {
			select {
			case <-running.Done():
				result, waitErr := running.Wait()
				ok := waitErr == nil && result != nil && result.Successful()
				finished = &Finished{OK: ok, Seconds: int(time.Since(started).Seconds())}
				say("claude finished: ok=%t after %ds", ok, finished.Seconds)
				running = nil
				if !ok && time.Since(started) < quickFailure {
					signedIn, lookedAt = signedInToClaude(ctx), time.Now()
				}
			default:
				state = "working"
				detail = "Claude is working, " + time.Since(started).Round(time.Minute).String()
			}
		}
		if running == nil && !signedIn && time.Since(lookedAt) >= signInEvery {
			signedIn, lookedAt = signedInToClaude(ctx), time.Now()
			if signedIn {
				say("claude is signed in again")
			}
		}
		if running == nil && !hasClaude(ctx) {
			state, detail = "missing", "Claude Code isn't installed on this computer, or isn't on its PATH"
		} else if running == nil && !signedIn {
			state, detail = "signed_out", SignedOut
		}

		answer, err := check(ctx, settings, Check{
			Device: device, Version: Version, Assistant: "claude",
			State: state, Detail: detail, Finished: finished,
		})
		if err != nil {
			say("check failed: %v", err)
		} else {
			finished = nil
			if answer.Every > 0 {
				every = time.Duration(answer.Every) * time.Second
			}
			if answer.Start && running == nil && state == "ready" && answer.Prompt != nil && *answer.Prompt != "" {
				running, err = startClaude(ctx, *answer.Prompt, log)
				if err != nil {
					say("couldn't start claude: %v", err)
					finished = &Finished{OK: false, Seconds: 0}
				} else {
					started = time.Now()
					say("started claude for %d waiting", answer.Cards)
					// Say Working straight away rather than on the next tick.
					continue
				}
			}
		}

		select {
		case <-ctx.Done():
			if running != nil {
				_, _ = running.Stop(10 * time.Second)
			}
			say("helper stopped")
			return nil
		case <-time.After(every):
		}
	}
}

// check posts one check to Koati. The key goes only in the header.
func check(ctx context.Context, settings Settings, body Check) (Answer, error) {
	response, err := httpclient.Token(settings.Key).JSON(body).Timeout(15*time.Second).Post(ctx, settings.URL)
	if err != nil {
		return Answer{}, err
	}
	if response.Status == 401 || response.Status == 403 {
		return Answer{}, errors.New("Koati didn't accept this computer's key; set it up again from Settings → Your assistant")
	}
	if response.Status >= 300 {
		return Answer{}, fmt.Errorf("Koati answered %d", response.Status)
	}
	return response.JSON[Answer]()
}

// deviceName is the computer's name as its owner sees it ("Derek's MacBook
// Pro"), not its network name ("Mac.home").
func deviceName(ctx context.Context) string {
	if runtime.GOOS == "darwin" {
		if result, err := process.Run(ctx, "scutil", "--get", "ComputerName"); err == nil && result.Successful() {
			if name := strings.TrimSpace(result.Output); name != "" {
				return name
			}
		}
	}
	name, _ := os.Hostname()
	if i := strings.IndexByte(name, '.'); i > 0 {
		name = name[:i]
	}
	return name
}

// loginShell runs a script the way the person's own Terminal would, so the
// PATH that finds `claude` is theirs.
func loginShell() string {
	if shell := os.Getenv("SHELL"); shell != "" {
		return shell
	}
	return "/bin/zsh"
}

// withPath puts the places Claude Code installs itself ahead of the login
// shell's PATH. A background service gets a login shell, which reads
// .zprofile but not .zshrc, and Claude's own installer adds ~/.local/bin in
// .zshrc: without this, launchd's helper said Claude was missing.
func withPath(script string) string {
	return `export PATH="$HOME/.local/bin:$HOME/.claude/local:/opt/homebrew/bin:/usr/local/bin:$PATH"; ` + script
}

func hasClaude(ctx context.Context) bool {
	result, err := process.Timeout(20*time.Second).Quietly().Run(ctx, loginShell(), "-l", "-c", withPath("command -v claude"))
	if err != nil || result == nil {
		return false
	}
	return result.Successful()
}

// signedInToClaude asks Claude Code itself: `claude auth status` fails when
// no sign-in works, including one that ran out.
func signedInToClaude(ctx context.Context) bool {
	result, err := process.Timeout(30*time.Second).Quietly().Run(ctx, loginShell(), "-l", "-c", withPath("claude auth status >/dev/null 2>&1"))
	return err == nil && result != nil && result.Successful()
}

// startClaude runs `claude -p` with Koati's prompt in ~/Koati. The prompt goes
// through the environment, never the command line, so nothing needs quoting.
func startClaude(ctx context.Context, prompt string, log io.Writer) (*process.Running, error) {
	dir := WorkDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return process.Timeout(RunLimit).
		Dir(dir).
		Env("KOATI_PROMPT", prompt).
		Stdout(log).
		Stderr(log).
		Start(ctx, loginShell(), "-l", "-c", withPath(`exec claude -p "$KOATI_PROMPT" --permission-mode auto`))
}

func openLog() (*os.File, error) {
	if err := os.MkdirAll(Home(), 0o700); err != nil {
		return nil, err
	}
	return os.OpenFile(filepath.Join(Home(), "helper.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
}
