package merge_test

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/server/wire"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicstamp"
)

// stashMergeFixture pauses the epic on a dirty trunk: the branch adds same.txt,
// and main's checkout holds a different untracked same.txt. late.txt is not
// dirty yet, so the pause does not name it.
func stashMergeFixture(t *testing.T) *schedFixture {
	t.Helper()
	return stashMergeFixtureWith(t, func(*schedFixture, *servertest.Turn) {})
}

// stashMergeFixtureWith is stashMergeFixture whose agent also runs conflictTurn
// for every prompt except the epic's first ticket, such as the trunk-conflict
// ticket a stash-merge opens.
func stashMergeFixtureWith(t *testing.T, conflictTurn func(f *schedFixture, p *servertest.Turn)) *schedFixture {
	t.Helper()
	f := newSchedFixture(t, map[string]servertest.TicketOpts{"01": {}}, func(f *schedFixture, p *servertest.Turn, _ string) {
		if p.Address != "proj:"+schedEpic+"/01" {
			// The trunk-conflict ticket a stash-merge opens may be picked up too; it has nothing to commit by default.
			conflictTurn(f, p)
			return
		}
		testutil.WriteFile(t, p.Cwd, "same.txt", "branch")
		testutil.WriteFile(t, p.Cwd, "late.txt", "branch")
		testutil.CommitAll(t, p.Cwd, "work")
		testutil.WriteFile(t, f.Repo, "same.txt", "local")
	}, func(c *server.Config) { c.WebAddr = "127.0.0.1:0" })
	servertest.WriteTicketWith(t, f.Store, "proj", "waiter", "01", "t", servertest.TicketOpts{})
	waiterMD := "---\nstatus: open\nblocked_by: [" + schedEpic + "]\n---\n"
	if err := os.WriteFile(filepath.Join(f.Store, "proj", "waiter", "ticket.md"), []byte(waiterMD), 0o644); err != nil {
		t.Fatal(err)
	}
	f.PauseRoot(t)
	return f
}

func (f *schedFixture) webStashMerge(t *testing.T, state string) (int, string) {
	t.Helper()
	hs, err := f.H.Client.Handshake(t.Context())
	if err != nil || hs.WebURL == "" {
		t.Fatalf("handshake web_url = %q (err %v)", hs.WebURL, err)
	}
	cookie := servertest.Login(t, f.H.StateDir, hs.WebURL)
	body := `{"address":"proj:` + schedEpic + `","state":"` + state + `"}`
	return servertest.WebPostJSON(t, hs.WebURL+"/v1/epics/stash-merge", body, cookie, "", servertest.JSONPost(hs.WebURL))
}

// Large: a stale click could still touch the trunk, which needs the web API and a real dirty trunk.
func TestStashMerge_WebRefusesAStaleTokenAndTouchesNothing(t *testing.T) {
	t.Parallel()
	f := stashMergeFixture(t)
	main := f.Git(t, "rev-parse", "main")

	code, body := f.webStashMerge(t, string(wire.EpicStateRunning))

	if code != http.StatusOK || servertest.ReasonOf(t, body) != wire.ReasonStale {
		t.Errorf("stale state = %d %s, want the stale refusal", code, body)
	}
	if got := f.Git(t, "rev-parse", "main"); got != main {
		t.Errorf("main moved to %s", got)
	}
	if got := f.read(t, "same.txt"); got != "local" {
		t.Errorf("same.txt = %q, want the local edit", got)
	}
	if refs := f.backupRefs(t); len(refs) != 0 {
		t.Errorf("backup refs = %v, want none", refs)
	}
}

// The Epics card sends the list state, which names a merge-blocked epic "merge-blocked"
// where the Epic page's EpicState says paused.
// Large: the card's blocked state could be refused, which needs a real paused epic.
func TestStashMerge_AcceptsTheCardsMergeBlockedState(t *testing.T) {
	t.Parallel()
	f := stashMergeFixture(t)

	code, body := f.webStashMerge(t, string(wire.EpicListMergeBlocked))

	if code != http.StatusOK || servertest.ReasonOf(t, body) != "" {
		t.Errorf("stash-merge from a card = %d %s, want it accepted", code, body)
	}
}

