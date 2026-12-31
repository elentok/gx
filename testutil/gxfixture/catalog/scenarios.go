// Package catalog holds the named scenarios of the gxfixture program.
package catalog

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/notifykind"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/gxfixture/limitseed"
	"github.com/elentok/gx/testutil/gxfixture/perfdata"
	"github.com/elentok/gx/testutil/gxfixture/presentationsseed"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/testutil/gxfixture/spec/costpersession"
	initiativespec "github.com/elentok/gx/testutil/gxfixture/spec/initiative"
	"github.com/elentok/gx/testutil/gxfixture/spec/spendpage"
	"github.com/elentok/gx/testutil/gxfixture/spec/standalone"
	"github.com/elentok/gx/testutil/gxfixture/spec/statspage"
	"github.com/elentok/gx/testutil/gxfixture/spec/wtd"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// slackKindsWithLongTicket is a --config entry that checks the default kinds
// plus long-ticket, which is unchecked by default, for the Slack channel.
func slackKindsWithLongTicket() string {
	ids := append(notifykind.DefaultIDs(), "long-ticket")
	raw, err := json.Marshal(ids)
	if err != nil {
		panic(err)
	}
	return "notification-channels.slack.kinds=" + string(raw)
}

// chatEpicDone is a merged ticket that took an hour and recorded its cost.
func chatEpicDone(doneAt string, tokens int64, cost float64) servertest.TicketOpts {
	opts := spec.DoneAt(doneAt)
	opts.TotalTokens, opts.ActualCost = tokens, cost
	return opts
}

const project = limitseed.Project

// oldShapeStatus is a pause status of the old shape: the strict ticket scan
// rejects it until the migration rewrites it.
const oldShapeStatus = "needs-answer"

// The scenario data model lives in the spec package; the aliases keep this
// package's code short.
type (
	ticket         = spec.Ticket
	epic           = spec.Epic
	scenario       = spec.Scenario
	recommendation = spec.Recommendation
	sessionSpec    = spec.SessionSpec
	restartSpec    = spec.RestartSpec
)

const (
	webSetupPending = spec.WebSetupPending
	webSignedOut    = spec.WebSignedOut
)

