package judgeseed

import (
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/agentfake/judgeplay"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/tickets/ticketlog"
	"github.com/elentok/gx/tickets/ticketspec"
)

// History is the epic of the batch shape that holds the finished judged
// tickets the harness ratios are read from.
const History = "history"

// The plain estimate and prefix of every seeded history ticket, and the ratio
// each harness works at. Both differ from the start ratios (1.49 and 2.05), so
// a ticket window made from the start ratio is wrong.
const (
	historyPlain  = 1000
	historyPrefix = 500
)

var historyRatios = map[string]float64{"claude": 2, "codex": 3}

// batchScenario is the batch shape: the run shape's text judges over one repo
// whose Ready epic is made by them, with a history of finished judged tickets
// for each harness (ten each, the fewest a measured ratio needs) so the ratio
// of a harness is its median and not its start value. An unbuilt ticket stands
// for a problem a reporter files again.
func batchScenario() spec.Scenario {
	now := time.Now()
	ago := func(d time.Duration) string { return stamp(now.Add(-d)) }
	sc := spec.Scenario{
		Hold: true, Migrate: true,
		Projects: []string{Demo, Side}, OwnRepos: []string{Demo, Side},
		EpicMeta: map[string]string{}, EpicBody: map[string]string{}, TicketLogs: map[string][]ticketlog.LogEvent{},
		Judge: &judgeplay.Config{Text: &judgeplay.TextScripts{
			RecordDir: spec.RootToken + "/" + RecordDirName, HookFile: spec.RootToken + "/" + HookFileName,
		}},
		JudgeRatios: map[string]float64{},
	}
	var history []spec.Ticket
	for _, harness := range slices.Sorted(maps.Keys(historyRatios)) {
		ratio := historyRatios[harness]
		for i := range ticketspec.RatioMinSamples {
			id := fmt.Sprintf("%s-%02d", harness, i+1)
			history = append(history, spec.Ticket{ID: fmt.Sprintf("%02d", len(history)+1), Slug: id, Opts: servertest.TicketOpts{
				Title: "Finished " + id, Status: "done", CreatedAt: ago(48 * time.Hour), ClaimedAt: ago(48 * time.Hour),
				DoneAt: stamp(now.Add(-time.Duration(40-i) * time.Hour)), PlainEstimate: historyPlain, JudgeHarness: harness,
				ActualContextWindow: historyPrefix + int(ratio*historyPlain), PrefixTokens: historyPrefix,
			}})
		}
		sc.JudgeRatios[harness] = ratio
	}
	sc.Epics = []spec.Epic{
		{Project: Demo, Name: History, Tickets: history},
		{Project: Demo, Name: Fixes, Tickets: []spec.Ticket{
			// A ticket made from a follow-up keeps its Evidence, where a repeat's note goes.
			{ID: "01", Slug: "unbuilt", Opts: servertest.TicketOpts{Title: "Quote names that hold a comma", OriginalAddress: Demo + ":" + followUps + "/1002", CreatedAt: ago(time.Hour), Sections: "\n## Evidence\n\nSeen in the fixture.\n"}},
		}},
		// Demo has a Backlog for Move; Side has none, so Move offers the default one.
		{Project: Demo, Name: Backlog, Tickets: []spec.Ticket{
			{ID: "01", Slug: "group-by-area", Opts: servertest.TicketOpts{Title: "Group exports by area", CreatedAt: ago(time.Hour)}},
		}},
	}
	sc.EpicMeta[Demo+":"+Backlog] = "kind: backlog\n"
	return sc
}
