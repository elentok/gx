package promotetest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/chatdrafts"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/tickets/promotecopy"
)

// retryRig is a Design with an image and a live session, in the workspace
// "Other", whose promote will fail to create until disarm.
type retryRig struct {
	promoteFixture
	hooks  string
	disarm func()
}

func startRetry(t *testing.T) retryRig {
	t.Helper()
	return startHooked(t, chatdrafts.HookPromoteCreateFail)
}

// startHooked is startRetry with the given promote hook armed instead.
func startHooked(t *testing.T, hook string) retryRig {
	t.Helper()
	hooks := t.TempDir()
	disarm := armHook(t, hooks, hook)
	f := startPromoteWith(t, "the idea", nil, func(c *server.Config) { c.ForkHookDir = hooks })
	if _, err := f.H.Client.Admin.CreateWorkspace(f.Ctx, "Other"); err != nil {
		t.Fatal(err)
	}
	if err := f.H.Server.Workspaces().SetMember("proj:idea", "Other"); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(f.mapDir, "images"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(f.mapDir, "images", "shot.png"), "png")
	return retryRig{promoteFixture: f, hooks: hooks, disarm: disarm}
}

func (f retryRig) retry(t *testing.T) (wire.SessionResult, error) {
	t.Helper()
	return f.H.Client.Sessions.RetryPromoteDesign(f.Ctx, ops.DesignRetryPromoteRequest{Epic: "proj:idea"})
}

