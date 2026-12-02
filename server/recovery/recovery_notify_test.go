package recovery_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/notify"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/recovery"
	"github.com/elentok/gx/server"
	srvrecovery "github.com/elentok/gx/server/recovery"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/ticketwrite"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/schema"
)

// startNotifyRecovery starts a server with a fake chat and one rule entry
// whose remedy is remedy; it returns the server and the chat bodies sent so far.
func startNotifyRecovery(t *testing.T, hold time.Duration, remedy recovery.Remedy) (*servertest.Harness, func() []string) {
	t.Helper()
	return startNotifyRecoveryWith(t, hold, recovery.Entry{
		ID: "TEST", Type: events.Paused, Kind: events.IterationError,
		Executor: recovery.ExecutorRule, Authority: recovery.AuthorityLow, Enabled: true, Remedy: remedy,
	})
}

func startNotifyRecoveryWith(t *testing.T, hold time.Duration, entry recovery.Entry, opts ...func(*server.Config)) (*servertest.Harness, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var bodies []string
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		bodies = append(bodies, string(b))
		mu.Unlock()
	}))
	t.Cleanup(hook.Close)
	store, repo := t.TempDir(), testutil.TempRepo(t)
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
	servertest.SetProjectRepo(t, store, "proj", repo)
	h := servertest.StartWithStore(t, store, func(c *server.Config) {
		c.Recovery = recovery.Catalog{Enabled: true, Entries: []recovery.Entry{entry}}
		c.RecoverySettings.NotifyHold = hold
		c.Chat = notify.ServerChatConfig{SlackWebhookURL: hook.URL, GateStatePath: filepath.Join(t.TempDir(), "gate.json"), FlushInterval: testFlushInterval}
		for _, opt := range opts {
			opt(c)
		}
	})
	return h, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), bodies...)
	}
}

// pauseMessages are the sends that are about the pause, not the server starting.
func pauseMessages(sent []string) []string {
	return pauseMessagesOf(sent, events.IterationError)
}

// pauseReasons is the reason each test passes to PauseAs per kind. The pause
// sentence no longer names the kind, so messages are told apart by reason.
var pauseReasons = map[events.Kind]string{
	events.IterationError: "boom",
	events.Spinning:       "paused and re-claimed",
}

func pauseMessagesOf(sent []string, kind events.Kind) []string {
	var out []string
	for _, b := range sent {
		if strings.Contains(b, pauseReasons[kind]) {
			out = append(out, b)
		}
	}
	return out
}

// waitPauseMessages polls until a pause message of kind is sent, then waits long
// enough for a wrong second one to show.
func waitPauseMessages(t *testing.T, sent func() []string, kind events.Kind) []string {
	t.Helper()
	servertest.Poll(10*time.Second, func() bool { return len(pauseMessagesOf(sent(), kind)) > 0 })
	time.Sleep(1500 * time.Millisecond) // negative wait: a wrong second message would show by now
	return pauseMessagesOf(sent(), kind)
}

// resume moves ticket 01 on the way a remedy's relaunch would.
func resume(t *testing.T, h *servertest.Harness) {
	t.Helper()
	path := filepath.Join(h.TicketStore, "proj", "epic-a", "issues", "01-first.md")
	if err := schema.UpdateTicket(path, func(tk *schema.Ticket) { tk.Status = schema.StatusClaimed }); err != nil {
		t.Error(err)
	}
}

