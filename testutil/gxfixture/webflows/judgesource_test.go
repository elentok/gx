package webflows

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/server/recovery"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/gxfixture/spec/judgeseed"
)

// fileAs files a follow-up as the agent of f: its session id in the
// environment and its working directory.
func (r *running) fileAs(t *testing.T, f output.Filer, tag string) string {
	t.Helper()
	cmd := exec.Command(fixturetest.GxBin, "tickets", "follow-up", "add", judgeseed.Demo+":follow-ups", "--body", followUpBody(tag, "close fixed"))
	cmd.Dir = f.Cwd
	cmd.Env = append(slices.Clone(r.Env), "GX_AGENT_SESSION="+f.Session)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("file %s as %s: %v\n%s", tag, f.Session, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r *running) judgeCount(t *testing.T) int {
	t.Helper()
	n := 0
	for _, row := range r.oneOffRows(t) {
		if row.Type == "judge" {
			n++
		}
	}
	return n
}

func TestJudgeSource_AFollowUpWaitsForItsEpicToBeMergedOrCancelled(t *testing.T) {
	t.Parallel()
	r := startWith(t, "judge", nil, "--shape", "source", "--fakecodex", fixturetest.FakeCodexBin)
	for _, key := range []string{judgeseed.FilerEpic, judgeseed.FilerRetro, judgeseed.FilerChat, judgeseed.FilerMerged} {
		if r.Filers[key].Session == "" {
			t.Fatalf("no filer %q in %v", key, r.Filers)
		}
	}

	// Source epics are read from the session ticket; the unjudged filings come
	// first, then the plain chat and the merged epic, whose results show that a
	// scan ran with the waiting ones in the store.
	fromEpic := r.fileAs(t, r.Filers[judgeseed.FilerEpic], "alpha")
	fromRetro := r.fileAs(t, r.Filers[judgeseed.FilerRetro], "bravo")
	if err := os.WriteFile(filepath.Join(r.ForkHookDir, recovery.ReporterHookFile), []byte(judgeseed.Demo+":"+judgeseed.Cancelled+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.fileAs(t, r.Filers[judgeseed.FilerChat], "charlie")
	r.fileAs(t, r.Filers[judgeseed.FilerMerged], "delta")
	r.waitResult(t, "charlie")
	r.waitResult(t, "delta")
	testutil.WaitFor(t, judgeWait, "the reporter hook to be read", func() bool {
		_, err := os.Stat(filepath.Join(r.ForkHookDir, recovery.ReporterHookFile))
		return os.IsNotExist(err)
	})

	for addr, epic := range map[string]string{fromEpic: judgeseed.Open, fromRetro: judgeseed.Open} {
		if got := r.Gx(t, "tickets", "show", addr); !strings.Contains(got, judgeseed.Demo+":"+epic) {
			t.Errorf("%s does not name its source epic %s:\n%s", addr, epic, got)
		}
	}
	if n := r.judgeCount(t); n != 2 {
		t.Errorf("%d judges before the merge, want 2 (chat and merged)", n)
	}
	for _, tag := range []string{"alpha", "bravo", "reporter"} {
		if _, ok := r.resultOf(t, tag); ok {
			t.Errorf("%s has a result before its epic is merged or cancelled", tag)
		}
	}

	r.Gx(t, "server", "epics", "merge", judgeseed.Demo+":"+judgeseed.Open)
	r.waitResult(t, "alpha")
	r.waitResult(t, "bravo")
	if _, ok := r.resultOf(t, "reporter"); ok {
		t.Error("the reporter's follow-up was judged by the merge of the other epic")
	}

	meta := filepath.Join(r.demoDir(), judgeseed.Cancelled, "ticket.md")
	raw, err := os.ReadFile(meta)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(meta, []byte(strings.Replace(string(raw), "status: open", "status: cancelled", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	r.waitResult(t, "reporter")
}
