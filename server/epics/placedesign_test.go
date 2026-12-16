package epics

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketspec"
)

func TestPlaceDesign_Working(t *testing.T) {
	t0 := time.Unix(100, 0)
	cases := []struct {
		name  string
		act   designActivity
		step  wire.ProgressStep
		words string
		work  bool
		impl  bool
	}{
		{"reported step wins", designActivity{running: true, working: true, reportedStep: "grill-findings"}, wire.ProgressSpec, "Reviewing", true, false},
		{"unknown report falls to map step", designActivity{running: true, working: true, reportedStep: "zzz"}, wire.ProgressResolveTickets, "Researching", true, false},
		{"subagent only falls to map step", designActivity{running: true, working: true, delegating: true}, wire.ProgressBranch, "Branching", true, false},
		{"done never works", designActivity{running: true, working: true}, wire.ProgressDone, "Designing", false, false},
		{"idle session does not work", designActivity{running: true}, wire.ProgressSpec, "Designing", false, false},
		{"no session does not work", designActivity{}, wire.ProgressCreateTickets, "Designing", false, false},
		{"creating works while idle", designActivity{running: true}, wire.ProgressCreateTickets, "Creating tickets", true, true},
		{"creating works in a countdown", designActivity{running: true, countdownAt: t0}, wire.ProgressCreateTickets, "Creating tickets", true, true},
		{"planning works while idle without drafts or impl", designActivity{running: true}, wire.ProgressCreateTickets, "Creating tickets", true, false},
		{"a countdown before planning is not creating", designActivity{running: true, countdownAt: t0}, wire.ProgressCreateTickets, "Designing", false, false},
		{"countdown otherwise keeps words", designActivity{running: true, working: true, countdownAt: t0}, wire.ProgressSpec, "Designing", false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := designPlacementFor("proj:map", c.step, false, c.impl, c.act, time.Time{})
			if p.working != c.work {
				t.Fatalf("working = %v, want %v", p.working, c.work)
			}
			if c.work {
				if p.workingWord != c.words || p.statusWords != c.words+"..." {
					t.Fatalf("word %q words %q, want %q", p.workingWord, p.statusWords, c.words)
				}
			} else if p.statusWords != c.words || p.workingWord != "" {
				t.Fatalf("words %q word %q", p.statusWords, p.workingWord)
			}
		})
	}
}

func TestPlaceDesign_QuestionBeatsWorking(t *testing.T) {
	p := designPlacementFor("proj:map", wire.ProgressSpec, false, false, designActivity{running: true, working: true, asking: true}, time.Time{})
	if p.section != wire.SectionNeedsYou || p.working {
		t.Fatalf("section %q working %v", p.section, p.working)
	}
}

func TestDecorateLive_MapWorkingFlag(t *testing.T) {
	root := queue.RootRef{Project: "p", Epic: "map"}
	e := tickets.Epic{Name: "map", IsMap: true}
	for _, c := range []struct {
		name string
		info wire.SessionInfo
		want bool
	}{
		{"turn", wire.SessionInfo{Status: wire.SessionStatus{State: wire.SessionWorking}}, true},
		{"starting", wire.SessionInfo{Status: wire.SessionStatus{State: wire.SessionStarting}}, true},
		{"subagent", wire.SessionInfo{Status: wire.SessionStatus{State: wire.SessionWorking, Background: true}}, true},
		{"idle", wire.SessionInfo{Status: wire.SessionStatus{State: wire.SessionIdle}}, false},
		{"exited", wire.SessionInfo{Status: wire.SessionStatus{State: wire.SessionExited}}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			c.info.Design, c.info.Ticket = true, "p:map/01"
			deps := fakeEpics()
			deps.Sessions = fakeSessions{list: []wire.SessionInfo{c.info}}
			deps.DesignUncharted = func(string, tickets.Epic) (bool, error) { return false, nil }
			d := wire.EpicDetail{Address: root.String()}
			New(deps).decorateLive(&d, root, e)
			if d.Working != c.want {
				t.Fatalf("Working = %v, want %v", d.Working, c.want)
			}
		})
	}
}

func TestDecorateDesignCard_CreateTickets(t *testing.T) {
	m := tickets.Epic{Name: "map", IsMap: true}
	impl := &wire.EpicListRow{Address: "proj:map-impl", Total: 4}
	var row wire.EpicListRow
	row.Address, row.ProgressStep = "proj:map", wire.ProgressCreateTickets
	cards := []sliceCard{{row: *impl}}
	decorateDesignCardSlices(&row, m, cards, designActivity{running: true})
	if !row.Working || row.WorkingWord != "Creating tickets" || row.WorkKind != wire.WorkKindDesign ||
		row.StatusWords != "Creating tickets (4 so far)..." || row.RingProgress != 0 {
		t.Fatalf("idle session: %+v", row)
	}

	row = wire.EpicListRow{Address: "proj:map", ProgressStep: wire.ProgressCreateTickets}
	decorateDesignCardSlices(&row, m, cards, designActivity{})
	if row.Working || row.StatusWords != "Designing" || row.Reason != "No design session is running" ||
		strings.Contains(row.StatusWords, "so far") {
		t.Fatalf("no session: %+v", row)
	}
}

