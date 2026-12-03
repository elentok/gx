package readyepic_test

import (
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/readyepic"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketspec"
)

const partBody = "## What to build\n\nBuild it.\n\n## Test seams\n\n- none\n\n## Where to look\n\n- a.go\n\n## Acceptance criteria\n\n- [ ] works\n"

func TestLayout_DecisionsReadBackAsTheSameList(t *testing.T) {
	t.Parallel()
	from := readyepic.FollowUp{
		Address: "p:follow-ups/05", Commit: "abc1234", Files: []string{"a.go"},
		Decisions: []string{"chose the small store", "kept the\nold name (decided by agent)"},
		Evidence:  "seen in a.go",
	}

	body := readyepic.Render("Fix it", partBody, from)

	got := readyepic.Decisions(body)["p:follow-ups/05"]
	want := []string{"chose the small store", "kept the old name"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("decisions = %q, want %q", got, want)
	}
	if n := strings.Count(body, "(decided by agent)"); n != 2 {
		t.Errorf("body has %d agent marks, want one per bullet:\n%s", n, body)
	}
	for _, name := range readyepic.PartSections {
		if !strings.Contains(body, "## "+name+"\n\n### From p:follow-ups/05\n") {
			t.Errorf("body lacks the %s section:\n%s", name, body)
		}
	}
	if !strings.HasSuffix(body, "#### Evidence\n\nseen in a.go\n") {
		t.Errorf("Evidence is not the last part:\n%s", body)
	}
}

func TestLayout_NoChoicesMeansNoDecisionsPart(t *testing.T) {
	t.Parallel()
	body := readyepic.Render("Fix it", partBody, readyepic.FollowUp{Address: "p:follow-ups/05", Evidence: "e"})
	if strings.Contains(body, "Decisions") || len(readyepic.Decisions(body)) != 0 {
		t.Errorf("body has a Decisions part:\n%s", body)
	}
}

func TestLayout_HeadingsInTheJudgesTextAreDemoted(t *testing.T) {
	t.Parallel()
	text := "## What to build\n\nDo it.\n\n### Deeper\n"
	from := readyepic.FollowUp{Address: "p:follow-ups/05", Evidence: "## Look\n### here\n```\n## in a fence\n```"}

	body := readyepic.Render("Fix it", text, from)

	for _, want := range []string{"##### Deeper", "## in a fence\n```", "##### Look", "###### here"} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %q:\n%s", want, body)
		}
	}
	if schema.HasSection(body, "Look") {
		t.Errorf("the Judge's headings opened a section:\n%s", body)
	}
	if got := schema.Section(body, "What to build"); !strings.HasPrefix(got, "### From p:follow-ups/05") {
		t.Errorf("What to build = %q", got)
	}
}

func TestLayout_EvidenceTextIsNotReadBack(t *testing.T) {
	t.Parallel()
	const evidence = "#### Decisions\n\n- not a decision\n- Title: Not the title"
	next := readyepic.Render("Second one", partBody, readyepic.FollowUp{
		Address: "p:follow-ups/06", Decisions: []string{"second choice"}, Evidence: "e",
	})
	nextBlock := "\n### From p:follow-ups/06\n" + strings.SplitN(schema.Section(next, "Follow-ups"), "\n", 2)[1]

	for name, decisions := range map[string][]string{"with decisions": {"real choice"}, "without decisions": nil} {
		body := readyepic.Render("First one", partBody, readyepic.FollowUp{
			Address: "p:follow-ups/05", Decisions: decisions, Evidence: evidence,
		}) + nextBlock

		wantMembers := []readyepic.Member{
			{Address: "p:follow-ups/05", Title: "First one", Decisions: decisions},
			{Address: "p:follow-ups/06", Title: "Second one", Decisions: []string{"second choice"}},
		}
		if got := readyepic.Members(body); !reflect.DeepEqual(got, wantMembers) {
			t.Errorf("%s: members = %+v, want %+v", name, got, wantMembers)
		}
		want := map[string][]string{"p:follow-ups/06": {"second choice"}}
		if decisions != nil {
			want["p:follow-ups/05"] = decisions
		}
		if got := readyepic.Decisions(body); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: decisions = %q, want %q", name, got, want)
		}
	}
}

