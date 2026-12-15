package designflows

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/ralphloop/supervise/startprompt"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
)

const (
	stallVimTicket      = "demo:stall-vim-epic/01"
	stallITicket        = "demo:stall-i-epic/01"
	lateRegistryTicket  = "demo:late-registry-epic/01"
	noUserRecordTicket  = "demo:no-record-epic/01"
	longVerifyTicket    = "demo:long-verify-epic/01"
	skillPromptSnippet  = "/gx-implement"
	nudgeEventWaitLimit = 60 * time.Second
)

// events is the ticket's run-log events of one type.
func (r *running) events(t *testing.T, addr, typ string) []runlog.Event {
	t.Helper()
	var h wire.History
	if err := json.Unmarshal([]byte(r.Gx(t, "server", "tickets", "history", addr, "--json")), &h); err != nil {
		t.Fatal(err)
	}
	var out []runlog.Event
	for _, ev := range h.Events {
		if ev.Type == typ {
			out = append(out, ev)
		}
	}
	return out
}

func (r *running) waitEvents(t *testing.T, addr, typ string) []runlog.Event {
	t.Helper()
	var got []runlog.Event
	if !testutil.Poll(nudgeEventWaitLimit, 500*time.Millisecond, func() bool {
		got = r.events(t, addr, typ)
		return len(got) > 0
	}) {
		t.Fatalf("no %s event for %s", typ, addr)
	}
	return got
}

// requireNotPaused fails the test when the ticket is in a paused state.
func (r *running) requireNotPaused(t *testing.T, addr string) {
	t.Helper()
	if s := r.TicketStatus(t, addr); strings.HasPrefix(s, "needs-") {
		t.Fatalf("ticket %s paused as %q:\n%s", addr, s, r.Gx(t, "server", "tickets", "history", addr))
	}
}

// agentInput is what the fake agent read off its terminal.
func (r *running) agentInput(t *testing.T) string {
	t.Helper()
	paths, _ := filepath.Glob(agentfake.TUIInputPath(r.Home(), "*"))
	var all strings.Builder
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		all.Write(data)
	}
	return all.String()
}

func (r *running) toggleVim(t *testing.T) {
	t.Helper()
	var ctl string
	if !testutil.Poll(30*time.Second, 200*time.Millisecond, func() bool {
		paths, _ := filepath.Glob(agentfake.TUIControlPath(r.Home(), "*"))
		if len(paths) == 1 {
			ctl = paths[0]
		}
		return ctl != ""
	}) {
		t.Fatal("no fake agent control file")
	}
	if err := agentfake.SendControl(ctl, agentfake.Control{Action: agentfake.ActionVimToggle}); err != nil {
		t.Fatal(err)
	}
}

// Large: a real terminal in vim mode turns the first nudge keystroke into a stray character that a smaller test cannot see.
func TestStallVimScenario_AToggleToVimGetsTheNudgeWithNoStrayCharacter(t *testing.T) {
	t.Parallel()
	r := start(t, "stall-vim")
	// The agent's first turn is empty, so the stall nudge is the next prompt.
	r.toggleVim(t)
	r.WaitStatus(t, stallVimTicket, "done")
	nudges := r.events(t, stallVimTicket, string(events.StallNudged))
	if len(nudges) == 0 || nudges[0].Text != startprompt.StallNudgeText {
		t.Fatalf("stall-nudged events = %+v, want one with the nudge text", nudges)
	}
	in := r.agentInput(t)
	if strings.Contains(in, "i"+startprompt.StallNudgeText) {
		t.Errorf("a stray i reached the input before the nudge:\n%q", in)
	}
	if !strings.Contains(in, startprompt.StallNudgeText) {
		t.Errorf("the nudge text never reached the agent:\n%q", in)
	}
	r.Stop(t)
}

// Large: the nudge typed into a real terminal must not gain a stray leading character, which only the live pty input shows.
func TestStallVimScenario_NormalSettingsGetTheNudgeWithNoStrayCharacter(t *testing.T) {
	t.Parallel()
	r := start(t, "stall-vim")
	r.WaitStatus(t, stallVimTicket, "done")
	in := r.agentInput(t)
	if strings.Contains(in, "i"+startprompt.StallNudgeText) {
		t.Errorf("a stray i reached the input before the nudge:\n%q", in)
	}
	if !strings.Contains(in, startprompt.StallNudgeText) {
		t.Errorf("the nudge text never reached the agent:\n%q", in)
	}
	r.Stop(t)
}

// Large: a stalled agent that leaves an i in its input must not make the nudge retry pause the ticket, which needs the live terminal and server together.
func TestStallLeavesIScenario_TheNudgeRetrySucceedsAndTheTicketIsNotPaused(t *testing.T) {
	t.Parallel()
	r := start(t, "stall-leaves-i")
	r.waitEvents(t, stallITicket, string(events.StallNudged))
	r.WaitStatus(t, stallITicket, "done")
	r.requireNotPaused(t, stallITicket)
	r.Stop(t)
}

// Large: a launch prompt typed before the agent registry fills is lost, and only a live agent and server show the nudge loop recovering it.
func TestLateRegistryScenario_TheLaunchPromptIsNudgedUntilATurnStarts(t *testing.T) {
	t.Parallel()
	r := start(t, "late-registry")
	r.waitEvents(t, lateRegistryTicket, string(events.PromptNudged))
	// The ticket finishes only when a turn started once the registry filled.
	r.WaitStatus(t, lateRegistryTicket, "done")
	r.Stop(t)
}

// A long verify relaunch note must not reach the typed prompt: the fake TUI
// takes a long typed skill prompt as a paste, and then the skill never runs
// and the ticket never finishes.
// Large: a long typed prompt becomes a paste in a real terminal, so the skill never runs, and only the live pty shows it.
func TestLongVerifyNoteScenario_TheSkillRunsAsACommandNotAPaste(t *testing.T) {
	t.Parallel()
	r := start(t, "long-verify-note")
	r.WaitStatus(t, longVerifyTicket, "done")
	r.Stop(t)
}

// Large: with no user record in the transcript the nudge could lose the original skill prompt, which only a live run end to end shows.
func TestNoUserRecordScenario_TheStallNudgeCarriesTheOriginalSkillPrompt(t *testing.T) {
	t.Parallel()
	r := start(t, "no-user-record")
	text := r.waitEvents(t, noUserRecordTicket, string(events.StallNudged))[0].Text
	if !strings.HasPrefix(text, skillPromptSnippet) || !strings.Contains(text, noUserRecordTicket) {
		t.Errorf("stall-nudged text = %q, want the original skill prompt for %s", text, noUserRecordTicket)
	}
	r.Stop(t)
}