// Large: a clash at click time could lose the local file, which needs a real dirty trunk and a real merge.
func TestStashMerge_LeavesMarkersUncommittedAndBacksUpAFileThatClashesAtClickTime(t *testing.T) {
	t.Parallel()
	f := stashMergeFixture(t)
	// Dirty only now: the pause did not list it.
	testutil.WriteFile(t, f.Repo, "late.txt", "local late")

	code, body := f.webStashMerge(t, string(wire.EpicStatePaused))

	if code != http.StatusOK || servertest.ReasonOf(t, body) != "" {
		t.Fatalf("stash-merge = %d %s", code, body)
	}
	if got, want := f.Git(t, "rev-parse", "main"), f.Git(t, "rev-parse", schedEpic); got != want {
		t.Errorf("main at %s, want the feature branch tip %s", got, want)
	}
	for _, name := range []string{"same.txt", "late.txt"} {
		if got := f.read(t, name); !strings.Contains(got, "<<<<<<<") {
			t.Errorf("%s = %q, want conflict markers", name, got)
		}
	}
	if got := f.Git(t, "log", "--format=%s", "-1", "main"); strings.Contains(got, "gx backup") {
		t.Errorf("main's tip is the backup commit: %q", got)
	}
	refs := f.backupRefs(t)
	if len(refs) != 1 {
		t.Fatalf("backup refs = %v, want one", refs)
	}
	if got := f.Git(t, "show", refs[0]+":late.txt"); got != "local late" {
		t.Errorf("backup late.txt = %q, want the local content", got)
	}
	if got := f.Git(t, "show", refs[0]+":same.txt"); got != "local" {
		t.Errorf("backup same.txt = %q, want the local content", got)
	}

	// A top-level trunk-conflict ticket in the root epic names the ref and files.
	ticket := f.TicketFile(t, "02")
	md := servertest.ReadFile(t, ticket)
	// Not "status: open": the queue may have claimed the ticket by the time it is read.
	for _, want := range []string{"type: trunk-conflict", refs[0], "same.txt", "late.txt"} {
		if !strings.Contains(md, want) {
			t.Errorf("trunk-conflict ticket lacks %q:\n%s", want, md)
		}
	}
	if strings.Contains(md, "parent:") {
		t.Errorf("trunk-conflict ticket has a parent:\n%s", md)
	}
	if !strings.Contains(body, `"trunk_conflict":"proj:`+schedEpic+`/02"`) {
		t.Errorf("result %s does not name the ticket", body)
	}
}

