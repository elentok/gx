// Package initiativespec defines the Initiative scenarios. It is a sub-package
// of spec because spec is at its sizeguard limit.
package initiativespec

import (
	"fmt"
	"strings"
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/gxfixture/limitseed"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/initiative"
	sliceslist "github.com/elentok/gx/tickets/slices"
)

const project = limitseed.Project

// Short names for the definition files in this package.
type (
	ticket   = spec.Ticket
	epic     = spec.Epic
	scenario = spec.Scenario
)

// Initiative and Design names the Initiative scenarios seed.
const (
	// InitiativeSlug is the Initiative of the fresh, m1-implementing and m1-gated scenarios.
	InitiativeSlug = "ship-sync"
	// InitiativeDesign1 and InitiativeDesign2 are the Designs of Milestones 1 and 2.
	InitiativeDesign1 = "sync-core"
	InitiativeDesign2 = "sync-retry"
	// InitiativeBrokenSlug is the Initiative of the broken-link scenario.
	InitiativeBrokenSlug = "broken-trip"
	// InitiativeStrayDesign is the Design whose initiative: names no Initiative.
	InitiativeStrayDesign = "stray-design"
	// InitiativeArchivedDesign is the archived Design a Milestone links.
	InitiativeArchivedDesign = "old-design"
	// InitiativeMissingDesign is the Design a Milestone links that is not in the store.
	InitiativeMissingDesign = "gone-design"
)

// Lines that do not parse, one per structured section of the broken-link Initiative.
const (
	UnparsedMilestoneLine  = "- typed by hand, no pipes or goal"
	UnparsedAssumptionLine = "- A9 | typed by hand without its fields"
	UnparsedDeferredLine   = "- typed by hand | to: nowhere"
	UnparsedGateLine       = "remember to ask about this gate"
)

const initiativeMeta = "status: open\nkind: initiative\n"

const implOpenMeta = "status: open\n"

// implMergedMeta is the merged impl meta every existing scenario seeds.
var implMergedMeta = ImplMergedMeta(time.Date(2026, 1, 1, 11, 0, 0, 0, time.UTC))

// ImplMergedMeta is the meta of a merged impl epic: merged at the given time,
// completed an hour earlier.
func ImplMergedMeta(merged time.Time) string {
	const layout = "2006-01-02T15:04:05Z"
	merged = merged.UTC()
	return "status: open\ncompleted_at: " + merged.Add(-time.Hour).Format(layout) +
		"\nmerged_at: " + merged.Format(layout) + "\n"
}

// DesignMeta is the meta of a Design map of a Milestone of the Initiative.
func DesignMeta(initiativeSlug, milestone string) string {
	return "status: open\nkind: map\ninitiative: " + initiativeSlug + "\nmilestone: " + milestone + "\n"
}

// must returns the rendered section text. The seeded values are constants, so
// a render error is a bug in the scenario.
func must(text string, err error) string {
	if err != nil {
		panic("initiative scenario: " + err.Error())
	}
	return text
}

// Sections holds the typed content of an Initiative body; an empty section is
// left out.
type Sections struct {
	Prompt, Destination string
	Milestones          []initiative.Milestone
	Assumptions         []initiative.Assumption
	Deferred            []initiative.DeferredItem
	Gate                []initiative.GateLine
	// Raw lines are written verbatim after the rendered lines of a section.
	RawMilestones, RawAssumptions, RawDeferred, RawGate []string
}

// InitiativeScenario is a scenario holding only the Initiative epic
// (`status: open`, `kind: initiative`) with the sections as its body.
func InitiativeScenario(slug string, s Sections) scenario {
	addr := project + ":" + slug
	return scenario{
		Epics:    []epic{initiativeEpic(slug)},
		EpicMeta: map[string]string{addr: initiativeMeta},
		EpicBody: map[string]string{addr: s.Body(slug)},
	}
}

