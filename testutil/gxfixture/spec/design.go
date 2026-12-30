package spec

import (
	"fmt"
	"slices"
	"time"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/gxfixture/mapfiles"
	"github.com/elentok/gx/tickets"
)

var DesignBase = DesignAt(time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC))

// DesignAt is the design scenario with its stamps placed around now.
func DesignAt(now time.Time) scenario {
	stamp := func(d time.Duration) string { return now.Add(d).UTC().Format("2006-01-02T15:04:05Z") }
	return scenario{
		Epics: []epic{
			{project, "design-epic", []ticket{
				{"01", "first", servertest.TicketOpts{}},
				{"02", "second", servertest.TicketOpts{BlockedBy: []string{"01"}}},
				{"03", "timed", servertest.TicketOpts{Status: "done", ClaimedAt: stamp(0), DoneAt: stamp(150 * time.Second)}},
			}},
			{project, "design-epic-impl", []ticket{
				{"01", "build", servertest.TicketOpts{}},
			}},
		},
		DesignSteps: map[string]string{project + ":design-epic": string(tickets.StepResolveTickets)},
		EpicMeta: map[string]string{
			project + ":design-epic": "status: open\nkind: map\ndesign_started_at: " + stamp(-time.Hour) + "\n" + ImplSlicesMeta("design-epic"),
			// The held worker never stamps started_at, which a running card's time reads.
			project + ":design-epic-impl": "status: open\ncreated_at: " + stamp(-30*time.Minute) + "\nstarted_at: " + stamp(-15*time.Minute) + "\n",
		},
	}
}

func DesignTwoLive() scenario {
	sc := DesignBase
	sc.LinkedDesigns = []string{project + ":design-epic"}
	sc.OpenDesigns = []string{project + ":design-epic"}
	return sc
}

// DesignJoined is the design scenario with its design session open and idle
// after one plain turn. A card reads "Creating tickets" at the create-tickets
// step only while a session runs; without one the card is a paused Design.
func DesignJoined() scenario {
	sc := DesignBase
	sc.DesignByMap = map[string][]string{project + ":design-epic": {agentfake.DesignTurnPlain}}
	sc.OpenDesigns = []string{project + ":design-epic"}
	return sc
}

// Models the tier scenarios configure: the strongest tier and worker tier of
// the demo project, and a worker model the fake claude refuses to start with.
const (
	StrongestModel = "opus"
	WorkerModel    = "claude-sonnet-5-5"
	staleProject   = "stale"
	// plainProject sets no tiers of its own, so its design session runs the empty global one.
	plainProject = "plain"
)

var emptyStrongest = []string{`agents.claude.strongest.model=""`, `agents.claude.strongest.effort=""`}

// tierAgents is project.json's agents key: a strongest and a worker model.
func tierAgents(worker string) string {
	return `,"agents":{"claude":{"model":"` + worker + `","effort":"medium","strongest":{"model":"` + StrongestModel + `","effort":"max"}}}`
}

// mapMeta is the ticket.md frontmatter of an open map at step.
func mapMeta(step string) string {
	return "status: open\nkind: map\ndesign_step: " + step + "\n"
}

// DesignModelTiers opens one design session on each of four maps: at chart
// (strongest), at a later step (worker), at a later step with an unconfirmed
// destination (strongest) and with no design step (strongest).
func DesignModelTiers() scenario {
	addr := func(name string) string { return project + ":" + name }
	return scenario{
		Epics: []epic{
			{project, "tier-chart", nil},
			{project, "tier-later", nil},
			{project, "tier-unconfirmed", nil},
			{project, "tier-no-step", nil},
			{plainProject, "tier-empty", nil},
		},
		// A project cannot blank a tier its global config sets, so the global strongest tier is
		// empty and demo, which sets its own, is the only project that has a model.
		Config:       emptyStrongest,
		ProjectExtra: map[string]string{project: tierAgents(WorkerModel)},
		EpicMeta: map[string]string{
			plainProject + ":tier-empty": mapMeta(string(tickets.StepChart)),
			addr("tier-chart"):           mapMeta(string(tickets.StepChart)),
			addr("tier-later"):           mapMeta(string(tickets.StepResolveTickets)),
			addr("tier-unconfirmed"):     mapMeta(string(tickets.StepResolveTickets)) + "destination_unconfirmed: true\n",
			addr("tier-no-step"):         "status: open\nkind: map\n",
		},
		OpenDesigns: []string{addr("tier-chart"), addr("tier-later"), addr("tier-unconfirmed"), addr("tier-no-step"), plainProject + ":tier-empty"},
	}
}

// ChartingHandoff opens a design session on three maps at the chart step, then
// moves each to the next step, so the session is due the handoff to the worker
// tier. The sessions differ in how they get there: auto-advance on (the agent
// ends its run and the countdown runs), auto-advance off (a person presses
// Continue), and a project whose worker model is stale, so the restart fails.
func ChartingHandoff() scenario {
	auto, manual, stale := project+":handoff-auto", project+":handoff-manual", staleProject+":handoff-stale"
	return scenario{
		Epics: []epic{
			{project, "handoff-auto", nil},
			{project, "handoff-manual", nil},
			{staleProject, "handoff-stale", nil},
		},
		ProjectExtra: map[string]string{
			project:      tierAgents(WorkerModel),
			staleProject: tierAgents(agentfake.StaleModel),
		},
		EpicMeta: map[string]string{
			auto:   mapMeta(string(tickets.StepChart)),
			manual: mapMeta(string(tickets.StepChart)),
			stale:  mapMeta(string(tickets.StepChart)),
		},
		DesignByMap: map[string][]string{
			auto:   {agentfake.DesignTurnRunEnd},
			manual: {agentfake.DesignTurnPlain},
			stale:  {agentfake.DesignTurnPlain},
		},
		OpenDesigns:    []string{auto, manual, stale},
		AutoAdvanceOff: []string{manual, stale},
		AdvanceSteps: map[string]string{
			auto:   string(tickets.StepResolveTickets),
			manual: string(tickets.StepResolveTickets),
			stale:  string(tickets.StepResolveTickets),
		},
	}
}

