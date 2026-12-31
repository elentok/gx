package cleanup_test

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/tickets"
)

// cleanRig is a server with a logged-in web page over repo.
type cleanRig struct {
	h      *servertest.Harness
	base   string
	cookie *http.Cookie
}

func startClean(t *testing.T, repo string, opts ...func(*server.Config)) cleanRig {
	t.Helper()
	if err := testutil.AgeRepo(repo); err != nil {
		t.Fatal(err)
	}
	store := t.TempDir()
	if err := servertest.WriteEpic(store, "proj", ""); err != nil {
		t.Fatal(err)
	}
	servertest.SetProjectRepo(t, store, "proj", repo)
	opts = append([]func(*server.Config){servertest.WithTestHolder(), func(c *server.Config) { c.WebAddr = "127.0.0.1:0" }}, opts...)
	h := servertest.StartWithStore(t, store, opts...)
	hs, err := h.Client.Handshake(context.Background())
	if err != nil || hs.WebURL == "" {
		t.Fatalf("handshake web_url = %q (err %v)", hs.WebURL, err)
	}
	return cleanRig{h: h, base: servertest.WebBase(hs.WebURL), cookie: servertest.Login(t, h.StateDir, hs.WebURL)}
}

func (r cleanRig) post(t *testing.T, path string, body any) (int, string) {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return servertest.WebPostJSON(t, r.base+path, string(b), r.cookie, "", map[string]string{"Origin": r.base, "Content-Type": "application/json"})
}