// waitRecoveryState polls the snapshot until the paused ticket shows want.
func waitRecoveryState(t *testing.T, h *servertest.Harness, want string) {
	t.Helper()
	var got wire.TicketInfo
	// 30s like servertest.WaitStatus: the chain (pause, investigate ticket, its failed
	// launch, its pause) takes ~1s alone and over 10s on a loaded machine.
	servertest.WaitFor(t, 30*time.Second, fmt.Sprintf("the ticket stuck with recovery %q", want), func() bool {
		snap, err := h.Client.Snapshot(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		for _, ti := range snap.Tickets {
			if ti.Address == "proj:epic-a/01" {
				got = ti
			}
		}
		return got.Status == "needs-repair" && got.Recovery == want
	})
}

func TestRecoveryNotify_SnapshotShowsTheHold(t *testing.T) {
	t.Parallel()
	t.Run("escalated after a failed remedy", func(t *testing.T) {
		release := make(chan struct{})
		h, _ := startNotifyRecovery(t, time.Minute, func(recovery.Failure, recovery.Verbs) error {
			<-release
			return errors.New("remedy refused")
		})
		if err := h.Server.PauseAs("proj:epic-a/01", events.IterationError, "boom"); err != nil {
			t.Fatal(err)
		}
		waitRecoveryState(t, h, wire.RecoveryPending)
		close(release)
		waitRecoveryState(t, h, wire.RecoveryEscalated)
	})
	t.Run("cleared when the hold expires", func(t *testing.T) {
		release := make(chan struct{})
		h, _ := startNotifyRecovery(t, 300*time.Millisecond, func(recovery.Failure, recovery.Verbs) error {
			<-release
			return nil
		})
		// Registered after the server, so it runs before the server's
		// cleanup waits for this remedy to end.
		t.Cleanup(func() { close(release) })
		if err := h.Server.PauseAs("proj:epic-a/01", events.IterationError, "boom"); err != nil {
			t.Fatal(err)
		}
		waitRecoveryState(t, h, "")
	})
}

func TestRecoveryState_FromInvestigations(t *testing.T) {
	t.Parallel()
	inv := func(status string) wire.TicketInfo {
		return wire.TicketInfo{Address: "p:e/01a", Type: "investigate", Status: status, Parent: "p:e/01"}
	}
	other := wire.TicketInfo{Address: "p:e/01b", Type: "implement", Status: "claimed", Parent: "p:e/01"}
	for name, tc := range map[string]struct {
		held string
		all  []wire.TicketInfo
		want string
	}{
		"none":              {"", []wire.TicketInfo{other}, ""},
		"open":              {"", []wire.TicketInfo{inv("open")}, wire.RecoveryPending},
		"claimed":           {"", []wire.TicketInfo{inv("claimed")}, wire.RecoveryPending},
		"paused":            {"", []wire.TicketInfo{inv("needs-repair")}, wire.RecoveryEscalated},
		"landed":            {"", []wire.TicketInfo{inv("done")}, ""},
		"open beats paused": {"", []wire.TicketInfo{inv("needs-answer"), inv("claimed")}, wire.RecoveryPending},
		"hold wins":         {wire.RecoveryEscalated, []wire.TicketInfo{inv("claimed")}, wire.RecoveryEscalated},
	} {
		if got := ticketwrite.RecoveryState(tc.held, "p:e/01", tc.all); got != tc.want {
			t.Errorf("%s: state = %q; want %q", name, got, tc.want)
		}
	}
}

// The investigation's own launch fails here (no herdr), which pauses it: that
// is recovery escalating. Its later merging leaves the pause's own state.
func TestRecoveryNotify_SnapshotFollowsTheInvestigation(t *testing.T) {
	t.Parallel()
	unmatched := recovery.Entry{ID: "TEST", Type: events.Paused, Kind: events.Spinning, Executor: recovery.ExecutorRule, Enabled: true}
	h, _ := startNotifyRecoveryWith(t, time.Minute, unmatched)
	if err := h.Server.PauseAs("proj:epic-a/01", events.IterationError, "boom"); err != nil {
		t.Fatal(err)
	}
	waitRecoveryState(t, h, wire.RecoveryEscalated)
	child := filepath.Join(h.TicketStore, "proj", "epic-a", "issues", "01a-investigate.md")
	if err := schema.UpdateTicket(child, func(tk *schema.Ticket) { tk.Status = schema.StatusDone }); err != nil {
		t.Fatal(err)
	}
	waitRecoveryState(t, h, "")
}

func TestRecoveryNotify_RecoveredPauseSendsNothingAndIsCounted(t *testing.T) {
	t.Parallel()
	done := make(chan struct{})
	var h *servertest.Harness
	h, sent := startNotifyRecovery(t, time.Minute, func(recovery.Failure, recovery.Verbs) error {
		resume(t, h)
		close(done)
		return nil
	})
	if err := h.Server.PauseAs("proj:epic-a/01", events.IterationError, "boom"); err != nil {
		t.Fatal(err)
	}
	<-done
	time.Sleep(1500 * time.Millisecond) // a wrongly sent message would show by now
	if got := pauseMessages(sent()); len(got) != 0 {
		t.Fatalf("a recovered pause sent %v", got)
	}
	if n := srvrecovery.RecoveredCount(filepath.Join(h.TicketStore, "proj"), "epic-a"); n != 1 {
		t.Errorf("recovered count = %d, want 1", n)
	}
}

// A pause racing a merge finds the ticket done: the pause is refused and logged,
// and no chat message or recovery follows. The caller sees no error, since a
// done ticket has nothing left to pause.
func TestRecoveryNotify_PauseOfDoneTicketIsRefusedAndLogged(t *testing.T) {
	t.Parallel()
	h, sent := startNotifyRecovery(t, time.Minute, func(recovery.Failure, recovery.Verbs) error {
		t.Error("recovery ran for a refused pause")
		return nil
	})
	path := filepath.Join(h.TicketStore, "proj", "epic-a", "issues", "01-first.md")
	if err := schema.UpdateTicket(path, func(tk *schema.Ticket) { tk.Status = schema.StatusDone }); err != nil {
		t.Fatal(err)
	}
	if err := h.Server.PauseAs("proj:epic-a/01", events.IterationError, "boom"); err != nil {
		t.Fatalf("PauseTicket = %v, want nil", err)
	}
	time.Sleep(1500 * time.Millisecond) // a wrongly sent message would show by now
	if got := pauseMessages(sent()); len(got) != 0 {
		t.Errorf("a refused pause sent %v", got)
	}
	raw, _ := os.ReadFile(path)
	if tk, err := schema.ParseTicketFromRaw(string(raw), path); err != nil || tk.Status != schema.StatusDone {
		t.Errorf("ticket = %+v (%v), want still done", tk, err)
	}
	log, _ := os.ReadFile(server.LogPath(h.StateDir))
	if !strings.Contains(string(log), "proj:epic-a/01") || !strings.Contains(string(log), "done") {
		t.Errorf("server log has no refusal for proj:epic-a/01:\n%s", log)
	}
}

func TestRecoveryNotify_FailedRemedySendsOneMessageNamingTheEntry(t *testing.T) {
	t.Parallel()
	h, sent := startNotifyRecovery(t, time.Minute, func(recovery.Failure, recovery.Verbs) error {
		return errors.New("remedy refused")
	})
	if err := h.Server.PauseAs("proj:epic-a/01", events.IterationError, "boom"); err != nil {
		t.Fatal(err)
	}
	got := waitPauseMessages(t, sent, events.IterationError)
	if len(got) != 1 || !strings.Contains(got[0], "Automatic recovery gave up. boom") || strings.Contains(got[0], "TEST") {
		t.Fatalf("sends = %v, want one escalation with the original reason and no entry id", got)
	}
}

func TestRecoveryNotify_OkRemedyThatLeavesTheTicketPausedSendsTheMessage(t *testing.T) {
	t.Parallel()
	h, sent := startNotifyRecovery(t, time.Minute, func(recovery.Failure, recovery.Verbs) error { return nil })
	if err := h.Server.PauseAs("proj:epic-a/01", events.IterationError, "boom"); err != nil {
		t.Fatal(err)
	}
	got := waitPauseMessages(t, sent, events.IterationError)
	if len(got) != 1 || !strings.Contains(got[0], "Automatic recovery gave up. boom") || strings.Contains(got[0], "TEST") {
		t.Fatalf("sends = %v, want one escalation with the original reason and no entry id", got)
	}
}

func TestRecoveryNotify_RecognizedPauseStillNotifiesAndIsNotCounted(t *testing.T) {
	t.Parallel()
	entries := recovery.Default().Entries
	r1 := entries[slices.IndexFunc(entries, func(e recovery.Entry) bool { return e.ID == "R1" })]
	h, sent := startNotifyRecoveryWith(t, time.Minute, r1)
	if err := h.Server.PauseAs("proj:epic-a/01", events.Spinning, "paused and re-claimed 3 times within 5m0s"); err != nil {
		t.Fatal(err)
	}
	if got := waitPauseMessages(t, sent, events.Spinning); len(got) != 1 {
		t.Fatalf("sends = %v, want the spinning pause message", got)
	}
	if n := srvrecovery.RecoveredCount(filepath.Join(h.TicketStore, "proj"), "epic-a"); n != 0 {
		t.Errorf("recovered count = %d, want 0", n)
	}
}

// escalationMessages are the sends that escalate a recovery.
func escalationMessages(sent []string) []string {
	var out []string
	for _, b := range sent {
		if strings.Contains(b, "Escalated") {
			out = append(out, b)
		}
	}
	return out
}

func TestRecoveryNotify_EveryEscalationSendsOneMessageNamingTheEntryAndTheReport(t *testing.T) {
	t.Parallel()
	rule := func(remedy recovery.Remedy) recovery.Entry {
		return recovery.Entry{
			ID: "TEST", Type: events.Paused, Kind: events.IterationError,
			Executor: recovery.ExecutorRule, Authority: recovery.AuthorityLow, Enabled: true, Remedy: remedy,
		}
	}
	ok := func(recovery.Failure, recovery.Verbs) error { return nil }
	person := rule(nil)
	person.Executor = recovery.ExecutorPerson
	unmatched := rule(ok)
	unmatched.Kind = events.Spinning
	for _, tc := range []struct {
		name  string
		entry recovery.Entry
		setup func(t *testing.T, h *servertest.Harness)
		want  string
	}{
		{"guard rail", rule(ok), func(t *testing.T, h *servertest.Harness) {
			ev := applied(events.IterationError)
			ev.Ticket = "01"
			if err := runlog.AppendEvent(filepath.Join(h.TicketStore, "proj"), "epic-a", ev); err != nil {
				t.Fatal(err)
			}
		}, "TEST"},
		{"person entry", person, nil, "TEST"},
		{"failed investigation", unmatched, func(t *testing.T, h *servertest.Harness) {
			// A map epic refuses the investigate ticket's queueing.
			testutil.WriteFile(t, filepath.Join(h.TicketStore, "proj", "epic-a"), "ticket.md", "---\nkind: map\nstatus: open\n---\n# map\n")
		}, "no match"},
		{"failed held remedy", rule(func(recovery.Failure, recovery.Verbs) error { return errors.New("remedy refused") }), nil, "TEST"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, sent := startNotifyRecoveryWith(t, time.Minute, tc.entry)
			if tc.setup != nil {
				tc.setup(t, h)
			}
			if err := h.Server.PauseAs("proj:epic-a/01", events.IterationError, "boom"); err != nil {
				t.Fatal(err)
			}
			servertest.Poll(10*time.Second, func() bool { return len(escalationMessages(sent())) > 0 })
			time.Sleep(1500 * time.Millisecond) // a wrong second message would show by now
			got := escalationMessages(sent())
			if len(got) != 1 || !strings.Contains(got[0], "Automatic recovery gave up.") {
				t.Fatalf("sends = %v, want one escalation", got)
			}
			for _, leak := range []string{"entry:", "report:", "01-first.md", "TEST"} {
				if strings.Contains(got[0], leak) {
					t.Fatalf("escalation %q shows %q, which belongs in the run log", got[0], leak)
				}
			}
		})
	}
}