// Large: the backup could go unrecorded or the root could merge, which needs a real dirty trunk and a real merge.
func TestStashMerge_RecordsTheBackupOnTheRootAndTheRunLogAndKeepsTheRootUnmerged(t *testing.T) {
	t.Parallel()
	f := stashMergeFixture(t)

	res, err := f.H.Client.Tickets.EpicStashMerge(context.Background(), "proj:"+schedEpic)
	if err != nil || res.Refused {
		t.Fatalf("stash-merge = %+v, %v", res, err)
	}

	refs := f.backupRefs(t)
	if len(refs) != 1 {
		t.Fatalf("backup refs = %v, want one", refs)
	}
	epic := tickets.LoadEpicTicketMD(filepath.Join(f.Store, "proj", schedEpic))
	if epic.TrunkConflictBackup != refs[0] || !slices.Equal(epic.TrunkConflictFiles, []string{"same.txt"}) || epic.TrunkFastForwardedAt.IsZero() {
		t.Errorf("epic fields = %q %v %v", epic.TrunkConflictBackup, epic.TrunkConflictFiles, epic.TrunkFastForwardedAt)
	}
	if !epic.MergedAt.IsZero() || !epic.CompletedAt.IsZero() {
		t.Errorf("merged_at %v, completed_at %v, want both unset", epic.MergedAt, epic.CompletedAt)
	}
	if md := f.EpicMD(t); strings.Contains(md, "land_block") {
		t.Errorf("the dirty-trunk pause is still stored:\n%s", md)
	}
	f.AssertRootQueued(t)

	log, _, err := runlog.ReadEvents(filepath.Join(f.Store, "proj"), schedEpic)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(log, func(ev runlog.Event) bool { return events.Type(ev.Type) == events.TrunkConflictOpened })
	if i < 0 || log[i].BackupRef != refs[0] || log[i].Reason != "same.txt" {
		t.Errorf("run log = %+v, want a trunk-conflict-opened event naming the ref and files", log)
	}

	// The dependent epic still waits for the merge.
	list, err := f.H.Client.Reads.Epics(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range list.Epics {
		if row.Name == "waiter" && (len(row.Blockers) != 1 || row.Blockers[0].Address != "proj:"+schedEpic) {
			t.Errorf("waiter blockers = %+v, want [proj:%s]", row.Blockers, schedEpic)
		}
	}
}

// Large: a commit added after the pause could be left out, which needs a real branch and a real merge.
func TestStashMerge_SquashesACommitAddedAfterThePause(t *testing.T) {
	t.Parallel()
	f := stashMergeFixture(t)
	main := f.Git(t, "rev-parse", "main")
	dir := filepath.Join(t.TempDir(), "late")
	f.Git(t, "worktree", "add", "--force", dir, schedEpic)
	testutil.WriteFile(t, dir, "second.txt", "second")
	testutil.CommitAll(t, dir, "second")
	tip := f.Git(t, "rev-parse", schedEpic)

	res, err := f.H.Client.Tickets.EpicStashMerge(context.Background(), "proj:"+schedEpic)
	if err != nil || res.Refused || res.TrunkConflict == "" {
		t.Fatalf("stash-merge = %+v, %v; want a trunk-conflict ticket", res, err)
	}

	if got := f.commitsIn(t, strings.TrimSpace(main)+"..main"); got != "1" {
		t.Errorf("new commits on main = %s, want 1", got)
	}
	if got := f.Git(t, "rev-parse", "refs/gx/squashed/"+schedEpic); got != tip {
		t.Errorf("saved tip = %s, want %s", got, tip)
	}
}

// Large: a pr epic could be stash-merged, which needs a real epic and a real trunk.
func TestStashMerge_RefusesAnEpicWithAPullRequestAndTouchesNothing(t *testing.T) {
	t.Parallel()
	f := stashMergeFixture(t)
	if err := epicstamp.StampEpicFields(filepath.Join(f.Store, "proj", schedEpic), map[string]any{"pr_number": 5, "pr_url": "https://github.com/o/r/pull/5"}); err != nil {
		t.Fatal(err)
	}
	f.H.Server.Rescan()
	main, branch := f.Git(t, "rev-parse", "main"), f.Git(t, "rev-parse", schedEpic)

	res, err := f.H.Client.Tickets.EpicStashMerge(context.Background(), "proj:"+schedEpic)

	if err != nil || res.Reason != wire.ReasonHasPR || !strings.Contains(res.Message, "#5") {
		t.Errorf("stash-merge = %+v, %v, want the has-pr refusal naming PR #5", res, err)
	}
	if got := f.Git(t, "rev-parse", "main"); got != main {
		t.Errorf("main moved to %s", got)
	}
	if got := f.Git(t, "rev-parse", schedEpic); got != branch {
		t.Errorf("epic branch moved to %s", got)
	}
	if got := f.read(t, "same.txt"); got != "local" {
		t.Errorf("same.txt = %q, want the local edit", got)
	}
	if refs := f.backupRefs(t); len(refs) != 0 {
		t.Errorf("backup refs = %v, want none", refs)
	}
	if got := f.Git(t, "for-each-ref", "refs/gx/squashed/"); got != "" {
		t.Errorf("squashed refs = %q, want none", got)
	}
	if got := tickets.LoadEpicTicketMD(filepath.Join(f.Store, "proj", schedEpic)).MergeBlockKind; got != string(events.DirtyTrunk) {
		t.Errorf("stored block = %q, want dirty-trunk kept", got)
	}
}

// Large: an epic that merged normally could miss the not-dirty-trunk refusal, which needs a real run to merge it.
func TestStashMerge_RefusesAnEpicThatIsNotPausedOnADirtyTrunk(t *testing.T) {
	t.Parallel()
	f := newSchedFixture(t, map[string]servertest.TicketOpts{"01": {}}, func(_ *schedFixture, p *servertest.Turn, _ string) {
		commitFiles(t, p, "a.txt")
	})
	f.runEpic(t, wire.EventRootCompleted)

	res, err := f.H.Client.Tickets.EpicStashMerge(context.Background(), "proj:"+schedEpic)

	if err != nil || res.Reason != wire.ReasonNotDirtyTrunk {
		t.Errorf("stash-merge = %+v, %v, want the not-dirty-trunk refusal", res, err)
	}
}