// Body renders the sections to an Initiative body under the given title.
func (s Sections) Body(title string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", title)
	add := func(heading, text string, raw []string) {
		lines := append(nonEmpty(text), raw...)
		if len(lines) == 0 {
			return
		}
		fmt.Fprintf(&b, "## %s\n\n%s\n\n", heading, strings.Join(lines, "\n"))
	}
	add(initiative.InitialPrompt, s.Prompt, nil)
	add(initiative.Destination, s.Destination, nil)

	var ms []initiative.Entry[initiative.Milestone]
	for _, m := range s.Milestones {
		ms = append(ms, initiative.Parsed(m))
	}
	add(initiative.Milestones, must(initiative.RenderMilestones(ms)), s.RawMilestones)

	var as []initiative.Entry[initiative.Assumption]
	for _, a := range s.Assumptions {
		as = append(as, initiative.Parsed(a))
	}
	add(initiative.Assumptions, must(initiative.RenderAssumptions(as)), s.RawAssumptions)

	var ds []initiative.Entry[initiative.DeferredItem]
	for _, d := range s.Deferred {
		ds = append(ds, initiative.Parsed(d))
	}
	add(initiative.Deferred, must(initiative.RenderDeferredItems(ds)), s.RawDeferred)

	var gs []initiative.Entry[initiative.GateLine]
	for _, g := range s.Gate {
		gs = append(gs, initiative.Parsed(g))
	}
	add(initiative.GateNotes, must(initiative.RenderGateNotes(gs)), s.RawGate)
	return strings.TrimSuffix(b.String(), "\n")
}

func nonEmpty(text string) []string {
	if text == "" {
		return nil
	}
	return []string{text}
}

func initiativeEpic(name string) epic { return epic{Project: project, Name: name} }

// addDesign seeds a Design map of the Initiative at the given step, and
// optionally its -impl epic (merged or not).
func addDesign(sc *scenario, design, milestone string, step, impl string) {
	AddDesignOf(sc, InitiativeSlug, design, milestone, step, impl)
}

// ImplEpicOf is the impl epic of a Design, with its one ticket, and the meta
// of the Design that links it (the Design's own meta plus the impl slices).
// It adds nothing to a scenario: a caller that archives the epics takes the
// pieces for its archived epic options.
func ImplEpicOf(initiativeSlug, design, milestone string) (designMeta string, impl spec.Epic) {
	return DesignMeta(initiativeSlug, milestone) + spec.ImplSlicesMeta(design), epic{
		Project: project,
		Name:    sliceslist.FirstEpic(design),
		Tickets: []ticket{{ID: "01", Slug: "build", Opts: servertest.TicketOpts{}}},
	}
}

// AddDesignOf adds a live Design map of a Milestone at the given step to the
// scenario, and, when implMeta is not empty, its impl epic with that meta
// (for example ImplMergedMeta(t)). Use ImplEpicOf to get the pieces without
// adding anything to a scenario.
func AddDesignOf(sc *scenario, initiativeSlug, design, milestone string, step, implMeta string) {
	addr := project + ":" + design
	sc.Epics = append(sc.Epics, initiativeEpic(design))
	sc.EpicMeta[addr] = DesignMeta(initiativeSlug, milestone)
	if sc.DesignSteps == nil {
		sc.DesignSteps = map[string]string{}
	}
	sc.DesignSteps[addr] = step
	if implMeta == "" {
		return
	}
	linked, impl := ImplEpicOf(initiativeSlug, design, milestone)
	sc.Epics = append(sc.Epics, impl)
	sc.EpicMeta[project+":"+impl.Name] = implMeta
	sc.EpicMeta[addr] = linked
}

// InitiativeFreshScenario is a new Initiative holding only its Initial prompt.
func InitiativeFreshScenario() scenario {
	return InitiativeScenario(InitiativeSlug, Sections{
		Prompt: "Make sync reliable on flaky networks.",
	})
}

func initiativeMilestones() []initiative.Milestone {
	return []initiative.Milestone{
		{Slug: "core", Name: "Core sync", Goal: "Pushes and pulls finish on a clean network", Design: InitiativeDesign1},
		{Slug: "retry", Name: "Retry", Goal: "A dropped connection resumes where it stopped"},
		{Slug: "report", Name: "Report", Goal: "A failed sync tells the user why"},
	}
}

func initiativeAssumptions() []initiative.Assumption {
	return []initiative.Assumption{
		initiative.NewAssumption(1, "The remote accepts a resumed push", "core"),
		initiative.NewAssumption(2, "Users retry by hand today", "retry"),
	}
}

func initiativeSectionsBase() Sections {
	return Sections{
		Prompt:      "Make sync reliable on flaky networks.",
		Destination: "Sync finishes or says why it could not, on any network.",
		Milestones:  initiativeMilestones(),
	}
}

