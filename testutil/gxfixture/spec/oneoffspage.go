package spec

import (
	"fmt"
	"time"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/server/schedules"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/gxfixture/questionseed"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/oneoff"
	"github.com/elentok/gx/tickets/ticketlog"
)

// OneOffsPageOtherProject is the second project of the one-offs-page scenario.
const OneOffsPageOtherProject = "garden"

// OneOffsPageShapes are the --shape names of the one-offs-page scenario.
var OneOffsPageShapes = []string{"full", "empty"}

const oneOffsDay = 24 * time.Hour

// oneOffs collects the tickets of one one-offs epic, numbering them in order.
type oneOffs struct{ tickets []Ticket }

// add seeds the next one-off and returns its id.
func (o *oneOffs) add(slug string, opts servertest.TicketOpts) string {
	id := fmt.Sprintf("%02d", len(o.tickets)+1)
	o.tickets = append(o.tickets, Ticket{ID: id, Slug: slug, Opts: opts})
	return id
}

// child seeds a one-off forked from parent.
func (o *oneOffs) child(parent, slug string, opts servertest.TicketOpts) {
	opts.Parent = parent
	o.tickets = append(o.tickets, Ticket{ID: parent + "a", Slug: slug, Opts: opts})
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// finished is a one-off with the given terminal status that ran for ran after it
// was created.
func finished(status, kind string, created time.Time, ran time.Duration, result string) servertest.TicketOpts {
	opts := servertest.TicketOpts{Type: kind, Status: status, CreatedAt: stamp(created), ElapsedTime: int(ran.Seconds()), Result: result}
	if status == "cancelled" {
		opts.CancelledAt = stamp(created.Add(ran))
		return opts
	}
	opts.ClaimedAt, opts.DoneAt = stamp(created), stamp(created.Add(ran))
	return opts
}

func done(kind string, created time.Time, ran time.Duration, result string) servertest.TicketOpts {
	return finished("done", kind, created, ran, result)
}

// pending is a one-off that has not finished.
func pending(status, kind string, created time.Time, blockedBy ...string) servertest.TicketOpts {
	return servertest.TicketOpts{Type: kind, Status: status, CreatedAt: stamp(created), BlockedBy: blockedBy}
}

func paused(reason string, created time.Time, blockedBy ...string) servertest.TicketOpts {
	return servertest.TicketOpts{Type: "prompt", PauseReason: reason, CreatedAt: stamp(created), BlockedBy: blockedBy}
}

// OneOffsPageScenario is the one-offs-page scenario in the given shape. Every
// time is relative to now, so the server's first sweep ages out the same rows on
// any day.
func OneOffsPageScenario(shape string) (Scenario, bool) {
	sc := Scenario{Chat: true, Hold: true, Projects: []string{project, OneOffsPageOtherProject, "scratch"}}
	switch shape {
	case "empty":
		return sc, true
	case "full":
	default:
		return Scenario{}, false
	}
	now := time.Now()
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	days := func(n int) time.Time { return ago(time.Duration(n) * oneOffsDay) }
	scheduled := func(name string, due time.Time, result string) servertest.TicketOpts {
		opts := done("prompt", due.Add(5*time.Second), 10*time.Minute, result)
		opts.Unique = schedules.DedupeKey(schedules.Key{Project: project, Slug: oneoff.Slug(name)}, SchedulesMachineID)
		opts.ScheduledFor = stamp(due)
		return opts
	}

	var live, archived, other oneOffs

	// Today: a family at the top of the list, then the Running and Queued rows.
	// Only the first open one-off is unblocked, so Hold keeps it the one run.
	parent := live.add("tidy-the-pelican-docs", done("prompt", ago(4*time.Minute), time.Minute, "Moved the notes into one page."))
	live.child(parent, "check-the-links", done("research", ago(3*time.Minute), time.Minute, "All links work."))
	running := live.add("rebuild-the-search-index", pending("open", "implement", ago(2*time.Minute)))
	next := live.add("report-the-index-size", pending("open", "research", ago(90*time.Second), running))
	live.add("announce-the-new-index", pending("open", "prompt", ago(time.Minute), next))
	live.add("sketch-a-release-note", pending("draft", "prompt", ago(time.Minute)))
	live.add("drop-the-old-experiment", finished("cancelled", "implement", ago(5*time.Minute), 30*time.Second, "Not needed any more."))

	// Yesterday: both kinds of Needs you.
	asks := live.add("pick-a-cache-layout", paused("self-reported", days(1)))
	live.add("wait-for-a-token", paused("self-reported", days(1)))
	live.add("morning-pr-digest", scheduled("Morning PR digest", days(1), "Two pull requests were opened."))

	// A family with one old and one recent member stays live.
	mixed := live.add("plan-the-spring-cleanup", done("research", days(60), time.Hour, "Listed the stale branches."))
	live.child(mixed, "delete-the-stale-branches", done("implement", days(2), 20*time.Minute, "Deleted four branches."))

	// Old and unfinished, so these never age out.
	live.add("decide-on-the-old-api", paused("self-reported", days(50)))
	live.add("write-the-old-proposal", pending("draft", "prompt", days(55)))
	blocker := live.add("export-the-old-data", done("implement", days(48), time.Hour, "Exported."))
	live.add("verify-the-old-export", paused("self-reported", days(47), blocker))

	// Old and finished: the sweep ages these out.
	logged := live.add("audit-the-old-hooks", done("research", days(45), 25*time.Minute, "The marmalade hook is the slow one."))
	live.add("drop-the-old-spike", finished("cancelled", "prompt", days(44), time.Minute, "Dropped."))
	live.add("weather-check", scheduled("Weather check", days(40), "Rain tomorrow, bring an umbrella."))
	live.add("weather-check", scheduled("Weather check", days(41), "Clear skies, no umbrella."))
	evolve := done("evolve", days(42), 15*time.Minute, "Proposed two skill changes.")
	evolve.Unique = "evolve:" + project + "/" + oneOffsEvolvedEpic
	evolveID := live.add("evolve-the-greeting-cache", evolve)
	// The first of a month, so the child's month differs from the parent's.
	month := time.Date(now.UTC().Year(), now.UTC().Month()-3, 1, 12, 0, 0, 0, time.UTC)
	across := live.add("start-the-two-month-job", done("implement", month, time.Hour, "Started."))
	live.child(across, "finish-the-two-month-job", done("implement", month.AddDate(0, 1, 0), time.Hour, "Finished."))

	// Enough recent families to pass one page of the list.
	kinds := []string{"prompt", "implement", "research"}
	for i := range 48 {
		live.add(fmt.Sprintf("routine-chore-%02d", i+1), done(kinds[i%len(kinds)], days(2+i%20), time.Duration(i+1)*time.Minute, "Done."))
	}
	for i := range 6 {
		other.add(fmt.Sprintf("water-the-bed-%d", i+1), done(kinds[i%len(kinds)], days(3+i), 5*time.Minute, "Watered."))
	}

	archived.add("close-the-old-sprint", done("prompt", days(70), 10*time.Minute, "Closed."))
	archived.add("close-the-last-sprint", done("prompt", days(3), 10*time.Minute, "Closed."))

	draft := "status: draft\n"
	sc.Epics = []Epic{
		{Project: project, Name: tickets.OneOffsEpic, Tickets: live.tickets},
		{Project: project, Name: tickets.ArchivedOneOffsEpic, Tickets: archived.tickets},
		{Project: OneOffsPageOtherProject, Name: tickets.OneOffsEpic, Tickets: other.tickets},
		{Project: project, Name: oneOffsEvolvedEpic, Tickets: []Ticket{{ID: "01", Slug: "cache-greetings", Opts: done("implement", days(46), time.Hour, "Cached.")}}},
	}
	sc.EpicMeta = map[string]string{
		// Open, unlike a real one: `queue add` refuses a draft epic.
		project + ":" + tickets.OneOffsEpic:                 "status: open\n",
		project + ":" + tickets.ArchivedOneOffsEpic:         draft,
		OneOffsPageOtherProject + ":" + tickets.OneOffsEpic: draft,
		project + ":" + oneOffsEvolvedEpic:                  "status: open\nevolved_at: " + stamp(days(42)) + "\nevolve_ticket: " + project + ":" + tickets.OneOffsEpic + "/" + evolveID + "\n",
	}
	moved := done("prompt", days(85), time.Minute, "Moved.")
	moved.OriginalAddress = project + ":" + tickets.OneOffsEpic + "/95"
	sc.Archived = []ArchivedEpic{
		{Project: project, Name: tickets.OneOffsEpic, Meta: draft, Tickets: []Ticket{{ID: "90", Slug: "hidden-in-the-archive", Opts: done("prompt", days(80), time.Minute, "Hidden.")}}},
		// A one-off that moved on: only its old address spends the number.
		{Project: project, Name: "retired-experiment", Meta: draft, Tickets: []Ticket{{ID: "01", Slug: "moved-out-of-one-offs", Opts: moved}}},
	}
	sc.Queue = []string{project + ":" + tickets.OneOffsEpic}
	sc.Questions = map[string]questionseed.Question{
		project + ":" + tickets.OneOffsEpic + "/" + asks: {
			Summary: "Which cache layout should it use?",
			Text:    "Both layouts pass the tests.",
			Handoff: "Nothing else changed.",
		},
	}
	sc.Schedules = []ScheduleSeed{{Project: project, Name: "Weather check", Prompt: "Check the weather for tomorrow.", Days: everyDay, Times: []string{"07:00"}, LateLimitHours: 2}}
	sc.RunLog = map[string][]RunLogLine{project + ":" + tickets.OneOffsEpic: {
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
