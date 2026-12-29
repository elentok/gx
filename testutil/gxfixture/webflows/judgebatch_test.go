package webflows

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/server/wire/followuplist"
	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
	"github.com/elentok/gx/testutil/gxfixture/spec/judgeseed"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

func startBatch(t *testing.T) *running {
	t.Helper()
	return startWith(t, "judge", nil, "--shape", "batch", "--fakecodex", fixturetest.FakeCodexBin)
}

func (r *running) demoDir() string {
	return filepath.Join(r.Root(), "data", "gx", "tickets", judgeseed.Demo)
}

// useCodex makes Codex the harness of the demo project's next judges. A Codex
// judge needs the person's login file, so it gets an empty one.
func (r *running) useCodex(t *testing.T) {
	t.Helper()
	codexHome := filepath.Join(r.Root(), "home", ".codex")
	if err := os.MkdirAll(codexHome, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(codexHome, "auth.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(r.demoDir(), "project.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	body := strings.TrimSuffix(strings.TrimSpace(string(raw)), "}") + `,"agents":{"default-harness":"codex"}}`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// readyTicket is the ticket in the demo project that a ready result points at.
func (r *running) readyTicket(t *testing.T, res followuplist.FollowUpResult) (string, schema.Ticket) {
	t.Helper()
	epic, id, ok := strings.Cut(strings.TrimPrefix(res.Ticket, judgeseed.Demo+":"), "/")
	if !ok || res.Outcome != followuplist.FollowUpOutcomeReady {
		t.Fatalf("result is not a ready ticket: %+v", res)
	}
	files, _ := filepath.Glob(filepath.Join(r.demoDir(), epic, "issues", id+"-*.md"))
	if len(files) != 1 {
		t.Fatalf("ticket %s files = %q", res.Ticket, files)
	}
	ticket, err := schema.ParseTicket(files[0])
	if err != nil {
		t.Fatal(err)
	}
	return files[0], ticket
}

// Large: follow-ups from different harnesses could land in one batch; only judge runs around a real harness switch show it.
func TestJudgeBatch_FollowUpsJoinATicketAndNoBatchMixesHarnesses(t *testing.T) {
	t.Parallel()
	r := startBatch(t)

	// Each result is waited for, so the follow-ups are placed one at a time.
	var claude []followuplist.FollowUpResult
	for _, tag := range []string{"alpha", "bravo", "charlie"} {
		r.fileFollowUp(t, judgeseed.Demo, tag, "ready files=export.go estimate=2000")
		claude = append(claude, r.waitResult(t, tag))
	}
	r.useCodex(t)
	r.fileFollowUp(t, judgeseed.Demo, "delta", "ready files=export.go estimate=2000")
	codex := r.waitResult(t, "delta")

	for _, res := range claude {
		if res.Ticket != claude[0].Ticket {
			t.Errorf("claude follow-ups are in %s and %s, want one batch", res.Ticket, claude[0].Ticket)
		}
	}
	if codex.Ticket == claude[0].Ticket {
		t.Errorf("the codex follow-up joined the claude batch %s", codex.Ticket)
	}
	if !strings.HasPrefix(claude[0].Ticket, judgeseed.Demo+":ready-follow-ups/") {
		t.Errorf("batch %q is not in the Ready epic", claude[0].Ticket)
	}
	_, got := r.readyTicket(t, codex)
	if got.JudgeHarness != "codex" {
		t.Errorf("codex batch harness = %q", got.JudgeHarness)
	}
}

// placePair files two follow-ups one at a time and returns the ticket of each.
// second may name the first one's ticket as %s.
func (r *running) placePair(t *testing.T, first, second string) (string, string) {
	t.Helper()
	r.fileFollowUp(t, judgeseed.Demo, "alpha", first)
	alpha := r.waitResult(t, "alpha").Ticket
	r.fileFollowUp(t, judgeseed.Demo, "bravo", strings.Replace(second, "%s", alpha, 1))
	return alpha, r.waitResult(t, "bravo").Ticket
}

// Large: a second judge run could miss the shared cause on a filed ticket and open another; a batcher test skips that reload.
func TestJudgeBatch_ASharedCauseAloneJoinsTheTicket(t *testing.T) {
	t.Parallel()
	r := startBatch(t)

	alpha, bravo := r.placePair(t, "ready files=a/one.go estimate=2000", "ready files=b/two.go estimate=2000 same=%s")

	if alpha == "" || bravo != alpha {
		t.Errorf("tickets = %q and %q, want one", alpha, bravo)
	}
}

// Large: a second judge run could miss the shared folder of a filed ticket and open another; a batcher test skips that reload.
func TestJudgeBatch_ASharedFolderAloneJoinsTheTicket(t *testing.T) {
	t.Parallel()
	r := startBatch(t)

	alpha, bravo := r.placePair(t, "ready files=pkg/one.go estimate=2000", "ready files=pkg/two.go estimate=2000")

	if alpha == "" || bravo != alpha {
		t.Errorf("tickets = %q and %q, want one", alpha, bravo)
	}
}

// Large: a second judge run could miss the neighbouring folder of a filed ticket and open another; a batcher test skips that reload.
func TestJudgeBatch_NeighbouringFoldersShareATicket(t *testing.T) {
	t.Parallel()
	r := startBatch(t)

	var placed []string
	for i, file := range []string{"server/judges/a.go", "server/projects/b.go", "webui/c.go", "server/d.go"} {
		tag := fmt.Sprintf("tag%d", i)
		r.fileFollowUp(t, judgeseed.Demo, tag, "ready files="+file+" estimate=2000")
		placed = append(placed, r.waitResult(t, tag).Ticket)
	}

	if placed[0] == "" || placed[1] != placed[0] || placed[3] != placed[0] || placed[2] == placed[0] {
		t.Errorf("tickets = %q, want the first, second and fourth in one and the third in another", placed)
	}
	epics, err := tickets.LoadResolved(judgeseed.Demo, r.demoDir())
	if err != nil {
		t.Fatal(err)
	}
	ready := slices.IndexFunc(epics, func(e tickets.Epic) bool { return e.Name == "ready-follow-ups" })
	if ready < 0 {
		t.Fatalf("no ready-follow-ups epic in %d epics", len(epics))
	}
	if got := epics[ready].BlockedBy; len(got) != 0 {
		t.Errorf("Ready epic blocked_by = %q, want none", got)
	}
}

// Each estimate is within one part, and the two together pass the batch's work
// limit once the harness ratio converts them.
// Large: the work limit applies to the ratio-converted estimates a real judge files, which a unit test of the batcher skips.
func TestJudgeBatch_TheWorkLimitKeepsRelatedFollowUpsApart(t *testing.T) {
	t.Parallel()
	r := startBatch(t)

	alpha, bravo := r.placePair(t, "ready files=export.go estimate=20000", "ready files=export.go estimate=20000")

	if alpha == "" || bravo == "" || bravo == alpha {
		t.Errorf("tickets = %q and %q, want two", alpha, bravo)
	}
}

// Large: a window scaled by the wrong harness median only shows in the ticket a real judge writes.
func TestJudgeBatch_AWindowIsThePlainEstimateTimesThePrintedMedian(t *testing.T) {
	t.Parallel()
	r := startBatch(t)
	const plain = 6000

	r.fileFollowUp(t, judgeseed.Demo, "alpha", "ready estimate=6000")
	_, claude := r.readyTicket(t, r.waitResult(t, "alpha"))
	r.useCodex(t)
	r.fileFollowUp(t, judgeseed.Demo, "bravo", "ready files=other.go estimate=6000")
	_, codex := r.readyTicket(t, r.waitResult(t, "bravo"))

	for harness, got := range map[string]int{"claude": claude.ExpectedContextWindow, "codex": codex.ExpectedContextWindow} {
		median := r.JudgeRatios[harness]
		if median == 0 {
			t.Fatalf("no printed median for %s: %v", harness, r.JudgeRatios)
		}
		if want := int(plain * median); got != want {
			t.Errorf("%s window = %d, want %d (%v x %d)", harness, got, want, median, plain)
		}
	}
}
