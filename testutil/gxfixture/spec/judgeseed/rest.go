package judgeseed

import (
	"fmt"
	"strings"
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/tickets/readyepic"
	"github.com/elentok/gx/tickets/schema"
)

// webPerf is the working epic two waiting follow-ups come from: three tickets
// done, then a chain whose first open ticket runs held.
func webPerf(ago func(time.Duration) time.Time) spec.Epic {
	titles := []string{"Measure the page load", "Cache the epics list", "Trim the bundle", "Lazy-load the diff page", "Debounce live updates", "Virtualise long lists", "Write the perf report"}
	e := spec.Epic{Project: Project, Name: WebPerf}
	for i, title := range titles {
		id := fmt.Sprintf("%02d", i+1)
		opts := servertest.TicketOpts{Title: title, CreatedAt: stamp(ago(6 * time.Hour))}
		switch {
		case i < 3:
			opts.Status, opts.Commitless = "done", true
			opts.ClaimedAt, opts.DoneAt = stamp(ago(5*time.Hour)), stamp(ago(4*time.Hour))
		case i > 3:
			opts.BlockedBy = []string{fmt.Sprintf("%02d", i)}
		}
		e.Tickets = append(e.Tickets, spec.Ticket{ID: id, Slug: fmt.Sprintf("perf-%d", i+1), Opts: opts})
	}
	return e
}

// resolution is the Resolution section of a closed follow-up.
func resolution(reason, note string) string {
	s := "## Resolution\n\n- reason: " + reason + "\n"
	if note != "" {
		s += "\n" + note + "\n"
	}
	return s
}

// addResults adds the five results: one promoted follow-up, three closed ones and
// a backlog ticket, newest first.
func addResults(sc *spec.Scenario, ago func(time.Duration) time.Time) {
	done := func(id, title, result string, age time.Duration, sections string, opts servertest.TicketOpts) spec.Ticket {
		opts.Title, opts.Commitless, opts.JudgeState, opts.JudgeResult = title, true, "result", result
		opts.Sections = sections
		if opts.Status == "" {
			opts.Status, opts.CreatedAt, opts.DoneAt = "done", stamp(ago(age+time.Hour)), stamp(ago(age))
		} else {
			opts.CreatedAt = stamp(ago(age))
		}
		return spec.Ticket{ID: id, Slug: "r" + id, Opts: opts}
	}
	sc.Epics = append(sc.Epics,
		spec.Epic{Project: Project, Name: archived, Tickets: []spec.Ticket{
			done("1048", "Epic page jumps to the top when a ticket merges", "ready", 12*time.Minute,
				resolution("promoted", "- original: "+Project+":"+followUps+"/1048"), servertest.TicketOpts{OriginalAddress: Project + ":" + followUps + "/1048"}),
			done("1043", "Toast covers the Send button on a phone", "closed-fixed", 34*time.Minute,
				resolution("fixed", "Fixed in the toast layout change."), servertest.TicketOpts{}),
			done("1040", "Low disk warning shows twice", "closed-duplicate", time.Hour,
				resolution("duplicate", "Same as the disk strip follow-up."), servertest.TicketOpts{}),
			done("1030", "Sync step skips rows that are gone", "closed-obsolete", 2*time.Hour,
				resolution("obsolete", "The Sync step was removed, so nothing skips rows now."), servertest.TicketOpts{}),
		}},
		spec.Epic{Project: Project, Name: Backlog, Tickets: []spec.Ticket{
			done("01", "Group epics by area on the Epics page", "backlog", 25*time.Hour, "", servertest.TicketOpts{Status: "open"}),
		}},
	)
	sc.EpicMeta[Project+":"+Backlog] = "kind: backlog\n"
}

// readyFrom is one follow-up a Ready ticket is made from.
type readyFrom struct {
	address, title string
	decisions      []string
}

func (r readyFrom) address1(project string) string {
	return project + ":" + followUps + "/" + r.address
}

