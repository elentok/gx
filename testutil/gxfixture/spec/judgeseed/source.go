package judgeseed

import (
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/agentfake/judgeplay"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/oneoff"
	"github.com/elentok/gx/tickets/ticketlog"
)

// The epics of the source shape, all in Demo. Open and Cancelled are unmerged
// implementation epics that no queue runs; Merged is finished and merged.
const (
	Open      = "checkout"
	Cancelled = "legacy"
	Merged    = "shipped"
)

// The keys of the source shape's filers in Output.Filers.
const (
	FilerEpic   = "epic"
	FilerRetro  = "retro"
	FilerChat   = "chat"
	FilerMerged = "merged"
)

// sourceScenario is the source shape: one repo with the epics a follow-up can
// come from. The tickets of Open and Cancelled are done and commitless, so
// `gx server epics merge` merges Open without a branch; a flow cancels Cancelled
// by setting `status: cancelled` in its ticket.md. Nothing is queued, so no epic
// runs. The filers are sessions: the epic's ticket agent, the Retro of Open, a
// plain chat and an agent of the merged epic. The reporter hook is the
// recovery.ReporterHookFile in Output.ForkHookDir.
func sourceScenario() spec.Scenario {
	now := time.Now()
	ago := func(d time.Duration) string { return stamp(now.Add(-d)) }
	built := func(title string) []spec.Ticket {
		return []spec.Ticket{{ID: "01", Slug: "built", Opts: servertest.TicketOpts{
			Title: title, Status: "done", Commitless: true, CreatedAt: ago(5 * time.Hour), ClaimedAt: ago(5 * time.Hour), DoneAt: ago(4 * time.Hour),
		}}}
	}
	retro := servertest.TicketOpts{
		Type: "evolve", Unique: oneoff.RetroKey(Demo, Open), Title: "Retro of " + Open,
		Status: "done", Commitless: true, CreatedAt: ago(3 * time.Hour), ClaimedAt: ago(3 * time.Hour), DoneAt: ago(2 * time.Hour),
	}
	sc := spec.Scenario{
		Hold: true, ForkHooks: true,
		Projects: []string{Demo}, OwnRepos: []string{Demo},
		EpicMeta: map[string]string{
			Demo + ":" + Open:      "status: open\nkind: loop\n",
			Demo + ":" + Cancelled: "status: open\nkind: loop\n",
			Demo + ":" + Merged:    "status: open\nkind: loop\ncompleted_at: " + ago(4*time.Hour) + "\nmerged_at: " + ago(3*time.Hour) + "\n",
		},
		EpicBody: map[string]string{}, TicketLogs: map[string][]ticketlog.LogEvent{},
		Judge: &judgeplay.Config{Text: &judgeplay.TextScripts{
			RecordDir: spec.RootToken + "/" + RecordDirName, HookFile: spec.RootToken + "/" + HookFileName,
		}},
		Epics: []spec.Epic{
			{Project: Demo, Name: Open, Tickets: built("Add the checkout page")},
			{Project: Demo, Name: Cancelled, Tickets: built("Port the legacy export")},
			{Project: Demo, Name: Merged, Tickets: built("Ship the export")},
			{Project: Demo, Name: tickets.OneOffsEpic, Tickets: []spec.Ticket{{ID: "01", Slug: "evolve-" + Open, Opts: retro}}},
		},
		Sessions: []spec.SessionSpec{
			{Project: Demo, Key: FilerEpic, Ticket: Demo + ":" + Open + "/01"},
			{Project: Demo, Key: FilerRetro, Ticket: Demo + ":" + tickets.OneOffsEpic + "/01"},
			{Project: Demo, Key: FilerChat},
			{Project: Demo, Key: FilerMerged, Ticket: Demo + ":" + Merged + "/01"},
		},
	}
	return sc
}
