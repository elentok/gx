package stats

import (
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/server/limits"
	spendwire "github.com/elentok/gx/server/wire/spendlimit"
	"github.com/elentok/gx/server/wire/statspage"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
	"github.com/elentok/gx/tickets/ticketmigrate"
)

const (
	followUpsEpic   = "follow-ups"
	statsTopReasons = 5
	statsOtherLabel = "other"
)

func emptyCounts(n int) []map[string]int {
	out := make([]map[string]int, n)
	for i := range out {
		out[i] = map[string]int{}
	}
	return out
}

// newStats is an all-zero payload with one point per window day in every series.
func newStats(win limits.StatsWindow) statspage.Stats {
	n := len(win.Days)
	ints := func() []int { return make([]int, n) }
	return statspage.Stats{
		Range: win.Range,
		Throughput: statspage.StatsThroughput{
			TicketsMerged: ints(), EpicsMerged: ints(), DesignsCompleted: ints(),
			LinesAdded: ints(), LinesRemoved: ints(),
			FollowUpsCreated: ints(), FollowUpsFinished: ints(),
			WaitingForDesign: ints(),
			ForksCodeReview:  ints(), ForksVerify: ints(), ForksOther: ints(),
		},
		Friction: statspage.StatsFriction{
			PauseReasons:   []string{},
			PausesByReason: emptyCounts(n), RunEvents: emptyCounts(n), PauseEndings: emptyCounts(n),
		},
		Launch: statspage.StatsLaunch{
			Days: make([]statspage.StatsAmount, n), StepMedianMs: map[string]int64{},
		},
		WebPerformance: newStatsWebPerformance(),
		MentalHealth:   newStatsMentalHealth(n),
	}
}

// statsInput is everything one Stats payload is built from.
type statsInput struct {
	Epics    []ticketmigrate.StoreEpic
	Window   limits.StatsWindow
	Project  string
	Ledger   costLedger
	Records  []conversations.Record
	IsDesign func(ticket string) bool
	Burn     statspage.StatsLimitBurns
	Spend    spendwire.StatsSpend
}

func buildStats(in statsInput) statspage.Stats {
	win, project, led := in.Window, in.Project, in.Ledger
	n := len(win.Days)
	out := newStats(win)
	out.Project, out.Days, out.ComingDays = project, win.Labels(), win.ComingLabels()
	b := statsBuilder{
		win: win, tp: &out.Throughput,
		design: make(costSeries, n), impl: make(costSeries, n),
		friction: frictionTally{
			pauses: out.Friction.PausesByReason, events: out.Friction.RunEvents, endings: out.Friction.PauseEndings,
			reasonTotal: map[string]int{},
		},
		launch: newLaunchTally(n),
	}
	b.promoted = map[string]*promotedFollowUp{}
	for _, se := range in.Epics {
		if project == "" || se.Project == project {
			b.collectPromoted(se.Project, se.Epic)
		}
	}
	for _, se := range in.Epics {
		if project == "" || se.Project == project {
			b.addEpic(se.Project, se.Epic)
		}
	}
	b.finishPromoted()
	b.friction.fill(&out.Friction)
	b.launch.fill(&out.Launch)
	out.Cost = statsCostOf(pickCostSource(costSourceInput{
		costLedger: led, Days: out.Days,
		Design: b.design, Impl: b.impl, Project: project,
	}))
	out.Grilling = buildGrilling(in.Records, in.IsDesign, win, project)
	out.LimitBurn, out.ClaudeSpend = in.Burn, in.Spend
	if out.ClaudeSpend.Days == nil {
		out.ClaudeSpend.Days = []spendwire.StatsSpendDay{}
	}
	out.Designs = buildDesigns(in.Epics, win, project)
	return out
}

// statsBuilder sums every series while the epics are walked once.
type statsBuilder struct {
	win      limits.StatsWindow
	tp       *statspage.StatsThroughput
	design   costSeries
	impl     costSeries
	friction frictionTally
	launch   launchTally

	promoted map[string]*promotedFollowUp // by follow-up address
}

