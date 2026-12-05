package promotetest

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/chatdrafts"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/tickets/promotecopy"
)

// restart restarts the server and follows its new web address.
func (f *promoteFixture) restart(t *testing.T) {
	t.Helper()
	f.H.Restart(t)
	hs, err := f.H.Client.Handshake(f.Ctx)
	if err != nil {
		t.Fatal(err)
	}
	f.Base = hs.WebURL
}

// halt promotes proj:idea and leaves it as a crash after the removal would.
func (f retryRig) halt(t *testing.T) {
	t.Helper()
	res, err := f.promote(t, "proj:idea", "what we found")
	if err != nil || res.Refused || res.EpicCreated {
		t.Fatalf("halted promote = %+v, %v", res, err)
	}
	if _, err := os.Stat(f.mapDir); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("map folder after a halted promote: %v", err)
	}
	if ok, err := promotecopy.Exists(f.project, "idea"); !ok || err != nil {
		t.Fatalf("copy after a halted promote = %v, %v", ok, err)
	}
	if rows := f.unfinished(t); len(rows) != 0 {
		t.Errorf("rows = %+v, want no recorded failure", rows)
	}
}

// saveCopy writes the saved copy a promote of proj:idea leaves when it is cut.
func (f promoteFixture) saveCopy(t *testing.T, images ...string) {
	t.Helper()
	c := promotecopy.Copy{Name: "idea", Body: "the idea\n", Findings: "what we found", Unfinished: true}
	if err := promotecopy.Save(f.project, c, images); err != nil {
		t.Fatal(err)
	}
}

// awaitCopyGone waits for the finish at start, which runs after Restart returns.
func (f promoteFixture) awaitCopyGone(t *testing.T) {
	t.Helper()
	if !servertest.Poll(10*time.Second, func() bool {
		ok, err := promotecopy.Exists(f.project, "idea")
		return !ok && err == nil
	}) {
		t.Fatal("the copy is still there after the restart")
	}
}

func (f promoteFixture) assertFile(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(got), want) {
		t.Errorf("%s = %q, %v, want %q", path, got, err, want)
	}
}

func TestStartFinishesAHaltedPromote(t *testing.T) {
	f := startHooked(t, chatdrafts.HookPromoteHalt)
	f.halt(t)

	f.restart(t)
	f.awaitCopyGone(t)

	made := f.initiative()
	if !strings.Contains(made, "the idea") || !strings.Contains(made, "what we found") {
		t.Errorf("initiative = %q, want the prompt and findings", made)
	}
	f.assertFile(t, filepath.Join(f.mapDir, "images", "shot.png"), "png")
	if live := f.Live(t); len(live) != 0 {
		t.Errorf("live sessions = %+v, want none", live)
	}
	f.H.Server.Rescan()
	if ws := f.H.Server.Workspaces().Workspace("proj:idea"); ws != "Other" {
		t.Errorf("workspace = %q, want Other", ws)
	}

	f.restart(t)
	f.H.Server.Rescan()
	if got := f.initiative(); got != made {
		t.Errorf("initiative after a second restart = %q, want %q", got, made)
	}
	if rows, live := f.unfinished(t), f.Live(t); len(rows) != 0 || len(live) != 0 {
		t.Errorf("after a second restart: rows = %+v, live = %+v", rows, live)
	}
}

func TestStartFinishesAPromoteCutBeforeTheStop(t *testing.T) {
	f := startPromote(t)
	f.saveCopy(t)

	f.restart(t)
	f.awaitCopyGone(t)

	if f.initiative() == "" {
		t.Error("no Initiative")
	}
	// The detail has no session to go to: the finish starts none.
	// Not assertDetail: the web login cannot be repeated on the new port.
	if d := f.detail(t); !d.NamesInitiative || d.PromoteSession != "" {
		t.Errorf("detail = %+v, want an Initiative and no session", d)
	}
	if live := f.Live(t); len(live) != 0 {
		t.Errorf("live sessions = %+v, want none: stopped and not resumed", live)
	}
	if _, err := os.Stat(f.worktree); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("design worktree: %v", err)
	}
}

