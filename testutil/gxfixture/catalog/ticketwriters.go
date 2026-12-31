package catalog

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/gxfixture/bgtx"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketspec"
)

func init() {
	sc, _ := TicketWritersScenario(TicketWritersShapes[0])
	sc.TicketWritersShaped = true
	Scenarios["ticket-writers"] = sc

	// ticket-writers-resume is the writing shape, whose session a test ends with
	// `gx agents stop`. The session that replaces it follows the resume plan. It has
	// the fake restart binary, so a test can restart the server while writers run.
	resume, _ := TicketWritersScenario("writing")
	resume.DesignByMap = map[string][]string{ticketWritersAt: {agentfake.DesignTurnResumeTickets}}
	resume.Restart = &restartSpec{StartsUp: true}
	Scenarios["ticket-writers-resume"] = resume
}

// TicketWritersShapes are the --shape values of the ticket-writers scenario, the
// default first.
var TicketWritersShapes = []string{"writing", "planning", "question", "failed", "waiting", "codex", "published", "split", "main"}

// ticketWritersSeeds is what each shape's session did; planning has nothing.
var ticketWritersSeeds = map[string]bgtx.Subagent{
	"main":      bgtx.TicketWritersMainShape,
	"writing":   bgtx.TicketWritersShape,
	"question":  bgtx.TicketWritersShape,
	"failed":    bgtx.TicketWritersFailedShape,
	"waiting":   bgtx.TicketWritersWaitingShape,
	"codex":     bgtx.TicketWritersCodexShape,
	"published": bgtx.TicketWritersPublishedShape,
	"split":     bgtx.TicketWritersPublishedShape,
}

// publishedPlan is writingTickets with every ticket handed in and accepted.
func publishedPlan() []draftTicket {
	plan := slices.Clone(writingTickets)
	for i := range plan {
		t := &plan[i]
		t.submit, t.problems, t.body = true, 0, ""
	}
	return plan
}

// failedPlan is writingTickets as the failed shape's writers left it: writer 1
// has one ticket to go, writer 2 was refused once and stopped, writer 3 is done.
func failedPlan() []draftTicket {
	plan := slices.Clone(writingTickets)
	for _, number := range []int{1, 2, 3, 4, 5, 6, 8, 9, 11, 14} {
		t := &plan[number-1]
		t.submit, t.problems, t.body = true, 0, ""
	}
	t := &plan[7-1]
	t.submit, t.problems, t.body = true, 2, draftTwoMisses
	return plan
}

// codexPlan gives the codex shape's seven writers two tickets each, handed in as
// far as each writer got.
func codexPlan() []draftTicket {
	plan := slices.Clone(writingTickets)
	for i := range plan {
		t := &plan[i]
		t.writer, t.problems, t.body = i/2+1, 0, ""
		t.submit = slices.Contains([]int{1, 3, 5, 9, 10, 11}, i+1)
	}
	return plan
}

// mainPlan is a run too small for writers: the main session writes all three,
// as writer 0.
func mainPlan() []draftTicket {
	plan := slices.Clone(writingTickets[:3])
	for i := range plan {
		plan[i].writer = 0
	}
	plan[1].submit, plan[1].problems, plan[1].body = true, 1, draftOneMiss
	plan[2].submit = false
	return plan
}

// draftTicket is one ticket of the seeded plan. Its position in the plan is its
// number.
type draftTicket struct {
	slug, title string
	writer      int
	// submit hands the body in at start; problems is how many the check must find.
	submit   bool
	problems int
	body     string
}

const (
	draftWhat       = "## What to build\n\nOne part of the writer split.\n\n"
	draftCriteria   = "## Acceptance criteria\n\n- [ ] It works.\n\n"
	draftSeams      = "## Test seams\n\nnone — fixture data\n\n"
	draftWhere      = "## Where to look\n\nThe drafts folder.\n"
	draftBody       = draftWhat + draftCriteria + draftSeams + draftWhere
	draftTwoMisses  = draftWhat + "## Acceptance criteria\n\n" + draftSeams
	draftOneMiss    = draftWhat + draftCriteria + draftWhere
	ticketWritersAt = project + ":design-epic"
)

