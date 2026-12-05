package judgeseed

import (
	"encoding/json"
	"time"

	"github.com/elentok/gx/server/servertest"
	wirejudges "github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/agentfake/judgeplay"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/tickets/ticketlog"
)

// The projects of the run shape: Demo is a repo with a Backlog epic, Side a repo
// with none, Notes a project with no git repo.
const (
	Demo  = "demo"
	Side  = "side"
	Notes = "notes"
	// Fixes is Demo's work epic.
	Fixes = "fixes"
	// limited is Demo's epic whose one worker hits the rate limit.
	limited = "limited"
)

// Judge file names under the fixture root, so a flow can read what a judge was
// given and hook one.
const (
	RecordDirName = "judge-records"
	HookFileName  = "judge-hook"
)

// runScenario is the run shape: real judges played from the text of their
// follow-up (judgeplay.TextScripts) over a store with something for each close
// reason to point at.
func runScenario() spec.Scenario {
	now := time.Now()
	ago := func(d time.Duration) string { return stamp(now.Add(-d)) }
	sc := spec.Scenario{
		Hold: true, Migrate: true,
		// The capture is how a flow reads the grouped notice of waiting questions.
		ChatCapture: true,
		Projects:    []string{Demo, Side, Notes}, OwnRepos: []string{Demo, Side}, PlainFolders: []string{Notes},
		EpicMeta: map[string]string{}, EpicBody: map[string]string{}, TicketLogs: map[string][]ticketlog.LogEvent{},
		Judge: &judgeplay.Config{Text: &judgeplay.TextScripts{
			RecordDir: spec.RootToken + "/" + RecordDirName, HookFile: spec.RootToken + "/" + HookFileName,
		}},
	}
	// The older follow-up already has its question, so the scan leaves it alone.
	raw, _ := json.Marshal(wirejudges.Result{
		Result:   wirejudges.ResultReadyQuestion,
		Question: &wirejudges.Question{Text: "Which of these should it do?", Options: []string{"Do the small fix", "Leave it"}, Recommended: "Do the small fix"},
	})
	older := Demo + ":" + followUps + "/1001"
	sc.TicketLogs[older] = []ticketlog.LogEvent{{Type: ticketlog.EventJudgeResult, By: Demo + ":" + oneOffs + "/01", TS: now.Add(-time.Hour), Result: raw}}
	sc.Epics = []spec.Epic{
		{Project: Demo, Name: followUps, Tickets: []spec.Ticket{followUp{
			"1001", "Export drops rows with a comma in the name", "The CSV export splits a name that holds a comma into two columns.",
			servertest.TicketOpts{CurrentJudge: Demo + ":" + oneOffs + "/01", JudgeState: "asking", JudgeResult: "question", CreatedAt: ago(time.Hour)},
		}.ticket()}},
		{Project: Demo, Name: Fixes, Tickets: []spec.Ticket{
			{ID: "01", Slug: "unbuilt", Opts: servertest.TicketOpts{Title: "Quote names that hold a comma", OriginalAddress: Demo + ":" + followUps + "/1002", CreatedAt: ago(time.Hour)}},
			{ID: "02", Slug: "ordinary", Opts: servertest.TicketOpts{Title: "Show the export size", CreatedAt: ago(time.Hour)}},
		}},
		{Project: Demo, Name: Backlog, Tickets: []spec.Ticket{
			{ID: "01", Slug: "group-by-area", Opts: servertest.TicketOpts{Title: "Group exports by area", CreatedAt: ago(time.Hour)}},
		}},
		// Not queued: queuing it is how a check makes a rate-limit hold.
		{Project: Demo, Name: limited, Tickets: []spec.Ticket{
			{ID: "01", Slug: "rate-limit", Opts: servertest.TicketOpts{Title: "Hit the rate limit", CreatedAt: ago(time.Hour)}},
		}},
		{Project: Demo, Name: oneOffs, Tickets: []spec.Ticket{
			// Done, as its question is saved: an open one is claimed again and
			// spends the hourly limit of Judge starts.
			{ID: "01", Slug: "judge-1001", Opts: servertest.TicketOpts{Type: "judge", Status: "done", Commitless: true, CreatedAt: ago(time.Hour), ClaimedAt: ago(time.Hour), DoneAt: ago(57 * time.Minute)}},
			{ID: "02", Slug: "check-size", Opts: servertest.TicketOpts{Type: "research", Title: "How big can an export get?", Status: "done", Commitless: true, CreatedAt: ago(3 * time.Hour), ClaimedAt: ago(3 * time.Hour), DoneAt: ago(2 * time.Hour)}},
		}},
	}
	sc.EpicMeta[Demo+":"+Backlog] = "kind: backlog\n"
	sc.Behaviour = map[string]string{Demo + ":" + limited + "/01": agentfake.BehaviourRateLimit}
	sc.Judges = []spec.JudgeSeed{{Judge: Demo + ":" + oneOffs + "/01", FollowUp: older}}
	return sc
}