func TestStartFinishesThePromotesBesideACorruptCopy(t *testing.T) {
	f := startPromote(t)
	f.saveCopy(t)
	// Sorts before "idea", so the start-up meets it first.
	broken := promotecopy.Dir(f.project, "broken")
	if err := os.MkdirAll(broken, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(broken, "copy.json"), "{")

	f.restart(t)
	<-f.H.Server.StartupDone()

	if f.initiative() == "" {
		t.Error("no Initiative from the good copy")
	}
	rows := f.unfinished(t)
	if len(rows) != 1 || rows[0].Address != "proj:broken" || rows[0].CopyPath != broken {
		t.Errorf("rows = %+v, want one for proj:broken", rows)
	}
	if ok, err := promotecopy.Exists(f.project, "broken"); !ok || err != nil {
		t.Errorf("corrupt copy = %v, %v, want it kept", ok, err)
	}
}

func TestStartOnlyRemovesTheCopyOfAMadeInitiative(t *testing.T) {
	f := startPromote(t)
	res, err := f.promote(t, "proj:idea", "what we found")
	if err != nil || !res.EpicCreated || res.Session == nil {
		t.Fatalf("promote = %+v, %v", res, err)
	}
	made := f.initiative()
	src := filepath.Join(t.TempDir(), "late.png")
	writeFile(t, src, "late bytes")
	f.saveCopy(t, src)

	f.restart(t)
	f.awaitCopyGone(t)

	if got := f.initiative(); got != made {
		t.Errorf("initiative = %q, want %q", got, made)
	}
	f.assertFile(t, filepath.Join(f.mapDir, "images", "late.png"), "late bytes")
	if live := f.Live(t); len(live) != 1 || live[0].ID != res.Session.ID {
		t.Errorf("live sessions = %+v, want only %s", live, res.Session.ID)
	}
}

func TestStartThatCannotFinishIsRetriedAtTheNextStart(t *testing.T) {
	f := startHooked(t, chatdrafts.HookPromoteHalt)
	f.halt(t)
	disarm := armHook(t, f.hooks, chatdrafts.HookPromoteCreateFail)

	f.restart(t)
	if !servertest.Poll(10*time.Second, func() bool { return len(f.unfinished(t)) == 1 }) {
		t.Fatalf("rows = %+v, want one unfinished promote", f.unfinished(t))
	}
	if ok, err := promotecopy.Exists(f.project, "idea"); !ok || err != nil {
		t.Errorf("copy = %v, %v, want it kept", ok, err)
	}

	disarm()
	f.restart(t)
	f.awaitCopyGone(t)
	if f.initiative() == "" {
		t.Error("no Initiative")
	}
	if rows := f.unfinished(t); len(rows) != 0 {
		t.Errorf("rows = %+v, want none", rows)
	}
}

func TestStartKeepsAMapChartedWhileDown(t *testing.T) {
	cases := map[string]func(t *testing.T, f promoteFixture){
		"destination": func(t *testing.T, f promoteFixture) {
			appendTo(t, filepath.Join(f.mapDir, "ticket.md"), "\n## Destination\n\nsomewhere\n")
		},
		"ticket": func(t *testing.T, f promoteFixture) {
			servertest.WriteTicket(t, filepath.Dir(f.project), "proj", "idea", "01", "first", "")
		},
	}
	for name, chart := range cases {
		t.Run(name, func(t *testing.T) {
			f := startPromote(t)
			branch := strings.TrimSpace(servertest.GitOut(t, f.worktree, "rev-parse", "--abbrev-ref", "HEAD"))
			if err := f.H.Stop(); err != nil {
				t.Fatal(err)
			}
			f.saveCopy(t)
			chart(t, f)

			f.restart(t)
			f.awaitCopyGone(t)

			if !servertest.Poll(10*time.Second, func() bool { return f.detail(t).PromoteError != "" }) {
				t.Error("no promote_error in the detail")
			}
			if f.initiative() != "" {
				t.Error("the map became an Initiative")
			}
			if _, err := os.Stat(filepath.Join(f.mapDir, "ticket.md")); err != nil {
				t.Errorf("map file: %v", err)
			}
			servertest.GitOut(t, f.worktree, "rev-parse", "--verify", branch)
			if live := f.Live(t); len(live) != 1 || live[0].ID != f.session {
				t.Errorf("live sessions = %+v, want %s kept", live, f.session)
			}
		})
	}
}