func TestRecovery_AgentEntryMatchIsRecordedWithItsSignatureBeforeTheInvestigation(t *testing.T) {
	t.Parallel()
	entry := recovery.Entry{ID: "AGENT", Type: events.Paused, Kind: events.IterationError, Executor: recovery.ExecutorAgent, Enabled: true}
	h, _ := startNotifyRecoveryWith(t, time.Minute, entry)
	if err := h.Server.PauseAs("proj:epic-a/01", events.IterationError, "boom"); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(h.TicketStore, "proj")
	var log []runlog.Event
	appliedAt := func() int {
		return slices.IndexFunc(log, func(ev runlog.Event) bool { return events.Type(ev.Type) == events.RecoveryApplied })
	}
	servertest.WaitFor(t, 10*time.Second, "recovery-applied", func() bool {
		log, _, _ = runlog.ReadEvents(dir, "epic-a")
		return appliedAt() >= 0
	})
	matchedAt := slices.IndexFunc(log, func(ev runlog.Event) bool { return events.Type(ev.Type) == events.RecoveryMatched })
	if matchedAt < 0 || matchedAt > appliedAt() {
		t.Fatalf("log = %+v, want recovery-matched before recovery-applied", log)
	}
	if m := log[matchedAt]; m.Reason != "AGENT" || m.Signature != entry.Signature() {
		t.Errorf("matched = %+v, want entry AGENT with signature %q", m, entry.Signature())
	}
}

func TestRecoveryNotify_SlowRecoverySendsTheOriginalPauseAfterTheHold(t *testing.T) {
	t.Parallel()
	release := make(chan struct{})
	h, sent := startNotifyRecovery(t, 200*time.Millisecond, func(recovery.Failure, recovery.Verbs) error {
		<-release
		return nil
	})
	// Registered after the server, so it runs before the server's cleanup
	// waits for this remedy to end.
	t.Cleanup(func() { close(release) })
	if err := h.Server.PauseAs("proj:epic-a/01", events.IterationError, "boom"); err != nil {
		t.Fatal(err)
	}
	var got []string
	servertest.Poll(10*time.Second, func() bool {
		got = pauseMessages(sent())
		return len(got) > 0
	})
	if len(got) != 1 || !strings.Contains(got[0], "boom") {
		t.Fatalf("sends = %v, want the original pause once the hold expired", got)
	}
}
