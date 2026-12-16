package epics

import (
	"cmp"
	"fmt"
	"github.com/elentok/gx/server/wire"
	"os"
	"slices"
	"time"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketspec"
)

// designPercent is the Designing progress in percent: the steps passed plus the
// closed map tickets, over the steps from Chart to Branch plus the map tickets,
// less one. It can go down when tickets are added. A finished Design is 100.
func designPercent(m tickets.Epic, step wire.ProgressStep) int {
	if step == wire.ProgressDone {
		return 100
	}
	closed := 0
	for _, t := range m.Tickets {
		if t.Status == string(schema.StatusDone) {
			closed++
		}
	}
	total := len(tickets.DesignSteps) - 1 + len(m.Tickets) - 1
	if total <= 0 {
		return 0
	}
	return min(100, (slices.Index(designProgressSteps, step)+closed)*100/total)
}

// reachedBranch reports whether a map's design is at Branch or later, which is
// when a joined card shows the -impl epic.
func reachedBranch(step wire.ProgressStep) bool {
	return slices.Index(designProgressSteps, step) >= slices.Index(designProgressSteps, wire.ProgressBranch)
}

// designSection is the section of the map's own Design card, whether or not a
// joined card currently shows the -impl epic instead. A finished Design only
// stays in Needs you while a question is still waiting on an answer.
func designSection(address string, m tickets.Epic, step wire.ProgressStep, hasPlan bool, act designActivity) wire.CardSection {
	p := designPlacementFor(address, step, mapNotStarted(m, step), hasPlan, act, time.Time{})
	if step == wire.ProgressDone && p.section != wire.SectionNeedsYou {
		return wire.SectionFinished
	}
	return p.section
}

// decorateDesignCard fills the card fields of a map row. impl is the card row of
// the map's -impl epic, or nil when the map has none, and implEpic is that epic,
// zero without one. A joined card lists the active part's address first.
func decorateDesignCard(row *wire.EpicListRow, m tickets.Epic, impl *wire.EpicListRow, implEpic tickets.Epic, act designActivity) {
	var cards []sliceCard
	if impl != nil {
		cards = []sliceCard{{row: *impl, epic: implEpic}}
	}
	decorateDesignCardSlices(row, m, cards, act)
}

// sliceCard is one Slice of a Design: its card row and its loaded epic.
type sliceCard struct {
	row  wire.EpicListRow
	epic tickets.Epic
}

// currentSlice is the first Slice that has not merged, else the last Slice.
// cards is not empty.
func currentSlice(cards []sliceCard) int {
	for i, c := range cards {
		if c.epic.MergedAt.IsZero() {
			return i
		}
	}
	return len(cards) - 1
}

// decorateDesignCardSlices fills the card fields of a map row from the card
// rows of its Slices in list order, none for a Design without Slices. The
// current Slice supplies state, section and actions; counts sum over all Slices.
func decorateDesignCardSlices(row *wire.EpicListRow, m tickets.Epic, cards []sliceCard, act designActivity) {
	var impl *wire.EpicListRow
	var epics []tickets.Epic
	var rest []string
	if len(cards) > 0 {
		cur := currentSlice(cards)
		impl = &cards[cur].row
		for i, c := range cards {
			epics = append(epics, c.epic)
			if i != cur {
				rest = append(rest, c.row.Address)
			}
		}
	}
	defer func() { row.Addresses = append(row.Addresses, rest...) }()
	for _, c := range cards {
		row.Slices = append(row.Slices, c.row.Address)
	}
	row.CardKind = wire.CardKindDesign
	row.Addresses = []string{row.Address}
	if impl != nil {
		row.Addresses = append(row.Addresses, impl.Address)
	}
	switch {
	case impl != nil && reachedBranch(row.ProgressStep):
		// The impl epic's time pair carries over; joinImplementation resets it on a question.
		joinImplementation(row, impl, act)
		sumSliceCounts(row, cards)
		for _, c := range cards[currentSlice(cards)+1:] {
			if c.row.Queued {
				row.QueuedSlice = c.row.Address
				break
			}
		}
		return
	case row.ProgressStep == wire.ProgressDone:
		row.Section = wire.SectionFinished
		row.StatusWords = "Designed"
		row.RingProgress = designPercent(m, row.ProgressStep)
	default:
		row.RingProgress = designPercent(m, row.ProgressStep)
		fallback := cmp.Or(lastActivity(m), m.CreatedAt)
		planned := hasPlan(m, impl != nil)
		p := designPlacementFor(row.Address, row.ProgressStep, mapNotStarted(m, row.ProgressStep), planned, act, fallback)
		p.applyTo(row)
		if row.Working && creatingTickets(row.ProgressStep, planned, act) {
			// The ring has no fraction to show yet; the client draws its placeholder.
			row.RingProgress = 0
			// The word stays in every case: the client reads it to know there is no fraction.
			row.WorkingWord = designWords[wire.ProgressCreateTickets]
			written, total := writtenCounts(m, epics...)
			switch {
			case total > 0:
				row.StatusWords = fmt.Sprintf("%s (%d of %d written)", row.WorkingWord, written, total)
			case impl != nil:
				so := 0
				for _, c := range cards {
					so += c.row.Total
				}
				row.StatusWords = fmt.Sprintf("Creating tickets (%d so far)...", so)
			case !planned:
				row.StatusWords = "Planning tickets..."
			}
		}
	}
	setCardTime(row, cardTimeSources{startedAt: m.DesignStartedAt})
}