func (b *statsBuilder) addEpic(project string, e tickets.Epic) {
	cost := b.impl
	switch {
	case e.IsPlanEpic():
		// A backlog or an Initiative is no loop epic and no design: its done
		// tickets are neither merged nor costed.
	case e.IsMap:
		cost = b.design
		cost.addMapRemainder(b.win, e)
		b.addWaiting(e)
		// A map's merged_at is copied from its impl epic, so a map counts once,
		// as a completed design, and not again as a merged epic.
		// An emptied charting map is stamped completed_at but never designed.
		if step := tickets.DesignStep(e.DesignStep); step == tickets.StepBranch || step == tickets.StepDone {
			if i := b.win.Bucket(e.CompletedAt); i >= 0 {
				b.tp.DesignsCompleted[i]++
			}
		}
	default:
		if i := b.win.Bucket(e.MergedAt); i >= 0 {
			b.tp.EpicsMerged[i]++
			if e.LinesAdded != nil {
				b.tp.LinesAdded[i] += *e.LinesAdded
			}
			if e.LinesRemoved != nil {
				b.tp.LinesRemoved[i] += *e.LinesRemoved
			}
		}
	}
	parents := e.ForkParents()
	for _, tk := range e.Tickets {
		b.addFork(parents, tk)
		b.addTicket(project, e, tk, cost)
	}
}

// addFork counts a forked ticket on its creation day. Tickets gx or the verify
// plan make as children are no forks.
func (b *statsBuilder) addFork(parents tickets.ForkParents, tk tickets.Ticket) {
	if tk.Parent == nil {
		return
	}
	switch schema.TicketType(tk.Type) {
	case schema.TypeInvestigate, schema.TypeConflictResolution:
		return
	case schema.TypeVerify:
		if schema.IsCollectBody(tk.Body) {
			return
		}
	}
	i := b.win.Bucket(tk.CreatedAt)
	if i < 0 {
		return
	}
	parent, _ := parents.Of(tk)
	switch schema.TicketType(parent.Type) {
	case schema.TypeCodeReview, schema.TypeMockReview:
		b.tp.ForksCodeReview[i]++
	case schema.TypeVerify:
		b.tp.ForksVerify[i]++
	default:
		b.tp.ForksOther[i]++
	}
}

// addTicket counts one ticket in the cost, merged, friction and follow-up
// series. Only done tickets are finished items for cost and merged counts;
// cancelled ones still count for friction and finished follow-ups. Map epics'
// tickets are design work, not merged tickets.
func (b *statsBuilder) addTicket(project string, e tickets.Epic, tk tickets.Ticket, cost costSeries) {
	if tk.IsDone() {
		if i := b.win.Bucket(tk.DoneAt); i >= 0 && !e.IsPlanEpic() {
			cost[i].add(tk.TotalTokens, tk.ActualCost)
			if !e.IsMap {
				b.tp.TicketsMerged[i]++
			}
		}
	}
	finished := b.win.Bucket(tk.FinishedAt())
	b.friction.addTicket(finished, tk)
	b.launch.addTicket(b.win, tk)
	if b.addPromoted(project, tk) {
		return
	}
	if originalEpic(tk, e.Name) == followUpsEpic {
		// A move finishes nothing: it sets neither done_at nor cancelled_at.
		if i := b.win.Bucket(tk.CreatedAt); i >= 0 {
			b.tp.FollowUpsCreated[i]++
		}
		if finished >= 0 {
			b.tp.FollowUpsFinished[finished]++
		}
	}
}

// promotedFollowUp tracks one archived follow-up closed as promoted: it is
// created on its own day and finishes when the last ticket naming it is done
// or cancelled. A split gives it several tickets; a group shares one ticket
// across several follow-ups, so each follow-up counts once either way.
type promotedFollowUp struct {
	tickets int
	open    bool
	last    time.Time
}

func address(project, raw string) string {
	addr, err := tickets.ParseAddress(raw, tickets.AddressContext{Project: project})
	if err != nil {
		return ""
	}
	return addr.String()
}

// collectPromoted registers the promoted follow-ups of one epic and counts
// them as created.
func (b *statsBuilder) collectPromoted(project string, e tickets.Epic) {
	if e.Name != tickets.ArchivedFollowUpsEpic {
		return
	}
	for _, tk := range e.Tickets {
		if !tickets.IsPromoted(tk) {
			continue
		}
		key := tickets.Address{Project: project, Epic: followUpsEpic, ID: tk.Identifier}.String()
		if raw := tk.OriginalAddress.First(); raw != "" {
			key = address(project, raw)
		}
		b.promoted[key] = &promotedFollowUp{}
		if i := b.win.Bucket(tk.CreatedAt); i >= 0 {
			b.tp.FollowUpsCreated[i]++
		}
	}
}