func TestDecorateDesignCardSlices_QuestionWinsAndTotalsSum(t *testing.T) {
	m := tickets.Epic{Name: "map", IsMap: true}
	cards := []sliceCard{
		{row: wire.EpicListRow{Address: "proj:map-impl", Section: wire.SectionImplementing, Done: 1, Total: 2}},
		{row: wire.EpicListRow{Address: "proj:map-part-2", Section: wire.SectionImplementing, Done: 1, Total: 3}},
	}
	var row wire.EpicListRow
	row.Address, row.ProgressStep = "proj:map", wire.ProgressBranch
	decorateDesignCardSlices(&row, m, cards, designActivity{running: true, asking: true})
	if row.Section != wire.SectionNeedsYou || row.StatePill != PillQuestion {
		t.Errorf("section %q pill %q, want needs-you Question", row.Section, row.StatePill)
	}
	if want := []string{"proj:map", "proj:map-impl", "proj:map-part-2"}; !slices.Equal(row.Addresses, want) {
		t.Errorf("addresses = %v, want %v", row.Addresses, want)
	}
	if row.Done != 2 || row.Total != 5 || row.RingProgress != 40 {
		t.Errorf("done %d total %d ring %d, want 2, 5, 40", row.Done, row.Total, row.RingProgress)
	}
	if want := []string{"proj:map-impl", "proj:map-part-2"}; !slices.Equal(row.Slices, want) {
		t.Errorf("slices = %v, want %v", row.Slices, want)
	}

	row = wire.EpicListRow{Address: "proj:map", ProgressStep: wire.ProgressCreateTickets}
	decorateDesignCardSlices(&row, m, cards, designActivity{running: true})
	if row.StatusWords != "Creating tickets (5 so far)..." {
		t.Errorf("status words = %q, want the sum over both Slices", row.StatusWords)
	}
	if want := []string{"proj:map", "proj:map-impl", "proj:map-part-2"}; !slices.Equal(row.Addresses, want) {
		t.Errorf("create-tickets addresses = %v, want %v", row.Addresses, want)
	}
}

func TestDecorateDesignCard_Planning(t *testing.T) {
	drafted := tickets.Epic{Name: "map", IsMap: true, Path: t.TempDir()}
	manifest := filepath.Join(drafted.Path, ticketspec.DraftsDir, ticketspec.DraftManifestName)
	if err := os.MkdirAll(filepath.Dir(manifest), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifest, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	planning := tickets.Epic{Name: "map", IsMap: true, Path: t.TempDir()}
	counted := tickets.Epic{Name: "map", IsMap: true, Path: t.TempDir()}
	countedManifest := filepath.Join(counted.Path, ticketspec.DraftsDir, ticketspec.DraftManifestName)
	if err := os.MkdirAll(filepath.Dir(countedManifest), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(countedManifest, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	progress := ticketspec.Progress{Tickets: []ticketspec.TicketProgress{
		{Slug: "first", State: ticketspec.ProgressWritten},
		// Published counts as written whatever its row still says.
		{Slug: "second", State: ticketspec.ProgressWaiting},
		{Slug: "third", State: ticketspec.ProgressRefused},
	}}
	if err := ticketspec.WriteProgress(countedManifest, progress); err != nil {
		t.Fatal(err)
	}
	published := tickets.Epic{Tickets: []tickets.Ticket{{Identifier: "02", Path: "issues/02-second.md"}}}
	countdown := designActivity{running: true, countdownAt: time.Unix(100, 0)}
	for _, c := range []struct {
		name  string
		m     tickets.Epic
		impl  tickets.Epic
		act   designActivity
		work  bool
		words string
	}{
		{"planning", planning, tickets.Epic{}, designActivity{running: true}, true, "Planning tickets..."},
		{"countdown before planning", planning, tickets.Epic{}, countdown, false, "Designing"},
		{"drafts without progress in a countdown", drafted, tickets.Epic{}, countdown, true, "Creating tickets..."},
		{"counted", counted, published, designActivity{running: true}, true, "Creating tickets (2 of 3 written)"},
	} {
		t.Run(c.name, func(t *testing.T) {
			row := wire.EpicListRow{Address: "proj:map", ProgressStep: wire.ProgressCreateTickets}
			var cards []sliceCard
			if len(c.impl.Tickets) > 0 {
				cards = []sliceCard{{row: wire.EpicListRow{Address: "proj:map-impl", Total: len(c.impl.Tickets)}, epic: c.impl}}
			}
			decorateDesignCardSlices(&row, c.m, cards, c.act)
			if row.Working != c.work || row.StatusWords != c.words {
				t.Fatalf("working %v words %q, want %v %q", row.Working, row.StatusWords, c.work, c.words)
			}
			if c.work && (row.WorkingWord != "Creating tickets" || row.RingProgress != 0) {
				t.Fatalf("word %q ring %d", row.WorkingWord, row.RingProgress)
			}
		})
	}
}
