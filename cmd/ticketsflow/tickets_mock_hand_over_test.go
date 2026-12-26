package ticketsflow

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/mockapprovals"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/mockresults"
	"github.com/elentok/gx/tickets/ticketlog"
)

// handOverFixture is project mine with epic "epic": claimed ticket 02 holds the
// unsettled mock state "down" (pill failed and approved, strip never run), open
// ticket 03 is blocked by 02 and open ticket 04 is a verify ticket.
type handOverFixture struct {
	cwd, mock, orig, target, verify string
}

func newHandOverFixture(t *testing.T) handOverFixture {
	t.Helper()
	repo, project := setupShowProject(t)
	// A trunk tree with testutil/gxfixture, or the finish gate exempts the project.
	if err := os.MkdirAll(filepath.Join(repo, "testutil", "gxfixture"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "testutil", "gxfixture", "f.go"), []byte("package gxfixture\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	testutil.CommitAll(t, repo, "add gxfixture")
	// A short root outside the project: the approval event summary holds the mock
	// path and is capped at 160 characters.
	root, err := os.MkdirTemp("/tmp", "mk")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	mock := filepath.Join(root, "01.html")
	if err := os.WriteFile(mock, []byte(`<div data-mock-state="down"><b data-mock-part="pill"></b><i data-mock-part="strip"></i></div>`), 0o644); err != nil {
		t.Fatal(err)
	}
	result := mockresults.Result{File: mock, State: "down", Width: "390", Part: "pill", Verdict: "fail",
		Binding: "web:", MockHash: mockresults.Hashes{}.Of(mock, "down", false, nil), Note: "pill border-radius"}.Line()
	body := "# T\n\n## Mock check\n\n- `" + mock + "`, down, 390px, parts: pill, strip\n\n## Mock results\n\n" + result + "\n"
	issues := filepath.Join(project, "epic", "issues")
	f := handOverFixture{cwd: repo, mock: mock,
		orig:   filepath.Join(issues, "02-orig.md"),
		target: filepath.Join(issues, "03-target.md"),
		verify: filepath.Join(issues, "04-verify.md")}
	writeTicketFile(t, f.orig, "---\nid: \"02\"\nstatus: claimed\ntype: implement\n---\n"+body)
	writeTicketFile(t, f.target, "---\nid: \"03\"\nstatus: open\ntype: implement\nblocked_by: [\"02\"]\n---\n# Target\n")
	writeTicketFile(t, f.verify, "---\nid: \"04\"\nstatus: open\ntype: verify\nblocked_by: [\"02\"]\n---\n# Verify\n")
	a := mockapprovals.Approval{Mock: mock, State: "down", Part: "pill", Property: "border-radius", Citation: "ticket proj:map/05"}
	if err := mockapprovals.Write(f.orig, a, ticketlog.SourceCLI); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f handOverFixture) handOver(t *testing.T, to string) (string, error) {
	t.Helper()
	return runIn(t, f.cwd, "tickets", "mock", "hand-over", "mine:epic/02", "mine:epic/"+to, "--mock", f.mock, "--state", "down")
}

func (f handOverFixture) finish(t *testing.T) error {
	t.Helper()
	_, err := runIn(t, f.cwd, "tickets", "set", "mine:epic/02", "--iteration-status", "finished")
	return err
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestMockHandOver_MovesStateToTargetAndSettlesOriginal(t *testing.T) {
	f := newHandOverFixture(t)
	if err := f.finish(t); err == nil || !strings.Contains(err.Error(), "down") {
		t.Fatalf("finish before the hand-over = %v, want a refusal listing the state", err)
	}

	if _, err := f.handOver(t, "03"); err != nil {
		t.Fatal(err)
	}

	tb := readFile(t, f.target)
	for _, want := range []string{"`" + f.mock + "`, down, 390px, parts: pill, strip", "pill border-radius", "border-radius | ticket proj:map/05"} {
		if !strings.Contains(tb, want) {
			t.Errorf("target lacks %q:\n%s", want, tb)
		}
	}
	if ob := readFile(t, f.orig); !strings.Contains(ob, mockresults.HandedPrefix+"mine:epic/03") {
		t.Errorf("original lacks the handed line:\n%s", ob)
	}
	evs, err := ticketlog.ReadLog(f.target)
	if err != nil || len(evs) != 1 || evs[0].Type != ticketlog.EventMockCopy || evs[0].SourceTicket != "mine:epic/02" || evs[0].SourceSeq == 0 {
		t.Errorf("target events = %+v, %v; want one mock.copy naming ticket 02 and its event", evs, err)
	}
	if err := f.finish(t); err != nil {
		t.Errorf("finish after the hand-over: %v", err)
	}
}

func TestMockHandOver_RefusalExitsOneAndChangesNothing(t *testing.T) {
	f := newHandOverFixture(t)
	before := [2]string{readFile(t, f.orig), readFile(t, f.verify)}

	_, err := f.handOver(t, "04")
	if err == nil || !strings.Contains(err.Error(), "hand-over refused") {
		t.Fatalf("hand-over to a verify ticket = %v, want a refusal", err)
	}
	if after := [2]string{readFile(t, f.orig), readFile(t, f.verify)}; after != before {
		t.Errorf("a refusal changed a ticket")
	}
	if _, err := os.Stat(ticketlog.LogPath(f.verify)); err == nil {
		t.Errorf("a refusal wrote a log")
	}
	if err := f.finish(t); err == nil || !strings.Contains(err.Error(), "down") {
		t.Errorf("finish after a refused hand-over = %v, want the state listed", err)
	}
}

func TestMockHandOver_CommitlessFinishRefusedWithForkAdvice(t *testing.T) {
	f := newHandOverFixture(t)
	before := [2]string{readFile(t, f.orig), readFile(t, f.target)}

	_, err := runIn(t, f.cwd, "tickets", "set", "mine:epic/02", "--iteration-status", "finished", "--commitless", "true")
	if err == nil {
		t.Fatal("commitless finish with an unsettled state succeeded")
	}
	for _, want := range []string{"gx tickets mock hand-over", "fork a child ticket", "gx tickets mock check"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("refusal lacks %q:\n%v", want, err)
		}
	}
	if after := [2]string{readFile(t, f.orig), readFile(t, f.target)}; after != before {
		t.Errorf("a refusal changed a ticket")
	}
}

func TestMockHandOver_ForkLinksSettleThenRefuseWithoutProgress(t *testing.T) {
	f := newHandOverFixture(t)
	fork := func(parent, slug, body string) error {
		d := testDeps(t, &bytes.Buffer{}, &bytes.Buffer{}, func() (string, error) { return f.cwd, nil })
		d.Stdin = strings.NewReader(body)
		return execute(t, []string{"tickets", "add", "mine:epic", "--parent", parent, "--slug", slug, "--expected-context-window", "40000", "--body", "-"}, d)
	}
	if err := fork("02", "child", "# Child\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.finish(t); err != nil {
		t.Errorf("finish after the fork copied the state: %v", err)
	}
	// The child settles nothing, so the first no-progress link needs a recovery plan.
	link := func(parent, slug string) error {
		return fork(parent, slug, "# Link\n\n## Recovery plan\n\n"+fmt.Sprintf("%s settled nothing; run the strip part first.\n", parent))
	}
	if err := link("02a", "link-a"); err != nil {
		t.Fatal(err)
	}
	err := link("02a1", "link-b")
	if err == nil || !strings.Contains(err.Error(), "gx tickets mock hand-over mine:epic/02a1 mock-review") {
		t.Fatalf("second no-progress link = %v, want the hand-over command", err)
	}
}