// addPromoted reports whether tk is a promoted follow-up or a ticket made from
// one. Neither adds to the follow-up series here: the follow-up was counted as
// created already and finishes in finishPromoted.
func (b *statsBuilder) addPromoted(project string, tk tickets.Ticket) bool {
	if tickets.IsPromoted(tk) && tk.Status == string(schema.StatusCancelled) {
		return true
	}
	found := false
	for _, raw := range tk.OriginalAddress {
		p := b.promoted[address(project, raw)]
		if p == nil {
			continue
		}
		found = true
		p.tickets++
		if tk.FinishedAt().IsZero() {
			p.open = true
		} else if tk.FinishedAt().After(p.last) {
			p.last = tk.FinishedAt()
		}
	}
	return found
}

func (b *statsBuilder) finishPromoted() {
	for _, p := range b.promoted {
		if p.tickets == 0 || p.open {
			continue
		}
		if i := b.win.Bucket(p.last); i >= 0 {
			b.tp.FollowUpsFinished[i]++
		}
	}
}

// addWaiting adds a map epic to every day it existed and was not yet
// completed at the end of. A draft map is not waiting for design.
func (b *statsBuilder) addWaiting(e tickets.Epic) {
	if e.CreatedAt.IsZero() || e.Status == string(schema.StatusDraft) {
		return
	}
	for i, start := range b.win.Days {
		end := start.AddDate(0, 0, 1)
		if e.CreatedAt.Before(end) && (e.CompletedAt.IsZero() || !e.CompletedAt.Before(end)) {
			b.tp.WaitingForDesign[i]++
		}
	}
}

// costDay is one day of one cost series while it is being summed.
type costDay struct {
	finished bool // an item finished on this day, stamped or not
	stamped  bool // at least one finished item carries the stamp
	tokens   int64
	spend    float64
}

func (d *costDay) add(tokens *int64, spend float64) {
	d.finished = true
	if tokens == nil {
		return
	}
	d.stamped = true
	d.tokens += *tokens
	d.spend += spend
}

// costSeries is the Design or Implementation side of the cost charts.
type costSeries []costDay

// addMapRemainder counts a completed map epic on its stamp day: the epic's
// stamp minus its tickets' stamps, which the tickets already count. An
// unstamped map still finishes an item that day.
func (c costSeries) addMapRemainder(win limits.StatsWindow, e tickets.Epic) {
	i := win.Bucket(e.CompletedAt)
	if i < 0 {
		return
	}
	if e.TotalTokens == nil {
		c[i].add(nil, 0)
		return
	}
	tokens, spend := *e.TotalTokens, e.ActualCost
	for _, tk := range e.Tickets {
		if tk.IsDone() && tk.TotalTokens != nil {
			tokens -= *tk.TotalTokens
			spend -= tk.ActualCost
		}
	}
	tokens = max(tokens, 0)
	c[i].add(&tokens, max(spend, 0))
}

// amounts returns the tokens and spend series. Stamps are all or nothing, so
// both share the same "no data" days.
func (c costSeries) amounts() (tokens, spend []statspage.StatsAmount) {
	tokens, spend = make([]statspage.StatsAmount, len(c)), make([]statspage.StatsAmount, len(c))
	for i, d := range c {
		if d.finished && !d.stamped {
			tokens[i].NoData, spend[i].NoData = true, true
			continue
		}
		tokens[i].Value, spend[i].Value = float64(d.tokens), d.spend
	}
	return tokens, spend
}

// frictionTally is the Friction section while it is being summed.
type frictionTally struct {
	pauses      []map[string]int
	events      []map[string]int
	endings     []map[string]int
	personSecs  []int
	reasonTotal map[string]int
}

// addTicket counts a ticket's friction on day i, its finish day (-1 for none).
func (f *frictionTally) addTicket(i int, tk tickets.Ticket) {
	if tk.Friction == nil || i < 0 {
		return
	}
	for k, n := range tk.Friction.PausesByReason {
		f.pauses[i][k] += n
		f.reasonTotal[k] += n
	}
	for k, n := range tk.Friction.RunEvents {
		f.events[i][k] += n
	}
	for k, n := range tk.Friction.PauseEndings {
		f.endings[i][k] += n
	}
	f.personSecs = append(f.personSecs, tk.Friction.PersonPauseSecs...)
}

