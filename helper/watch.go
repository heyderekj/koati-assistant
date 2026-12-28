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
	"go.laravel.com/httpclient"
	"go.laravel.com/process"
)

// RunLimit is the longest one card's run may take before it's stopped.
const RunLimit = 45 * time.Minute

// A run that fails sooner than this didn't get going: its sign-in may have run
// out, or the session it went back to is gone.
const quickFailure = 60 * time.Second

// After a run that failed at once the helper starts nothing for this long, then
// four times it, then nine: a plan that has run out isn't tried every few
// seconds, whatever Koati says.
const holdOff = 20 * time.Second

// An assistant that can't start is looked at again this often. One that can is
// asked much less: each look opens a shell.
const (
	lookAgain  = 60 * time.Second
	lookAtEase = 10 * time.Minute
)

// Check is what the helper tells Koati each time it looks.
type Check struct {
	Device  string `json:"device"`
	Version string `json:"version"`
	// Assistant and State are the one working, or else Claude's, for a Koati
	// that knew only Claude.
	Assistant  string  `json:"assistant"`
	State      string  `json:"state"`
	Detail     string  `json:"detail,omitempty"`
	Assistants []Found `json:"assistants"`
	// Resting: a run failed at once, so nothing starts for a moment.
	Resting  bool      `json:"resting,omitempty"`
	Finished *Finished `json:"finished,omitempty"`
}

// Finished goes once, on the first check after a run ends.
type Finished struct {
	OK      bool `json:"ok"`
	Seconds int  `json:"seconds"`
	Card    int  `json:"card,omitempty"`
	// Why is what it said last, when it stopped at once.
	Why string `json:"why,omitempty"`
}

// Answer is what Koati says back: whether to start, which assistant, and the
// card it's for, which is how its session is found again.
type Answer struct {
	Start     bool    `json:"start"`
	Cards     int     `json:"cards"`
	Assistant string  `json:"assistant"`
	Card      int     `json:"card"`
	Prompt    *string `json:"prompt"`
	Every     int     `json:"every"`
}

// Watch is the long-running loop the background service runs: check in with
// Koati, start the assistant a card was left for, one run at a time.
type Watch struct{}

