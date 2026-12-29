package urgenttest_test

import (
	"os"
	"testing"

	"github.com/elentok/gx/server/followuplist"
	"github.com/elentok/gx/server/judgepace"
	"github.com/elentok/gx/server/judges"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	wirelist "github.com/elentok/gx/server/wire/followuplist"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

func urgentMark(t *testing.T, path string) schema.UrgentMark {
	t.Helper()
	return parse(t, path).UrgentMark
}

func setUrgent(t *testing.T, j *judges.Judges, c judges.UrgentChange) judges.UrgentOutcome {
	t.Helper()
	out, err := j.FollowUps.SetUrgent(c)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func agentMarks(address, reason string) judges.UrgentChange {
	return judges.UrgentChange{Address: address, By: schema.UrgentByAgent, Urgent: true, Reason: reason}
}

func personSets(address string, urgent bool) judges.UrgentChange {
	return judges.UrgentChange{Address: address, By: schema.UrgentByPerson, Urgent: urgent}
}

func TestSetUrgent_WhoMayChangeTheMark(t *testing.T) {
	t.Parallel()
	agent, person, off := schema.AgentUrgentMark("first"), schema.PersonUrgentMark(), schema.PersonOffMark()
	address := followUp("01").String()
	for name, c := range map[string]struct {
		before  schema.UrgentMark
		change  judges.UrgentChange
		want    schema.UrgentMark
		refused judges.UrgentRefusal
		kept    bool
	}{
		"agent marks":                  {change: agentMarks(address, " first "), want: agent},
		"agent without a reason":       {change: agentMarks(address, ""), refused: judges.UrgentRefusedNoReason},
		"agent with a blank reason":    {change: agentMarks(address, " \n "), refused: judges.UrgentRefusedNoReason},
		"agent after the Person's off": {before: off, change: agentMarks(address, "again"), want: off, refused: judges.UrgentRefusedTurnedOff},
		"blank reason after off":       {before: off, change: agentMarks(address, " "), want: off, refused: judges.UrgentRefusedNoReason},
		"agent over an agent mark":     {before: agent, change: agentMarks(address, "second"), want: agent, kept: true},
		"agent over a Person mark":     {before: person, change: agentMarks(address, "second"), want: person, kept: true},
		"Person marks":                 {change: personSets(address, true), want: person},
		"Person marks over an agent":   {before: agent, change: personSets(address, true), want: person},
		"Person marks after off":       {before: off, change: personSets(address, true), want: person},
		"Person off, never marked":     {change: personSets(address, false), want: off},
		"Person off over a mark":       {before: agent, change: personSets(address, false), want: off},
		"Person off twice":             {before: off, change: personSets(address, false), want: off},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			store := t.TempDir()
			write(t, store, tickets.FollowUpsEpic, "01", "scan", servertest.TicketOpts{})
			path := followUpPath(store, "01", "scan")
			update(t, path, func(tk *schema.Ticket) { tk.UrgentMark = c.before })
			before := read(t, path)

			got := setUrgent(t, judges.New(deps(t, store)), c.change)

			if got.Refused != c.refused || (got.Kept != "") != c.kept || got.Changed != (c.refused == "" && !c.kept) {
				t.Errorf("outcome = %+v, want refused %q, kept %v", got, c.refused, c.kept)
			}
			if mark := urgentMark(t, path); mark != c.want {
				t.Errorf("mark = %+v, want %+v", mark, c.want)
			}
			if (c.refused != "" || c.kept) && read(t, path) != before {
				t.Errorf("file changed, want it untouched")
			}
		})
	}
}

