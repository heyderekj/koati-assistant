package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.laravel.com/process"
)

// Assistant is one the person already has on this computer. The helper knows
// four things about each: how to find it, how to tell it's signed in, how to
// tell it reaches Koati, and how to start or carry on a run with no window.
type Assistant struct {
	// Name is what Koati calls it: claude or chatgpt.
	Name string
	// Tool is its command line tool, as a person knows it.
	Tool string
	// SignIn is what to run when it's signed out.
	SignIn string

	program  string
	signedIn string
	// knows fails on a version too old to be started this way. Empty: any will do.
	knows string
	// connected is how it stands with Koati: Ready, NotConnected, or nothing
	// when it couldn't tell. Nil: it can't be asked.
	connected func(context.Context, Settings) string
	// gone is what it says when the session it was sent back to isn't there.
	gone string
	// start begins a session, carryOn goes back to one. Both read the
	// environment, so nothing Koati or a card says needs quoting.
	start, carryOn string
	// namesItself: it makes its own session id and says it in its output.
	namesItself bool
}

// koatiInCodex adds Koati to this run whether or not it's in the person's own
// settings, and lets Koati's tools run without asking: they gave the card, and
// nobody is there to press Allow. Anything else goes to Codex's own reviewer.
// The run waits for Koati: on a busy Mac Codex otherwise starts without it, with
// nothing to read the card by.
const koatiInCodex = `-c "mcp_servers.koati.url=$KOATI_MCP" -c 'mcp_servers.koati.default_tools_approval_mode="approve"' -c mcp_servers.koati.required=true -c mcp_servers.koati.startup_timeout_sec=60`

// Assistants, in the order they're told to Koati.
var Assistants = []Assistant{
	{
		Name: "claude", Tool: "Claude Code", SignIn: "claude auth login",
		program:  "claude",
		signedIn: "claude auth status",
		start:    `exec claude -p "$KOATI_PROMPT" --permission-mode auto --session-id "$KOATI_SESSION"`,
		gone:     "No conversation found with session ID",
		carryOn:  `exec claude -p "$KOATI_PROMPT" --permission-mode auto --resume "$KOATI_SESSION"`,
	},
	{
		// ChatGPT's app and Codex are one program with one sign-in: a run is on
		// the person's own ChatGPT plan.
		Name: "chatgpt", Tool: "Codex", SignIn: "codex login",
		program:     "codex",
		signedIn:    "codex login status",
		knows:       "codex exec --help | grep -q -- --approve-for-me",
		connected:   codexToKoati,
		gone:        "no rollout found",
		start:       `exec codex exec --json --skip-git-repo-check --approve-for-me ` + koatiInCodex + ` -- "$KOATI_PROMPT"`,
		carryOn:     `exec codex exec --json --skip-git-repo-check --approve-for-me ` + koatiInCodex + ` resume "$KOATI_SESSION" -- "$KOATI_PROMPT"`,
		namesItself: true,
	},
}

// The states Koati knows an assistant by.
const (
	Ready        = "ready"
	Working      = "working"
	Missing      = "missing"
	SignedOut    = "signed_out"
	NotConnected = "not_connected"
	Outdated     = "outdated"
)

// Found is an assistant and how it was when last looked at.
type Found struct {
	Name  string `json:"name"`
	State string `json:"state"`
}

// look asks the assistant itself, in the person's own shell. Nothing means it
// couldn't tell this time, so what it was before stands.
func (a Assistant) look(ctx context.Context, settings Settings) string {
	for _, ask := range []struct{ script, no string }{
		{"command -v " + a.program, Missing},
		{a.signedIn, SignedOut},
		{a.knows, Outdated},
	} {
		if ask.script == "" {
			continue
		}
		if yes, sure := quietly(ctx, settings, ask.script); !sure {
			return ""
		} else if !yes {
			return ask.no
		}
	}
	if a.connected != nil {
		return a.connected(ctx, settings)
	}
	return Ready
}

// lookLimit keeps a look short: Koati thinks a helper it hasn't heard from in a
// minute is asleep.
var lookLimit = 15 * time.Second

