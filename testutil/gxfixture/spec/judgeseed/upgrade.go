package judgeseed

import (
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/agentfake/judgeplay"
	"github.com/elentok/gx/testutil/gxfixture/limitseed"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
	"github.com/elentok/gx/tokenledger"
)

// The names of the upgrade shape, all in Demo.
const (
	// JudgeStep is the migration step the shape leaves pending: the one that
	// registered the judge fields.
	JudgeStep = "follow-up-judge-fields"
	// SkipPaceStep is the pending step of the skip_judge_pace field.
	SkipPaceStep = "judge-skip-pace-field"
	// UrgentStep is the pending step of the urgent_mark field.
	UrgentStep = "follow-up-urgent-mark"
	// OldReadyEpic is the ready epic an old Triage made: an ordinary open epic
	// with no Ready epic mark.
	OldReadyEpic = "triage-ready"
	// ClaimedFollowUp is the follow-up a person already claimed, so it gets no judge.
	ClaimedFollowUp = "1002"
	// OldTriageRecord is the file of the old Triage record under the project's
	// ticket directory.
	OldTriageRecord = "data/gx/tickets/" + Demo + "/.triage/20260101T090000-a1b2c3.json"
	// The keys of the old Triage sessions in Output.Filers.
	OldTriageSession  = "triage-old"
	OldTriageSession2 = "triage-older"
)

// UpgradeFollowUps are the open follow-ups of the shape, oldest first. All have
// no source epic. The second is the claimed one.
var UpgradeFollowUps = []string{"1001", ClaimedFollowUp, "1003", "1004"}

// OldTriageRecordContent is a version 2 Triage record as the deleted triage
// package wrote it: done, with one written row and the ready epic it made.
const OldTriageRecordContent = `{
  "version": 2,
  "id": "20260101T090000-a1b2c3",
  "startedAt": "2026-01-01T09:00:00Z",
  "project": "demo",
  "state": "done",
  "step": "done",
  "revision": 4,
  "rows": [
    {
      "address": "demo:follow-ups/0900",
      "title": "Old row the Triage already wrote",
      "person": {"action": "ready"},
      "write": "done",
      "newAddresses": ["demo:triage-ready/01"]
    }
  ],
  "approved": true,
  "lastPassComplete": true,
  "readyEpic": "triage-ready"
}
`

// upgradeScenario is the upgrade shape: a store as the gx before the Judges left
// it, with the judge migration step still pending. The judges are text-driven
// and every unclaimed follow-up is hooked to hold, so a flow reads their start
// order, then removes Output.HoldFile (the one hold-release step) to let them end.
func upgradeScenario() spec.Scenario {
	now := time.Now()
	ago := func(d time.Duration) string { return stamp(now.Add(-d)) }
	sc := spec.Scenario{
		Hold:     true,
		Projects: []string{Demo}, OwnRepos: []string{Demo},
		EpicMeta:          map[string]string{Demo + ":" + OldReadyEpic: "status: open\nkind: loop\n"},
		EpicBody:          map[string]string{},
		TicketLogs:        map[string][]ticketlog.LogEvent{},
		PendingMigrations: []string{JudgeStep, SkipPaceStep, UrgentStep},
		Judge: &judgeplay.Config{Text: &judgeplay.TextScripts{
			RecordDir: spec.RootToken + "/" + RecordDirName, HookFile: spec.RootToken + "/" + HookFileName,
		}},
	}
	var ups []spec.Ticket
	var hook string
	for i, id := range UpgradeFollowUps {
		opts := servertest.TicketOpts{CreatedAt: ago(time.Duration(5-i) * time.Hour)}
		if id == ClaimedFollowUp {
			opts.Status, opts.ClaimedAt = "claimed", ago(time.Hour)
		} else {
			hook += Demo + ":" + followUps + "/" + id + " hold\n"
		}
		if i == 0 {
			opts.UrgentMark = storedMark(schema.AgentUrgentMark("The old gx cannot close this one, so only a Judge can."))
		}
		ups = append(ups, followUp{id, "Old follow-up " + id, "The old gx left this one open.\n\njudge: close fixed", opts}.ticket())
	}
	sc.Epics = []spec.Epic{
		{Project: Demo, Name: followUps, Tickets: ups},
		{Project: Demo, Name: OldReadyEpic, Tickets: []spec.Ticket{
			{ID: "01", Slug: "old-row", Opts: servertest.TicketOpts{Title: "Old row the Triage already wrote", CreatedAt: ago(48 * time.Hour)}},
			{ID: "02", Slug: "old-row-two", Opts: servertest.TicketOpts{Title: "Another old ready row", CreatedAt: ago(48 * time.Hour)}},
		}},
	}
	sc.Files = map[string]string{OldTriageRecord: OldTriageRecordContent, HookFileName: hook}
	// Two stopped Triage sessions and their cost, as the old Triage left them.
	sc.Sessions = []spec.SessionSpec{
		{Project: Demo, Key: OldTriageSession, Flow: "triage", Finish: true},
		{Project: Demo, Key: OldTriageSession2, Flow: "triage", Finish: true},
	}
	day := func(ago int) string {
		return limitseed.LocalMidnight(now).AddDate(0, 0, -ago).Format(tokenledger.DayLayout)
	}
	var rows []tokenledger.Row
	for ago := 3; ago >= 1; ago-- {
		rows = append(rows, tokenledger.Row{
			Key:    tokenledger.Key{Day: day(ago), Project: Demo, Group: tokenledger.GroupTriage, Harness: "claude"},
			Tokens: int64(50_000 * ago), Dollars: float64(ago),
		})
	}
	sc.Ledger = &limitseed.Ledger{Live: rows, LiveSince: limitseed.LocalMidnight(now).AddDate(0, 0, -4)}
	return sc
}