// fill writes the tally into the payload: the top reasons of the range plus
// "other", and the headline values over person-ended pauses only.
func (f *frictionTally) fill(out *statspage.StatsFriction) {
	reasons := make([]string, 0, len(f.reasonTotal))
	for k := range f.reasonTotal {
		reasons = append(reasons, k)
	}
	slices.SortFunc(reasons, func(a, b string) int {
		if c := f.reasonTotal[b] - f.reasonTotal[a]; c != 0 {
			return c
		}
		return strings.Compare(a, b)
	})
	if len(reasons) > statsTopReasons {
		reasons = append(reasons[:statsTopReasons], statsOtherLabel)
	}
	out.PauseReasons = append(out.PauseReasons, reasons...)

	total := map[string]int{}
	for _, day := range f.endings {
		for src, n := range day {
			total[src] += n
		}
	}
	out.WebShare = WebShare(total)
	if len(f.personSecs) > 0 {
		secs := slices.Clone(f.personSecs)
		slices.Sort(secs)
		mid := len(secs) / 2
		median := secs[mid]
		if len(secs)%2 == 0 {
			median = (secs[mid-1] + secs[mid]) / 2
		}
		out.MedianResumeSec = &median
	}
}

// LaunchTargetMs is the launch-time target the under-target share counts
// against.
const LaunchTargetMs = int64(events.SlowLaunch / time.Millisecond)

// launchTally is the Launch section while it is being summed.
type launchTally struct {
	totals []int64
	days   [][]int64
	steps  map[string][]int64
}

func newLaunchTally(n int) launchTally {
	return launchTally{days: make([][]int64, n), steps: map[string][]int64{}}
}

// addTicket counts each launch of a finished ticket on its own claim day.
func (l *launchTally) addTicket(win limits.StatsWindow, tk tickets.Ticket) {
	if tk.FinishedAt().IsZero() {
		return
	}
	for _, s := range tk.Launch {
		i := win.Bucket(s.ClaimedAt)
		if i < 0 {
			continue
		}
		l.totals = append(l.totals, s.TotalMs)
		l.days[i] = append(l.days[i], s.TotalMs)
		l.steps["worktree"] = append(l.steps["worktree"], s.WorktreeMs)
		l.steps["deps"] = append(l.steps["deps"], s.DepsMs)
		if s.SetupMs > 0 {
			l.steps["setup"] = append(l.steps["setup"], s.SetupMs)
		}
		l.steps["agent"] = append(l.steps["agent"], s.AgentMs)
		l.steps["prompt"] = append(l.steps["prompt"], s.PromptMs)
	}
}

func (l *launchTally) fill(out *statspage.StatsLaunch) {
	out.Count, out.TargetMs = len(l.totals), LaunchTargetMs
	for i, d := range l.days {
		if len(d) == 0 {
			out.Days[i].NoData = true
			continue
		}
		out.Days[i].Value = float64(medianMs(d))
	}
	if len(l.totals) == 0 {
		return
	}
	m := medianMs(l.totals)
	out.MedianMs = &m
	under := 0
	for _, t := range l.totals {
		if t <= LaunchTargetMs {
			under++
		}
	}
	share := float64(under) / float64(len(l.totals))
	out.ShareUnderTgt = &share
	for k, v := range l.steps {
		out.StepMedianMs[k] = medianMs(v)
	}
}

func medianMs(xs []int64) int64 {
	s := slices.Clone(xs)
	slices.Sort(s)
	mid := len(s) / 2
	if len(s)%2 == 0 {
		return (s[mid-1] + s[mid]) / 2
	}
	return s[mid]
}

// WebShare is web / (web + TUI + CLI) over pause endings by source; gx- and
// unknown-ended pauses are not person endings, so with none it returns nil.
func WebShare(endings map[string]int) *float64 {
	web := endings[ticketlog.SourceWeb]
	person := web + endings[ticketlog.SourceTUI] + endings[ticketlog.SourceCLI]
	if person == 0 {
		return nil
	}
	share := float64(web) / float64(person)
	return &share
}

// originalEpic is the epic a ticket was first created in, wherever it lives
// now: its original address, else the move's Resolution line, else its epic.
func originalEpic(tk tickets.Ticket, current string) string {
	raw := tk.OriginalAddress.First() // a list names follow-ups of one epic
	if raw == "" {
		raw = schema.ParseResolution(tk.Body).Original
	}
	if raw == "" {
		return current
	}
	addr, err := tickets.ParseAddress(raw, tickets.AddressContext{})
	if err != nil {
		return current
	}
	return addr.Epic
}