func (*Watch) Name() string { return "watch" }
func (*Watch) Description() string {
	return "Check in with Koati and start your assistant when a card is waiting"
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

	seen := newWatched(settings)
	var running *Run
	var finished *Finished
	// Runs that failed at once, in a row: each makes the next wait longer.
	failures := 0
	var notBefore time.Time
	every := 5 * time.Second

	for {
		detail := ""
		if running != nil {
			select {
			case <-running.Done():
				finished = running.over()
				say("%s finished card #%d: ok=%t after %ds", running.with.Tool, running.card, finished.OK, finished.Seconds)
				if !finished.OK && finished.Seconds < int(quickFailure.Seconds()) {
					failures++
					notBefore = time.Now().Add(min(time.Duration(failures*failures)*holdOff, time.Hour))
					seen.again(running.with)
				} else {
					failures = 0
				}
				running = nil
			default:
				detail = running.with.Tool + " is working, " + time.Since(running.started).Round(time.Minute).String()
			}
		}

		// Nothing new starts during a run, so nobody needs looking at.
		if running == nil {
			for _, line := range seen.look(ctx) {
				say("%s", line)
			}
		}

		answer, err := check(ctx, settings, seen.check(device, running, detail, finished, time.Now().Before(notBefore)))
		if err != nil {
			say("check failed: %v", err)
		} else {
			finished = nil
			if answer.Every > 0 {
				every = time.Duration(answer.Every) * time.Second
			}
			if answer.Start && running == nil && answer.Prompt != nil && *answer.Prompt != "" {
				with, ok := seen.ready(answer.Assistant)
				switch {
				case !ok:
				case time.Now().Before(notBefore):
					say("not starting %s yet: the last %d runs failed at once", with.Tool, failures)
				default:
					run, err := with.run(ctx, settings, answer.Card, *answer.Prompt, log)
					if err != nil {
						say("couldn't start %s: %v", with.Tool, err)
						finished = &Finished{OK: false, Card: answer.Card, Why: err.Error()}
						break
					}
					running = run
					say("started %s on card #%d (carrying on: %t), %d waiting", with.Tool, run.card, run.resumed, answer.Cards)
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

// watched is how each assistant on this computer was when last looked at.
type watched struct {
	settings Settings
	states   map[string]string
	at       map[string]time.Time
}

func newWatched(settings Settings) *watched {
	return &watched{settings: settings, states: map[string]string{}, at: map[string]time.Time{}}
}

// look asks the ones due, and says what changed since.
func (w *watched) look(ctx context.Context) []string {
	var lines []string
	for _, a := range Assistants {
		wait := lookAgain
		if w.states[a.Name] == Ready {
			wait = lookAtEase
		}
		if at, ok := w.at[a.Name]; ok && time.Since(at) < wait {
			continue
		}
		state := a.look(ctx, w.settings)
		if state == "" && w.states[a.Name] == "" {
			// Slow just after it starts: the second time is quicker.
			state = a.look(ctx, w.settings)
		}
		if state == "" {
			// Couldn't tell: as it was.
			if state = w.states[a.Name]; state == "" {
				if state = NotConnected; a.connected == nil {
					state = SignedOut
				}
			}
		}
		if state != w.states[a.Name] {
			lines = append(lines, a.Tool+": "+state)
		}
		w.states[a.Name], w.at[a.Name] = state, time.Now()
	}
	return lines
}

// again has this one looked at on the next check, whatever it said before.
func (w *watched) again(a Assistant) { delete(w.at, a.Name) }

// ready is the assistant Koati named, if it can start. No name is Claude, from
// a Koati that knew only that one.
func (w *watched) ready(name string) (Assistant, bool) {
	if name == "" {
		name = "claude"
	}
	for _, a := range Assistants {
		if a.Name == name {
			return a, w.states[name] == Ready
		}
	}
	return Assistant{}, false
}

func (w *watched) check(device string, running *Run, detail string, finished *Finished, resting bool) Check {
	said := Check{Device: device, Version: Version, Assistant: "claude", State: w.states["claude"], Detail: detail, Resting: resting, Finished: finished}
	switch {
	case running != nil:
		said.Assistant, said.State = running.with.Name, Working
	case said.State == Missing:
		said.Detail = "Claude Code isn't installed on this computer, or isn't on its PATH"
	case said.State == SignedOut:
		said.Detail = "Sign in to Claude Code again."
	}
	for _, a := range Assistants {
		said.Assistants = append(said.Assistants, Found{Name: a.Name, State: w.states[a.Name]})
	}
	return said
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
// PATH that finds their assistant is theirs.
func loginShell() string {
	if shell := os.Getenv("SHELL"); shell != "" {
		return shell
	}
	return "/bin/zsh"
}

// withPath puts the places assistants install themselves ahead of the login
// shell's PATH. A background service gets a login shell, which reads
// .zprofile but not .zshrc, and Claude's own installer adds ~/.local/bin in
// .zshrc: without this, launchd's helper said Claude was missing.
func withPath(script string) string {
	// Theirs first, then where npm, bun, volta and nvm put a tool: a login shell
	// often doesn't know those, since they're set up in .zshrc.
	path := "$HOME/.local/bin:$HOME/.claude/local:/opt/homebrew/bin:/usr/local/bin:$PATH:$HOME/.bun/bin:$HOME/.volta/bin:$HOME/.npm-global/bin"
	home, _ := os.UserHomeDir()
	node, _ := filepath.Glob(filepath.Join(home, ".nvm", "versions", "node", "*", "bin"))
	return `export PATH="` + strings.Join(append([]string{path}, node...), ":") + `"; ` + script
}

func openLog() (*os.File, error) {
	if err := os.MkdirAll(Home(), 0o700); err != nil {
		return nil, err
	}
	path := filepath.Join(Home(), "helper.log")
	// Each start keeps one older log at most.
	if info, err := os.Stat(path); err == nil && info.Size() > 5<<20 {
		_ = os.Rename(path, path+".old")
	}
	return os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
}