// The mark is refused for exactly the follow-ups the page does not list, or
// lists as Judging.
func TestSetUrgent_AgreesWithTheGroupsOfThePage(t *testing.T) {
	t.Parallel()
	judged := func(state schema.JudgeState, result schema.JudgeResult) func(*schema.Ticket) {
		return func(tk *schema.Ticket) {
			tk.CurrentJudge, tk.JudgeState, tk.JudgeResult = oldJudge.String(), state, result
		}
	}
	held := judged("", "")
	const notListed wirelist.FollowUpState = ""
	for name, c := range map[string]struct {
		judge   servertest.TicketOpts
		mutate  func(*schema.Ticket)
		group   wirelist.FollowUpState
		refused judges.UrgentRefusal
	}{
		"no judge yet":    {group: wirelist.FollowUpStateWaiting},
		"draft follow-up": {mutate: func(tk *schema.Ticket) { tk.Status = schema.StatusDraft }, group: wirelist.FollowUpStateWaiting},
		"judge open":      {judge: servertest.TicketOpts{Status: "open"}, mutate: held, group: wirelist.FollowUpStateWaiting},
		"judge draft":     {judge: servertest.TicketOpts{Status: "draft"}, mutate: held, group: wirelist.FollowUpStateWaiting},
		"judge claimed":   {judge: servertest.TicketOpts{Status: "claimed"}, mutate: held, group: wirelist.FollowUpStateJudging, refused: judges.UrgentRefusedJudging},
		"judge paused":    {judge: servertest.TicketOpts{PauseReason: "question"}, mutate: held, group: wirelist.FollowUpStateJudging, refused: judges.UrgentRefusedJudging},
		"judge gone":      {mutate: held, group: wirelist.FollowUpStateJudging, refused: judges.UrgentRefusedJudging},
		"judge address unparseable": {mutate: func(tk *schema.Ticket) { tk.CurrentJudge = "nonsense" },
			group: wirelist.FollowUpStateJudging, refused: judges.UrgentRefusedJudging},
		"judge cancelled":      {judge: servertest.TicketOpts{Status: "cancelled"}, mutate: held, group: wirelist.FollowUpStateFailed},
		"judge out of retries": {judge: servertest.TicketOpts{PauseReason: "retry-exhausted"}, mutate: held, group: wirelist.FollowUpStateFailed},
		"asking": {judge: servertest.TicketOpts{Status: "done"},
			mutate: judged(schema.JudgeStateAsking, schema.JudgeResultQuestion), group: wirelist.FollowUpStateAsking},
		"claimed by the Person": {mutate: func(tk *schema.Ticket) { tk.Status = schema.StatusClaimed }, group: notListed, refused: judges.UrgentRefusedClosed},
		"result saved":          {mutate: judged(schema.JudgeStateResult, schema.JudgeResultReady), group: notListed, refused: judges.UrgentRefusedClosed},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			store := t.TempDir()
			write(t, store, tickets.FollowUpsEpic, "01", "scan", servertest.TicketOpts{})
			if c.judge.Status != "" || c.judge.PauseReason != "" {
				c.judge.Type = "judge"
				write(t, store, tickets.OneOffsEpic, oldJudge.ID, "judge", c.judge)
			}
			path := followUpPath(store, "01", "scan")
			if c.mutate != nil {
				update(t, path, c.mutate)
			}
			if c.group == wirelist.FollowUpStateAsking {
				ask(t, path, oldJudge.String())
			}
			j := judges.New(deps(t, store))

			l := &followuplist.Lister{
				ProjectCache: tickets.NewProjectCache(store, nil), Projects: storeProjects(store), Judges: j.FollowUps,
				Pace: func() judgepace.Asker {
					return func(tickets.Address, tickets.Ticket) judgepace.Answer { return judgepace.Answer{} }
				},
				WaitingOn: func([]string) []string { return nil },
			}
			page, err := l.List(wirelist.FollowUpQuery{})
			if err != nil {
				t.Fatal(err)
			}
			group := notListed
			for _, rows := range [][]wirelist.FollowUpRow{page.Asking, page.Failed, page.Judging, page.Waiting} {
				if len(rows) == 1 {
					group = rows[0].State
				}
			}
			if group != c.group {
				t.Fatalf("group of the page = %q, want %q", group, c.group)
			}

			if got := setUrgent(t, j, personSets(followUp("01").String(), true)); got.Refused != c.refused {
				t.Errorf("outcome = %+v, want refused %q", got, c.refused)
			}
		})
	}
}