// sumSliceCounts gives a joined card the ticket counts and ring of all Slices.
func sumSliceCounts(row *wire.EpicListRow, cards []sliceCard) {
	if len(cards) < 2 {
		return
	}
	row.Done, row.Total = 0, 0
	for _, c := range cards {
		row.Done += c.row.Done
		row.Total += c.row.Total
	}
	if row.Total > 0 {
		row.RingProgress = row.Done * 100 / row.Total
	}
}

// joinImplementation turns a map row into the Implementation card of the joined
// pair: the -impl epic sets state, section and progress. A Design question still
// waiting on an answer wins the card for Needs you.
func joinImplementation(row *wire.EpicListRow, impl *wire.EpicListRow, act designActivity) {
	m := *row
	*row = *impl
	row.Address, row.Name, row.Kind, row.ProgressStep = m.Address, m.Name, m.Kind, m.ProgressStep
	row.Slices = m.Slices
	// The map keeps its own timestamps; the queue slot stays the impl epic's.
	row.CreatedAt, row.CompletedAt, row.QueuedAt, row.LastActivityAt = m.CreatedAt, m.CompletedAt, m.QueuedAt, m.LastActivityAt
	row.Actions = make([]wire.CardAction, len(impl.Actions))
	for i, a := range impl.Actions {
		a.Target = cmp.Or(a.Target, impl.Address)
		row.Actions[i] = a
	}
	row.Addresses = []string{impl.Address, m.Address}
	if impl.Section == wire.SectionNeedsYou {
		return
	}
	p := designPlacementFor(m.Address, m.ProgressStep, false, true, act, act.askedAt)
	if p.pill == PillQuestion {
		row.Section, row.StatePill, row.Reason = wire.SectionNeedsYou, p.pill, p.reason
		row.WaitingSince, row.Actions = p.waitingSince, p.actions
		setCardTime(row, cardTimeSources{})
		row.Addresses = []string{m.Address, impl.Address}
		return
	}
	// At Branch the Design session still works while the -impl epic does not:
	// the joined card shows the Design state. A countdown wins over working.
	if m.ProgressStep == wire.ProgressBranch && !impl.Working && p.working && p.countdownEndsAt.IsZero() {
		row.Working, row.WorkKind = true, wire.WorkKindDesign
		row.WorkingWord = designWords[wire.ProgressBranch]
		row.StatusWords = row.WorkingWord + "..."
	}
}

func (p designPlacement) applyTo(row *wire.EpicListRow) {
	row.Section, row.StatusWords, row.StatePill, row.Reason = p.section, p.statusWords, p.pill, p.reason
	row.WaitingSince, row.CountdownEndsAt, row.Actions = p.waitingSince, p.countdownEndsAt, p.actions
	row.Working, row.WorkingWord, row.WorkKind = p.working, p.workingWord, ""
	if p.working {
		row.WorkKind = wire.WorkKindDesign
	}
}

// designWords is the bare working word of each Design step.
var designWords = map[wire.ProgressStep]string{
	wire.ProgressChart:          "Charting",
	wire.ProgressResolveTickets: "Researching",
	wire.ProgressSpec:           "Writing spec",
	wire.ProgressReview:         "Reviewing",
	wire.ProgressCreateTickets:  "Creating tickets",
	wire.ProgressBranch:         "Branching",
}

