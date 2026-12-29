package diff_test

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/diffwire"
	"github.com/elentok/gx/testutil"
)

// These route tests live here, not in server/web, because the worktree
// helpers of this package are what a worktree target needs.

type commentRig struct {
	h      *servertest.Harness
	repo   string
	base   string
	cookie *http.Cookie
	events <-chan wire.Event
}

// startComments runs a web server with projects "proj" and "other", both with
// an epic "epic" and each with its own repo.
func startComments(t *testing.T) *commentRig {
	t.Helper()
	return startCommentsWith(t, nil)
}

// startCommentsWith is startComments after seed has written more tickets to the store.
func startCommentsWith(t *testing.T, seed func(store string)) *commentRig {
	t.Helper()
	store := t.TempDir()
	repo := testutil.TempRepo(t)
	for _, p := range []string{project, "other"} {
		servertest.WriteTicketWith(t, store, p, "epic", "01", "t", servertest.TicketOpts{})
		servertest.SetProjectRepoNoAutoMerge(t, store, p, repo)
	}
	if seed != nil {
		seed(store)
	}
	h := servertest.StartWithStore(t, store, servertest.WithTestHolder(), func(c *server.Config) { c.WebAddr = "127.0.0.1:0" })
	r := &commentRig{h: h, repo: repo}
	r.connect(t)
	return r
}

// connect learns the web address (a restart gets a new port) and listens for events.
func (r *commentRig) connect(t *testing.T) {
	t.Helper()
	hs, err := r.h.Client.Handshake(context.Background())
	if err != nil || hs.WebURL == "" {
		t.Fatalf("handshake = %+v, %v", hs, err)
	}
	r.base = servertest.WebBase(hs.WebURL)
	r.cookie = servertest.Login(t, r.h.StateDir, r.base)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	if r.events, err = r.h.Client.Events(ctx, 0); err != nil {
		t.Fatal(err)
	}
}

func (r *commentRig) add(t *testing.T, body string) (int, string) {
	t.Helper()
	return servertest.WebPostJSON(t, r.base+"/v1/diff/comments", body, r.cookie, "", servertest.JSONPost(r.base))
}

func (r *commentRig) list(t *testing.T, query url.Values) diffwire.DiffCommentTarget {
	t.Helper()
	code, body := servertest.WebDoCookie(t, http.MethodGet, r.base+"/v1/diff/comments?"+query.Encode(), r.cookie)
	var out diffwire.DiffComments
	if err := json.Unmarshal([]byte(body), &out); code != http.StatusOK || err != nil || len(out.Targets) != 1 {
		t.Fatalf("list %v = %d %q (%v), want one target", query, code, body, err)
	}
	return out.Targets[0]
}

func refsQuery(p string) url.Values {
	return url.Values{"project": {p}, "target": {"refs"}, "first": {"main"}, "second": {"feat"}}
}