func TestSetUrgent_RefusesAnAddressThatIsNoOpenFollowUp(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	write(t, store, "test-health", "01", "flaky", servertest.TicketOpts{})
	write(t, store, tickets.ArchivedFollowUpsEpic, "02", "stale", servertest.TicketOpts{Status: "cancelled"})
	j := judges.New(deps(t, store))

	for address, want := range map[string]judges.UrgentRefusal{
		"proj:test-health/01":                           judges.UrgentRefusedNotFollowUp,
		"proj:" + tickets.ArchivedFollowUpsEpic + "/02": judges.UrgentRefusedClosed,
		followUp("09").String():                         judges.UrgentRefusedUnknownTicket,
		"nonsense":                                      judges.UrgentRefusedInvalidAddress,
	} {
		if got := setUrgent(t, j, personSets(address, true)); got.Refused != want || got.Changed {
			t.Errorf("%s: outcome = %+v, want refused %q", address, got, want)
		}
	}
}

func TestSetUrgent_CloseAndReopenKeepTheMark(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	write(t, store, tickets.FollowUpsEpic, "01", "scan", servertest.TicketOpts{})
	want := schema.AgentUrgentMark("the build is red")
	j := judges.New(deps(t, store))
	if got := setUrgent(t, j, agentMarks(followUp("01").String(), want.Reason)); !got.Changed {
		t.Fatalf("outcome = %+v, want changed", got)
	}

	res := post(t, j, "/v1/follow-ups/close", `{"address":"proj:follow-ups/01","close_reason":"obsolete"}`)
	if res.Refused {
		t.Fatalf("close = %+v", res)
	}
	archived := ticketFile(t, store, res.Closed)
	if mark := urgentMark(t, archived); mark != want {
		t.Errorf("mark after close = %+v, want %+v", mark, want)
	}

	// Only a follow-up a Judge closed can be reopened.
	update(t, archived, func(tk *schema.Ticket) { tk.JudgeResult = schema.JudgeResultClosedObsolete })
	reopened := post(t, j, "/v1/follow-ups/reopen", `{"address":"`+res.Closed+`"}`)
	if reopened.Refused {
		t.Fatalf("reopen = %+v", reopened)
	}
	if mark := urgentMark(t, ticketFile(t, store, reopened.Reopened)); mark != want {
		t.Errorf("mark after reopen = %+v, want %+v", mark, want)
	}
}