// InitiativeM1ImplementingScenario is an active Initiative whose Milestone 1
// has a Design and an -impl epic that is not merged.
func InitiativeM1ImplementingScenario() scenario {
	s := initiativeSectionsBase()
	s.Assumptions = initiativeAssumptions()
	s.Deferred = []initiative.DeferredItem{
		{Item: "Proxy support", To: "retry", Why: "Needs the retry loop first", From: "core", State: initiative.DeferredOpen},
		{Item: "Bandwidth limit", To: initiative.Unplaced, Why: "No Milestone owns it yet", From: "core", State: initiative.DeferredOpen},
	}
	sc := InitiativeScenario(InitiativeSlug, s)
	addDesign(&sc, InitiativeDesign1, "core", string(tickets.StepDone), implOpenMeta)
	return sc
}

// InitiativeM1GatedScenario is an Initiative whose Milestone 1 is gated, with
// a merged -impl epic, and whose Milestone 2 is being designed.
func InitiativeM1GatedScenario() scenario {
	s := initiativeSectionsBase()
	s.Milestones[1].Design = InitiativeDesign2
	a := initiativeAssumptions()
	a[0].State, a[0].Evidence = initiative.StateConfirmed, "resumed push passed in sync-core"
	a[1].State, a[1].Evidence = initiative.StateBroken, "users give up after one failure"
	s.Assumptions = a
	s.Deferred = []initiative.DeferredItem{
		{Item: "Proxy support", To: "retry", Why: "Needs the retry loop first", From: "core", State: initiative.DeferredTaken},
		{Item: "Bandwidth limit", To: initiative.Unplaced, Why: "No Milestone owns it yet", From: "core", State: initiative.DeferredOpen},
	}
	s.Gate = []initiative.GateLine{
		{Kind: initiative.GateHeading, Slug: "core"},
		{Kind: initiative.GateOutcome, Outcome: initiative.OutcomeContinue},
		{Kind: initiative.GateAssumption, N: 1, State: initiative.StateConfirmed, Evidence: "resumed push passed in sync-core"},
		{Kind: initiative.GateAssumption, N: 2, State: initiative.StateBroken, Evidence: "users give up after one failure"},
		{Kind: initiative.GateTaught, Text: "A resumed push needs the remote to keep partial data"},
		{Kind: initiative.GatePlacement, Text: "Proxy support goes to retry"},
	}
	sc := InitiativeScenario(InitiativeSlug, s)
	addDesign(&sc, InitiativeDesign1, "core", string(tickets.StepDone), implMergedMeta)
	addDesign(&sc, InitiativeDesign2, "retry", string(tickets.StepChart), "")
	return sc
}

// InitiativeBrokenLinksScenario is an Initiative with every link problem the
// read verbs report: a Milestone whose Design is missing, a Design naming no
// Initiative, one hand-typed line in each structured section, and a Milestone
// whose Design is archived, which counts as existing.
func InitiativeBrokenLinksScenario() scenario {
	s := Sections{
		Prompt: "Check the broken link reports.",
		Milestones: []initiative.Milestone{
			{Slug: "missing", Name: "Missing Design", Goal: "Its Design is gone", Design: InitiativeMissingDesign},
			{Slug: "archived", Name: "Archived Design", Goal: "Its Design is archived", Design: InitiativeArchivedDesign},
			{Slug: "plain", Name: "Plain", Goal: "Nothing linked"},
		},
		Assumptions: []initiative.Assumption{initiative.NewAssumption(1, "A parsed line", "plain")},
		Deferred: []initiative.DeferredItem{
			{Item: "A parsed item", To: initiative.Unplaced, Why: "Kept", From: "plain", State: initiative.DeferredOpen},
		},
		RawMilestones:  []string{UnparsedMilestoneLine},
		RawAssumptions: []string{UnparsedAssumptionLine},
		RawDeferred:    []string{UnparsedDeferredLine},
		RawGate:        []string{UnparsedGateLine},
	}
	sc := InitiativeScenario(InitiativeBrokenSlug, s)
	sc.Epics = append(sc.Epics, initiativeEpic(InitiativeStrayDesign))
	sc.EpicMeta[project+":"+InitiativeStrayDesign] = DesignMeta("no-such-initiative", "plain")
	sc.DesignSteps = map[string]string{project + ":" + InitiativeStrayDesign: string(tickets.StepChart)}
	sc.Archived = []spec.ArchivedEpic{{
		Project: project, Name: InitiativeArchivedDesign,
		Meta: DesignMeta(InitiativeBrokenSlug, "archived") + "archived_at: 2026-02-01T10:00:00Z\n",
	}}
	return sc
}