func (r cleanRig) list(t *testing.T) ops.CleanupList {
	t.Helper()
	list, err := r.h.Client.Reads.CleanupAll(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return list
}

// shown is the request for every part of the named rows, as the page shows them.
// A row is named by its ID or by the last element of its name.
func (r cleanRig) shown(t *testing.T, names ...string) ops.CleanupCleanRequest {
	t.Helper()
	var req ops.CleanupCleanRequest
	var rows []ops.CleanupRow
	if !testutil.Poll(30*time.Second, 50*time.Millisecond, func() bool {
		rows = r.list(t).Rows
		return len(rows) > 0
	}) {
		t.Fatal("the list never had rows")
	}
	for _, row := range rows {
		if !slices.Contains(names, filepath.Base(row.Name)) && !slices.Contains(names, row.ID) {
			continue
		}
		out := ops.CleanupCleanRow{ID: row.ID, Project: row.Project, Token: row.Token}
		for _, p := range row.Parts {
			out.Parts = append(out.Parts, ops.CleanupCleanPart{Kind: p.Kind, Name: p.Name, Token: p.Token})
		}
		req.Rows = append(req.Rows, out)
	}
	if len(req.Rows) != len(names) {
		t.Fatalf("rows = %+v, want %v", rows, names)
	}
	return req
}

// finished waits for the job to end and returns its result.
func (r cleanRig) finished(t *testing.T) ops.CleanupJob {
	t.Helper()
	var job ops.CleanupJob
	if !testutil.Poll(30*time.Second, 50*time.Millisecond, func() bool {
		if got := r.list(t).Job; got != nil {
			job = *got
			return !job.Running
		}
		return false
	}) {
		t.Fatalf("the job never finished: %+v", job)
	}
	return job
}

func stayed(job ops.CleanupJob) map[string]string {
	out := map[string]string{}
	for _, s := range job.Stayed {
		out[s.ID] = s.Reason
	}
	return out
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// unmergeLast takes main's last merge back, so a branch shown as safe no longer
// is, at the same commit.
func unmergeLast(t *testing.T, repo string) {
	t.Helper()
	gitIn(t, repo, "reset", "--hard", "HEAD~1")
}

func TestCleanupClean_RemovesTheNamedSafeWorktreesAndRefusesTheRest(t *testing.T) {
	repo := listRepo(t)
	dirtied := mergedWorktree(t, repo, "dirtied")
	clean := mergedWorktree(t, repo, "clean")
	unnamed := mergedWorktree(t, repo, "unnamed")
	chatted := mergedWorktree(t, repo, "chatted")
	mergedBranch(t, repo, "bare")
	r := startClean(t, repo)
	req := r.shown(t, "dirtied", "clean", "chatted", "bare")
	unmergeLast(t, repo)
	if err := os.WriteFile(filepath.Join(dirtied, "new.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	startChat(t, r.h, chatted)

	if code, body := r.post(t, "/v1/cleanup/clean", req); code != http.StatusOK {
		t.Fatalf("start = %d %s", code, body)
	}
	job := r.finished(t)

	if job.Total != 4 || job.Done != 4 || job.Removed != 1 {
		t.Errorf("job = %+v, want 4 of 4 with 1 removed", job)
	}
	want := map[string]string{
		"proj:worktree:dirtied": "Has uncommitted changes now",
		"proj:worktree:chatted": "A chat is live in its worktree",
		"proj:branch:bare":      "No longer proven merged",
	}
	got := stayed(job)
	for id, reason := range want {
		if got[id] != reason {
			t.Errorf("stayed[%s] = %q, want %q", id, got[id], reason)
		}
	}
	if len(got) != len(want) {
		t.Errorf("stayed = %v, want %v", got, want)
	}
	if exists(clean) || !exists(dirtied) || !exists(unnamed) || !exists(chatted) {
		t.Errorf("folders: clean %t, dirtied %t, unnamed %t, chatted %t",
			exists(clean), exists(dirtied), exists(unnamed), exists(chatted))
	}
}

// addOrigin gives repo a bare origin and pushes branches to it.
func addOrigin(t *testing.T, repo string, branches ...string) string {
	t.Helper()
	origin := t.TempDir()
	gitIn(t, origin, "init", "--bare")
	gitIn(t, repo, "remote", "add", "origin", origin)
	gitIn(t, repo, append([]string{"push", "origin"}, branches...)...)
	return origin
}

// mergedBranch is a safe branch with no worktree.
func mergedBranch(t *testing.T, repo, branch string) {
	t.Helper()
	oldBranch(t, repo, branch)
	gitIn(t, repo, "merge", "--ff-only", branch)
}

// detachedOnOrigin is a detached worktree whose commit only origin's branch
// still holds.
func detachedOnOrigin(t *testing.T, repo, branch string) string {
	t.Helper()
	wt := filepath.Join(t.TempDir(), "detached")
	gitIn(t, repo, "worktree", "add", "--detach", wt, branch)
	gitIn(t, repo, "branch", "-D", branch)
	return wt
}

func (r cleanRig) clean(t *testing.T, req ops.CleanupCleanRequest) ops.CleanupJob {
	t.Helper()
	if code, body := r.post(t, "/v1/cleanup/clean", req); code != http.StatusOK {
		t.Fatalf("start = %d %s", code, body)
	}
	return r.finished(t)
}

func TestCleanupClean_RemovesBranchesAndDetachedWorktreesThatOriginHolds(t *testing.T) {
	repo := listRepo(t)
	merged := mergedWorktree(t, repo, "merged")
	oldBranch(t, repo, "pushed")
	oldBranch(t, repo, "seen")
	addOrigin(t, repo, "pushed", "seen")
	detached := detachedOnOrigin(t, repo, "seen")
	r := startClean(t, repo)

	job := r.clean(t, r.shown(t, "merged", "pushed", "detached"))

	if job.Removed != 3 || job.Done != 3 || len(job.Stayed) != 0 {
		t.Errorf("job = %+v, want all 3 removed", job)
	}
	if left := branches(t, repo); left != "main\n" {
		t.Errorf("branches = %q, want only main", left)
	}
	if exists(merged) || exists(detached) {
		t.Errorf("folders: merged %t, detached %t", exists(merged), exists(detached))
	}
}

func TestCleanupClean_ADetachedCommitGoneFromOriginStays(t *testing.T) {
	repo := listRepo(t)
	oldBranch(t, repo, "seen")
	origin := addOrigin(t, repo, "seen")
	detached := detachedOnOrigin(t, repo, "seen")
	r := startClean(t, repo)
	req := r.shown(t, "detached")
	gitIn(t, origin, "branch", "-D", "seen")

	job := r.clean(t, req)

	if got := stayed(job)[req.Rows[0].ID]; got != "Origin no longer has every commit" {
		t.Errorf("stayed = %q, job = %+v", got, job)
	}
	if !exists(detached) {
		t.Error("the detached worktree is gone")
	}
}

// The branch "epic" is what proves the iteration branch merged, so it must go
// last although the request names it first.
func TestCleanupClean_IterationBranchesGoBeforeTheBranchTheyWereMergedInto(t *testing.T) {
	repo := listRepo(t)
	oldBranch(t, repo, "epic")
	gitIn(t, repo, "switch", "-c", "ralph-loop/epic-item-01", "epic")
	commitFile(t, repo, "i.txt")
	testutil.AmendAged(t, repo)
	gitIn(t, repo, "switch", "epic")
	gitIn(t, repo, "cherry-pick", "ralph-loop/epic-item-01")
	testutil.AmendAged(t, repo)
	gitIn(t, repo, "switch", "main")
	addOrigin(t, repo, "epic")
	r := startClean(t, repo)
	req := r.shown(t, "epic", "epic-item-01")
	slices.SortFunc(req.Rows, func(a, b ops.CleanupCleanRow) int { return strings.Compare(a.ID, b.ID) })

	job := r.clean(t, req)

	if job.Removed != 2 || len(job.Stayed) != 0 {
		t.Errorf("job = %+v, want both removed", job)
	}
}

func TestCleanupClean_ARefusedRowStaysAndTheOtherRowIsRemoved(t *testing.T) {
	// subject is pushed and unmerged, so only origin makes it safe.
	pushed := func(t *testing.T, repo string) string {
		oldBranch(t, repo, "subject")
		addOrigin(t, repo, "subject")
		return ""
	}
	tests := []struct {
		name  string
		setup func(t *testing.T, repo string) (wt string)
		// change happens after the page read the list.
		change func(t *testing.T, r cleanRig, repo, wt string)
		id     string
		want   string
		// hidden marks a change that also takes the row off the list.
		hidden bool
	}{
		{
			name: "a new commit on a branch", setup: pushed,
			change: func(t *testing.T, _ cleanRig, repo, _ string) {
				gitIn(t, repo, "switch", "subject")
				commitFile(t, repo, "more.txt")
				testutil.AmendAged(t, repo)
				gitIn(t, repo, "switch", "main")
				if err := testutil.AgeRepo(repo); err != nil {
					t.Fatal(err)
				}
			},
			id: "proj:branch:subject", want: "The branch has new commits",
		},
		{
			name: "a branch removed from origin", setup: pushed,
			change: func(t *testing.T, _ cleanRig, repo, _ string) {
				gitIn(t, strings.TrimSpace(gitIn(t, repo, "remote", "get-url", "origin")), "branch", "-D", "subject")
			},
			id: "proj:branch:subject", want: "Origin no longer has every commit",
		},
		{
			name: "an unreachable origin", setup: pushed,
			change: func(t *testing.T, _ cleanRig, repo, _ string) {
				gitIn(t, repo, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "nowhere"))
			},
			id: "proj:branch:subject", want: "Could not reach origin",
		},
		{
			name: "a branch whose ref is locked", setup: pushed,
			change: func(t *testing.T, _ cleanRig, repo, _ string) {
				lock := filepath.Join(repo, ".git", "refs", "heads", "subject.lock")
				if err := os.WriteFile(lock, nil, 0o644); err != nil {
					t.Fatal(err)
				}
			},
			id: "proj:branch:subject", want: "A git lock file is in the way",
		},
		{
			name: "a worktree that became dirty",
			setup: func(t *testing.T, repo string) string {
				return mergedWorktree(t, repo, "subject")
			},
			change: func(t *testing.T, _ cleanRig, repo, wt string) {
				file := filepath.Join(wt, "new.txt")
				if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
					t.Fatal(err)
				}
				if err := testutil.AgeRepo(repo, file); err != nil {
					t.Fatal(err)
				}
			},
			id: "proj:worktree:subject", want: "Has uncommitted changes now",
		},
		{
			name: "a live chat",
			setup: func(t *testing.T, repo string) string {
				return mergedWorktree(t, repo, "subject")
			},
			change: func(t *testing.T, r cleanRig, _, wt string) { startChat(t, r.h, wt) },
			id:     "proj:worktree:subject", want: "A chat is live in its worktree", hidden: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := listRepo(t)
			mergedBranch(t, repo, "other")
			wt := tt.setup(t, repo)
			r := startClean(t, repo)
			req := r.shown(t, "subject", "other")
			tt.change(t, r, repo, wt)

			job := r.clean(t, req)

			if got := stayed(job); len(got) != 1 || got[tt.id] != tt.want {
				t.Errorf("stayed = %v, want %s: %s", got, tt.id, tt.want)
			}
			if left := branches(t, repo); strings.Contains(left, "other") || !strings.Contains(left, "subject") {
				t.Errorf("branches = %q, want subject and not other", left)
			}
			listed := func() bool {
				return slices.ContainsFunc(r.list(t).Rows, func(row ops.CleanupRow) bool { return row.ID == tt.id })
			}
			if !tt.hidden && !testutil.Poll(30*time.Second, 50*time.Millisecond, listed) {
				t.Errorf("rows = %+v, want %s still listed", r.list(t).Rows, tt.id)
			}
		})
	}
}

func TestCleanupClean_RemovesASafeBrokenRecordAndNoOther(t *testing.T) {
	repo := listRepo(t)
	gone := mergedWorktree(t, repo, "gone")
	empty := mergedWorktree(t, repo, "empty")
	unnamed := mergedWorktree(t, repo, "unnamed")
	r := startClean(t, repo)
	for _, wt := range []string{gone, empty, unnamed} {
		if err := os.RemoveAll(wt); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(empty, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}

	job := r.clean(t, r.shown(t, "gone", "empty"))

	if job.Removed != 2 || exists(empty) {
		t.Errorf("job = %+v, empty folder there %t, want both removed", job, exists(empty))
	}
	records := gitIn(t, repo, "worktree", "list", "--porcelain")
	for branch, want := range map[string]bool{"gone": false, "empty": false, "unnamed": true} {
		if got := strings.Contains(records, "branch refs/heads/"+branch+"\n"); got != want {
			t.Errorf("record of %s there %t, want %t:\n%s", branch, got, want, records)
		}
	}
}

func TestCleanupClean_RemovesAnIdleChatAndRefusesOneWorkingAgain(t *testing.T) {
	repo := listRepo(t)
	folder := mergedWorktree(t, repo, "chatfolder")
	r := startClean(t, repo, servertest.WithEnv(agentfake.ProgramInputEnv+"=1", "CLAUDE_CONFIG_DIR="+t.TempDir()))
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	evs, err := r.h.Client.Events(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	idle, working := startChat(t, r.h, folder), startChat(t, r.h, folder)
	makeIdle(ctx, t, r.h, evs, idle)
	makeIdle(ctx, t, r.h, evs, working)
	req := r.shown(t, "proj:chat:"+idle, "proj:chat:"+working)
	reportState(ctx, t, r.h, evs, working, wire.SessionWorking)

	job := r.clean(t, req)

	want := map[string]string{"proj:chat:" + working: "The chat is working again"}
	if got := stayed(job); !maps.Equal(got, want) || job.Removed != 1 {
		t.Errorf("job = %+v, want 1 removed and %v", job, want)
	}
	snap, err := r.h.Client.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	states := map[string]string{}
	for _, s := range snap.Sessions {
		states[s.ID] = s.Status.State
	}
	if wantStates := map[string]string{working: wire.SessionWorking}; !maps.Equal(states, wantStates) {
		t.Errorf("sessions = %v, want %v", states, wantStates)
	}
	if !exists(folder) {
		t.Errorf("the chat's folder %s is gone", folder)
	}
}

// designRow is the finished Design's row with an Idle session, a merged
// worktree of each half and an iteration worktree.
func designRow(t *testing.T) (r designRig, web cleanRig, chat string, folders []string) {
	t.Helper()
	r = startDesignRig(t)
	slice := mergedWorktree(t, r.repo, "idea-impl")
	design := mergedWorktree(t, r.repo, "idea-design")
	iter := filepath.Join(t.TempDir(), "iter")
	gitIn(t, r.repo, "worktree", "add", "-b", "ralph-loop/idea-impl-item-01", iter, "idea-impl")
	r.age(t)
	chat = r.idleSession(t)
	web = cleanRig{h: r.f.H, base: servertest.WebBase(r.f.Base), cookie: r.f.Ck}
	return r, web, chat, []string{slice, design, iter}
}

func archivedEpic(t *testing.T, store, epic string) bool {
	t.Helper()
	archived, err := tickets.ArchivedEpicNames(filepath.Join(store, "proj"))
	if err != nil {
		t.Fatal(err)
	}
	return archived[epic]
}

func TestCleanupClean_ArchivesAFinishedEpicAndRemovesItsParts(t *testing.T) {
	r, web, _, folders := designRow(t)

	job := web.clean(t, web.shown(t, "proj:epic:idea"))

	if job.Removed != 1 || len(job.Stayed) != 0 {
		t.Errorf("job = %+v, want the row removed", job)
	}
	if !archivedEpic(t, r.store, "idea") || !archivedEpic(t, r.store, "idea-impl") {
		t.Error("the Design and its Slice are not both archived")
	}
	if live := r.f.Live(t); len(live) != 0 {
		t.Errorf("live = %+v, want none", live)
	}
	for _, folder := range folders {
		if exists(folder) {
			t.Errorf("worktree %s is still there", folder)
		}
	}
	if got := gitIn(t, r.repo, "branch", "--list", "idea*", "ralph-loop/*"); got != "" {
		t.Errorf("branches left: %s", got)
	}
}

func TestCleanupClean_ARefusedWorktreeOfAnArchivedEpicKeepsItsBranch(t *testing.T) {
	r, web, _, folders := designRow(t)
	iter := folders[2]
	req := web.shown(t, "proj:epic:idea")
	writeAged(t, filepath.Join(iter, "scratch.txt"))

	job := web.clean(t, req)

	want := map[string]string{"proj:epic:idea": "Has uncommitted changes now"}
	if got := stayed(job); !maps.Equal(got, want) {
		t.Errorf("stayed = %v, want %v", got, want)
	}
	if !archivedEpic(t, r.store, "idea") {
		t.Error("the epic is not archived")
	}
	if !exists(iter) || gitIn(t, r.repo, "branch", "--list", "ralph-loop/idea-impl-item-01") == "" {
		t.Error("the refused worktree or its branch is gone")
	}
}

func TestCleanupClean_ALiveSessionThatIsNoPartOfTheRowRefusesTheEpic(t *testing.T) {
	r, web, chat, folders := designRow(t)
	req := web.shown(t, "proj:epic:idea")
	req.Rows[0].Parts = slices.DeleteFunc(req.Rows[0].Parts, func(p ops.CleanupCleanPart) bool { return p.Name == chat })

	job := web.clean(t, req)

	want := map[string]string{"proj:epic:idea": "A chat is live on the epic"}
	if got := stayed(job); !maps.Equal(got, want) {
		t.Errorf("stayed = %v, want %v", got, want)
	}
	if live := r.f.Live(t); len(live) != 1 {
		t.Errorf("live = %+v, want the Design session", live)
	}
	if archivedEpic(t, r.store, "idea") || !exists(folders[0]) {
		t.Error("the epic was archived or a later part removed")
	}
}

func TestCleanupClean_AnEpicWithAnUnfinishedRetroStaysWithItsReason(t *testing.T) {
	r := newEpicRig(t)
	r.ticket(t, "landed", "done")
	mergedWorktree(t, r.repo, "landed")
	if err := testutil.AgeRepo(r.repo); err != nil {
		t.Fatal(err)
	}
	servertest.WriteTicketWith(t, r.store, "proj", "one-offs", "01", "retro",
		servertest.TicketOpts{Type: "evolve", Unique: "evolve:proj/landed"})
	h := servertest.StartWithStore(t, r.store, servertest.WithTestHolder(), func(c *server.Config) { c.WebAddr = "127.0.0.1:0" })
	hs, err := h.Client.Handshake(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	web := cleanRig{h: h, base: servertest.WebBase(hs.WebURL), cookie: servertest.Login(t, h.StateDir, hs.WebURL)}

	job := web.clean(t, ops.CleanupCleanRequest{Rows: []ops.CleanupCleanRow{{
		ID: "proj:epic:landed", Project: "proj",
		Parts: []ops.CleanupCleanPart{{Kind: ops.CleanupKindEpic, Name: "landed"}},
	}}})

	want := map[string]string{"proj:epic:landed": "the Retro proj:one-offs/01 of landed is not finished; wait for it or cancel it"}
	if got := stayed(job); !maps.Equal(got, want) {
		t.Errorf("stayed = %v, want %v", got, want)
	}
}

func TestCleanupClean_ASecondStartIsRefusedWhileTheJobRuns(t *testing.T) {
	repo := listRepo(t)
	wt := mergedWorktree(t, repo, "waiting")
	r := startClean(t, repo)
	req := r.shown(t, "waiting")
	req.Rows[0].Parts = req.Rows[0].Parts[:1]

	worktree.Lock.Lock()
	unlock := sync.OnceFunc(worktree.Lock.Unlock)
	defer unlock()
	if code, body := r.post(t, "/v1/cleanup/clean", req); code != http.StatusOK {
		t.Fatalf("start = %d %s", code, body)
	}
	if code, body := r.post(t, "/v1/cleanup/clean", req); code != http.StatusConflict {
		t.Errorf("second start = %d %s, want 409", code, body)
	}
	if job := r.list(t).Job; job == nil || !job.Running || job.Total != 1 || job.Done != 0 {
		t.Errorf("progress = %+v, want 0 of 1 running", job)
	}
	unlock()

	if job := r.finished(t); job.Removed != 1 || exists(wt) {
		t.Errorf("job = %+v, folder there %t", job, exists(wt))
	}
}

func TestCleanupClean_ReasonsStayUntilTheScanResultAfterANewPageOpen(t *testing.T) {
	repo := listRepo(t)
	mergedBranch(t, repo, "bare")
	r := startClean(t, repo)
	req := r.shown(t, "bare")
	unmergeLast(t, repo)
	if code, body := r.post(t, "/v1/cleanup/clean", req); code != http.StatusOK {
		t.Fatalf("start = %d %s", code, body)
	}
	if job := r.finished(t); len(job.Stayed) != 1 {
		t.Fatalf("job = %+v, want one row that stayed", job)
	}

	if code, body := r.post(t, "/v1/cleanup/scan", struct{}{}); code != http.StatusOK {
		t.Fatalf("scan = %d %s", code, body)
	}
	if !testutil.Poll(30*time.Second, 50*time.Millisecond, func() bool { return r.list(t).Job == nil }) {
		t.Errorf("job = %+v after a new page open's scan", r.list(t).Job)
	}
}