// GrillingStats is the design scenario with conversation records that carry
// fixed Grilling items; see the scenario map for the totals they sum to.
func GrillingStats() scenario {
	sc := DesignBase
	sc.Conversations = func(now time.Time) (time.Time, []conversations.Record) {
		noon := func(daysAgo int) time.Time {
			return time.Date(now.Year(), now.Month(), now.Day()-daysAgo, 12, 0, 0, 0, time.Local)
		}
		rec := func(id, ticket string, items ...conversations.GrillingItem) conversations.Record {
			return conversations.Record{ID: id, Dir: "/tmp/" + id, Harness: "claude", Ticket: ticket, Design: true, Grilling: items}
		}
		item := func(id string, daysAgo, questions, words int) conversations.GrillingItem {
			return conversations.GrillingItem{MessageID: id, At: noon(daysAgo), Questions: questions, Words: words}
		}
		return noon(12), []conversations.Record{
			rec("conv-a", "demo:design-epic/01", item("m1", 25, 2, 100), item("m2", 17, 3, 150)),
			rec("conv-b", "other:plan-epic/01", item("m3", 17, 1, 40), item("m4", 3, 4, 200)),
			rec("conv-c", "demo:design-epic/01", item("m5", 3, 2, 60)),
			rec("conv-uncounted", "demo:design-epic/01"),
			// A plain session: not Design, so its record has no counts.
			{ID: "conv-plain", Dir: "/tmp/conv-plain", Harness: "claude", Ticket: "demo:design-epic/01"},
		}
	}
	return sc
}

// DoneAt is a merged ticket claimed an hour before it closed at stamp.
func DoneAt(stamp string) servertest.TicketOpts {
	closed, _ := time.Parse(time.RFC3339, stamp)
	return servertest.TicketOpts{Status: "done", ClaimedAt: closed.Add(-time.Hour).Format(time.RFC3339), DoneAt: stamp}
}

// DesignHold is the design scenario with the first design turn held busy for
// good, so a session stays running instead of racing to its Grilling round.
// Hold also freezes ticket workers, which this scenario does not run.
func DesignHold() scenario {
	sc := DesignBase
	sc.Hold = true
	sc.DesignHold = true
	return sc
}

// DesignScript is the design scenario with the map at step and the design
// agent playing turns, one per prompt in order.
// DesignQuestionWait is chat-capture with a design session whose first turn, a
// Grilling round, is held busy until the hold file is removed (DesignHold). A
// test opens the session with `gx designs open`, sets focus and AFK, then
// removes the hold; the session then waits on the round. Hold also freezes
// ticket workers, which this scenario does not run.
func DesignQuestionWait() scenario {
	sc := DesignScript(tickets.StepResolveTickets, agentfake.DesignTurnRound, agentfake.DesignTurnRound)
	sc.ChatCapture = true
	sc.Hold = true
	sc.DesignHold = true
	return sc
}

// DesignBranchReadyImplTickets is how many tickets the impl epic of
// DesignBranchReady holds.
const DesignBranchReadyImplTickets = 3

// DesignBranchReady is chat-capture with the map at create-tickets and an impl
// epic of DesignBranchReadyImplTickets tickets. A test moves the map to branch
// while the server runs: `gx tickets set demo:design-epic --design-step branch`.
func DesignBranchReady() scenario {
	sc := DesignScript(tickets.StepCreateTickets, agentfake.DesignTurnRunEnd)
	sc.ChatCapture = true
	sc.Epics = slices.Clone(sc.Epics)
	impl := make([]ticket, 0, DesignBranchReadyImplTickets)
	for i := 1; i <= DesignBranchReadyImplTickets; i++ {
		impl = append(impl, ticket{fmt.Sprintf("%02d", i), fmt.Sprintf("build-%d", i), servertest.TicketOpts{}})
	}
	sc.Epics[1] = epic{project, "design-epic-impl", impl}
	return sc
}

// DesignImagesCount is how many images DesignImages attaches to the map.
const DesignImagesCount = 4

// DesignImages is a Design with DesignImagesCount attached images and its
// first round open.
func DesignImages() scenario {
	sc := DesignScript(tickets.StepResolveTickets, agentfake.DesignTurnRound)
	sc.EpicImages = map[string]int{project + ":design-epic": DesignImagesCount}
	block, files := mapfiles.Seed(RootToken, project+"/design-epic")
	sc.EpicBody = map[string]string{project + ":design-epic": "## Initial prompt\n\nPlan the screens in these.\n\n" +
		SeededImagesList("design-epic", DesignImagesCount) + "\n\n" + block + "\n"}
	sc.Files = files
	sc.OpenDesigns = []string{project + ":design-epic"}
	return sc
}

func DesignScript(step tickets.DesignStep, turns ...string) scenario {
	sc := DesignBase
	sc.DesignSteps = map[string]string{project + ":design-epic": string(step)}
	sc.Design = turns
	return sc
}