// codexToKoati asks Codex whether it's signed in to this Koati.
func codexToKoati(ctx context.Context, settings Settings) string {
	// Everything before the mark is the shell's own greeting.
	const mark = "KOATI-ASKS"
	result, err := process.Timeout(lookLimit).
		Env("KOATI_MCP", settings.MCP()).
		Run(ctx, loginShell(), "-l", "-c", withPath("echo "+mark+`; codex -c "mcp_servers.koati.url=$KOATI_MCP" mcp list --json 2>/dev/null`))
	if err != nil || result == nil || !result.Successful() {
		return ""
	}
	_, said, _ := strings.Cut(result.Output, mark)
	var servers []struct {
		Name string `json:"name"`
		Auth string `json:"auth_status"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(said)), &servers) != nil {
		return ""
	}
	for _, server := range servers {
		if server.Name != "koati" {
			continue
		}
		switch server.Auth {
		case "o_auth", "bearer_token":
			return Ready
		case "not_logged_in", "unsupported":
			return NotConnected
		}
		// "unknown": Codex couldn't reach Koati to find out.
		return ""
	}
	return NotConnected
}

// quietly says whether a script worked, and whether it got to answer: just after
// the computer wakes, a slow one isn't a no.
func quietly(ctx context.Context, settings Settings, script string) (yes, sure bool) {
	asked := time.Now()
	result, err := process.Timeout(lookLimit).Quietly().
		Env("KOATI_MCP", settings.MCP()).
		Run(ctx, loginShell(), "-l", "-c", withPath(script))
	yes = err == nil && result != nil && result.Successful()
	return yes, yes || time.Since(asked) < lookLimit
}

// Run is one assistant at work on one card.
type Run struct {
	*process.Running
	with    Assistant
	card    int
	started time.Time
	// resumed: it went back to the session it had for this card.
	resumed bool
	said    *listener
}

// run starts the assistant on one card, or goes back to the session it already
// had for that card, so what it read and made there is still in front of it.
func (a Assistant) run(ctx context.Context, settings Settings, card int, prompt string, log io.Writer) (*Run, error) {
	dir := WorkDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	run := &Run{with: a, card: card, started: time.Now()}
	script, session := a.carryOn, session(a, card)
	run.resumed = session != ""
	if !run.resumed {
		script = a.start
		if !a.namesItself {
			session = newID()
			keepSession(a, card, session)
		}
	}
	run.said = &listener{to: log, events: a.namesItself, heard: func(id string) { keepSession(a, card, id) }}
	var err error
	run.Running, err = process.Timeout(RunLimit).
		Quietly().
		Dir(dir).
		Env("KOATI_PROMPT", prompt).
		Env("KOATI_SESSION", session).
		Env("KOATI_MCP", settings.MCP()).
		Stdout(run.said).
		Stderr(run.said).
		Start(ctx, loginShell(), "-l", "-c", withPath(script+" </dev/null"))
	return run, err
}

// over is how it went. A session that's gone, or one that never got as far as
// existing, is forgotten so the next try starts fresh. Any other failure, a
// plan that ran out or a lost connection, keeps its place.
func (r *Run) over() *Finished {
	result, err := r.Wait()
	done := &Finished{OK: err == nil && result != nil && result.Successful(), Seconds: int(time.Since(r.started).Seconds()), Card: r.card}
	if !done.OK && (r.said.has(r.with.gone) || !r.resumed && time.Since(r.started) < quickFailure) {
		keepSession(r.with, r.card, "")
	}
	if !done.OK && time.Since(r.started) < quickFailure {
		done.Why = r.said.why()
	}
	return done
}

// why is the last thing it said, in words a person can read: what's wrong when
// a run stops at once, such as a model the plan doesn't have.
func (l *listener) why() string {
	lines := strings.Split(string(append(append([]byte(nil), l.tail...), l.line...)), "\n")
	last, sure := "", ""
	for _, line := range lines {
		line = strings.TrimSpace(line)
		event := l.events && strings.HasPrefix(line, "{")
		if event {
			var said struct {
				Message string `json:"message"`
				Error   struct {
					Message string `json:"message"`
				} `json:"error"`
			}
			_ = json.Unmarshal([]byte(line), &said)
			line = said.Error.Message + said.Message
		}
		if line == "" {
			continue
		}
		if last = line; event {
			// An event says it for sure. A plain line can be its log.
			sure = line
		}
	}
	if sure != "" {
		last = sure
	}
	if words := []rune(last); len(words) > 200 {
		last = string(words[:200]) + "…"
	}
	return last
}

// listener writes a run down, and picks out what the helper needs from it.
//
// With events, the assistant says one JSON event a line. The first names its
// session: {"type":"thread.started","thread_id":"…"}. The ones about items hold
// what it read and wrote, a client's words among them, so they stay out of the
// log.
type listener struct {
	to     io.Writer
	events bool
	heard  func(string)

	line []byte
	tail []byte
}

func (l *listener) Write(p []byte) (int, error) {
	l.line = append(l.line, p...)
	for {
		at := bytes.IndexByte(l.line, '\n')
		if at < 0 {
			// One line this long is only ever an item.
			if len(l.line) > 1<<20 {
				l.line = nil
			}
			return len(p), nil
		}
		line := l.line[:at+1]
		l.line = l.line[at+1:]
		if l.events {
			var said struct {
				Type string `json:"type"`
				ID   string `json:"thread_id"`
			}
			if json.Unmarshal(line, &said) == nil {
				if said.Type == "thread.started" && said.ID != "" {
					l.heard(said.ID)
				}
				if strings.HasPrefix(said.Type, "item.") {
					continue
				}
			}
		}
		l.tail = append(l.tail, line...)
		if len(l.tail) > 4<<10 {
			l.tail = append([]byte(nil), l.tail[len(l.tail)-4<<10:]...)
		}
		if _, err := l.to.Write(line); err != nil {
			return 0, err
		}
	}
}

// has says whether these words are near the end of what it said.
func (l *listener) has(words string) bool {
	return words != "" && (bytes.Contains(l.tail, []byte(words)) || bytes.Contains(l.line, []byte(words)))
}

// Sessions are kept by card and assistant in ~/.koati/sessions.json. Losing
// the file costs nothing but a fresh start: the card holds the record.
func sessionsPath() string { return filepath.Join(Home(), "sessions.json") }

func sessions() map[string]string {
	kept := map[string]string{}
	if raw, err := os.ReadFile(sessionsPath()); err == nil {
		_ = json.Unmarshal(raw, &kept)
	}
	return kept
}

func sessionKey(a Assistant, card int) string { return fmt.Sprintf("%s:%d", a.Name, card) }

func session(a Assistant, card int) string {
	if card == 0 {
		return ""
	}
	return sessions()[sessionKey(a, card)]
}

// keepSession remembers a card's session, or forgets it when id is empty.
func keepSession(a Assistant, card int, id string) {
	if card == 0 {
		return
	}
	kept := sessions()
	if id == "" {
		delete(kept, sessionKey(a, card))
	} else {
		kept[sessionKey(a, card)] = id
	}
	if raw, err := json.Marshal(kept); err == nil {
		_ = os.WriteFile(sessionsPath(), raw, 0o600)
	}
}

// newID is a random UUID, for the assistant that takes a session's id from us.
func newID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
