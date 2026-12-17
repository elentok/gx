package archive_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/server/diffcomments"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
)

// designName is the bare Design name the Diff page saves under ("map" for
// "proj:map"): the page sends "design:<name>", never the full epic address.
func designName(epic string) string { return strings.TrimPrefix(epic, "proj:") }

// commentKeys are the three Comment keys of an epic address.
func commentKeys(epic string) (epicKey, ticketKey, designKey string) {
	return diffcomments.EpicKey("proj", epic), diffcomments.TicketKey("proj", epic+"/01"), diffcomments.DesignKey("proj", designName(epic))
}

// seedComments writes one Comment under each key of epic, labelled with the epic
// address. The server loads the file lazily, so it reads these on first use.
func (r rig) seedComments(t *testing.T, epic string) {
	t.Helper()
	s := diffcomments.Open(r.H.StateDir)
	a, b, c := commentKeys(epic)
	for _, k := range []string{a, b, c} {
		if _, err := s.Add("proj", "Diff of "+epic, diffcomments.Comment{Target: k, Path: "a.txt", Side: "new", StartLine: 1, EndLine: 1, Text: "note"}); err != nil {
			t.Fatal(err)
		}
	}
}

// commentsUnder lists the Comments and the label stored under each key of epic.
func (r rig) commentsUnder(t *testing.T, epic string) (counts [3]int, label string) {
	t.Helper()
	s := diffcomments.Open(r.H.StateDir)
	a, b, c := commentKeys(epic)
	for i, k := range []string{a, b, c} {
		list, err := s.List("proj", k)
		if err != nil {
			t.Fatal(err)
		}
		counts[i] = len(list)
		if l, _ := s.Label("proj", k); l != "" {
			label = l
		}
	}
	return counts, label
}

func (r rig) wantComments(t *testing.T, epic string, want int, wantLabel string) {
	t.Helper()
	counts, label := r.commentsUnder(t, epic)
	if counts != [3]int{want, want, want} || (want > 0 && label != wantLabel) {
		t.Errorf("comments under %s = %v label %q, want %d each with label %q", epic, counts, label, want, wantLabel)
	}
}

func TestArchive_RekeysEveryCommentKeyAndFreesTheOldName(t *testing.T) {
	r := start(t, "done", "other")
	r.seedComments(t, "proj:done")
	r.seedComments(t, "proj:other")

	if got := r.archive(t, true, false, "proj:done")[0]; got.Status != wire.TargetDone {
		t.Fatalf("archive = %+v", got)
	}
	r.wantComments(t, "proj:.archive/done", 1, "Diff of proj:.archive/done")
	r.wantComments(t, "proj:done", 0, "")
	r.wantComments(t, "proj:other", 1, "Diff of proj:other")

	// A new epic reusing the name inherits nothing.
	servertest.WriteCompleteEpic(t, r.store, "done")
	r.wantComments(t, "proj:done", 0, "")
	r.wantComments(t, "proj:.archive/done", 1, "Diff of proj:.archive/done")
}

func TestUnarchive_RekeysCommentKeysBackIncludingAClash(t *testing.T) {
	r := start(t, "foo")
	r.seedComments(t, "proj:foo")
	r.archive(t, false, false, "proj:foo")
	servertest.WriteCompleteEpic(t, r.store, "foo")

	if got := r.unarchive(t, "proj:foo")[0]; got.NewAddress != "proj:foo-2" {
		t.Fatalf("unarchive = %+v, want new_address proj:foo-2", got)
	}
	r.wantComments(t, "proj:foo-2", 1, "Diff of proj:foo-2")
	r.wantComments(t, "proj:.archive/foo", 0, "")
	r.wantComments(t, "proj:foo", 0, "")
}

func (r rig) lockComments(t *testing.T) {
	t.Helper()
	dir := filepath.Join(r.H.StateDir, "diff-comments")
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
}

func TestArchive_FailedCommentRekeyIsAFailedTarget(t *testing.T) {
	r := start(t, "done")
	r.seedComments(t, "proj:done")
	r.lockComments(t)

	got := r.archive(t, true, false, "proj:done")[0]
	if got.Status != wire.TargetFailed || !strings.Contains(got.Message, "re-key comments") {
		t.Fatalf("archive = %+v, want a failed target naming the comment re-key", got)
	}
}

func TestUnarchive_FailedCommentRekeyIsAFailedTarget(t *testing.T) {
	r := start(t, "done")
	r.seedComments(t, "proj:done")
	r.archive(t, true, false, "proj:done")
	r.lockComments(t)

	got := r.unarchive(t, "proj:done")[0]
	if got.Status != wire.TargetFailed || !strings.Contains(got.Message, "re-key comments") {
		t.Fatalf("unarchive = %+v, want a failed target naming the comment re-key", got)
	}
}
