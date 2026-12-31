package spendhistory

import (
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tokenledger"
)

// doneFile marks the machine-wide fill in the state dir.
const doneFile = "spend-history-done"

// firstNewCounterDay is the first day whose saved costs need no correction.
const firstNewCounterDay = "2026-11-01"

// Options is what the fill takes from the migration that runs it.
type Options struct {
	StateDir string
	// Projects are the project folders of the ticket store.
	Projects []string
	// Cutoff is the first local day that is not filled.
	Cutoff string
	// Epics lists every epic of a project.
	Epics func(project string) ([]tickets.Epic, error)
	// Group is the Agent group of a ticket's sessions.
	Group func(tickets.Epic, schema.Ticket) string
	// Steps gives the step of each ticket of an epic.
	Steps func(tickets.Epic) func(tickets.Ticket) string
	// Native maps a gx session id to its native conversation id.
	Native map[string]string
	// Conversations is the folder of the conversation records.
	Conversations string
	// Log is told about what is skipped; nil means no logging.
	Log *slog.Logger
}

// Fill stores spend records for the done Claude tickets and the Design
// conversations of before the cut-off day. The done file is written after the records are committed, and a
// stored record is never changed, so it is safe to repeat.
func Fill(o Options) ([]tickets.MigrationChange, error) {
	marker := filepath.Join(o.StateDir, doneFile)
	if _, err := os.Stat(marker); err == nil {
		return nil, nil
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	// Read before the write, which holds off the collector while it runs.
	found, err := foundRecords(o)
	if err != nil {
		return nil, err
	}
	db := filepath.Join(o.StateDir, spendstore.FileName)
	store, err := spendstore.Open(db)
	if err != nil {
		return nil, err
	}
	defer store.Close()
	var filled int
	err = store.FillAbsent(spendstore.HarnessClaude, func(view spendstore.FillView) []spendstore.Record {
		records := plan(found, view)
		filled = len(records)
		return records
	})
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(marker, []byte(time.Now().UTC().Format(time.RFC3339)+"\n"), 0o644); err != nil {
		return nil, err
	}
	if filled == 0 {
		return nil, nil
	}
	note := fmt.Sprintf("%d spend records of past tickets filled", filled)
	return []tickets.MigrationChange{{Path: db, Notes: []string{note}}}, nil
}

// filledWork is one ticket or Design conversation the fill takes.
type filledWork struct {
	base spendstore.Record
	// address names the records of work with no session.
	address    string
	cost       float64
	tokens     int64
	sessionIDs []string
	modelCosts schema.ModelCosts
}

// designRefs is what the tickets say about the conversations linked to them.
type designRefs struct {
	// mapEpics are keyed "project:epic".
	mapEpics map[string]bool
	// priced are the addresses of the tickets with their own cost, which already
	// holds the totals of their linked conversations.
	priced map[string]bool
}

// foundRecords gives a session that two of the tickets and conversations name to
// the one that finished first. The record ids cannot catch it: only a ticket
// with model costs has the model in them.
func foundRecords(o Options) ([]spendstore.Record, error) {
	work, refs, err := filledTickets(o)
	if err != nil {
		return nil, err
	}
	talks, err := designConversations(o, refs)
	if err != nil {
		return nil, err
	}
	work = append(work, talks...)
	slices.SortStableFunc(work, func(a, b filledWork) int { return a.base.At.Compare(b.base.At) })
	var records []spendstore.Record
	taken := map[string]bool{}
	for _, w := range work {
		records = append(records, splitWork(w, o.Native, taken)...)
	}
	return records, nil
}

func filledTickets(o Options) ([]filledWork, designRefs, error) {
	var work []filledWork
	refs := designRefs{mapEpics: map[string]bool{}, priced: map[string]bool{}}
	for _, dir := range o.Projects {
		epics, err := o.Epics(dir)
		if err != nil {
			return nil, refs, err
		}
		project := tickets.ProjectName(dir)
		for _, epic := range epics {
			if epic.IsMap {
				refs.mapEpics[project+":"+epic.Name] = true
			}
			step := o.Steps(epic)
			for _, file := range epic.Tickets {
				t, err := schema.ParseTicket(file.FilePath())
				if err != nil {
					o.Log.Warn("spend history fill skipped a ticket", "path", file.FilePath(), "err", err)
					continue
				}
				address := project + ":" + epic.Name + "/" + file.Identifier
				if t.ActualCost > 0 {
					refs.priced[address] = true
				}
				if !filledTicket(t) {
					continue
				}
				if t.DoneAt.IsZero() {
					o.Log.Warn("spend history fill skipped a ticket with no done_at", "path", file.FilePath())
					continue
				}
				day := t.DoneAt.Local().Format(tokenledger.DayLayout)
				if day >= o.Cutoff {
					continue
				}
				var tokens int64
				if t.TotalTokens != nil {
					tokens = *t.TotalTokens
				}
				work = append(work, filledWork{
					base: spendstore.Record{
						Harness: spendstore.HarnessClaude, At: t.DoneAt, Day: day,
						Project: project, Group: o.Group(epic, t),
						Step: step(file), Subagent: spendstore.SubagentUnknown,
					},
					address: address, cost: t.ActualCost, tokens: tokens,
					sessionIDs: t.SessionIDs, modelCosts: t.ModelCosts,
				})
			}
		}
	}
	return work, refs, nil
}

func designConversations(o Options, refs designRefs) ([]filledWork, error) {
	records, err := conversations.ListReadable(o.Conversations)
	// The done file would lose every conversation for good.
	if errors.Is(err, conversations.ErrFolderUnreadable) {
		return nil, err
	}
	if err != nil {
		o.Log.Warn("spend history fill skipped conversation records", "err", err)
	}
	var work []filledWork
	for _, r := range records {
		claude := r.Harness == "" || r.Harness == spendstore.HarnessClaude
		if !claude || r.Totals == nil || r.Totals.Cost <= 0 || refs.priced[r.Ticket] {
			continue
		}
		project, rest, ok := strings.Cut(r.Ticket, ":")
		if !ok {
			project, rest = "", ""
		}
		epic, _, _ := strings.Cut(rest, "/")
		if !r.Design && !refs.mapEpics[project+":"+epic] {
			continue
		}
		if r.RecordedAt.IsZero() {
			o.Log.Warn("spend history fill skipped a conversation with no recorded_at", "id", r.ID)
			continue
		}
		day := r.RecordedAt.Local().Format(tokenledger.DayLayout)
		if day >= o.Cutoff {
			continue
		}
		var model string
		if r.Closed != nil {
			model = r.Closed.Model
		}
		work = append(work, filledWork{
			base: spendstore.Record{
				Harness: spendstore.HarnessClaude, At: r.RecordedAt, Day: day,
				Project: project, Group: tokenledger.GroupDesign, Model: model,
				Step: spendstore.StepNone, Subagent: spendstore.SubagentUnknown,
			},
			cost: r.Totals.Cost, tokens: int64(r.Totals.TotalTokens),
			sessionIDs: []string{r.ID},
		})
	}
	return work, nil
}

func filledTicket(t schema.Ticket) bool {
	claude := t.Agent == "" || t.Agent == spendstore.HarnessClaude
	return t.Status == schema.StatusDone && t.ActualCost > 0 && claude && !t.HadCodex
}

// splitWork shares the cost and tokens of w evenly over its distinct sessions,
// and each share over its models. A session in taken gets no record, and the
// others are added to it.
func splitWork(w filledWork, native map[string]string, taken map[string]bool) []spendstore.Record {
	cost, tokens := w.cost, w.tokens
	// The whole ticket is corrected: the formulas are not linear.
	if w.base.Day < firstNewCounterDay {
		cost, tokens = Correct(cost, tokens)
	}

	var sessions []string
	for _, id := range w.sessionIDs {
		if mapped := native[id]; mapped != "" {
			id = mapped
		}
		if id != "" {
			sessions = append(sessions, id)
		}
	}
	slices.Sort(sessions)
	sessions = slices.Compact(sessions)
	if len(sessions) == 0 {
		r := w.base
		r.ID, r.Input, r.Dollars = "history/"+w.address, tokens, cost
		return splitModels(r, w.modelCosts)
	}

	n := int64(len(sessions))
	var records []spendstore.Record
	for i, session := range sessions {
		if taken[session] {
			continue
		}
		taken[session] = true
		r := w.base
		r.ID, r.Root = "history/"+session, session
		r.Input, r.Dollars = tokens/n, cost/float64(n)
		if int64(i) < tokens%n {
			r.Input++
		}
		records = append(records, splitModels(r, w.modelCosts)...)
	}
	return records
}

// splitModels divides r by each model's share of costs. Without model costs r
// stays whole.
func splitModels(r spendstore.Record, costs schema.ModelCosts) []spendstore.Record {
	models := slices.Sorted(maps.Keys(costs))
	var total float64
	for _, m := range models {
		total += costs[m]
	}
	if total <= 0 {
		return []spendstore.Record{r}
	}
	records := make([]spendstore.Record, len(models))
	var seen float64
	var given int64
	for i, m := range models {
		part := r
		part.ID, part.Model = r.ID+"/"+m, m
		part.Dollars = r.Dollars * (costs[m] / total)
		// Rounded on the running sum, so the tokens add up.
		seen += costs[m]
		part.Input = int64(math.Round(float64(r.Input)*(seen/total))) - given
		given += part.Input
		records[i] = part
	}
	return records
}

// dayGroup is what the old records without a session are matched on.
type dayGroup struct{ day, group string }

type amount struct {
	dollars float64
	tokens  int64
}

// plan drops the sessions the store holds, then takes the old records without a
// session out of the rest of their day and group.
func plan(found []spendstore.Record, view spendstore.FillView) []spendstore.Record {
	stored := map[dayGroup]amount{}
	for _, r := range view.Unrooted {
		k := dayGroup{r.Day, r.Group}
		a := stored[k]
		a.dollars += r.Dollars
		a.tokens += r.Input + r.Output + r.CacheRead + r.CacheWrite
		stored[k] = a
	}
	found = slices.DeleteFunc(slices.Clone(found), func(r spendstore.Record) bool { return view.Roots[r.Root] })
	filled := map[dayGroup]amount{}
	for _, r := range found {
		k := dayGroup{r.Day, r.Group}
		a := filled[k]
		a.dollars += r.Dollars
		a.tokens += r.Input
		filled[k] = a
	}

	var records []spendstore.Record
	for _, r := range found {
		k := dayGroup{r.Day, r.Group}
		old, ok := stored[k]
		if ok {
			r.Dollars *= left(old.dollars, filled[k].dollars)
			r.Input = int64(math.Round(float64(r.Input) * left(float64(old.tokens), float64(filled[k].tokens))))
			if r.Dollars == 0 && r.Input == 0 {
				continue
			}
		}
		records = append(records, r)
	}
	return records
}

// left is the share of filled that stays after stored is taken out of it.
func left(stored, filled float64) float64 {
	share := 1 - stored/filled
	// Also covers filled == 0, and the float noise of two equal sums.
	if !(share > 1e-9) {
		return 0
	}
	return share
}