var writingTickets = []draftTicket{
	{slug: "plan-file", title: "Add the writer plan file and its schema", writer: 1, submit: true},
	{slug: "writer-subagents", title: "Split ticket writing into writer subagents", writer: 1, submit: true},
	{slug: "check-ticket", title: "Check each submitted ticket and return every problem in one reply, with the section and line", writer: 2, submit: true},
	{slug: "publish-step", title: "Publish checked tickets in one step", writer: 3, submit: true},
	{slug: "run-state", title: "Store per-ticket writing state in the run folder", writer: 1, submit: true, problems: 2, body: draftTwoMisses},
	{slug: "progress-detail", title: "Send writing progress with the epic detail", writer: 2, submit: true},
	{slug: "writer-rows", title: "Show writer rows under Create tickets", writer: 2},
	{slug: "list-card", title: "Say how many tickets are written on the Design list card", writer: 3, submit: true, problems: 1, body: draftOneMiss},
	{slug: "failed-writer", title: "Keep a failed writer's unwritten tickets visible after the server restarts in the middle of a run", writer: 1},
	{slug: "small-runs", title: "Let the main agent write small runs", writer: 2},
	{slug: "writer-transcript", title: "Open a writer's transcript from its row", writer: 3},
	{slug: "e2e-flow", title: "Cover the progress rows with an e2e flow", writer: 2},
	{slug: "skill-text", title: "Update the gx-to-tickets skill for the new submit command and its refusal messages", writer: 1},
	{slug: "writer-adr", title: "Record the writer split in an ADR", writer: 3},
}

// TicketWritersScenario is a Design at Create tickets with a working session. In
// shape writing the session runs three writer subagents: the progress file starts
// with every ticket waiting, and the written and refused states come from real
// `draft submit` runs. Shape question is writing plus an open round. In shape
// planning nothing is drafted yet. Shapes failed, waiting and codex (a Codex
// session) hold the other writer states (see bgtx). Shape published runs a real
// `publish` after every ticket is handed in; shape split is the same with the
// tickets planned as two Slices. Shape main has no writer: the main session
// writes three tickets itself.
func TicketWritersScenario(shape string) (spec.Scenario, bool) {
	if !slices.Contains(TicketWritersShapes, shape) {
		return spec.Scenario{}, false
	}
	// An agent that asks has ended its turn; a busy one takes no answer.
	session := spec.SessionSpec{Project: project, Prompt: agentfake.ChatSlowMarker, Link: ticketWritersAt, Key: shape,
		FinishAfterSeed: shape == "question"}
	sc := spec.Scenario{
		Epics:       []epic{{Project: project, Name: "design-epic"}},
		DesignSteps: map[string]string{ticketWritersAt: string(tickets.StepCreateTickets)},
		Chat:        true,
	}
	if sub, ok := ticketWritersSeeds[shape]; ok {
		if sub.Codex {
			// A spawn_agent call has no tools entry to name: the wait is for the task rows.
			session.Harness, session.Prompt, session.BgTasks = "codex", "background tasks", sub.Tasks
			sc.Codex = true
		} else {
			session.Prompt += " subagents"
		}
		session.BgSeed = func(now time.Time, p bgtx.Paths) bgtx.Seed {
			lines := bgtx.NewLines(now, p)
			sub.Build(lines)
			if shape == "question" {
				lines.TicketWritersRound()
			}
			seed := lines.Seed()
			seed.Ready, seed.Calls, seed.Version = sub.Ready, sub.Calls, sub.Version
			return seed
		}
		plan, ran := writingTickets, 5*time.Minute
		switch shape {
		case "main":
			// The main session's elapsed time counts from the first draft.
			plan, ran = mainPlan(), 96*time.Second
		case "failed":
			plan = failedPlan()
		case "codex":
			plan = codexPlan()
		case "published", "split":
			plan = publishedPlan()
		}
		sc.Files = draftFiles(plan, ran, shape == "split")
		sc.PostStart = submitDrafts(plan)
		if shape == "published" || shape == "split" {
			sc.PostStart = publishDrafts(plan)
		}
	}
	sc.Sessions = []spec.SessionSpec{session}
	return sc, true
}