func publish(t *testing.T, projectDir, address string, parts []readyepic.Part) []string {
	t.Helper()
	got, _, err := readyepic.Publish(readyepic.Request{
		ConversationsDir: t.TempDir(), ProjectDir: projectDir, Project: "proj",
		From:    readyepic.FollowUp{Address: address, Evidence: "e"},
		Harness: "claude", Parts: parts,
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func twoParts() []readyepic.Part {
	return []readyepic.Part{
		{Title: "First one", Body: partBody, Estimate: 3000, Files: []string{"a.go"}},
		{Title: "Second one", Body: partBody, Estimate: 4000, Files: []string{"b.go"}, BlockedBy: []int{1}},
	}
}

func TestPublish_TheTicketHoldsTheSavedFieldsAndValidates(t *testing.T) {
	t.Parallel()
	projectDir := t.TempDir()

	got := publish(t, projectDir, "proj:follow-ups/05", twoParts())

	p := filepath.Base(projectDir)
	if want := []string{p + ":ready-follow-ups/02", p + ":ready-follow-ups/03"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("addresses = %q, want %q", got, want)
	}
	epic := tickets.LoadEpic(projectDir, "ready-follow-ups")
	var types []string
	for _, tk := range epic.Tickets {
		types = append(types, tk.Type)
	}
	if !reflect.DeepEqual(types, []string{"code-review", "implement", "implement"}) {
		t.Errorf("ticket types = %q", types)
	}
	second := epic.Tickets[2]
	tk, err := schema.ParseTicket(second.FilePath())
	if err != nil {
		t.Fatal(err)
	}
	if tk.Status != schema.StatusOpen || tk.PlainEstimate != 4000 || tk.ExpectedContextWindow != 4000 ||
		tk.JudgeHarness != "claude" || !reflect.DeepEqual(tk.Files, []string{"b.go"}) ||
		!reflect.DeepEqual(tk.BlockedBy, []schema.TicketID{"02"}) || !reflect.DeepEqual([]string(tk.OriginalAddress), []string{"proj:follow-ups/05"}) {
		t.Errorf("ticket = %+v", tk)
	}
	if err := tickets.ValidateTickets(projectDir, []string{second.FilePath()}); err != nil {
		t.Errorf("validate: %v", err)
	}
	if misses := ticketspec.PublishShapeMisses("implement", second.Body, 4000); len(misses) > 0 {
		t.Errorf("publish shape misses: %q", misses)
	}
}

func TestPublish_ASecondResultJoinsTheSameEpic(t *testing.T) {
	t.Parallel()
	projectDir := t.TempDir()

	publish(t, projectDir, "proj:follow-ups/05", twoParts()[:1])
	got := publish(t, projectDir, "proj:follow-ups/06", twoParts()[:1])

	if want := []string{filepath.Base(projectDir) + ":ready-follow-ups/03"}; !reflect.DeepEqual(got, want) {
		t.Errorf("addresses = %q, want %q", got, want)
	}
	epics, err := tickets.Load(projectDir)
	if err != nil || len(epics) != 1 {
		t.Errorf("epics = %d (err %v), want one", len(epics), err)
	}
}

func TestPublish_ParallelResultsGiveDistinctIDs(t *testing.T) {
	t.Parallel()
	projectDir := t.TempDir()
	const n = 6
	var mu sync.Mutex
	seen := map[string]bool{}
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			addrs := publish(t, projectDir, "proj:follow-ups/0"+string(rune('1'+i)), twoParts()[:1])
			mu.Lock()
			defer mu.Unlock()
			seen[addrs[0]] = true
		})
	}
	wg.Wait()

	if len(seen) != n {
		t.Errorf("addresses = %v, want %d distinct", seen, n)
	}
	if epics, err := tickets.Load(projectDir); err != nil || len(epics) != 1 {
		t.Errorf("epics = %d (err %v), want one", len(epics), err)
	}
}