// leftover writes the map folder back with the given map file, as a removal that
// did not finish leaves it.
func (f retryRig) leftover(t *testing.T, ticket []byte) string {
	t.Helper()
	if err := os.MkdirAll(f.mapDir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(f.mapDir, "ticket.md")
	writeFile(t, path, string(ticket))
	return path
}

func (f retryRig) mapFile(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(f.mapDir, "ticket.md"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// waitChanged waits for a ticket-changed event of proj:idea after which ok holds.
func waitChanged(t *testing.T, events <-chan wire.Event, ok func() bool) {
	t.Helper()
	timeout := time.After(10 * time.Second)
	for {
		select {
		case e := <-events:
			if e.Type == wire.EventTicketChanged && e.Address == "proj:idea" && ok() {
				return
			}
		case <-timeout:
			t.Fatal("no ticket-changed event for proj:idea in the wanted state")
		}
	}
}

func (f retryRig) assertUnfinishedAnswer(t *testing.T, res wire.SessionResult, err error) {
	t.Helper()
	if err != nil || res.Refused || res.EpicCreated || res.Reason != ops.ReasonPromoteDesignDeleted {
		t.Fatalf("retry = %+v, %v, want an unfinished promote", res, err)
	}
	if rows := f.unfinished(t); len(rows) != 1 || rows[0].Address != "proj:idea" || rows[0].Error == "" || !strings.Contains(res.Message, rows[0].Error) {
		t.Errorf("rows = %+v, want one of proj:idea with the error of %q", rows, res.Message)
	}
	if _, err := os.Stat(filepath.Join(f.project, ".promotes", "idea")); err != nil {
		t.Errorf("copy: %v", err)
	}
}

func TestRetryThatFailsKeepsTheRowAndTheCopy(t *testing.T) {
	f := startRetry(t)
	f.promoteUnfinished(t, "proj:idea")
	events := rigs.EventStream(t, f.H)

	res, err := f.retry(t)
	f.assertUnfinishedAnswer(t, res, err)
	waitChanged(t, events, func() bool { return len(f.unfinished(t)) == 1 })
}

func TestDeleteIsRefusedWhileThePromoteIsUnfinished(t *testing.T) {
	f := startRetry(t)
	ticket := f.mapFile(t)
	f.promoteUnfinished(t, "proj:idea")
	path := f.leftover(t, ticket)
	var d wire.EpicDetail
	servertest.WaitFor(t, 10*time.Second, "the leftover Design's detail", func() bool {
		var err error
		d, err = f.H.Client.Reads.EpicDetail(f.Ctx, "proj:idea")
		return err == nil
	})
	if d.Deletable {
		t.Error("deletable = true while a copy exists")
	}

	res, err := f.H.Client.Sessions.DeleteDesign(f.Ctx, wire.DesignDeleteRequest{Epic: "proj:idea"})
	copyDir := promotecopy.Dir(f.project, "idea")
	if err != nil || !res.Refused || res.Reason != ops.ReasonPromoteUnfinished || !strings.Contains(res.Message, copyDir) {
		t.Errorf("delete = %+v, %v, want a refusal naming %s", res, err, copyDir)
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("map file: %v", err)
	}
	if rows := f.unfinished(t); len(rows) != 1 {
		t.Errorf("rows = %+v, want one", rows)
	}
	if _, err := promotecopy.Read(f.project, "idea"); err != nil {
		t.Errorf("copy: %v", err)
	}
}

func TestRetryThatCannotRemoveTheLeftoverKeepsTheRow(t *testing.T) {
	f := startRetry(t)
	ticket := f.mapFile(t)
	f.promoteUnfinished(t, "proj:idea")
	f.disarm()
	f.leftover(t, ticket)
	locked := filepath.Join(f.mapDir, "locked")
	if err := os.MkdirAll(locked, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(locked, "file"), "x")
	if err := os.Chmod(locked, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })

	res, err := f.retry(t)
	f.assertUnfinishedAnswer(t, res, err)
}

func TestRetryMakesTheInitiative(t *testing.T) {
	f := startRetry(t)
	ticket := f.mapFile(t)
	f.promoteUnfinished(t, "proj:idea")
	f.leftover(t, ticket)
	disarmHold := armHook(t, f.hooks, chatdrafts.HookPromoteHoldRemoved)
	f.disarm()
	events := rigs.EventStream(t, f.H)

	var res wire.SessionResult
	var err error
	done := make(chan struct{})
	go func() {
		defer close(done)
		res, err = f.retry(t)
	}()
	servertest.WaitFor(t, 10*time.Second, "the leftover map folder to go", func() bool {
		_, err := os.Stat(f.mapDir)
		return os.IsNotExist(err)
	})
	if rows := f.unfinished(t); len(rows) != 1 {
		t.Errorf("rows while the retry runs = %+v, want one", rows)
	}
	disarmHold()
	<-done

	if err != nil || res.Refused || !res.EpicCreated || res.StartError != "" || res.Session == nil {
		t.Fatalf("retry = %+v, %v, want an Initiative with a session", res, err)
	}
	waitChanged(t, events, func() bool { return len(f.unfinished(t)) == 0 })
	text := f.initiative()
	for _, want := range []string{"the idea", "what we found"} {
		if !strings.Contains(text, want) {
			t.Errorf("Initiative lacks %q:\n%s", want, text)
		}
	}
	if got, err := os.ReadFile(filepath.Join(f.mapDir, "images", "shot.png")); err != nil || string(got) != "png" {
		t.Errorf("image = %q, %v", got, err)
	}
	if got := f.H.Server.Workspaces().Workspace("proj:idea"); got != "Other" {
		t.Errorf("workspace = %q, want Other", got)
	}
	if live := f.Live(t); len(live) != 1 || live[0].ID != res.Session.ID || live[0].ID == f.session {
		t.Errorf("live sessions = %+v, want only %+v", live, res.Session)
	}
	assertNoCopy(t, f.project)
	assertDetail(t, f.H, f.Base, true, res.Session.ID)

	if again, err := f.retry(t); err != nil || !again.Refused || again.Reason != ops.ReasonPromoteNothingToRetry {
		t.Errorf("second retry = %+v, %v, want nothing to retry", again, err)
	}
}

func TestTwoRetriesRunOneAttempt(t *testing.T) {
	f := startRetry(t)
	f.promoteUnfinished(t, "proj:idea")
	f.disarm()

	type answer struct {
		res wire.SessionResult
		err error
	}
	answers := make(chan answer, 2)
	for range 2 {
		go func() {
			res, err := f.retry(t)
			answers <- answer{res, err}
		}()
	}
	first, second := <-answers, <-answers

	live := f.Live(t)
	if len(live) != 1 {
		t.Fatalf("live sessions = %+v, want one", live)
	}
	started := 0
	for _, a := range []answer{first, second} {
		switch {
		case a.err == nil && a.res.Session != nil && a.res.Session.ID == live[0].ID:
			started++
		case a.err != nil || a.res.Reason != ops.ReasonPromoteNothingToRetry:
			t.Errorf("retry = %+v, %v, want the session or nothing to retry", a.res, a.err)
		}
	}
	if started == 0 {
		t.Error("no retry answered with the session")
	}
}

func TestRetryWithNothingUnfinishedIsRefused(t *testing.T) {
	f := retryRig{promoteFixture: startPromote(t)}
	before := f.state(t)

	res, err := f.retry(t)
	if err != nil || !res.Refused || res.Reason != ops.ReasonPromoteNothingToRetry {
		t.Errorf("retry = %+v, %v, want nothing to retry", res, err)
	}
	f.assertUnchanged(t, before)
}

func TestRetryNeverDiscardsAChartedLeftover(t *testing.T) {
	cases := map[string]func(t *testing.T, f retryRig){
		"destination": func(t *testing.T, f retryRig) {
			appendTo(t, filepath.Join(f.mapDir, "ticket.md"), "\n## Destination\n\nthere\n")
		},
		"ticket": func(t *testing.T, f retryRig) {
			servertest.WriteTicket(t, filepath.Dir(f.project), "proj", "idea", "01", "first", "")
		},
	}
	for name, chart := range cases {
		t.Run(name, func(t *testing.T) {
			f := startRetry(t)
			ticket := f.mapFile(t)
			f.promoteUnfinished(t, "proj:idea")
			path := f.leftover(t, ticket)
			chart(t, f)
			f.disarm()
			before := f.mapFile(t)

			res, err := f.retry(t)
			if err != nil || !res.Refused || res.Reason != wire.ReasonDesignNotUncharted {
				t.Fatalf("retry = %+v, %v, want a charted refusal", res, err)
			}
			if after, err := os.ReadFile(path); err != nil || string(after) != string(before) {
				t.Errorf("map file = %q, %v, want it unchanged", after, err)
			}
			assertNoCopy(t, f.project)
			if rows := f.unfinished(t); len(rows) != 0 {
				t.Errorf("rows = %+v, want none", rows)
			}
			if d := f.detail(t); d.PromoteError != res.Message {
				t.Errorf("detail error = %q, want %q", d.PromoteError, res.Message)
			}
		})
	}
}

func TestRetryWithAFailedStartKeepsTheInitiative(t *testing.T) {
	hooks := t.TempDir()
	disarm := armHook(t, hooks, chatdrafts.HookPromoteCreateFail)
	h, base := startWithEpic(t, "map", "no-such-harness", func(c *server.Config) { c.ForkHookDir = hooks })
	res, err := h.Client.Sessions.PromoteDesign(t.Context(), ops.DesignPromoteRequest{Epic: "proj:idea", Findings: "what we found"})
	if err != nil || res.Reason != ops.ReasonPromoteDesignDeleted {
		t.Fatalf("promote = %+v, %v, want an unfinished promote", res, err)
	}
	disarm()

	res, err = h.Client.Sessions.RetryPromoteDesign(t.Context(), ops.DesignRetryPromoteRequest{Epic: "proj:idea"})
	if err != nil || res.Refused || !res.EpicCreated || res.StartError == "" {
		t.Fatalf("retry = %+v, %v, want a failed start", res, err)
	}
	assertDetail(t, h, base, true, "")
}