// reportedStepSteps maps a session's reported step to the Design step it names.
var reportedStepSteps = map[string]wire.ProgressStep{
	"chart": wire.ProgressChart, "resolve-tickets": wire.ProgressResolveTickets,
	"spec": wire.ProgressSpec, "review": wire.ProgressReview, "grill-findings": wire.ProgressReview,
	"create-tickets": wire.ProgressCreateTickets, "branch": wire.ProgressBranch,
}

// designWorkingWord is the bare word of a working Design: the working session's
// reported step, then the map's own step, then "Designing".
func designWorkingWord(act designActivity, step wire.ProgressStep) string {
	if w, ok := designWords[reportedStepSteps[act.reportedStep]]; ok {
		return w
	}
	return cmp.Or(designWords[step], "Designing")
}

// designPlacement is where a Design card sits and what it shows. working is set
// with workingWord (bare); statusWords then ends with "...".
type designPlacement struct {
	section         wire.CardSection
	statusWords     string
	working         bool
	workingWord     string
	pill            string
	reason          string
	waitingSince    time.Time
	countdownEndsAt time.Time
	actions         []wire.CardAction
}

// creatingTickets is the map at Create tickets, which works even while the
// session is idle: background writers run then. hasPlan is a drafts manifest or
// the -impl epic. Without one, a countdown means planning has not started.
func creatingTickets(step wire.ProgressStep, hasPlan bool, act designActivity) bool {
	return step == wire.ProgressCreateTickets && (hasPlan || act.countdownAt.IsZero())
}

// hasPlan reports whether the map's tickets are drafted or published.
func hasPlan(m tickets.Epic, hasImpl bool) bool {
	if hasImpl {
		return true
	}
	_, err := os.Stat(ticketspec.DraftManifestPath(m.Path))
	return err == nil
}

// designPlacementFor is the one placement decision of a map's Design card, read
// by the card, the epic detail and the section helper. It owns the creating rule.
// fallback starts a question's wait when the session holds no time for it. step
// is the map's own step, which names the working word when no step is reported.
func designPlacementFor(address string, step wire.ProgressStep, notStarted, hasPlan bool, act designActivity, fallback time.Time) designPlacement {
	return placeDesign(address, act, notStarted, fallback, step, creatingTickets(step, hasPlan, act))
}

// placeDesign places the Design card of the map at address from its sessions. A
// Done map never works.
func placeDesign(address string, act designActivity, notStarted bool, fallback time.Time, step wire.ProgressStep, creating bool) designPlacement {
	p := designPlacement{statusWords: "Designing"}
	working := func() {
		if step == wire.ProgressDone {
			return
		}
		p.working = true
		p.workingWord = designWorkingWord(act, step)
		if creating {
			p.workingWord = designWords[wire.ProgressCreateTickets]
		}
		p.statusWords = p.workingWord + "..."
	}
	switch {
	case !act.running && notStarted:
		p.section = wire.SectionReadyToDesign
		p.statusWords = "Not started"
		p.actions = []wire.CardAction{{Kind: wire.CardActionDesign, Label: "Design", Target: address}}
	case !act.running:
		// Nothing waits on the person: the Design is only paused until they continue it.
		p.section = wire.SectionDesigning
		p.reason = "No design session is running"
		p.actions = []wire.CardAction{{Kind: wire.CardActionContinue, Label: "Continue", Target: address}}
	case !act.countdownAt.IsZero():
		p.section = wire.SectionDesigning
		p.countdownEndsAt = act.countdownAt
		if creating {
			working()
		}
	case act.asking:
		p.section = wire.SectionNeedsYou
		p.pill = PillQuestion
		p.reason = "The design session waits on your answer"
		p.waitingSince = cmp.Or(act.askedAt, fallback)
		p.actions = []wire.CardAction{{Kind: wire.CardActionAnswer, Label: "Answer", Target: address, Link: "#/d/" + address}}
	default:
		p.section = wire.SectionDesigning
		if act.working || creating {
			working()
		}
		p.actions = []wire.CardAction{{Kind: wire.CardActionOpen, Label: "Open", Target: address}}
	}
	return p
}
