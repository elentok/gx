// Package oneoffspage seeds the one-offs-page scenario.
package oneoffspage

import (
	"fmt"
	"time"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/server/schedules"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/gxfixture/limitseed"
	"github.com/elentok/gx/testutil/gxfixture/questionseed"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/oneoff"
	"github.com/elentok/gx/tickets/ticketlog"
)

// OneOffsPageOtherProject is the second project of the one-offs-page scenario.
const OneOffsPageOtherProject = "garden"

// OneOffsPageShapes are the --shape names of the one-offs-page scenario.
var OneOffsPageShapes = []string{"full", "empty"}

const (
	project    = limitseed.Project
	oneOffsDay = 24 * time.Hour
)

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// OneOffsPageScenario is the one-offs-page scenario in the given shape. Every
// time is relative to now, so the server's first sweep ages out the same rows on
// any day.
func OneOffsPageScenario(shape string, now time.Time) (spec.Scenario, bool) {
	sc := spec.Scenario{Chat: true, Hold: true, Projects: []string{project, OneOffsPageOtherProject, "scratch"}}
	switch shape {
	case "empty":
		return sc, true
	case "full":
	default:
		return spec.Scenario{}, false
	}
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	days := func(n int) time.Time { return ago(time.Duration(n) * oneOffsDay) }
	scheduled := func(name string, due time.Time, result string) servertest.TicketOpts {
		opts := spec.Done("prompt", due.Add(5*time.Second), 10*time.Minute, result)
		opts.Unique = schedules.DedupeKey(schedules.Key{Project: project, Slug: oneoff.Slug(name)}, spec.SchedulesMachineID)
		opts.ScheduledFor = stamp(due)
		return opts
	}

	var live, archived, other spec.OneOffs

	// Today: a family at the top of the list, then the Running and Queued rows.
	// Only the first open one-off is unblocked, so Hold keeps it the one run.
	parent := live.Add("tidy-the-pelican-docs", spec.Done("prompt", ago(4*time.Minute), time.Minute, "Moved the notes into one page."))
	live.Child(parent, "check-the-links", spec.Done("research", ago(3*time.Minute), time.Minute, "All links work."))
	running := live.Add("rebuild-the-search-index", spec.Pending("open", "implement", ago(2*time.Minute)))
	next := live.Add("report-the-index-size", spec.Pending("open", "research", ago(90*time.Second), running))
	live.Add("announce-the-new-index", spec.Pending("open", "prompt", ago(time.Minute), next))
	live.Add("sketch-a-release-note", spec.Pending("draft", "prompt", ago(time.Minute)))
	live.Add("drop-the-old-experiment", spec.Finished("cancelled", "implement", ago(5*time.Minute), 30*time.Second, "Not needed any more."))

	// Yesterday: both kinds of Needs you.
	asks := live.Add("pick-a-cache-layout", spec.Paused("self-reported", days(1)))
	live.Add("wait-for-a-token", spec.Paused("self-reported", days(1)))
	live.Add("morning-pr-digest", scheduled("Morning PR digest", days(1), "Two pull requests were opened."))

	// A family with one old and one recent member stays live.
	mixed := live.Add("plan-the-spring-cleanup", spec.Done("research", days(60), time.Hour, "Listed the stale branches."))
	live.Child(mixed, "delete-the-stale-branches", spec.Done("implement", days(2), 20*time.Minute, "Deleted four branches."))

	// Old and unfinished, so these never age out.
	live.Add("decide-on-the-old-api", spec.Paused("self-reported", days(50)))
	live.Add("write-the-old-proposal", spec.Pending("draft", "prompt", days(55)))
	blocker := live.Add("export-the-old-data", spec.Done("implement", days(48), time.Hour, "Exported."))
	live.Add("verify-the-old-export", spec.Paused("self-reported", days(47), blocker))

	// Old and finished: the sweep ages these out.
	logged := live.Add("audit-the-old-hooks", spec.Done("research", days(45), 25*time.Minute, "The marmalade hook is the slow one."))
	live.Add("drop-the-old-spike", spec.Finished("cancelled", "prompt", days(44), time.Minute, "Dropped."))
	live.Add("weather-check", scheduled("Weather check", days(40), "Rain tomorrow, bring an umbrella."))
	live.Add("weather-check", scheduled("Weather check", days(41), "Clear skies, no umbrella."))
	evolve := spec.Done("evolve", days(42), 15*time.Minute, "Proposed two skill changes.")
	evolve.Unique = "evolve:" + project + "/" + oneOffsEvolvedEpic
	evolveID := live.Add("evolve-the-greeting-cache", evolve)
	// The first of a month, so the child's month differs from the parent's.
	month := time.Date(now.UTC().Year(), now.UTC().Month()-3, 1, 12, 0, 0, 0, time.UTC)
	across := live.Add("start-the-two-month-job", spec.Done("implement", month, time.Hour, "Started."))
	live.Child(across, "finish-the-two-month-job", spec.Done("implement", month.AddDate(0, 1, 0), time.Hour, "Finished."))

	// Enough recent families to pass one page of the list.
	kinds := []string{"prompt", "implement", "research"}
	for i := range 48 {
		live.Add(fmt.Sprintf("routine-chore-%02d", i+1), spec.Done(kinds[i%len(kinds)], days(2+i%20), time.Duration(i+1)*time.Minute, "Done."))
	}
	for i := range 6 {
		other.Add(fmt.Sprintf("water-the-bed-%d", i+1), spec.Done(kinds[i%len(kinds)], days(3+i), 5*time.Minute, "Watered."))
	}

	archived.Add("close-the-old-sprint", spec.Done("prompt", days(70), 10*time.Minute, "Closed."))
	archived.Add("close-the-last-sprint", spec.Done("prompt", days(3), 10*time.Minute, "Closed."))

	draft := "status: draft\n"
	sc.Epics = []spec.Epic{
		{Project: project, Name: tickets.OneOffsEpic, Tickets: live.Tickets},
		{Project: project, Name: tickets.ArchivedOneOffsEpic, Tickets: archived.Tickets},
		{Project: OneOffsPageOtherProject, Name: tickets.OneOffsEpic, Tickets: other.Tickets},
		{Project: project, Name: oneOffsEvolvedEpic, Tickets: []spec.Ticket{{ID: "01", Slug: "cache-greetings", Opts: spec.Done("implement", days(46), time.Hour, "Cached.")}}},
	}
	sc.EpicMeta = map[string]string{
		// Open, unlike a real one: `queue add` refuses a draft epic.
		project + ":" + tickets.OneOffsEpic:                 "status: open\n",
		project + ":" + tickets.ArchivedOneOffsEpic:         draft,
		OneOffsPageOtherProject + ":" + tickets.OneOffsEpic: draft,
		project + ":" + oneOffsEvolvedEpic:                  "status: open\nevolved_at: " + stamp(days(42)) + "\nevolve_ticket: " + project + ":" + tickets.OneOffsEpic + "/" + evolveID + "\n",
	}
	moved := spec.Done("prompt", days(85), time.Minute, "Moved.")
	moved.OriginalAddress = project + ":" + tickets.OneOffsEpic + "/95"
	sc.Archived = []spec.ArchivedEpic{
		{Project: project, Name: tickets.OneOffsEpic, Meta: draft, Tickets: []spec.Ticket{{ID: "90", Slug: "hidden-in-the-archive", Opts: spec.Done("prompt", days(80), time.Minute, "Hidden.")}}},
		// A one-off that moved on: only its old address spends the number.
		{Project: project, Name: "retired-experiment", Meta: draft, Tickets: []spec.Ticket{{ID: "01", Slug: "moved-out-of-one-offs", Opts: moved}}},
	}
	sc.Queue = []string{project + ":" + tickets.OneOffsEpic}
	sc.Questions = map[string]questionseed.Question{
		project + ":" + tickets.OneOffsEpic + "/" + asks: {
			Summary: "Which cache layout should it use?",
			Text:    "Both layouts pass the tests.",
			Handoff: "Nothing else changed.",
		},
	}
	sc.Schedules = []spec.ScheduleSeed{{Project: project, Name: "Weather check", Prompt: "Check the weather for tomorrow.", Days: spec.EveryDay, Times: []string{"07:00"}, LateLimitHours: 2}}
	sc.RunLog = map[string][]spec.RunLogLine{project + ":" + tickets.OneOffsEpic: {
		{Ticket: logged, Type: string(events.IterationStarted), At: days(45)},
		{Ticket: logged, Type: string(events.CherryPicked), At: days(45).Add(25 * time.Minute)},
	}}
	sc.TicketLogs = map[string][]ticketlog.LogEvent{project + ":" + tickets.OneOffsEpic + "/" + logged: {
		{TS: days(45), Type: ticketlog.EventPauseQuestion, By: "agent", Summary: "Include the global hooks?", Handoff: "The local hooks are audited."},
		{TS: days(45).Add(time.Minute), Type: ticketlog.EventPauseClosed, Question: 1},
	}}
	return sc, true
}

const oneOffsEvolvedEpic = "greeting-cache"
