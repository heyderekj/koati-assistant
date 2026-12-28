package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.laravel.com/laraveltest"
)

// A stand-in for an assistant's command line tool: it writes down how it was
// started, so a test can read what the helper asked of it.
func fake(t *testing.T, dir, name, script string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestEachCardStartsItsOwnAssistantAndGoesBackToItsSession(t *testing.T) {
	home := t.TempDir()
	bin := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	ran := filepath.Join(home, "ran")
	fake(t, bin, "claude", `[ "$1" = auth ] && exit 0
echo "claude $*" | tr '\n' ' ' >> `+ran+`; echo >> `+ran)
	fake(t, bin, "codex", `case "$*" in
"login status") exit 0 ;;
*"--help"*) echo "  --approve-for-me"; exit 0 ;;
*"mcp list"*) echo '[ { "name": "koati", "auth_status": "o_auth" }, { "name": "other", "auth_status": "not_logged_in" } ]'; exit 0 ;;
esac
echo '{"type":"thread.started","thread_id":"0199-codex"}'
echo '{"type":"item.completed","item":{"text":"a client said this"}}'
echo "codex $*" | tr '\n' ' ' >> `+ran+`; echo >> `+ran)
	t.Setenv("HOME", home)
	t.Setenv("SHELL", "/bin/sh")
	t.Setenv("KOATI_HELPER_HOME", home)
	t.Setenv("KOATI_HELPER_WORKDIR", filepath.Join(home, "Koati"))

	// Koati gives four turns: each assistant a card, then both cards come back.
	turns := []Answer{{Assistant: "claude", Card: 7}, {Assistant: "chatgpt", Card: 8}, {Assistant: "claude", Card: 7}, {Assistant: "chatgpt", Card: 8}}
	ctx, stop := context.WithTimeout(laraveltest.New(t, options()).Context(), 20*time.Second)
	defer stop()
	turn, finished := 0, 0
	var first Check
	koati := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var said Check
		_ = json.NewDecoder(r.Body).Decode(&said)
		if first.Device == "" {
			first = said
		}
		if said.Finished != nil {
			finished++
			if !said.Finished.OK {
				t.Errorf("card #%d failed", said.Finished.Card)
			}
		}
		answer := Answer{Every: 1}
		if said.State != Working && turn < len(turns) {
			prompt := "Say \"$HOME\" and 'this'"
			answer = turns[turn]
			answer.Start, answer.Prompt, answer.Every = true, &prompt, 1
			turn++
		}
		_ = json.NewEncoder(w).Encode(answer)
		if finished == len(turns) {
			stop()
		}
	}))
	defer koati.Close()
	env := "KOATI_HELPER_KEY=k\nKOATI_HELPER_URL=" + koati.URL + "/api/helper/check\n"
	if err := os.WriteFile(filepath.Join(home, "helper.env"), []byte(env), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := (&Watch{}).Run(ctx, nil); err != nil {
		t.Fatal(err)
	}

	if len(first.Assistants) != 2 || first.Assistants[0].State != Ready || first.Assistants[1].State != Ready {
		t.Errorf("both should be ready: %+v", first.Assistants)
	}
	raw, _ := os.ReadFile(ran)
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 4 {
		t.Fatalf("four runs, got:\n%s", raw)
	}
	if log, _ := os.ReadFile(filepath.Join(home, "helper.log")); strings.Contains(string(log), "a client said this") {
		t.Error("what it read stays out of the log")
	}
	id := session(Assistants[0], 7)
	for i, want := range []string{"--session-id " + id, "exec --json", "--resume " + id, "resume 0199-codex --"} {
		if !strings.Contains(lines[i], want) {
			t.Errorf("run %d should have %q: %s", i+1, want, lines[i])
		}
		if !strings.Contains(lines[i], `Say "$HOME" and 'this'`) {
			t.Errorf("run %d lost Koati's words: %s", i+1, lines[i])
		}
	}
	if !strings.Contains(lines[1], koati.URL+"/mcp/koati") {
		t.Errorf("Codex should reach the same Koati: %s", lines[1])
	}
}

func TestAFailedRunKeepsItsPlaceUnlessItsSessionIsGone(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SHELL", "/bin/sh")
	t.Setenv("KOATI_HELPER_HOME", home)
	t.Setenv("KOATI_HELPER_WORKDIR", home)
	ctx := laraveltest.New(t, options()).Context()
	for _, try := range []struct{ says, kept string }{
		{"You've hit your usage limit.", "0199"},
		{"Error: no rollout found for thread id 0199", ""},
	} {
		a := Assistant{Name: "chatgpt", carryOn: `echo "` + try.says + `" >&2; exit 1; :`, gone: "no rollout found", namesItself: true}
		keepSession(a, 9, "0199")
		run, err := a.run(ctx, Settings{}, 9, "hi", io.Discard)
		if err != nil {
			t.Fatal(err)
		}
		if done := run.over(); done.OK || session(a, 9) != try.kept || done.Why != try.says {
			t.Errorf("%q: ok=%t, kept %q, why %q", try.says, done.OK, session(a, 9), done.Why)
		}
	}
}

func TestAnAssistantThatIsntThereIsSaidPlainly(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SHELL", "/bin/sh")
	ctx := laraveltest.New(t, options()).Context()
	a := Assistant{program: "no-such-assistant", signedIn: "true"}
	if got := a.look(ctx, Settings{}); got != Missing {
		t.Errorf("missing, got %s", got)
	}
	a = Assistant{program: "sh", signedIn: "false"}
	if got := a.look(ctx, Settings{}); got != SignedOut {
		t.Errorf("signed out, got %s", got)
	}
	a = Assistant{program: "sh", signedIn: "true", connected: func(context.Context, Settings) string { return NotConnected }}
	if got := a.look(ctx, Settings{}); got != NotConnected {
		t.Errorf("not connected, got %s", got)
	}
}

// A session keeps the settings it began with, so one that never worked is no place to go back to.
func TestASessionThatNeverGotGoingIsForgotten(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SHELL", "/bin/sh")
	t.Setenv("KOATI_HELPER_HOME", home)
	t.Setenv("KOATI_HELPER_WORKDIR", home)
	ctx := laraveltest.New(t, options()).Context()
	a := Assistant{Name: "chatgpt", start: `echo '{"type":"thread.started","thread_id":"0199"}'; exit 1; :`, namesItself: true}
	run, err := a.run(ctx, Settings{}, 9, "hi", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if run.over(); session(a, 9) != "" {
		t.Errorf("kept %q", session(a, 9))
	}
}

func TestWhatStoppedARunIsReadFromItsEvents(t *testing.T) {
	said := &listener{to: io.Discard, events: true, heard: func(string) {}}
	_, _ = said.Write([]byte(`{"type":"thread.started","thread_id":"0199"}
{"type":"item.completed","item":{"text":"a client said this"}}
{"type":"turn.failed","error":{"message":"That model is not supported."}}
WARN a line of its log
`))
	if got := said.why(); got != "That model is not supported." {
		t.Errorf("why: %q", got)
	}
}

func TestASlowAnswerIsntANo(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SHELL", "/bin/sh")
	limit := lookLimit
	lookLimit = 300 * time.Millisecond
	defer func() { lookLimit = limit }()
	ctx := laraveltest.New(t, options()).Context()
	if got := (Assistant{program: "sh", signedIn: "sleep 2"}).look(ctx, Settings{}); got != "" {
		t.Errorf("couldn't tell, got %q", got)
	}
}
