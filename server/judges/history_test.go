package judges_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/server/servertest"
	wirejudges "github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/testutil"
)

// historyRig is a Judge whose follow-up stores a commit that has an earlier
// commit behind it and a later one after it.
type historyRig struct {
	rig
	repo                 string
	first, stored, after string
}

func commit(t *testing.T, repo, file, content, message string) string {
	t.Helper()
	testutil.WriteFile(t, repo, file, content)
	testutil.CommitAll(t, repo, message)
	hash, err := git.ShortHead(repo)
	if err != nil {
		t.Fatal(err)
	}
	return hash
}

func startHistory(t *testing.T) historyRig {
	t.Helper()
	h := historyRig{repo: testutil.TempRepo(t)}
	h.first = commit(t, h.repo, "a.txt", "one\n", "first change")
	h.stored = commit(t, h.repo, "dir/b.txt", "two\n", "stored change")
	h.after = commit(t, h.repo, "a.txt", "three\n", "later change")
	h.rig = start(t, func(store string) {
		servertest.SetProjectRepo(t, store, "proj", h.repo)
		storeCommit(t, store, h.stored)
	})
	h.create(t, judge, "")
	return h
}

// storeCommit saves hash as the commit the judged follow-up's Judge read.
func storeCommit(t *testing.T, store, hash string) {
	t.Helper()
	data, err := os.ReadFile(judgedPath(store))
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Replace(string(data), "---\n", "---\njudge_commit: \""+hash+"\"\n", 1)
	if err := os.WriteFile(judgedPath(store), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (r rig) history(t *testing.T, req wirejudges.HistoryRequest) wirejudges.History {
	t.Helper()
	req.Judge = judge.String()
	got, err := r.h.Client.Judges.History(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// wantText checks an accepted read for what it holds and what it leaves out.
func wantText(t *testing.T, got wirejudges.History, holds, lacks []string) {
	t.Helper()
	if got.Refused {
		t.Fatalf("refused (%s): %s", got.Reason, got.Message)
	}
	for _, s := range holds {
		if !strings.Contains(got.Text, s) {
			t.Errorf("text lacks %q:\n%s", s, got.Text)
		}
	}
	for _, s := range lacks {
		if strings.Contains(got.Text, s) {
			t.Errorf("text holds %q:\n%s", s, got.Text)
		}
	}
}

func TestHistory_ListsCommitsUpToTheStoredOne(t *testing.T) {
	r := startHistory(t)

	wantText(t, r.history(t, wirejudges.HistoryRequest{}),
		[]string{"stored change", "first change"}, []string{"later change"})
	wantText(t, r.history(t, wirejudges.HistoryRequest{Paths: []string{"a.txt"}}),
		[]string{"first change"}, []string{"stored change", "later change"})
	wantText(t, r.history(t, wirejudges.HistoryRequest{Limit: 1}),
		[]string{"stored change"}, []string{"first change"})
	wantText(t, r.history(t, wirejudges.HistoryRequest{Paths: []string{"nothing.txt"}}),
		[]string{"no commits"}, nil)
}

func TestHistory_ShowsACommitWithThePatchOnRequest(t *testing.T) {
	r := startHistory(t)

	wantText(t, r.history(t, wirejudges.HistoryRequest{Commit: r.stored}),
		[]string{"stored change", "dir/b.txt"}, []string{"+two"})
	wantText(t, r.history(t, wirejudges.HistoryRequest{Commit: r.first, Patch: true}),
		[]string{"first change", "a.txt", "+one"}, nil)
}

func TestHistory_ShowsTheFilesOfAMerge(t *testing.T) {
	repo := testutil.TempRepo(t)
	testutil.MustGitExported(t, repo, "checkout", "-b", "side")
	commit(t, repo, "side.txt", "side\n", "side change")
	testutil.MustGitExported(t, repo, "checkout", "-")
	commit(t, repo, "main.txt", "main\n", "main change")
	testutil.MustGitExported(t, repo, "merge", "--no-ff", "-m", "join side", "side")
	merge, err := git.ShortHead(repo)
	if err != nil {
		t.Fatal(err)
	}
	r := start(t, func(store string) {
		servertest.SetProjectRepo(t, store, "proj", repo)
		storeCommit(t, store, merge)
	})
	r.create(t, judge, "")

	wantText(t, r.history(t, wirejudges.HistoryRequest{Commit: merge}), []string{"join side", "side.txt"}, nil)
}

func TestHistory_RefusesWhatLeavesTheHistoryOrTheCheckout(t *testing.T) {
	r := startHistory(t)

	for name, c := range map[string]struct {
		req    wirejudges.HistoryRequest
		reason string
	}{
		"a later commit":    {wirejudges.HistoryRequest{Commit: r.after}, wirejudges.ReasonBadCommit},
		"an unknown commit": {wirejudges.HistoryRequest{Commit: "0123456789abcdef"}, wirejudges.ReasonHistoryFailed},
		"a ref":             {wirejudges.HistoryRequest{Commit: "HEAD"}, wirejudges.ReasonBadCommit},
		"an option commit":  {wirejudges.HistoryRequest{Commit: "--all"}, wirejudges.ReasonBadCommit},
		"an option path":    {wirejudges.HistoryRequest{Paths: []string{"--all"}}, wirejudges.ReasonBadPath},
		"a parent path":     {wirejudges.HistoryRequest{Paths: []string{"dir/../../x"}}, wirejudges.ReasonBadPath},
		"an absolute path":  {wirejudges.HistoryRequest{Paths: []string{"/etc/passwd"}}, wirejudges.ReasonBadPath},
		"a magic path":      {wirejudges.HistoryRequest{Paths: []string{":(top)a.txt"}}, wirejudges.ReasonBadPath},
		"an empty path":     {wirejudges.HistoryRequest{Paths: []string{""}}, wirejudges.ReasonBadPath},
	} {
		got := r.history(t, c.req)
		if !got.Refused || got.Reason != c.reason || got.Text != "" {
			t.Errorf("%s: got %+v, want a %s refusal", name, got, c.reason)
		}
	}
}

func TestHistory_CutsALongOutput(t *testing.T) {
	repo := testutil.TempRepo(t)
	big := commit(t, repo, "big.txt", strings.Repeat("a long line\n", wirejudges.HistoryLimit), "big change")
	r := start(t, func(store string) {
		servertest.SetProjectRepo(t, store, "proj", repo)
		storeCommit(t, store, big)
	})
	r.create(t, judge, "")

	got := r.history(t, wirejudges.HistoryRequest{Commit: big, Patch: true})

	kept, ok := strings.CutSuffix(got.Text, "\n[cut, narrow the paths]")
	if !ok || len(kept) != wirejudges.HistoryLimit {
		t.Errorf("kept %d bytes, cut line present = %v", len(kept), ok)
	}
}

func TestHistory_RunsNoProgramTheRepoNames(t *testing.T) {
	r := startHistory(t)
	dir := t.TempDir()
	marker := filepath.Join(dir, "ran")
	script := filepath.Join(dir, "spy.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho ran >>'"+marker+"'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	testutil.WriteFile(t, r.repo, ".git/info/attributes", "*.txt diff=spy\n")
	testutil.MustGitExported(t, r.repo, "config", "diff.spy.textconv", script)
	testutil.MustGitExported(t, r.repo, "config", "diff.external", script)
	testutil.MustGitExported(t, r.repo, "config", "core.fsmonitor", script)

	wantText(t, r.history(t, wirejudges.HistoryRequest{Commit: r.first, Patch: true}), []string{"+one"}, nil)

	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Errorf("a program of the repo ran: %v", err)
	}
}

func TestHistory_IsRefusedWithoutGitOrACommit(t *testing.T) {
	for name, c := range map[string]struct {
		seed   func(t *testing.T, store string)
		reason string
	}{
		"no repo": {func(t *testing.T, store string) { storeCommit(t, store, "abc1234") }, wirejudges.ReasonNoGit},
		"vcs none": {func(t *testing.T, store string) {
			if err := servertest.WriteProjectRepo(store, "proj", t.TempDir(), `,"vcs":"none"`); err != nil {
				t.Fatal(err)
			}
			storeCommit(t, store, "abc1234")
		}, wirejudges.ReasonNoGit},
		"no stored commit": {func(t *testing.T, store string) {
			servertest.SetProjectRepo(t, store, "proj", testutil.TempRepo(t))
		}, wirejudges.ReasonNoCommit},
		"a stored ref": {func(t *testing.T, store string) {
			servertest.SetProjectRepo(t, store, "proj", testutil.TempRepo(t))
			storeCommit(t, store, "--all")
		}, wirejudges.ReasonNoCommit},
	} {
		t.Run(name, func(t *testing.T) {
			r := start(t, func(store string) { c.seed(t, store) })
			r.create(t, judge, "")

			got := r.history(t, wirejudges.HistoryRequest{})

			if !got.Refused || got.Reason != c.reason {
				t.Errorf("got %+v, want a %s refusal", got, c.reason)
			}
		})
	}
}

func TestHistory_AnUnknownJudgeIsRefused(t *testing.T) {
	r := start(t, nil)

	if got := r.history(t, wirejudges.HistoryRequest{}); got.Reason != wirejudges.ReasonUnknownJudge {
		t.Errorf("got %+v, want an unknown-judge refusal", got)
	}
}
