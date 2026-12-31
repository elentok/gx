// This file holds the data of the Grilling, Friction, Launch and Mental health
// sections. All of it is between today and 7 days ago, with none 4 days ago.
package statspage

import (
	"fmt"
	"path/filepath"
	"time"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/server/rest"
	"github.com/elentok/gx/testutil/gxfixture/limitseed"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

func (b Builder) time(ago int) time.Time {
	// at formats with this layout, so it always parses.
	t, _ := time.Parse(time.RFC3339, b.At(ago))
	return t
}

// conversationRecords is one Design conversation per project for each day.
func (b Builder) conversationRecords() (time.Time, []conversations.Record) {
	days := []struct{ ago, words, questions int }{
		{7, 24000, 61}, {6, 31000, 88}, {5, 18500, 47}, {3, 28000, 74},
		{2, 12000, 29}, {1, 16000, 52}, {0, 8000, 18},
	}
	var recs []conversations.Record
	for i, d := range days {
		owner := []string{project + ":checkout/01", docs + ":search/01"}[i%2]
		id := fmt.Sprintf("stats-conv-%d", d.ago)
		recs = append(recs, conversations.Record{
			ID: id, Dir: "/tmp/" + id, Harness: "claude", Ticket: owner, Design: true,
			Grilling: []conversations.GrillingItem{{MessageID: id, At: b.time(d.ago), Questions: d.questions, Words: d.words}},
		})
	}
	// Roots that name only their project, so their opening decides the group.
	for _, t := range limitseed.ClaudeSeed(b.now).Transcripts {
		if t.ViaConversation {
			recs = append(recs, conversations.Record{ID: t.Session, Dir: "/tmp/" + t.Session, Harness: "claude", Ticket: project + ":checkout/01"})
		}
	}
	return b.time(7), recs
}

// friction is the summary of each finished ticket that had trouble, by
// "project:epic/id". It counts on the ticket's finish day.
func friction() map[string]schema.FrictionSummary {
	one := func(reasons []schema.PauseReason, sources []string, event events.Type, personSecs ...int) schema.FrictionSummary {
		f := schema.FrictionSummary{
			PausesByReason:  map[string]int{},
			PauseEndings:    map[string]int{},
			RunEvents:       map[string]int{string(event): 1},
			PersonPauseSecs: personSecs,
		}
		for _, r := range reasons {
			f.PausesByReason[string(r)]++
		}
		for _, s := range sources {
			f.PauseEndings[s]++
		}
		for _, s := range personSecs {
			f.TotalPausedSecs += s
		}
		return f
	}
	type reasons = []schema.PauseReason
	const web, gx, tui, cli = ticketlog.SourceWeb, ticketlog.SourceGx, ticketlog.SourceTUI, ticketlog.SourceCLI
	return map[string]schema.FrictionSummary{
		project + ":checkout/01": one(reasons{schema.PauseSelfReported, schema.PauseSelfReported, schema.PauseMergeConflict},
			[]string{web, web, gx}, events.ConflictHit, 240, 900),
		project + ":checkout/02": one(reasons{schema.PauseMergeConflict, schema.PauseSpinning},
			[]string{tui, "unknown"}, events.TicketStartedOver, 420),
		project + ":checkout/03": one(reasons{schema.PauseSelfReported, schema.PauseDirtyTrunk},
			[]string{cli, web}, events.ManualMerge, 1500, 180),
		project + ":payments/01": one(reasons{schema.PauseBlockedPane, schema.PauseSelfReported},
			[]string{web, gx}, events.RecoveryEscalated, 600),
		docs + ":search/01": one(reasons{schema.PauseRetryExhausted, schema.PauseZeroCommit},
			[]string{web, gx}, events.PausedRateLimit, 3600),
		docs + ":search/02": one(reasons{schema.PauseMergeError, schema.PauseSelfReported},
			[]string{gx, web}, events.LaunchFailed, 300),
		docs + ":themes/01": one(reasons{schema.PauseMergeConflict},
			[]string{web}, events.ConflictHit, 120),
	}
}

// launchMs is the claim-to-prompt time of one launched ticket per day, some
// under the target and some over it.
var launchMs = map[string]int64{
	project + ":checkout/01": 9000,
	project + ":checkout/02": 24000,
	project + ":checkout/03": 11000,
	docs + ":search/01":      31000,
	docs + ":search/02":      8000,
	project + ":payments/01": 13000,
	docs + ":themes/01":      19000,
}

// addLaunches stamps the launches, each claimed on its ticket's finish day.
func addLaunches(epics []epic) {
	for _, e := range epics {
		for i, t := range e.Tickets {
			ms, ok := launchMs[e.Project+":"+e.Name+"/"+t.ID]
			if !ok {
				continue
			}
			claimed, _ := time.Parse(time.RFC3339, t.Opts.DoneAt)
			e.Tickets[i].Opts.Launch = []schema.LaunchStamp{{
				ClaimedAt: claimed, TotalMs: ms,
				WorktreeMs: ms / 10, DepsMs: ms * 4 / 10, AgentMs: ms * 3 / 10, PromptMs: ms * 2 / 10,
			}}
		}
	}
}

// addClaudeSessions names each seeded Claude root on its ticket's session_ids.
// A transcript's Ticket is "epic/id" in its project; Project is the expected
// one, except for the root no ticket names.
func addClaudeSessions(epics []epic, usage *limitseed.ClaudeUsage) {
	for _, tr := range usage.Transcripts {
		if tr.Ticket == "" || tr.Child != "" {
			continue
		}
		for _, e := range epics {
			for i, t := range e.Tickets {
				if e.Project == tr.Project && e.Name+"/"+t.ID == tr.Ticket {
					e.Tickets[i].Opts.SessionIDs = append(e.Tickets[i].Opts.SessionIDs, tr.Session)
				}
			}
		}
	}
}

// restRecords are Break starts and unlocks. The mental health settings stay off,
// so no Rest period covers the page.
func (b Builder) restRecords() []rest.Record {
	var recs []rest.Record
	add := func(kind rest.RecordKind, period rest.Kind, agos ...int) {
		for _, ago := range agos {
			recs = append(recs, rest.Record{Kind: kind, Time: b.time(ago), Rest: period})
		}
	}
	add(rest.RecordBreakStart, "", 7, 6, 6, 5, 3, 3, 3, 2, 1, 0)
	add(rest.RecordUnlock, rest.KindBreak, 6, 3, 1)
	add(rest.RecordUnlock, rest.KindBedtime, 7, 5, 2)
	return recs
}

// storeSeed writes what the ticket options cannot: the friction frontmatter,
// the rest records and the Small task data.
func (b Builder) storeSeed(epics []epic) func(storeDir, stateDir string) error {
	return func(storeDir, stateDir string) error {
		summaries := friction()
		for _, e := range epics {
			for _, t := range e.Tickets {
				f, ok := summaries[e.Project+":"+e.Name+"/"+t.ID]
				if !ok {
					continue
				}
				path := filepath.Join(storeDir, e.Project, e.Name, "issues", t.ID+"-"+t.Slug+".md")
				if err := schema.UpdateTicket(path, func(tk *schema.Ticket) { tk.Friction = &f }); err != nil {
					return fmt.Errorf("stamp friction: %w", err)
				}
			}
		}
		if err := b.seedSmallTasks(stateDir); err != nil {
			return fmt.Errorf("seed small tasks: %w", err)
		}
		records, err := rest.OpenRecords(stateDir, time.Now)
		if err != nil {
			return err
		}
		return records.Append(b.restRecords()...)
	}
}