// batchBody renders the body (without its H1) of a ticket made from several
// follow-ups of project, merging their sections the way a join does.
func batchBody(project string, froms []readyFrom) string {
	part := func(title string) string {
		return "## What to build\n\n" + title + ".\n\n## Test seams\n\n- The fixture flows.\n\n## Acceptance criteria\n\n- [ ] " + title + ".\n"
	}
	var body string
	for i, f := range froms {
		added := readyepic.Render(f.title, part(f.title), readyepic.FollowUp{
			Address: f.address1(project), Decisions: f.decisions, Evidence: "Seen in the fixture.",
		})
		if i == 0 {
			body = added
			continue
		}
		for _, name := range append(append([]string{}, readyepic.PartSections...), "Follow-ups") {
			body = schema.SetSection(body, name, strings.TrimSpace(schema.Section(body, name)+"\n\n"+schema.Section(added, name)))
		}
	}
	_, rest, _ := strings.Cut(body, "\n")
	return strings.TrimLeft(rest, "\n")
}

// addReadyEpic adds the Ready epic: three batch tickets and the review ticket.
// The queued shape stamps queued_at so the epic reads as queued.
func addReadyEpic(sc *spec.Scenario, shape string, now time.Time) {
	epic, meta, body := ReadyEpicIn(Project, shape == "queued", now)
	sc.Epics = append(sc.Epics, epic)
	key := Project + ":" + ReadyEpic
	sc.EpicMeta[key], sc.EpicBody[key] = meta, body
}

// ReadyEpicIn is the Ready epic of project with its ticket.md frontmatter and
// body; the fixture's add-ready-epic control writes it into a running fixture.
func ReadyEpicIn(project string, queued bool, now time.Time) (epic spec.Epic, meta, body string) {
	batch := func(id, slug, title string, froms ...readyFrom) spec.Ticket {
		if len(froms) > 1 {
			title += fmt.Sprintf(" and %d more", len(froms)-1)
		}
		var originals []string
		for _, f := range froms {
			originals = append(originals, `"`+f.address1(project)+`"`)
		}
		return spec.Ticket{ID: id, Slug: slug, Opts: servertest.TicketOpts{
			Title: title, OriginalAddress: "[" + strings.Join(originals, ", ") + "]",
			CreatedAt: stamp(now.Add(-time.Hour)), Sections: batchBody(project, froms),
		}}
	}
	review := spec.Ticket{ID: "04", Slug: "review", Opts: servertest.TicketOpts{
		Type: "code-review", Title: "Review the epic", BlockedBy: []string{"01", "02", "03"}, CreatedAt: stamp(now.Add(-time.Hour)),
	}}
	epic = spec.Epic{Project: project, Name: ReadyEpic, Tickets: []spec.Ticket{
		batch("01", "still-pages", "Keep the Epics and epic pages still during live updates",
			readyFrom{"1048", "Epic page jumps to the top when a ticket merges", []string{"Keep the scroll position, with no animation."}},
			readyFrom{"1039", "Epics page filter loses focus on a live update", nil},
			readyFrom{"1031", "Ticket card flickers while its clock ticks", nil}),
		batch("02", "sidebar-phone", "Fix the sidebar workspace menu on phones",
			readyFrom{"1044", "Sidebar stays open after picking a workspace on a phone", nil},
			readyFrom{"1036", "Long workspace names push the menu off screen", []string{"Cut the name with an ellipsis."}}),
		batch("03", "files-url", "Let gx files url accept a symlinked temp folder",
			readyFrom{"1041", "gx files url refuses a symlinked temp folder", nil}),
		review,
	}}
	meta = "status: open\nkind: loop\nready_follow_ups: true\n"
	summary := readyepic.OpenSummary
	if queued {
		meta += "queued_at: " + stamp(now.Add(-time.Minute)) + "\n"
		summary = readyepic.QueuedSummary
	}
	// The page reads the summary line from this section only.
	return epic, meta, "# " + ReadyEpic + "\n\n## Summary\n\n" + summary + "\n"
}

// MoreResults is n more closed results for the archived follow-ups epic, older
// than the board's, in the form addResults uses.
func MoreResults(n int, now time.Time) spec.Epic {
	e := spec.Epic{Project: Project, Name: archived}
	for i := range n {
		done := now.Add(-(3*time.Hour + time.Duration(i)*time.Minute))
		id := fmt.Sprintf("%d", 2000+i)
		e.Tickets = append(e.Tickets, spec.Ticket{ID: id, Slug: "r" + id, Opts: servertest.TicketOpts{
			Title: fmt.Sprintf("Older result %d", i+1), Commitless: true, JudgeState: "result", JudgeResult: "closed-fixed",
			Status: "done", CreatedAt: stamp(done.Add(-time.Hour)), DoneAt: stamp(done),
			Sections: resolution("fixed", "Fixed long ago."),
		}})
	}
	return e
}