func TestUrgentJudges_NamesTheJudgesOfUrgentFollowUps(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	for _, id := range []string{"01", "02", "03", "04"} {
		write(t, store, tickets.FollowUpsEpic, id, "f"+id, servertest.TicketOpts{})
	}
	for _, id := range []string{"01", "03", "04"} {
		update(t, followUpPath(store, id, "f"+id), func(tk *schema.Ticket) { tk.UrgentMark = schema.PersonUrgentMark() })
	}
	loads := 0
	dir, _ := storeProjects(store).Dir("proj")
	epics, err := tickets.LoadResolved("proj", dir)
	if err != nil {
		t.Fatal(err)
	}
	j := judges.New(judges.Deps{
		StateDir: t.TempDir(), Projects: storeProjects(store),
		Loaded: func() map[string][]tickets.Epic {
			loads++
			return map[string][]tickets.Epic{dir: epics}
		},
	})
	urgent, normal, gone, unreadable, unrecorded := oneOffJudge("81"), oneOffJudge("82"), oneOffJudge("83"), oneOffJudge("84"), oneOffJudge("85")
	for judge, of := range map[tickets.Address]string{urgent: "01", normal: "02", gone: "09", unreadable: "04"} {
		if err := j.Create(judge, followUp(of), ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(followUpPath(store, "04", "f04"), []byte("---\n: [\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	got := j.FollowUps.UrgentJudges([]tickets.Address{urgent, normal, gone, unreadable, unrecorded})

	if len(got) != 1 || !got[urgent] {
		t.Errorf("urgent judges = %v, want only %s", got, urgent)
	}
	if loads != 1 {
		t.Errorf("Loaded was read %d times, want once", loads)
	}
}

func TestUrgentJudges_ANewJudgeOfARetryIsInTheSet(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	write(t, store, tickets.OneOffsEpic, oldJudge.ID, "judge", servertest.TicketOpts{Type: "judge", Status: "cancelled"})
	write(t, store, tickets.FollowUpsEpic, "01", "scan", servertest.TicketOpts{})
	path := followUpPath(store, "01", "scan")
	update(t, path, func(tk *schema.Ticket) {
		tk.CurrentJudge, tk.UrgentMark = oldJudge.String(), schema.PersonUrgentMark()
	})
	j := judges.New(deps(t, store))
	if err := j.Create(oldJudge, followUp("01"), ""); err != nil {
		t.Fatal(err)
	}

	if res, err := j.FollowUps.RetryFollowUp(wire.QueueRequest{Address: followUp("01").String()}); err != nil || res.Refused {
		t.Fatalf("retry = %+v, %v", res, err)
	}
	next, err := tickets.ParseAddress(parse(t, path).CurrentJudge, tickets.AddressContext{})
	if err != nil || next == oldJudge {
		t.Fatalf("current judge = %s, %v; want a new one", next, err)
	}

	if got := j.FollowUps.UrgentJudges([]tickets.Address{next}); !got[next] {
		t.Errorf("urgent judges = %v, want %s", got, next)
	}
}

// The web route: the wanted state travels in the body, with no state token.
func TestUrgentRoute_SetsAndRefuses(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	write(t, store, tickets.FollowUpsEpic, "01", "scan", servertest.TicketOpts{})
	write(t, store, tickets.FollowUpsEpic, "02", "busy", servertest.TicketOpts{})
	write(t, store, tickets.FollowUpsEpic, "03", "taken", servertest.TicketOpts{Status: "claimed"})
	write(t, store, tickets.OneOffsEpic, oldJudge.ID, "judge", servertest.TicketOpts{Type: "judge", Status: "claimed"})
	update(t, followUpPath(store, "02", "busy"), func(tk *schema.Ticket) { tk.CurrentJudge = oldJudge.String() })
	j := judges.New(deps(t, store))
	path := followUpPath(store, "01", "scan")

	if res := post(t, j, "/v1/follow-ups/urgent", `{"address":"proj:follow-ups/01"}`); !res.Refused {
		t.Errorf("without the wanted state = %+v, want a refusal", res)
	}
	if mark := urgentMark(t, path); mark != (schema.UrgentMark{}) {
		t.Errorf("mark = %+v, want none", mark)
	}
	for body, want := range map[string]schema.UrgentMark{
		`{"address":"proj:follow-ups/01","urgent":true}`:  schema.PersonUrgentMark(),
		`{"address":"proj:follow-ups/01","urgent":false}`: schema.PersonOffMark(),
	} {
		if res := post(t, j, "/v1/follow-ups/urgent", body); res.Refused {
			t.Errorf("POST %s = %+v, want it accepted", body, res)
		}
		if mark := urgentMark(t, path); mark != want {
			t.Errorf("mark after %s = %+v, want %+v", body, mark, want)
		}
	}
	for id, want := range map[string]wire.QueueResult{
		"02": {Refused: true, Reason: "judging", Message: "This follow-up's Judge is already running. Reload the page."},
		"03": {Refused: true, Reason: "closed", Message: "This follow-up is closed. Reload the page."},
	} {
		res := post(t, j, "/v1/follow-ups/urgent", `{"address":"proj:follow-ups/`+id+`","urgent":true}`)
		if res.Refused != want.Refused || res.Reason != want.Reason || res.Message != want.Message {
			t.Errorf("follow-up %s = %+v, want %+v", id, res, want)
		}
	}
}
