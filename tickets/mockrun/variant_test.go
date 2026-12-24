package mockrun_test

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/mockcapture"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/mockresults"
)

const variantHTML = mockHTML + `
<section data-mock-state="down" data-mock-width="390" data-mock-scenario="s" data-mock-left-out="strip" hidden><b data-mock-part="pill"></b></section>`

// chainTicket is a ticket that lists parts of state "down".
func (p project) chainTicket(t *testing.T, id, frontmatter, parts string) string {
	t.Helper()
	body := "## Mock check\n\n- " + p.mock + ", down, 390px, parts: " + parts + "\n"
	testutil.WriteFile(t, p.epic, "issues/"+id+"-t.md",
		"---\nid: \""+id+"\"\nstatus: claimed\ntype: implement\n"+frontmatter+"---\n\n# T\n\n"+body)
	return p.epic + "/issues/" + id + "-t.md"
}

// leftOut runs the check on ticket and returns the set of the state it compared.
func (p project) leftOut(t *testing.T, ticket string) []string {
	t.Helper()
	var got []string
	out, err := p.run(context.Background(), ticket, p.deps(passing))
	if err != nil {
		t.Fatalf("Run: %v\n%s", err, out)
	}
	d := p.deps(passing)
	d.Compare = func(_ context.Context, _ mockcapture.Browser, req mockcapture.CompareRequest) (mockcapture.Compared, error) {
		got = req.State.LeftOut
		return passing(req.State.Name)
	}
	if out, err := p.run(context.Background(), ticket, d); err != nil {
		t.Fatalf("Run: %v\n%s", err, out)
	}
	return got
}

func TestRun_AnEarlierTicketIsCheckedAgainstTheVariant(t *testing.T) {
	p := newProject(t)
	testutil.WriteFile(t, p.epic, "mocks/01.html", variantHTML)
	ticket := p.chainTicket(t, "02", "", "pill")
	later := p.chainTicket(t, "03", "blocked_by: [\"02\"]\n", "strip")

	if got := p.leftOut(t, ticket); !slices.Equal(got, []string{"strip"}) {
		t.Errorf("left out = %v, want [strip]", got)
	}

	ids, err := mockresults.CurrentIDs(p.repo)
	if err != nil {
		t.Fatal(err)
	}
	freshness := func() string {
		return mockresults.Statuses(p.projectDir(), "x:demo/02", read(t, ticket), ids)[0].Freshness
	}
	if got := freshness(); got != mockresults.Fresh {
		t.Errorf("freshness = %s, want fresh", got)
	}
	if err := os.Remove(later); err != nil {
		t.Fatal(err)
	}
	if got := freshness(); got != mockresults.Stale {
		t.Errorf("freshness after the set changed = %s, want stale", got)
	}
}

func TestRun_AHandedStateLeavesOutWhatWaitsForTheParent(t *testing.T) {
	p := newProject(t)
	testutil.WriteFile(t, p.epic, "mocks/01.html", variantHTML)
	p.chainTicket(t, "02", "", "pill")
	child := p.chainTicket(t, "02a", "parent: \"02\"\n", "pill")
	p.chainTicket(t, "03", "blocked_by: [\"02\"]\n", "strip")

	if got := p.leftOut(t, child); !slices.Equal(got, []string{"strip"}) {
		t.Errorf("left out = %v, want [strip]", got)
	}
}

func TestRun_AStateOnlyALaterPartCanReachIsSkipped(t *testing.T) {
	p := newProject(t)
	testutil.WriteFile(t, p.epic, "mocks/01.html", mockHTML+`
	<section data-mock-state="down" data-mock-width="390" data-mock-left-out="strip" data-mock-unreachable="true" hidden></section>`)
	ticket := p.chainTicket(t, "02", "", "pill")
	p.chainTicket(t, "03", "blocked_by: [\"02\"]\n", "strip")

	out, err := p.run(context.Background(), ticket, p.deps(passing))
	if err != nil || !strings.Contains(out, "01.html down 390: skipped: only the later part(s) strip can reach this state") {
		t.Errorf("err = %v, out = %q", err, out)
	}
	if got := lines(t, ticket); len(got) != 0 || *p.stopped != 0 {
		t.Errorf("lines = %q, fixtures = %d, want none", got, *p.stopped)
	}
}

func TestRun_AMissingVariantFailsTheStateByName(t *testing.T) {
	p := newProject(t)
	ticket := p.chainTicket(t, "02", "", "pill")
	p.chainTicket(t, "03", "blocked_by: [\"02\"]\n", "strip")

	out, err := p.run(context.Background(), ticket, p.deps(passing))
	if err == nil {
		t.Errorf("err = nil, out = %q", out)
	}
	for _, want := range []string{`state "down" has no variant without strip`, "gx mock save <states.json> --out " + p.mock + " --leave-out strip"} {
		if !strings.Contains(out, want) {
			t.Errorf("out = %q, want %q", out, want)
		}
	}
	if *p.stopped != 0 {
		t.Errorf("started %d fixtures on the full state, want 0", *p.stopped)
	}
}