func commentBody(t *testing.T, extra map[string]any) string {
	t.Helper()
	m := map[string]any{
		"project": project, "target": "refs", "first": "main", "second": "feat",
		"path": "a.txt", "side": "new", "startLine": 1, "endLine": 2, "quoted": []string{"x", "y"}, "text": "note",
	}
	maps.Copy(m, extra)
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// waitChanged reports whether a diff-comments-changed event arrives soon.
func (r *commentRig) waitChanged(timeout time.Duration) (wire.Event, bool) {
	deadline := time.After(timeout)
	for {
		select {
		case ev := <-r.events:
			if ev.Type == diffwire.EventCommentsChanged {
				return ev, true
			}
		case <-deadline:
			return wire.Event{}, false
		}
	}
}

func TestComments_SurviveRestartAndStayInTheirProject(t *testing.T) {
	t.Parallel()
	r := startComments(t)
	if code, out := r.add(t, commentBody(t, map[string]any{"label": "/tmp/evil", "commit": "abc1234", "ticket": "proj:epic/01"})); code != http.StatusOK {
		t.Fatalf("add = %d %q", code, out)
	}
	got := r.list(t, refsQuery(project))
	if len(got.Comments) != 1 || got.Comments[0].Text != "note" || got.Comments[0].Commit != "abc1234" || got.Comments[0].Ticket != "proj:epic/01" {
		t.Fatalf("comments = %+v", got.Comments)
	}
	if got.Label != "main...feat" {
		t.Errorf("label = %q, want the refs as typed, not the client's", got.Label)
	}
	if other := r.list(t, refsQuery("other")); len(other.Comments) != 0 {
		t.Errorf("other project lists %+v, want none", other.Comments)
	}
	r.h.Restart(t)
	r.connect(t)
	if again := r.list(t, refsQuery(project)); len(again.Comments) != 1 {
		t.Errorf("after restart: %+v, want the comment", again.Comments)
	}
}

func TestComments_NoCommitForUncommittedEdits(t *testing.T) {
	t.Parallel()
	r := startComments(t)
	if code, out := r.add(t, commentBody(t, nil)); code != http.StatusOK {
		t.Fatalf("add = %d %q", code, out)
	}
	if c := r.list(t, refsQuery(project)).Comments[0]; c.Commit != "" || c.Ticket != "" {
		t.Errorf("commit %q ticket %q, want none", c.Commit, c.Ticket)
	}
}

func TestComments_RefusalsKeepTheirReasonAndStoreNothing(t *testing.T) {
	t.Parallel()
	r := startComments(t)
	lines := func(n int) []string { return make([]string, n) }
	cases := []struct {
		name   string
		extra  map[string]any
		reason string
	}{
		{"blank", map[string]any{"text": "  \n"}, "The comment is empty."},
		{"lines", map[string]any{"quoted": lines(201)}, "Too many quoted lines (200 at most)."},
		{"quoted", map[string]any{"quoted": []string{strings.Repeat("😀", 100_001)}}, "The quoted lines are too long (100,000 characters at most)."},
		{"text", map[string]any{"text": strings.Repeat("😀", 10_001)}, "The comment text is too long (10,000 characters at most)."},
	}
	for _, c := range cases {
		code, out := r.add(t, commentBody(t, c.extra))
		if code != http.StatusBadRequest || strings.TrimSpace(out) != c.reason {
			t.Errorf("%s: %d %q, want 400 %q", c.name, code, out, c.reason)
		}
	}
	if code, out := r.add(t, commentBody(t, map[string]any{"text": strings.Repeat("x", 4<<20)})); code != http.StatusRequestEntityTooLarge {
		t.Errorf("oversized body = %d %q, want 413", code, out)
	}
	if n := len(r.list(t, refsQuery(project)).Comments); n != 0 {
		t.Errorf("%d comments stored by refusals, want 0", n)
	}
	if ev, ok := r.waitChanged(300 * time.Millisecond); ok {
		t.Errorf("event %+v after refusals, want none", ev)
	}
	// Each cap is accepted at its limit, with the largest code points.
	atLimit := map[string]any{"quoted": append(lines(199), strings.Repeat("😀", 100_000)), "text": strings.Repeat("😀", 10_000)}
	if code, out := r.add(t, commentBody(t, atLimit)); code != http.StatusOK {
		t.Fatalf("at the caps = %d %.200q, want 200", code, out)
	}
	if ev, ok := r.waitChanged(5 * time.Second); !ok || ev.Address != project || !strings.HasSuffix(ev.Target, "refs:main..feat") {
		t.Errorf("event %+v, %v; want diff-comments-changed with the project and key", ev, ok)
	}
}

func TestComments_WorktreeLabelIsTheBranchAndSurvivesDeletion(t *testing.T) {
	t.Parallel()
	r := startComments(t)
	wt := filepath.Join(t.TempDir(), "feature-x")
	if err := git.AddWorktree(git.Repo{Root: r.repo}, "feature-x", wt, ""); err != nil {
		t.Fatal(err)
	}
	id := chatIn(t, r.h, wt, "")
	body := commentBody(t, map[string]any{"target": "chat:" + id})
	if code, out := r.add(t, body); code != http.StatusOK {
		t.Fatalf("add = %d %q", code, out)
	}
	q := url.Values{"project": {project}, "target": {"chat:" + id}}
	if got := r.list(t, q).Label; got != "feature-x" {
		t.Fatalf("label = %q, want the branch name", got)
	}
	if err := os.RemoveAll(wt); err != nil {
		t.Fatal(err)
	}
	if code, out := r.add(t, body); code != http.StatusOK {
		t.Fatalf("add after delete = %d %q", code, out)
	}
	if got := r.list(t, q); got.Label != "feature-x" || len(got.Comments) != 2 {
		t.Errorf("after the worktree is gone: label %q, %d comments; want feature-x and 2", got.Label, len(got.Comments))
	}
}