// splitSlices heads the split shape's manifest; each Slice gets half the plan.
const splitSlices = `slices:
- title: Write the tickets
  delivers: The writers hand in checked tickets.
  stories: ["1"]
  epic: design-epic-impl-1
- title: Show the progress
  delivers: The Person follows the writing.
  stories: ["2"]
  epic: design-epic-impl-2
tickets:
`

// draftFiles are the manifest, bodies and progress file `draft` would write.
// They are written here because `draft` refuses a writer with this many tickets,
// and because it would stamp the start as now; ran backdates it.
func draftFiles(plan []draftTicket, ran time.Duration, split bool) map[string]string {
	dir := "data/gx/tickets/" + project + "/design-epic/" + ticketspec.DraftsDir + "/"
	files := map[string]string{}
	var manifest strings.Builder
	if split {
		manifest.WriteString(splitSlices)
	}
	progress := ticketspec.Progress{StartedAt: time.Now().Add(-ran)}
	for i, t := range plan {
		body := fmt.Sprintf("%02d-%s.md", i+1, t.slug)
		fmt.Fprintf(&manifest, "- slug: %s\n  type: implement\n  body: %s\n", t.slug, body)
		if split {
			fmt.Fprintf(&manifest, "  slice: %d\n", i*2/len(plan)+1)
		}
		files[dir+body] = draftBody
		if t.body != "" {
			files[dir+body] = t.body
		}
		progress.Tickets = append(progress.Tickets, ticketspec.TicketProgress{
			Slug: t.slug, Title: t.title, Writer: t.writer, State: ticketspec.ProgressWaiting,
		})
	}
	raw, err := json.Marshal(progress)
	if err != nil {
		panic(err)
	}
	files[dir+ticketspec.DraftManifestName] = manifest.String()
	files[dir+ticketspec.ProgressPath(ticketspec.DraftManifestName)] = string(raw)
	return files
}

// publishDrafts hands the plan in and publishes it to the map's -impl address,
// which creates that epic, or the manifest's Slice epics, as drafts. The drafts
// folder stays.
func publishDrafts(plan []draftTicket) func(output.PostStartEnv) (*output.WorktreeDiffOutput, error) {
	submit := submitDrafts(plan)
	return func(env output.PostStartEnv) (*output.WorktreeDiffOutput, error) {
		if _, err := submit(env); err != nil {
			return nil, err
		}
		if out, err := env.Gx(env.Repo, "tickets", "publish", ticketWritersAt+"-impl"); err != nil {
			return nil, fmt.Errorf("publish: %w\n%s", err, out)
		}
		return nil, nil
	}
}

// submitDrafts hands in every ticket marked submit. A refusal exits non-zero, so
// the printed verdict is checked instead of the error.
func submitDrafts(plan []draftTicket) func(output.PostStartEnv) (*output.WorktreeDiffOutput, error) {
	return func(env output.PostStartEnv) (*output.WorktreeDiffOutput, error) {
		for _, t := range plan {
			if !t.submit {
				continue
			}
			want := t.slug + ": written"
			if t.problems > 0 {
				want = fmt.Sprintf("%s: refused, %d problem(s)", t.slug, t.problems)
			}
			out, err := env.Gx(env.Repo, "tickets", "draft", "submit", ticketWritersAt+"-impl", t.slug)
			if !strings.Contains(string(out), want) {
				return nil, fmt.Errorf("draft submit %s: want %q, got %v\n%s", t.slug, want, err, out)
			}
		}
		return nil, nil
	}
}