// Scenarios maps each scenario name to its data.
var Scenarios = map[string]scenario{
	// empty: a project with no epics, so the Epics page has no cards.
	"empty": {Projects: []string{project}},
	// web-setup: the web setup is pending and the page is not signed in.
	"web-setup": {Projects: []string{project}, Web: webSetupPending},
	// web-login: the setup is done and the page is not signed in.
	"web-login": {Projects: []string{project}, Web: webSignedOut},
	// web-logins: signed in, with three more web logins, one idle for 70 days.
	"web-logins": {Projects: []string{project}, ExtraLogins: []time.Duration{time.Hour, 3 * 24 * time.Hour, 70 * 24 * time.Hour}},
	// limits: a project with no epics and a seeded limits state, shaped by --shape.
	"limits": {Projects: []string{project}, Limits: true},
	// limits-timed: limits, with scripted claude and codex that the server reads. In --shape high
	// the Claude weekly reading is near the limit.
	"limits-timed": {Projects: []string{project}, LimitsTimed: true},
	// web-performance: 28 days of web performance samples in two builds, with dev
	// samples (mock states hard-loads and route-changes).
	"web-performance": {Projects: []string{project}, WebPerf: perfdata.WebPerfFull},
	// web-performance-low: one build and under 20 samples of every metric (mock state low-samples).
	"web-performance-low": {Projects: []string{project}, WebPerf: perfdata.WebPerfLow},
	// limit-burn: seeded limit history (--shape, see limitburn.go) and one Codex
	// ticket held running. It writes no usage sample of its own. The ticket's
	// rollout is under Output.CodexSessionsDir; the usage scan reads it for the
	// gate only and saves no limit sample from it.
	"limit-burn": {
		Codex:       true,
		Epics:       []epic{{Project: project, Name: "limit-burn-epic", Tickets: []ticket{{ID: "01", Slug: "running", Opts: servertest.TicketOpts{}}}}},
		Queue:       []string{project + ":limit-burn-epic"},
		QueueAgents: map[string]string{project + ":limit-burn-epic": "codex"},
		Hold:        true,
		LimitBurn:   true,
	},
	// stats-page: data on every Throughput and Cost and effort card of the Stats page.
	"stats-page": statspage.Scenario(time.Now()),
	// spend-page: Spend page readings and fill data (--shape, see spendpage.Scenario).
	"spend-page": spendpage.Scenario(),
	// spend-page-codex: the fill shape with a held Codex Queue agent and a Codex chat.
	"spend-page-codex": spendpage.CodexScenario(),
	// cost-per-session*: average cost per session (see package costpersession).
	"cost-per-session":       costpersession.Scenario(),
	"cost-per-session-calm":  costpersession.Calm(),
	"cost-per-session-empty": costpersession.Empty(),
	// presentations*: presentations on disk (presentations spec, "Mock states").
	"presentations":         presentationsseed.Five(),
	"presentations-damaged": presentationsseed.Damaged(),
	"presentations-tour":    presentationsseed.Tour(),
	"presentations-many":    presentationsseed.Many(),
	"presentations-chat":    presentationsChatScenario(),
	// ready: an epic that is not queued yet. It has no quiet work, so the empty
	// states of the Cleanup mock open on it.
	"ready": {
		MockPages: map[string]string{
			"#/cleanup?variant=A&state=empty":         "#/cleanup",
			"#/cleanup?variant=A&state=empty-project": "#/cleanup?project=demo",
		},
		Epics: []epic{{Project: project, Name: "ready-epic", Tickets: []ticket{
			{ID: "01", Slug: "first", Opts: servertest.TicketOpts{}},
			{ID: "02", Slug: "second", Opts: servertest.TicketOpts{BlockedBy: []string{"01"}}},
		}}},
	},
	// scratchpad: ready plus a saved Scratchpad text.
	"scratchpad": {
		Epics: []epic{{Project: project, Name: "ready-epic", Tickets: []ticket{
			{ID: "01", Slug: "first", Opts: servertest.TicketOpts{}},
			{ID: "02", Slug: "second", Opts: servertest.TicketOpts{BlockedBy: []string{"01"}}},
		}}},
		Scratchpad: "Release notes\n- mention the new Scratchpad\n- check the phone layout\n\nAsk about the disk warning on the laptop.",
	},
	// drafts: ready plus three New Design drafts (the several-drafts, naming and
	// switcher-open mock states): one unnamed, one named, one named with images.
	"drafts": {
		Epics: []epic{{Project: project, Name: "ready-epic", Tickets: []ticket{
			{ID: "01", Slug: "first", Opts: servertest.TicketOpts{}},
			{ID: "02", Slug: "second", Opts: servertest.TicketOpts{BlockedBy: []string{"01"}}},
		}}},
		Drafts: []spec.Draft{
			{Project: project, Idea: "A dark mode for the settings page"},
			{Project: project, Slug: "export-csv", Idea: "Export the stats table as CSV"},
			{Project: project, Slug: "onboarding", Idea: "A first-run walkthrough", Images: 2},
		},
	},
	// fork-hooks: one empty-handed epic and the draft failure hooks, for the draft-save and Start failure tests.
	"fork-hooks": {
		Epics:     []epic{{Project: project, Name: "hooks-epic", Tickets: []ticket{{ID: "01", Slug: "first", Opts: servertest.TicketOpts{}}}}},
		ForkHooks: true,
	},
	// disk-low: an unqueued epic whose project cleans through the disk control files.
	"disk-low": {
		Epics: []epic{{Project: project, Name: "disk-epic", Tickets: []ticket{
			{ID: "01", Slug: "first", Opts: servertest.TicketOpts{}},
			{ID: "02", Slug: "second", Opts: servertest.TicketOpts{BlockedBy: []string{"01"}}},
		}}},
		DiskLow: true,
	},
	// unknown-skill: a queued epic whose agent rejects every skill prompt as an
	// unknown command, refresh or not, until a flow calls learnSkill (it creates
	// the file the env names), so the ticket pauses as agent_prompt_stalled.
	"unknown-skill": {
		Epics: []epic{{Project: project, Name: "unknown-epic", Tickets: []ticket{{ID: "01", Slug: "first", Opts: servertest.TicketOpts{}}}}},
		Queue: []string{project + ":unknown-epic"},
		Env:   []string{agentfake.TUIUnknownUntilFileEnv + "=" + spec.RootToken + "/disk/skill-known", "GX_LAUNCH_UNKNOWN_GRACE=3s"},
	},
	// unknown-skill-refresh: the agent knows the skill only once gx's refresh has
	// installed it, so the launch ends with no pause.
	"unknown-skill-refresh": {
		Epics:                 []epic{{Project: project, Name: "refresh-epic", Tickets: []ticket{{ID: "01", Slug: "first", Opts: servertest.TicketOpts{}}}}},
		Queue:                 []string{project + ":refresh-epic"},
		UnknownUntilInstalled: true,
	},
	// chat-capture: a server whose Slack and Telegram posts land in the `chat_capture` file
	// (see chat.go); the base of the notification checks. CLI Telegram sends do not reach it.
	"chat-capture": {ChatCapture: true},
	// chat-tickets: chat-capture plus tickets whose events make the server send
	// ticket messages, one per mock part: answer-question (a worker asks),
	// repair-blocked (a worker blocks on a question menu), repair-fallback (a
	// manual pause with a long unmapped reason). The repair pauses and the escalation:
	//   - repair-stall: produced, by chat-tickets-stall below (a server-wide env).
	//   - repair-died: not produced. The only died pause is nativerunner.ReasonAgentDied,
	//     which reclaim writes for a holder that died while the server was down; the
	//     scenario would have to stop the server, kill the holder and restart it.
	//   - repair-herdr: not produced. The fixture runs the pty runner, not herdr.
	//   - repair-worktree: not produced. It needs a leftover worktree folder the
	//     fixture would have to forge in git.
	//   - escalated-ticket: not produced. An unmatched pause (a failing agent's
	//     iteration-error) gets no recovery at all, and the catalog rules that
	//     could escalate need a smart-zone compaction timeout, a lost merge or a
	//     zero-commit finish the fake cannot make.
	// Those are covered by the pause tickets' server-level Go tests. Not produced yet: answer-noquestion,
	// answer-zerocommit, conflict, done-result and the one-offs with an empty or an
	// over-1500-character Result. The fake worker finishes a one-off, which runs in a
	// detached or non-git folder, without a commit and with a short fixed Result; the
	// empty and over-long Results need a fake behaviour that writes them.
	"chat-tickets": {
		ChatCapture: true,
		Epics: []epic{
			{Project: project, Name: "ask-epic", Tickets: []ticket{{ID: "01", Slug: "asks", Opts: servertest.TicketOpts{}}}},
			{Project: project, Name: "menu-epic", Tickets: []ticket{{ID: "01", Slug: "menu", Opts: servertest.TicketOpts{}}}},
			{Project: project, Name: "manual-epic", Tickets: []ticket{{ID: "01", Slug: "manual", Opts: servertest.TicketOpts{}}}},
		},
		Queue: []string{project + ":ask-epic", project + ":menu-epic"},
		Behaviour: map[string]string{
			project + ":ask-epic/01":  agentfake.BehaviourAsk,
			project + ":menu-epic/01": agentfake.BehaviourQuestionMenu,
		},
		Steps: [][]string{
			{"server", "tickets", "pause", project + ":manual-epic/01", "--reason", "the operator set this ticket aside while the long unmapped reason explains why it has to wait for a person to look at it"}},
	},
	// chat-tickets-stall: chat-capture plus a ticket whose agent never takes its
	// launch prompt, so the launch proof gives up and the ticket pauses as
	// agent_prompt_stalled (repair-stall). It is its own scenario because the
	// fake's no-turn switch is an env var that every agent of a server shares.
	"chat-tickets-stall": {
		ChatCapture: true,
		Epics:       []epic{{Project: project, Name: "stall-chat-epic", Tickets: []ticket{{ID: "01", Slug: "stalls", Opts: servertest.TicketOpts{}}}}},
		Queue:       []string{project + ":stall-chat-epic"},
		Env:         []string{agentfake.TUINoTurnEnv + "=1", "GX_LAUNCH_UNKNOWN_GRACE=500ms"},
	},
	// chat-epics: chat-capture plus three queued epics, one per epic message of
	// the mock: epic merged (auto project, two done tickets with cost and time,
	// one recovery, and a last ticket that finishes and merges), epic complete
	// unmerged (demo has auto-merge off) and epic escalation (two tickets
	// are paused for repair and the third finishes, so the epic is deadlocked with
	// no agent holding it; a paused agent that waits for an answer would keep it
	// held. A seeded earlier recovery of that kind makes the guard rail escalate
	// it instead of investigating).
	"chat-epics": {
		ChatCapture: true,
		Projects:    []string{"auto"},
		ManualMerge: []string{project},
		Epics: []epic{
			{Project: "auto", Name: "merged-chat-epic", Tickets: []ticket{
				{ID: "01", Slug: "first", Opts: chatEpicDone("2026-01-01T10:00:00Z", 1_000, 0.5)},
				{ID: "02", Slug: "second", Opts: chatEpicDone("2026-01-01T12:00:00Z", 2_000, 0.75)},
				{ID: "03", Slug: "last", Opts: servertest.TicketOpts{BlockedBy: []string{"02"}}},
			}},
			{Project: project, Name: "unmerged-chat-epic", Tickets: []ticket{
				{ID: "01", Slug: "first", Opts: chatEpicDone("2026-01-01T10:00:00Z", 1_000, 0.5)},
				{ID: "02", Slug: "last", Opts: servertest.TicketOpts{BlockedBy: []string{"01"}}},
			}},
			{Project: project, Name: "stuck-chat-epic", Tickets: []ticket{
				{ID: "01", Slug: "repair", Opts: servertest.TicketOpts{PauseReason: string(schema.PauseIterationError)}},
				{ID: "02", Slug: "repair-too", Opts: servertest.TicketOpts{PauseReason: string(schema.PauseIterationError)}},
				{ID: "03", Slug: "runs", Opts: servertest.TicketOpts{}},
			}},
		},
		Recovered: map[string]string{
			"auto:merged-chat-epic":      string(schema.PauseIterationError),
			project + ":stuck-chat-epic": string(events.AllPaused),
		},
		Queue: []string{"auto:merged-chat-epic", project + ":unmerged-chat-epic", project + ":stuck-chat-epic"},
	},
	// chat-sessions: chat-capture with AFK on (set by a step before the sessions
	// exist) and four interactive sessions, one per session alert of the mock: Done
	// (an idle turn), Blocked (a permission prompt), Rate-limited (a usage-limit
	// error) and Exited (the fake crashes). None is marked read, so each state
	// change fires the session banner, which in AFK mode also goes to Chat.
	"chat-sessions": {
		ChatCapture: true,
		Chat:        true,
		Steps:       [][]string{{"afk", "on"}},
		Sessions: []sessionSpec{
			{Project: project, Prompt: "hello"},
			{Project: project, Prompt: "hello", Failure: wire.FailureKindBlocked,
				Control: &agentfake.Control{Action: agentfake.ActionBlock}},
			{Project: project, Prompt: "hello", Failure: wire.FailureKindRateLimit,
				Control: &agentfake.Control{Action: agentfake.ActionAPIError, Error: "rate_limit", Status: 429, Message: "You've hit your limit · resets at 3pm"}},
			{Project: project, Prompt: "hello", Crash: true},
		},
	},
	// next-prompt: a Working chat and a Working Design, each held until a test cues
	// it, and an idle chat with images. See nextPromptScenario.
	"next-prompt": nextPromptScenario(),
	// composer-states: the states the composer mock checks load (see composerStatesScenario).
	"composer-states": composerStatesScenario(),
	// long-chat: a chat whose message box scrolls by itself (see longChatScenario).
	"long-chat": longChatScenario(),
	// chat-server: chat-capture with the server-notice sources a fixture can reach.
	// A held fake agent on a queued demo epic gives the spend ledger (seeded, today
	// under the soft limit) a transcript to append usage to; the one-turn long-ticket
	// threshold makes that same line a long ticket. DiskLow gives the fake disk. The
	// "gone" project has its own repo for a test to delete.
	//   - produced: server started, low disk, disk clean, dispatch resumed, budget
	//     soft and hard limit, long ticket, project unavailable, trunk missing and found.
	//   - not produced: extra usage (needs a Claude account state), daily summary (it
	//     fires on the budget day rolling over, which follows the real clock). The
	//     server-level Go tests (server/server_notify_test.go) cover them.
	"chat-server": {
		ChatCapture: true,
		Epics: []epic{
			{Project: project, Name: "server-epic", Tickets: []ticket{{ID: "01", Slug: "held", Opts: servertest.TicketOpts{}}}},
			{Project: "gone", Name: "gone-epic", Tickets: []ticket{{ID: "01", Slug: "first", Opts: servertest.TicketOpts{}}}},
		},
		OwnRepos: []string{"gone"},
		Queue:    []string{project + ":server-epic"},
		Hold:     true,
		DiskLow:  true,
		Spend:    true,
		Config:   []string{"budget.soft-limit=6", "budget.hard-limit=9", "budget.long-ticket-turns=1", slackKindsWithLongTicket()},
		Env:      []string{"GX_GUARD_POLL=250ms", "GX_BUDGET_KILL_GRACE=100ms"},
	},
	// chat-batch: chat-capture with a 5s flush interval (ChatFlush), so a test can
	// queue several messages inside one tick. The startup messages are the server
	// start, the session Done (AFK on, a step) and ask-epic's worker question (the
	// answer), which comes last; a test waits for that post, then within one tick:
	//   - repair: `gx server tickets pause <project>:manual-epic/01`,
	//   - server notice: `r.setDisk(t, "free", "5G")` (DiskLow gives the fake disk).
	"chat-batch": {
		ChatCapture: true,
		ChatFlush:   "5s",
		Chat:        true,
		DiskLow:     true,
		Epics: []epic{
			{Project: project, Name: "ask-epic", Tickets: []ticket{{ID: "01", Slug: "asks", Opts: servertest.TicketOpts{}}}},
			{Project: project, Name: "manual-epic", Tickets: []ticket{{ID: "01", Slug: "manual", Opts: servertest.TicketOpts{}}}},
		},
		Queue:     []string{project + ":ask-epic"},
		Behaviour: map[string]string{project + ":ask-epic/01": agentfake.BehaviourAsk},
		Steps:     [][]string{{"afk", "on"}},
		Sessions:  []sessionSpec{{Project: project, Prompt: "hello"}},
	},
	"rejected-first-prompt":       spec.RejectedFirstPrompt,
	"stall-vim":                   spec.StallVim,
	"stall-leaves-i":              spec.StallLeavesI,
	"late-registry":               spec.LateRegistry,
	"no-user-record":              spec.NoUserRecord,
	"long-verify-note":            spec.LongVerifyNote,
	"hung-pane-twice":             spec.HungPaneTwice,
	"hung-pane-once":              spec.HungPaneOnce,
	"hung-pane-twice-codex":       spec.HungPaneTwiceCodex,
	"live-task-gate":              spec.LiveTaskGate,
	"live-task-gate-codex":        spec.LiveTaskGateCodex,
	"dead-run-empty":              spec.DeadRunEmpty,
	"dead-run-work":               spec.DeadRunWithWork,
	"herdr-config":                spec.HerdrConfig,
	"herdr-leftover-empty":        spec.HerdrLeftoverEmpty,
	"herdr-leftover-work":         spec.HerdrLeftoverWork,
	"agent-pane-busy":             spec.AgentPaneBusy,
	"old-run-log":                 spec.OldRunLog,
	"process-storm":               standalone.ProcessStorm,
	"process-burst":               standalone.ProcessBurst,
	"session-storm":               standalone.SessionStorm,
	"outside-storm":               standalone.OutsideStorm,
	"dead-many":                   standalone.DeadManyScenario(),
	"dead-question":               standalone.DeadQuestionScenario(),
	"dead-design":                 standalone.DeadDesignScenario(),
	"restart-sessions":            standalone.RestartSessionsScenario(),
	"live-task-gate-dirty":        spec.LiveTaskGateDirty,
	"slow-holder":                 spec.SlowHolder,
	"holder-unreachable":          spec.HolderUnreachable,
	"codex-drops-prompt":          spec.CodexDropsPrompt,
	"codex-unknown-skill":         spec.CodexUnknownSkill,
	"codex-unknown-skill-refresh": spec.CodexUnknownSkillRefresh,
	"verify-notes":                spec.VerifyNotes,
	"verify-unchecked":            spec.VerifyUnchecked,
	"summary-notes":               spec.SummaryNotes,
	"map-evolve":                  spec.MapEvolve,
	"classifier-outage":           spec.ClassifierOutage,
	"answer-queued":               spec.AnswerQueued,
	"pr-flow-draft-ci-running":    spec.PRFlowDraftCIRunning(),
	"pr-flow-fixing":              spec.PRFlowFixing(),
	"pr-flow-ready":               spec.PRFlowReady(),
	"pr-flow-ci-failing":          spec.PRFlowCIFailing(),
	"pr-flow-merge-blocked":       spec.PRFlowMergeBlocked(),
	"pr-flow-awaiting":            spec.PRFlowAwaiting(),
	"rebase-on-main":              rebaseOnMain(),
	"pr-flow-merge-project":       spec.PRFlowMergeProject(),
	"answer-finished":             spec.AnswerFinished,
	"keep-worktree":               spec.KeepWorktree,
	"keep-agent":                  spec.KeepAgent,
	"keep-cleanup":                spec.KeepCleanup,
	"cleanup":                     standalone.Cleanup,
	"cleanup-list":                standalone.CleanupList,
	"cache-gate":                  cacheGate,
	"launch-held":                 launchHeld,
	"launch-fail":                 launchFail,
	"epic-at-cap":                 epicAtCap,
	// restart-agents: a running agent on a queued epic, and a restart binary that passes its checks.
	"restart-agents": {
		Epics: []epic{{Project: project, Name: "restart-epic", Tickets: []ticket{
			{ID: "01", Slug: "held", Opts: servertest.TicketOpts{}},
			{ID: "02", Slug: "second", Opts: servertest.TicketOpts{BlockedBy: []string{"01"}}},
		}}},
		Queue:   []string{project + ":restart-epic"},
		Hold:    true,
		Restart: &restartSpec{StartsUp: true},
	},
	// restart-projects: two projects, "broken" failing its migration dry run and "demo" passing.
	"restart-projects": {
		Epics: []epic{
			{Project: project, Name: "demo-epic", Tickets: []ticket{{ID: "01", Slug: "first", Opts: servertest.TicketOpts{}}}},
			{Project: "broken", Name: "broken-epic", Tickets: []ticket{{ID: "01", Slug: "first", Opts: servertest.TicketOpts{}}}},
		},
		OwnRepos: []string{"broken"},
		Restart:  &restartSpec{Failing: map[string]string{"broken": "fixture migration failed"}, Pending: map[string]int{"broken": 2}},
	},
	// migrate-pending: a project with no applied list and a ticket in the old shape.
	"migrate-pending": {
		Epics: []epic{{Project: project, Name: "demo-epic", Tickets: []ticket{
			{ID: "01", Slug: "broken-shape", Opts: servertest.TicketOpts{Status: oldShapeStatus}},
		}}},
		Migrate: true,
	},
	// migrate-held: migrate-pending with the migration held open. demo also holds an
	// old-shape ticket the strict index scan rejects, and a ready queued ticket.
	// stuck-epic (every ticket paused) is deadlocked once it is claimed, so it
	// needs a recovery, and merge-epic's last ticket merges the epic when it
	// finishes. Both are queued; the workers are held so a started agent stays
	// running until a flow releases it.
	"migrate-held": {
		Epics: []epic{
			{Project: project, Name: "ready-epic", Tickets: []ticket{{ID: "01", Slug: "first", Opts: servertest.TicketOpts{}}}},
			{Project: project, Name: "old-epic", Tickets: []ticket{{ID: "01", Slug: "broken-shape", Opts: servertest.TicketOpts{Status: oldShapeStatus}}}},
			{Project: project, Name: "stuck-epic", Tickets: []ticket{{ID: "01", Slug: "paused", Opts: servertest.TicketOpts{PauseReason: "iteration-error"}}}},
			{Project: project, Name: "merge-epic", Tickets: []ticket{
				{ID: "01", Slug: "merged", Opts: servertest.TicketOpts{Status: "done"}},
				{ID: "02", Slug: "last", Opts: servertest.TicketOpts{BlockedBy: []string{"01"}}},
			}},
		},
		// A queue add of the whole stuck-epic is refused (no open ticket), so its ticket is queued.
		Queue:       []string{project + ":ready-epic", project + ":stuck-epic/01", project + ":merge-epic"},
		Hold:        true,
		Migrate:     true,
		MigrateHold: true,
	},
	// migrate-broken: project broken fails its migration (a ticket the schema rejects), demo is fine.
	"migrate-broken": {
		Epics: []epic{
			{Project: project, Name: "demo-epic", Tickets: []ticket{{ID: "01", Slug: "first", Opts: servertest.TicketOpts{}}}},
			{Project: "broken", Name: "broken-epic", Tickets: []ticket{
				{ID: "01", Slug: "first", Opts: servertest.TicketOpts{}},
				{ID: "90", Slug: "bad", Opts: servertest.TicketOpts{Status: "bogus"}},
			}},
		},
		OwnRepos: []string{"broken"},
		Queue:    []string{project + ":demo-epic", "broken:broken-epic"},
		Migrate:  true,
	},
	// restart-launchd: the restart binary sits at a launchd-style path, not the server's own.
	"restart-launchd": {
		Epics:   []epic{{Project: project, Name: "restart-epic", Tickets: []ticket{{ID: "01", Slug: "first", Opts: servertest.TicketOpts{}}}}},
		Restart: &restartSpec{Path: spec.RestartAtLaunchd},
	},
	// restart-missing: the restart binary's path has no file behind it.
	"restart-missing": {
		Epics:   []epic{{Project: project, Name: "restart-epic", Tickets: []ticket{{ID: "01", Slug: "first", Opts: servertest.TicketOpts{}}}}},
		Restart: &restartSpec{Path: spec.RestartMissing},
	},
	// health: disk-low plus one fake agent held running on a queued epic, so the
	// busy state can pause the queue and a process table has an agent to tie to.
	"health": {
		Epics: []epic{{Project: project, Name: "health-epic", Tickets: []ticket{
			{ID: "01", Slug: "held", Opts: servertest.TicketOpts{}},
			{ID: "02", Slug: "second", Opts: servertest.TicketOpts{BlockedBy: []string{"01"}}},
		}}},
		Queue:      []string{project + ":health-epic"},
		Hold:       true,
		DiskLow:    true,
		AgentProcs: true,
	},
	// spend: a seeded budget ledger (--shape) and one fake agent held running, so a
	// flow can add spend by appending a usage line to the agent's transcript.
	"spend": {
		Epics: []epic{{Project: project, Name: "spend-epic", Tickets: []ticket{
			{ID: "01", Slug: "held", Opts: servertest.TicketOpts{}},
		}}},
		Queue: []string{project + ":spend-epic"},
		Hold:  true,
		Spend: true,
	},
	// check-lock: one fake agent held running, with a live waiting state for the
	// check lock that a flow removes to end the wait.
	"check-lock": {
		Epics: []epic{{Project: project, Name: "lock-epic", Tickets: []ticket{
			{ID: "01", Slug: "held", Opts: servertest.TicketOpts{}},
		}}},
		Queue:        []string{project + ":lock-epic"},
		Hold:         true,
		CheckWaiting: true,
	},
	// mixed: tickets in several states, and a worker that asks and fails.
	"mixed": {
		PushService: true,
		Epics: []epic{{Project: project, Name: "mixed-epic", Tickets: []ticket{
			{ID: "01", Slug: "merged", Opts: servertest.TicketOpts{Status: "done"}},
			{ID: "02", Slug: "open", Opts: servertest.TicketOpts{}},
			{ID: "03", Slug: "blocked", Opts: servertest.TicketOpts{BlockedBy: []string{"02"}}},
			{ID: "04", Slug: "drafted", Opts: servertest.TicketOpts{Status: "draft"}},
			{ID: "05", Slug: "dropped", Opts: servertest.TicketOpts{Status: "cancelled"}},
			{ID: "06", Slug: "asks", Opts: servertest.TicketOpts{}},
			{ID: "07", Slug: "fails", Opts: servertest.TicketOpts{}},
		}}},
		Behaviour: map[string]string{
			project + ":mixed-epic/06": agentfake.BehaviourAskOptions,
			project + ":mixed-epic/07": agentfake.BehaviourFail,
		},
	},
	// long-running: one ticket carries the long-ticket mark, one does not.
	"long-running": {
		Epics: []epic{{Project: project, Name: "long-epic", Tickets: []ticket{
			{ID: "01", Slug: "marked", Opts: servertest.TicketOpts{LongTicketTurns: 120}},
			{ID: "02", Slug: "plain", Opts: servertest.TicketOpts{}},
		}}},
	},
	// finishing: queued, and its last ticket can finish and merge.
	"finishing": {
		Epics: []epic{{Project: project, Name: "finishing-epic", Tickets: []ticket{
			{ID: "01", Slug: "merged", Opts: servertest.TicketOpts{Status: "done"}},
			{ID: "02", Slug: "last", Opts: servertest.TicketOpts{BlockedBy: []string{"01"}}},
		}}},
		Queue: []string{project + ":finishing-epic"},
	},
	// refused-ask: queued, and its only ticket commits, is refused by the finish
	// guard (no `gx check` run) and then asks.
	"refused-ask": {
		Epics: []epic{{Project: project, Name: "refused-epic", Tickets: []ticket{
			{ID: "01", Slug: "refused", Opts: servertest.TicketOpts{}},
		}}},
		Queue:     []string{project + ":refused-epic"},
		Behaviour: map[string]string{project + ":refused-epic/01": agentfake.BehaviourRefuseAsk},
	},
	// blocked-menu: queued, and its only ticket's worker blocks on a question
	// menu, which Approve cannot answer, so only Retry lifts the pause.
	"blocked-menu": {
		Epics: []epic{{Project: project, Name: "menu-epic", Tickets: []ticket{
			{ID: "01", Slug: "menu", Opts: servertest.TicketOpts{}},
		}}},
		Queue:     []string{project + ":menu-epic"},
		Behaviour: map[string]string{project + ":menu-epic/01": agentfake.BehaviourQuestionMenu},
	},
	// rate-limited: both epics are queued. The first epic's worker hits a Claude
	// rate limit, so the hold keeps the second epic's ticket from claiming.
	"rate-limited": {
		Epics: []epic{
			{Project: project, Name: "limited-epic", Tickets: []ticket{{ID: "01", Slug: "limited", Opts: servertest.TicketOpts{}}}},
			{Project: project, Name: "waiting-epic", Tickets: []ticket{{ID: "01", Slug: "waiting", Opts: servertest.TicketOpts{}}}},
		},
		// Keep the waiting ticket queued until the first worker reports its hold.
		ProjectExtra: map[string]string{project: `,"max-agents":1`},
		Queue:        []string{project + ":limited-epic", project + ":waiting-epic"},
		Behaviour:    map[string]string{project + ":limited-epic/01": agentfake.BehaviourRateLimit},

		RateLimitFromUsage: true,
	},
	// usage-gated: the first epic's worker reports the weekly window at 99% and
	// holds, so the usage gate keeps the second epic's ticket from claiming.
	"usage-gated": {
		Epics: []epic{
			{Project: project, Name: "busy-epic", Tickets: []ticket{{ID: "01", Slug: "busy", Opts: servertest.TicketOpts{}}}},
			{Project: project, Name: "gated-epic", Tickets: []ticket{{ID: "01", Slug: "gated", Opts: servertest.TicketOpts{}}}},
		},
		Queue:           []string{project + ":busy-epic"},
		QueueAfterUsage: []string{project + ":gated-epic"},
		Hold:            true,
		Usage:           true,
	},
	// paused: one ticket per recovery path. Every paused ticket opens a pause
	// round. The approve epic is queued, so its worker really blocks on a
	// permission prompt in the pty runner; the other epic is not, so nothing
	// launches under the paused tickets.
	"paused": {
		Epics: []epic{
			{Project: project, Name: "paused-epic", Tickets: []ticket{
				{ID: "01", Slug: "blocker-a", Opts: servertest.TicketOpts{}},
				{ID: "02", Slug: "blocker-b", Opts: servertest.TicketOpts{}},
				{ID: "03", Slug: "answer", Opts: servertest.TicketOpts{PauseReason: "self-reported"}},
				{ID: "04", Slug: "choose-base", Opts: servertest.TicketOpts{PauseReason: "ambiguous-base", BlockedBy: []string{"01", "02"}}},
				{ID: "05", Slug: "resolve-conflict", Opts: servertest.TicketOpts{PauseReason: "merge-conflict"}},
				{ID: "06", Slug: "retry", Opts: servertest.TicketOpts{PauseReason: "zero-commit"}},
				{ID: "07", Slug: "repair", Opts: servertest.TicketOpts{PauseReason: "iteration-error"}},
				{ID: "08", Slug: "manual", Opts: servertest.TicketOpts{PauseReason: "manual"}},
				{ID: "09", Slug: "recommended", Opts: servertest.TicketOpts{PauseReason: "iteration-error"}},
			}},
			{Project: project, Name: "approve-epic", Tickets: []ticket{
				{ID: "01", Slug: "approve", Opts: servertest.TicketOpts{}},
			}},
		},
		Behaviour: map[string]string{project + ":approve-epic/01": agentfake.BehaviourPermission},
		Queue:     []string{project + ":approve-epic"},
		Recommend: map[string]recommendation{
			project + ":paused-epic/09": {Verb: "retry", Diagnosis: "The run hit a transient error; retrying should work."},
		},
		// A merge-conflict pause keeps its iteration branch and the epic's feature
		// worktree, so Merge again has something to merge into.
		GitSetup: func(git spec.Git, repo string) error {
			if err := git(repo, "worktree", "add", "-b", "paused-epic", filepath.Join(repo, ".worktrees", "paused-epic")); err != nil {
				return err
			}
			return spec.CommitOnBranch(git, repo, "ralph-loop/paused-epic-item-05", "conflict.txt", "branch")
		},
	},
	// model-mismatch: one ticket paused because its session ran on a model other
	// than its tier's. The epic is not queued, so nothing launches under it.
	"model-mismatch": {
		Epics: []epic{
			{Project: project, Name: "mismatch-epic", Tickets: []ticket{
				{ID: "01", Slug: "mismatch", Opts: servertest.TicketOpts{PauseReason: "model-mismatch", ModelRan: "claude-opus-4", ModelExpected: "claude-sonnet-4"}},
			}},
		},
	},
	// design: a map epic at the Resolve tickets step, with open tickets. Its
	// design session replays fakeclaude's scripted chat. Its implementation
	// epic exists, so Progress links to it at Branch and Done.
	"design": spec.DesignBase,
	// design-joined: design with its session open and idle, so the joined card
	// shows Creating tickets at that step. See spec.DesignJoined.
	"design-joined": spec.DesignJoined(),
	// design-hold: design with the first design turn held busy, so the session
	// stays running. See spec.DesignHold.
	"design-hold": spec.DesignHold(),
	// design-two-live: design plus two live design sessions on design-epic, for
	// the ⋯ menu's "Live sessions" list. The older one is a plain session made by
	// `gx agents create` and marked a design session by `gx agent link` (with
	// GX_AGENT_SESSION set); it stays idle because its prompt has no /gx-design
	// prefix. The newer one is the scripted design session `gx designs open`
	// starts afterwards, so the page shows it with round one (Q8, Q8b) up. The
	// link comes last: a live design session makes `designs open` return it.
	"design-two-live": spec.DesignTwoLive(),
	// grilling-stats: design plus seeded Grilling counts. The totals below are
	// per `gx server stats` range, days counted back from today; "all" is both
	// projects:
	//
	//	         30 days          14 days
	//	         words questions  words questions
	//	demo       310     7        60     2
	//	other      240     5       200     4
	//	all        550    12       260     6
	//
	// Counted days are 25, 17 and 3 days ago. The 4 days before the 25th have
	// no_data (hatched); day 24 has no rounds, so it is a zero bar. The "started"
	// marker is 12 days ago, so a transcript older than that sits before it.
	// One Design record has no counts, so it is not counted.
	"grilling-stats": spec.GrillingStats(),
	// design-images: a live design session with its first round open and
	// spec.DesignImagesCount images attached to the map.
	"design-images": spec.DesignImages(),
	// design-plain (V3): a round, then a plain-text turn after the answer.
	"design-plain": spec.DesignScript(tickets.StepResolveTickets,
		agentfake.DesignTurnRound, agentfake.DesignTurnPlain),
	// design-question-wait: chat-capture plus a design session whose first round is
	// held until the hold file is removed. See spec.DesignQuestionWait.
	"design-question-wait": spec.DesignQuestionWait(),
	// design-branch (V4): the map is at Branch and the agent ends the run.
	"design-branch": spec.DesignScript(tickets.StepBranch, agentfake.DesignTurnRunEnd),
	// design-branch-ready: chat-capture, the map at create-tickets and an impl epic
	// of three tickets; a test sets the design step to branch while the server runs.
	"design-branch-ready": spec.DesignBranchReady(),
	// running-ticket-tick: chat-capture, one epic with a Claude and a Codex ticket
	// held running and a third that finishes after the release; Progress every 3s.
	"running-ticket-tick": spec.RunningTicketTick(),
	// design-error (V13): a round, then an error turn before the run-end line.
	"design-error": spec.DesignScript(tickets.StepResolveTickets,
		agentfake.DesignTurnRound, agentfake.DesignTurnError),
	// design-guard (V14): six run-end turns in a row.
	"design-guard": spec.DesignScript(tickets.StepResolveTickets,
		slices.Repeat([]string{agentfake.DesignTurnRunEnd}, 6)...),
	// design-mixed: one asked question and two defaulted ones.
	"design-mixed": spec.DesignScript(tickets.StepResolveTickets, agentfake.DesignTurnMixed),
	// design-defaulted: every question of the round is defaulted.
	"design-defaulted": spec.DesignScript(tickets.StepResolveTickets, agentfake.DesignTurnDefaulted),
	// design-text: one free-text question, so the sheet shows an answer textarea.
	"design-text": spec.DesignScript(tickets.StepResolveTickets, agentfake.DesignTurnText),
	// design-working: a long busy turn, for the Working row.
	"design-working": spec.DesignScript(tickets.StepResolveTickets, agentfake.DesignTurnSlow),
	// design-model-tiers: four design sessions, one per launch tier rule. See
	// spec.DesignModelTiers.
	"design-model-tiers": spec.DesignModelTiers(),
	// charting-handoff: three design sessions launched at the chart step whose
	// map has since moved on. See spec.ChartingHandoff.
	"charting-handoff": spec.ChartingHandoff(),
	// united: one card per Epics page section and per Needs-you reason, across
	// two projects. demo has auto-merge off and a two-agent cap, so with the
	// workers held the permission and running epics fill it and the queued
	// epic and one-off wait. auto has auto-merge on.
	"united": {
		Projects:         []string{"auto"},
		Epics:            spec.UnitedEpics(),
		EpicMeta:         spec.UnitedMeta(),
		ManualMerge:      []string{project},
		ProjectExtra:     map[string]string{project: `,"max-agents":2`},
		Hold:             true,
		RecentlyFinished: 2,
		Behaviour:        map[string]string{project + ":perm-epic/01": agentfake.BehaviourPermission},
		DesignSteps: map[string]string{
			project + ":design-question": string(tickets.StepResolveTickets),
			project + ":design-live":     string(tickets.StepResolveTickets),
			project + ":design-stopped":  string(tickets.StepSpec),
			project + ":design-new":      string(tickets.StepChart),
		},
		// design-question's session ends on a question; design-live's does not.
		DesignByMap: map[string][]string{
			project + ":design-question": {agentfake.DesignTurnRound},
			project + ":design-live":     {agentfake.DesignTurnPlain},
		},
		Queue: []string{
			project + ":perm-epic", project + ":running-epic", project + ":queued-epic",
			project + ":one-offs/02",
		},
		OpenDesigns: []string{project + ":design-question", project + ":design-live"},
	},
	// workspaces: three workspaces with members, held items, agents and one card
	// per section. See spec.WorkspacesScenario.
	"workspaces": spec.WorkspacesScenario(),
	// fork-source and chat-draft: fork-ws with the Fork sources, or with chat drafts. See spec/fork.go.
	"fork-source": spec.ForkSourceScenario(),
	"chat-draft":  spec.ChatDraftScenario(),
	// draft-history: Draft history lists plus the pages and sessions its flow opens. See spec/drafthistory.go.
	"draft-history": spec.DraftHistoryScenario(),
	// bulk-actions: finished, queued, held and Design epics, live agents and
	// archived epics for the bulk actions. See spec.BulkActionsScenario.
	"bulk-actions": spec.BulkActionsScenario(),

	// The Initiative scenarios. See spec/initiative/initiative.go.
	"initiative-fresh":           initiativespec.InitiativeFreshScenario(),
	"initiative-m1-implementing": initiativespec.InitiativeM1ImplementingScenario(),
	"initiative-m1-gated":        initiativespec.InitiativeM1GatedScenario(),
	"initiative-broken-links":    initiativespec.InitiativeBrokenLinksScenario(),
	"initiative-stopped":         initiativespec.InitiativeStoppedScenario(),
	"initiative-finished":        initiativespec.InitiativeFinishedScenario(),
	"initiative-list":            initiativespec.InitiativeListScenario(),
	"initiative-epics-cards":     initiativespec.InitiativeEpicsCardsScenario(),
	"initiative-gate-ready":      initiativespec.InitiativeGateReadyScenario(),
	"initiative-resume":          initiativespec.InitiativeResumeScenario(),
	"initiative-two-slice":       initiativespec.InitiativeTwoSliceScenario(),
	// worktree-diff: one target for each way a Worktree diff opens. See wtd.Scenario.
	"worktree-diff": wtd.Scenario(),
	// backlog: three Backlogs and a half-filled map, with the fake Start Design chat. See spec/backlog.go.
	"backlog": spec.BacklogScenario(),
	// schedules: Schedules and their Last runs in the shape --shape names (default list).
	// run swaps in spec.SchedulesScenario(shape).
	"schedules": {SchedulesShaped: true},
	"rest":      {RestShaped: true},
	// --shape picks the login's state; see spec.ClaudeLoginScenario.
	"claude-login": {ClaudeLoginShaped: true},
	// epic-diff: real git history and stored epics for the Diff page, in the shape --shape
	// names (default merged). run swaps in epicdiff.EpicDiffScenario(shape).
	"epic-diff": {EpicDiffShaped: true},
	// epic-waiting: Waiting epics and their blockers, in the shape --shape names (default
	// two-blockers). run swaps in epicwaiting.Scenario(shape).
	"epic-waiting": {EpicWaitingShaped: true},
	// bg-progress: a Working Claude Design session whose transcript and task files hold
	// background tasks, in the shape --shape names (default claude). run swaps in
	// spec.BgProgressScenario(shape).
	"bg-progress": {BgProgressShaped: true},
	// subagents: a Working Claude Design session whose transcript and subagent files hold
	// subagents, in the shape --shape names (default claude). run swaps in
	// spec.SubagentsScenario(shape).
	"subagents": {SubagentsShaped: true},
	// card-pages: Working sessions with subagents on the Design and chat
	// pages. See spec.CardPagesScenario.
	"card-pages": spec.CardPagesScenario(),
	// dev-mode: a Dev checkout and a fake pnpm in the state --shape names (default running).
	"dev-mode": {DevMode: true},
	// dev-build: Dev checkouts, a fake make, go and pnpm and the restart control
	// files, in the --shape state (default ready). See package devbuildseed.
	"dev-build": {
		Epics:    []epic{{Project: project, Name: "build-epic", Tickets: []ticket{{ID: "01", Slug: "first", Opts: servertest.TicketOpts{}}}}},
		Restart:  &restartSpec{StartsUp: true},
		DevBuild: true,
	},
	// dirty-trunk: a complete epic whose merge is paused because trunk's checkout
	// holds an uncommitted same.txt that the epic's branch also adds, so
	// restoring the stash after the merge conflicts.
	"squash-merge": squashMergeScenario(),
	"dirty-trunk": {
		Epics: []epic{{Project: project, Name: "dirty-epic", Tickets: []ticket{
			{ID: "01", Slug: "built", Opts: servertest.TicketOpts{Status: "done"}},
		}}},
		EpicMeta: map[string]string{project + ":dirty-epic": spec.DirtyTrunkMeta("same.txt")},
		GitSetup: func(git spec.Git, repo string) error {
			if err := spec.CommitOnBranch(git, repo, "dirty-epic", "same.txt", "branch"); err != nil {
				return err
			}
			return os.WriteFile(filepath.Join(repo, "same.txt"), []byte("local"), 0o644)
		},
	},
	// checks-missing: two projects with a repo and an epic each, neither with check
	// config. demo's repo has a Makefile test target and a package.json with only
	// a build script; auto has its own repo, so a save on demo leaves auto missing.
	"checks-missing": {
		Epics: []epic{
			{Project: project, Name: "demo-epic", Tickets: []ticket{{ID: "01", Slug: "first", Opts: servertest.TicketOpts{}}}},
			{Project: "auto", Name: "auto-epic", Tickets: []ticket{{ID: "01", Slug: "first", Opts: servertest.TicketOpts{}}}},
		},
		NoCheckConfig: true,
		OwnRepos:      []string{"auto"},
		Chat:          true,
		GitSetup: func(git spec.Git, repo string) error {
			files := map[string]string{
				"Makefile":     "test:\n\tgo test ./...\n",
				"package.json": `{"name":"demo","scripts":{"build":"tsc"}}` + "\n",
			}
			for name, body := range files {
				if err := os.WriteFile(filepath.Join(repo, name), []byte(body), 0o644); err != nil {
					return err
				}
			}
			for _, args := range [][]string{{"add", "."}, {"commit", "-m", "build files"}} {
				if err := git(repo, args...); err != nil {
					return err
				}
			}
			return nil
		},
	},
	// many-done: an epic with five merged tickets closed at different times, and
	// one open ticket.
	"many-done": {
		Epics: []epic{{Project: project, Name: "many-done-epic", Tickets: []ticket{
			{ID: "01", Slug: "merged-a", Opts: spec.DoneAt("2026-01-01T10:00:00Z")},
			{ID: "02", Slug: "merged-b", Opts: spec.DoneAt("2026-01-02T10:00:00Z")},
			{ID: "03", Slug: "merged-c", Opts: spec.DoneAt("2026-01-03T10:00:00Z")},
			{ID: "04", Slug: "merged-d", Opts: spec.DoneAt("2026-01-04T10:00:00Z")},
			{ID: "05", Slug: "merged-e", Opts: spec.DoneAt("2026-01-05T10:00:00Z")},
			{ID: "06", Slug: "open", Opts: servertest.TicketOpts{}},
		}}},
	},
	// agents: eight sessions in demo (4), other (2) and site (2), one per row of
	// the Agents mock, and a worktree in demo. See spec.AgentsScenario.
	"agents": spec.AgentsScenario(),
	// chat-progress: a step list and links on a demo chat. See chatprogress.Scenario.
	"chat-progress": {ChatProgressShaped: true},
	// context-window: Claude sessions at each context level, a fresh, a finished, a
	// no-chat, a /compact and a no-transcript session, Codex, Queue and Design
	// agents. See spec.ContextWindowScenario.
	"context-window": spec.ContextWindowScenario(),
	// cost-popover: Claude with one model (key claude-one-model), Claude with three
	// models and subagents, Codex with reasoning, a nochat session, an unpriced Codex.
	"cost-popover": spec.CostPopoverScenario(),
	// agents-tools: four Working Claude sessions with tool calls in flight. See spec.ToolsScenario.
	"agents-tools": spec.ToolsScenario(),
	// agents-promote: agents plus a Codex session with one message, a held Queue
	// agent and two design sessions, for the Promote to Design flows. See spec.PromoteScenario.
	"agents-promote": spec.PromoteScenario(),
	// agents-images: agents plus saved images in the chat of one Claude and one Codex session.
	"agents-images": agentsImagesScenario(),
	// deliver-cards: three idle Claude chats for the three delivery-failure cards. See deliverCardsScenario.
	"deliver-cards": deliverCardsScenario(),
	// deliver-launch-*: a project with no session and one fake knob each. See deliverLaunchScenario.
	"launch-rejected":              launchRejected,
	"launch-undecided":             launchUndecided,
	"deliver-launch-undecided":     deliverLaunchScenario(agentfake.TUIUndecidedEnv + "=1"),
	"deliver-launch-rejected":      deliverLaunchScenario(agentfake.TUIUnknownSkillEnv+"=1", "GX_LAUNCH_TIMINGS=3s"),
	"deliver-launch-never-started": deliverLaunchScenario(agentfake.TUINoPidFileEnv + "=1"),
	"deliver-launch-pasted":        deliverLaunchScenario(agentfake.TUIPasteOverEnv+"=10", "GX_LAUNCH_TIMINGS=3s"),
	"deliver-launch-dropped":       deliverLaunchScenario(agentfake.TUIDropTypedEnv+"=1", "GX_LAUNCH_TIMINGS=3s"),
	// host-files: demo's repo files, a second worktree, a mock page with a second origin and a
	// chat that links them. -shape no-main-worktree checks out demo's trunk nowhere.
	"host-files": hostFilesScenario(),
	// agents-interrupted: Claude and Codex, Chat and Design sessions whose chat holds one interrupted turn.
	"agents-interrupted": standalone.InterruptedScenario(),
	// agents-chat-times: a Chat and a Design session whose transcripts span several days, for the chat times.
	"agents-chat-times": spec.ChatTimesScenario(),
	// agents-notices: one Chat session per non-blocking notice kind (untrusted read, no composer marker).
	"agents-notices": spec.NoticesScenario(),
	// agents-commands: six lean sessions and two design sessions with fixed
	// command lists from both fakes and an extra skill in the feature worktree.
	// -slow delays the list probes past what a flow waits; -failed fails them.
	"agents-commands":        spec.CommandsScenario("", false),
	"agents-commands-slow":   spec.CommandsScenario(spec.SlowProbeDelay, false),
	"agents-commands-failed": spec.CommandsScenario("", true),
	// agents-blocked: agents plus the command fakes, sessions with command
	// entries, every Blocked state, a Rate limited one, a held Queue agent and
	// two design sessions, for the key and permission flows.
	"agents-blocked": spec.BlockedScenario(),
	// default-harness: the global Default harness is claude; gx overrides to codex,
	// demo and dotfiles inherit. One ticket waits behind a held Claude worker, and
	// the Agents tab holds a Claude, a Codex and a model-switched Claude session.
	// Start it with --fakecodex for codex on PATH. See spec.DefaultHarnessScenario.
	"default-harness": spec.DefaultHarnessScenario(),
	// model-switch: in demo, an idle Codex chat on an outdated model, an idle Claude chat on a
	// lagging alias, a chat with no turns and a design session, over fake model lists.
	// Start it with --fakecodex. See spec.ModelSwitchScenario.
	"model-switch": spec.ModelSwitchScenario(),
	// model-picker: one idle Claude chat on Opus 4.8 with High effort and the session picker mock's
	// model list (Haiku 5.5, Opus 5.5, Sonnet 5.5, Fable 5.2 and seven older models). See spec.ModelPickerScenario.
	"model-picker": spec.ModelPickerScenario(),

	// settings: a config with non-default values, three projects and a pending
	// restart. See standalone.SettingsScenario.
	"settings": standalone.SettingsScenario(),
	// codex-queue: Default harness claude; two running tickets (Codex, Claude) and
	// three waiting (follows default, pinned to Codex, ran on Claude). See spec.CodexQueueScenario.
	"codex-queue": spec.CodexQueueScenario(),
	// codex-design: Default harness codex; one map whose design session starts on
	// Codex. See spec.CodexDesignScenario.
	"codex-design": spec.CodexDesignScenario(),
	// codex-blocked: two Codex tickets (one per epic) whose workers raise a
	// approval dialog and stay blocked, so each pauses on the approval card
	// after the dwell. One server serves both decisions: Allow once and Deny. A
	// plain Codex chat also waits on a request_user_input call with one question.
	"codex-blocked": {
		Codex: true,
		Sessions: []sessionSpec{{Project: project, Harness: "codex", Failure: wire.FailureKindBlocked,
			Control: &agentfake.Control{Action: agentfake.ActionQuestion, Question: &agentfake.QuestionCall{
				CallID: "call_fixture_one",
				Questions: []agentfake.QuestionSpec{{ID: "store", Header: "Store", Question: "Which store?",
					Options: []agentfake.QuestionOption{{Label: "SQLite", Description: "One file"}, {Label: "Files", Description: "Plain files"}}}},
			}}}},
		Epics: []epic{
			{Project: project, Name: "codex-blocked-epic", Tickets: []ticket{{ID: "01", Slug: "approve", Opts: servertest.TicketOpts{}}}},
			{Project: project, Name: "codex-denied-epic", Tickets: []ticket{{ID: "01", Slug: "deny", Opts: servertest.TicketOpts{}}}},
			{Project: project, Name: "codex-error-epic", Tickets: []ticket{{ID: "01", Slug: "fail", Opts: servertest.TicketOpts{}}}},
			{Project: project, Name: "design-epic"},
		},
		Behaviour: map[string]string{
			project + ":codex-blocked-epic/01": agentfake.BehaviourPermission,
			project + ":codex-denied-epic/01":  agentfake.BehaviourPermission,
			project + ":codex-error-epic/01":   agentfake.BehaviourError,
		},
		Queue: []string{project + ":codex-blocked-epic", project + ":codex-denied-epic", project + ":codex-error-epic"},
		QueueAgents: map[string]string{
			project + ":codex-blocked-epic": "codex",
			project + ":codex-denied-epic":  "codex",
			project + ":codex-error-epic":   "codex",
		},
		// The codex-design seed: a Codex design session with a scripted round, for flow 119's last steps.
		DesignSteps:  map[string]string{project + ":design-epic": string(tickets.StepResolveTickets)},
		ProjectExtra: map[string]string{project: `,"agents":{"default-harness":"codex"}`},
		Design:       []string{agentfake.DesignTurnRound, agentfake.DesignTurnRunEnd},
		OpenDesigns:  []string{project + ":design-epic"},
	},
	// codex-error: one Codex ticket whose first turn ends in a model error with no
	// usage-limit signal, so the ticket pauses after the dwell. The Retry prompt
	// finishes it.
	"codex-error": {
		Codex: true,
		Epics: []epic{
			{Project: project, Name: "codex-error-epic", Tickets: []ticket{{ID: "01", Slug: "fail", Opts: servertest.TicketOpts{}}}},
		},
		Behaviour:   map[string]string{project + ":codex-error-epic/01": agentfake.BehaviourError},
		Queue:       []string{project + ":codex-error-epic"},
		QueueAgents: map[string]string{project + ":codex-error-epic": "codex"},
	},
	// codex-rate-limited: a held Codex ticket whose rollout shows the weekly window at
	// 99%, a Codex ticket queued after the sample is stored (so it waits on the Codex
	// gate), and a held Claude ticket the gate leaves running.
	"codex-rate-limited": {
		Codex: true,
		Epics: []epic{
			{Project: project, Name: "codex-running-epic", Tickets: []ticket{{ID: "01", Slug: "running", Opts: servertest.TicketOpts{}}}},
			{Project: project, Name: "codex-waiting-epic", Tickets: []ticket{{ID: "01", Slug: "waiting", Opts: servertest.TicketOpts{}}}},
			{Project: project, Name: "claude-running-epic", Tickets: []ticket{{ID: "01", Slug: "running", Opts: servertest.TicketOpts{}}}},
		},
		Queue:           []string{project + ":codex-running-epic", project + ":claude-running-epic"},
		QueueAfterUsage: []string{project + ":codex-waiting-epic"},
		QueueAgents: map[string]string{
			project + ":codex-running-epic": "codex", project + ":codex-waiting-epic": "codex",
			project + ":claude-running-epic": "claude",
		},
		// Room for all three, so only the Codex gate keeps the waiting ticket queued.
		ProjectExtra: map[string]string{project: `,"max-agents":3`},
		Hold:         true,
		CodexUsage:   true,
	},
	// queue-agents: one PTY Queue agent and one Design agent. See spec.QueueAgentsScenario.
	"queue-agents": spec.QueueAgentsScenario(),
	// agents-failures: four Claude sessions in demo, one per failure (stalled,
	// auth, rate-limit, blocked). See spec.AgentsFailuresScenario.
	"agents-failures": spec.AgentsFailuresScenario(),
	// long-question: a long and a short open agent question. See longQuestion.
	"long-question": longQuestion(),
	// one-off-question: a One-off with an open question. See oneOffQuestion.
	"one-off-question": oneOffQuestion(),
	// map-page: live and archived maps for the Map page. See spec.MapPageScenario.
	"map-page": spec.MapPageScenario(time.Now()),
	// permission: an open question whose live agent is blocked at a permission
	// prompt. See permissionQuestion.
	"permission": permissionQuestion(),
	// option-preview: a chat holding a question with Option previews (--shape).
	"option-preview": {OptionPreviewShaped: true},
	// chat-questions: a plain chat with an open question round (--shape).
	"chat-questions": {ChatQuestionsShaped: true},
	// edge: a project with no epics, an epic with no tickets, and a ticket
	// blocked by a dependency that is not merged.
	"edge": {
		Projects: []string{"bare"},
		Epics: []epic{
			{Project: project, Name: "empty-epic", Tickets: nil},
			{Project: project, Name: "blocked-epic", Tickets: []ticket{
				{ID: "01", Slug: "unmerged", Opts: servertest.TicketOpts{}},
				{ID: "02", Slug: "waiting", Opts: servertest.TicketOpts{BlockedBy: []string{"01"}}},
			}},
		},
	},
}

// Names lists the scenario names in order.
func Names() []string {
	return slices.Sorted(maps.Keys(Scenarios))
}
