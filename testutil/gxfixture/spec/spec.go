// Package spec holds the data model of the gxfixture scenarios and the scenario
// definitions that need nothing from the fixture program itself.
package spec

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/agentfake/judgeplay"
	"github.com/elentok/gx/testutil/gxfixture/bgtx"
	"github.com/elentok/gx/testutil/gxfixture/closedchatsseed"
	"github.com/elentok/gx/testutil/gxfixture/limitseed"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/gxfixture/perfdata"
	"github.com/elentok/gx/testutil/gxfixture/questionseed"
	"github.com/elentok/gx/testutil/gxfixture/spendlimitseed"
	"github.com/elentok/gx/tickets/ticketlog"
)

const project = limitseed.Project

// Short names for the definition files in this package.
type (
	ticket         = Ticket
	epic           = Epic
	scenario       = Scenario
	recommendation = Recommendation
	sessionSpec    = SessionSpec
	commandStep    = CommandStep
)

// Ticket is one seeded ticket of an epic.
type Ticket struct {
	ID, Slug string
	Opts     servertest.TicketOpts
}

// Epic is one seeded epic.
type Epic struct {
	Project, Name string
	Tickets       []Ticket
}

// ArchivedEpic is one epic seeded under <store>/<project>/.archive/<name>. Meta
// is its ticket.md frontmatter (the lines between the "---" fences), so it can
// carry archived_at and archived_workspace or leave them out.
type ArchivedEpic struct {
	Project, Name, Meta string
	Tickets             []Ticket
	// Body is what follows the frontmatter; RootToken in it is the fixture's root.
	Body string
	// Images is how many saved images the epic holds in its images/ folder.
	Images int
	// Full writes each ticket with all its Opts front matter. Off, only id,
	// status, unique and original_address are written, as the map-page
	// scenario's archived epics expect.
	Full bool
}

// LeftoverRun is one run left behind for the server's start-up recovery.
type LeftoverRun struct {
	// Address is the ticket, project:epic/id. Its epic must be seeded.
	Address string
	// Runner is the runner recorded in the run's runs.json entry.
	Runner string
	// Commit adds one commit to the run's worktree; false leaves it clean.
	Commit bool
}

// RunLogLine is one run-log event. Type and Kind are plain strings so a line
// can carry a name the code no longer defines.
type RunLogLine struct {
	Type, Kind, Reason string
	// Ticket is the id of the ticket the event is about, empty for the epic's own.
	Ticket string
	// At is the event's time; zero means the seeding time.
	At time.Time
}

// Git runs git in dir for a GitSetup hook.
type Git func(dir string, args ...string) error

// Scenario is what one gxfixture scenario seeds and switches on.
type Scenario struct {
	// Projects have no epics.
	Projects []string
	Epics    []Epic
	// Archived are epics seeded in the projects' .archive folders.
	Archived []ArchivedEpic
	// Behaviour is the fake worker's per-ticket behaviour, by address.
	Behaviour map[string]string
	// RateLimitFromUsage makes the ratelimit worker's reset come from a usage window that
	// resets soon, and shortens the hold's wait past that reset, so a flow can wait the hold out.
	RateLimitFromUsage bool
	// RateLimitReset is a Go duration: how far ahead the ratelimit worker's error puts its reset.
	RateLimitReset string
	// PromptGrace, when set, is the server's wait for a typed key or prompt to take effect
	// (GX_PROMPT_GRACE); empty means the 45s default.
	PromptGrace string
	// DesignSteps makes each epic, by address, a map and sets its design step
	// with the CLI verb, so no spec file is needed in trunk.
	DesignSteps map[string]string
	// Design scripts the design agent's turns (agentfake.DesignTurn*), one per
	// prompt in order; none means the fake's default.
	Design []string
	// DesignHold holds the first design turn busy until the hold file is removed.
	DesignHold bool
	// DesignByMap scripts the design turns of one map, by address, over Design.
	DesignByMap map[string][]string
	// DesignTextByMap is the text of an agentfake.DesignTurnScripted turn, by map address.
	// It is tied to the DesignByMap entry of the same address: a scripted turn
	// without text there makes the fake agent panic.
	DesignTextByMap map[string]string
	// EpicImages is how many saved images each map, by address, holds in its images/ folder.
	EpicImages    map[string]int
	Presentations func(dataDir string, now time.Time) error // run before the server starts
	// Drafts are the New Design drafts seeded into the server's draft store.
	Drafts []Draft
	// ChatDrafts are chat drafts seeded once the server is up, through the create route.
	ChatDrafts []ChatDraft
	// Scratchpad is the saved Scratchpad text; empty seeds nothing.
	Scratchpad string
	// History seeds the Draft history lists before the server starts (see DraftHistoryScenario).
	History []HistoryEntry
	// Queue lists the epics put on the queue once the server is up.
	Queue []string
	// QueueAgents maps a queued address to its `queue add --agent`; others follow the default.
	QueueAgents map[string]string
	// RanOnClaude lists tickets that get a real Claude run before the queue loop:
	// the fake asks, the ticket is sent back to waiting, and it keeps its recorded
	// session. Their epics are queued by the queue loop like any other.
	RanOnClaude []string
	// Transcripts makes the fake Claude record a ticket prompt in its transcript.
	Transcripts bool
	// Config is --config style key=value overrides of the global config.
	Config []string
	// EpicMeta replaces an epic's ticket.md frontmatter (the lines between the
	// "---" fences), by address, e.g. "status: draft\n".
	EpicMeta map[string]string
	// EpicBody is an epic's ticket.md body (what follows the frontmatter), by
	// address, e.g. its Notes section. RootToken in it is the fixture's root.
	EpicBody map[string]string
	// Recovered seeds one applied, successful recovery in an epic's run log,
	// by epic address, with the failure kind it recovered (an events.Kind). A
	// later failure of the same kind in that epic is then not recovered again.
	Recovered map[string]string
	// ManualMerge lists the projects whose auto-ff-merge is off; the others have it on.
	ManualMerge []string
	// ProjectExtra is raw project.json members (leading comma) added per project.
	ProjectExtra map[string]string
	// Hold keeps every worker running until the hold file is removed, as --hold does.
	Hold bool
	// HoldLateFinishScan stops the server's late-finish rescan until the flow removes
	// Output.LateFinishScanHoldFile.
	HoldLateFinishScan bool
	// AgentProcs writes the first fake agent's pids into the process table once it runs.
	AgentProcs bool
	// RecentlyFinished is the server.recently-finished cap; zero keeps the default.
	RecentlyFinished int
	// OpenDesigns lists the maps whose design session is opened once the server is up.
	OpenDesigns []string
	// AutoAdvanceOff lists the opened maps whose design session gets auto-advance off.
	AutoAdvanceOff []string
	// DesignSeeds adds transcript lines to an opened Design session, by map, once it settles. A
	// usage control would end its run-end line, so a Design's reading comes from these lines.
	DesignSeeds map[string]func(time.Time, bgtx.Paths) bgtx.Seed
	// AdvanceSteps moves each map, by address, to a design step once its design
	// session is open, as the agent does while it charts.
	AdvanceSteps map[string]string
	// LinkedDesigns lists the maps that get an extra plain session, linked to the
	// map as a design session before OpenDesigns runs, so it is the older run.
	LinkedDesigns []string
	// Conversations seeds the conversation records, and the time recording began
	// (the "started" marker). It is called with the time of seeding, so the days
	// it picks stay inside the stats range.
	Conversations func(now time.Time) (started time.Time, recs []conversations.Record)
	// RemovedChats seeds removed chats: their records and conversation files.
	RemovedChats []closedchatsseed.Removed
	// AtSeed builds the scenario to use from the one seed-time now. It runs after
	// the binaries are installed (which read the unbuilt scenario's flag fields)
	// and before the scenario env is applied. Nil leaves the scenario as it is.
	AtSeed func(now time.Time) Scenario
	// Recommend stores an investigate recommendation on the open round of a
	// paused ticket, by ticket address.
	Recommend map[string]Recommendation
	// Questions seeds an agent's open question and its earlier answered rounds
	// on a paused ticket, by ticket address, in place of the bare gx round.
	Questions map[string]questionseed.Question
	// GitSetup shapes the project repo (branches, a dirty checkout) after its first commit.
	GitSetup func(git Git, repo string) error
	// PostStart runs at the end of the post-start seeding, once the claimed and Design
	// worktrees exist; its result is Output.WorktreeDiff.
	PostStart func(output.PostStartEnv) (*output.WorktreeDiffOutput, error)
	// MockPages opens a mock state whose stored page address is not the built
	// route: stored address to route.
	MockPages map[string]string
	// MockFiles are files, by path under the fixture's root, that opening one of
	// those pages writes first: stored address, then path to content.
	MockFiles map[string]map[string]string
	// NoCheckConfig leaves the projects without a checks key in project.json; the
	// other scenarios write an empty one, so the Epics page shows no banner.
	NoCheckConfig bool
	// OwnRepos lists the projects that get a repo of their own instead of the shared one.
	OwnRepos []string
	// AgentRepos lists the OwnRepos projects whose queued tickets launch agents.
	// Their repo commits the worker config before OwnGitSetup cuts any branch, so
	// the iteration worktrees inherit it.
	AgentRepos []string
	// PlainFolders lists the projects with no git ("vcs": "none"): each is a folder
	// under the fixture root, and carries the worker config when Judge plays text.
	PlainFolders []string
	// OwnGitSetup shapes an OwnRepos project's repo, like GitSetup does the shared one.
	OwnGitSetup map[string]func(git Git, repo string) error
	// PickedEpics (project:epic) get a run log with a cherry-picked event, the
	// mark of an epic whose commits reached trunk.
	PickedEpics []string
	// LeftoverRuns are claimed tickets with a worktree and a runs.json entry
	// staged before the server starts, as a server that died mid-iteration leaves them.
	LeftoverRuns []LeftoverRun
	// RunLog holds extra run-log events by epic address, written with the epic's seed.
	RunLog map[string][]RunLogLine
	// QueueAfterSessions queues sc.Queue once the sessions are seeded: a Queue
	// agent's control file would otherwise break seedSession's before/after diff.
	QueueAfterSessions bool
	// StepsAfterSessions are `gx` commands run once the sessions are seeded, for
	// what starts an agent and so has the same control-file problem.
	StepsAfterSessions [][]string
	// QueueAfterUsage lists the epics queued once the server has stored a usage
	// sample, so the usage gate is already up when they first try to claim.
	QueueAfterUsage []string
	// Usage makes the fake workers report the weekly window at 99%.
	Usage bool
	// CodexUsage makes the fake Codex workers write a weekly sample at 99% into their rollout.
	CodexUsage bool
	// DiskLow gives each project a cleanup command that follows the disk's clean file.
	DiskLow bool
	// FakeGo writes the gate dir's fake go (see cachegate.go).
	FakeGo bool
	// FakeGH puts the scripted fake gh first on PATH over a bare origin (see prflow.go).
	FakeGH *FakeGH
	// FakeNpm writes the gate dir's fake npm and holds it (see launchstate.go).
	FakeNpm bool
	// ForkHooks gives the server a GX_FORK_HOOK_DIR: a save-fail or start-fail
	// file in Output.ForkHookDir makes a draft save or a chat draft Start fail.
	ForkHooks bool
	// FailingNpm makes that fake npm fail at once instead of holding.
	FailingNpm bool
	// AgentExitsAfterAsk makes the fake agent exit once the turn that asked is
	// over, so the asking agent is gone while its worktree is kept (see
	// keepworktree.go).
	AgentExitsAfterAsk bool
	// FastPacing caps the server's ralphloop pacing waits and shortens its
	// index and claim poll (GX_FAST_PACING), for a scenario whose flow waits on
	// several launches in a row.
	FastPacing bool
	// UnknownSkill makes the fake TUI agent reject every skill prompt as an unknown command.
	UnknownSkill bool
	// UnknownUntilInstalled makes the fake TUI agent reject a skill prompt until
	// gx's skill refresh has installed the skill.
	UnknownUntilInstalled bool
	// Env is extra server environment, for the fake's knobs and the server's test hooks.
	Env []string
	// Restart points the server's restart at a fake gx binary (see restart.go).
	Restart *RestartSpec
	// ServerStops lets a flow stop the server and start another itself, without the fixture ending.
	ServerStops bool
	// ServerControl writes the `server` script and Output.MigrateDir like Migrate
	// does, without the migration hooks, and lets the first server exit.
	ServerControl bool
	// Chat turns the fake's chat knob on, so a plain prompt is a chat turn.
	Chat bool
	// ChatCapture points the server's Slack webhook and Telegram base URL at a
	// capture endpoint and prints the file it appends to (see chat.go).
	ChatCapture bool
	// PushService starts a fake push service on loopback, lets the server accept
	// its http: endpoint and prints its URL, control file and capture file (see push.go).
	PushService bool
	// ChatFlush overrides the capture's short flush interval, so a test can queue
	// several messages inside one tick.
	ChatFlush string
	// Steps are gx argument lists run against the server once the queue is set,
	// in order; the first failing one stops the fixture.
	Steps [][]string
	// Sessions are created in order once the server is up, as `gx agents create` makes them.
	Sessions []SessionSpec
	// DeadSessions is how many prompt-less sessions are created together, after Sessions,
	// then all crashed, so a large dead set seeds fast.
	DeadSessions int
	// RealProcesses makes the server read the real process table instead of the
	// fixture's fake one, for scenarios whose processes are real trees.
	RealProcesses bool
	// OutsideTree starts a process tree of this many sleepers once the server is
	// up, outside any agent of gx; it lives as long as the fixture.
	OutsideTree int
	// Commands is what the fakes' list probes answer; nil leaves them empty.
	Commands *agentfake.ProbeConfig
	// ModelFakes logs the fakes' model queries and prints where the fakes' config and
	// per-session launch and release files are (Output.ModelFakes).
	ModelFakes bool
	// EnvVars prints Output.EnvVars (the env log's path, fakes, GOCACHE folder).
	EnvVars bool
	// Codex installs the fake codex on PATH without the --fakecodex flag, for a
	// scenario that runs a Codex session.
	Codex bool
	// StallThreshold is how long a Working session's transcript may stay untouched
	// before it counts as stalled; the --stall-threshold flag overrides it.
	StallThreshold string
	// Web is how far the fixture takes the web login; the zero value signs in.
	Web WebMode
	// ExtraLogins seeds web logins before the server starts, as how long ago each was last used.
	ExtraLogins []time.Duration
	// Limits seeds the limits state file before the server starts, in the
	// shape the --shape flag names (default fresh).
	Limits bool
	// LimitsTimed puts the reading fakes on PATH and seeds the limits, the read
	// state and their control file in the --shape state (default fresh); see
	// limitseed.TimedShapes.
	LimitsTimed bool
	// SpendLimit makes the machine a gateway one: a scripted claude answers the
	// usage reading with the Spend limit text of the --shape (default low); see
	// spendlimitseed.Shapes. No codex is on PATH.
	SpendLimit bool
	// GatewaySpend stores a gateway spend period before the server starts, from
	// the seed time: samples, Claude records and the stored limit. Seed-only:
	// the normal fake claude stays and the scenario is not re-dispatched.
	GatewaySpend func(now time.Time) spendlimitseed.Stored
	// Spend seeds the budget ledger before the server starts, in the shape the
	// --shape flag names (default normal), and prints the held agent's transcript path.
	Spend bool
	// WebPerf names the canned web performance samples (perfdata.WebPerfFull or
	// perfdata.WebPerfLow) written to disk before the server starts.
	WebPerf func() []perfdata.WebPerfDay
	// CheckRecords is the checkseed shape of the demo project's check records.
	CheckRecords string
	// CheckWaiting writes a live check-lock waiting state for the held agent's
	// worktree once it runs, and prints the file's path.
	CheckWaiting bool
	// LimitBurn seeds the Claude limits file and the limit history before the
	// server starts, in the shape the --shape flag names (default menu).
	LimitBurn bool
	// LimitShape replaces menu as the default --shape of a LimitBurn scenario.
	LimitShape string
	// StoreSeed writes what the other fields cannot into the ticket store and the
	// state dir, after the seed and before the store is committed.
	StoreSeed func(storeDir, stateDir string) error
	// TokenPoll shortens the token ledger poll and prints the four live
	// transcripts (the limit-burn live shape).
	TokenPoll bool
	// ClaudePoll only turns the token poll on, with the short interval, so a
	// transcript written later is collected. Unlike TokenPoll it holds no agents.
	ClaudePoll bool
	// Migrate turns on the migration test hooks and the bare-server control script (see migrate.go).
	Migrate bool
	// MigrateHold also holds the start-up migration open until the hold file is removed.
	MigrateHold bool
	// PendingMigrations are the steps left out of the projects' applied lists, so
	// the server runs only those on the seed at start. Migrate runs every step.
	PendingMigrations []string
	// Files are extra files by path under the fixture root (RootToken allowed), written after the seed.
	Files map[string]string
	// Ledger is a token ledger seeded at start.
	Ledger *limitseed.Ledger
	// FailedMigration records a failed migration for this project once the server is
	// up (the start-up migration would clear an earlier record) and starts its
	// project-level Fix agent. The migration hooks stay off, so the queue is not held.
	FailedMigration string
	// FixAgents are the ticket addresses a Fix agent is started on after the server is up.
	FixAgents []string
	// WorkingFixAgents are the FixAgents tickets whose agent is then given a plain
	// prompt, which the fake never finishes, so the agent reads Working, not Idle.
	WorkingFixAgents []string
	// DoneAfterFixAgents maps a FixAgents ticket address to its slug: once the
	// Fix agent runs, the ticket is rewritten as done, so the epic can be archived
	// with that agent on it (a Fix agent only starts on a paused ticket).
	DoneAfterFixAgents map[string]string
	// Schedules seeds Schedules and their per-machine state before the server
	// starts (see SchedulesScenario).
	Schedules []ScheduleSeed
	// SchedulesShaped marks the schedules scenario, whose whole content comes
	// from the --shape value (SchedulesScenario).
	SchedulesShaped bool
	// OneOffsPageShaped marks the one-offs-page scenario, whose whole content
	// comes from the --shape value (OneOffsPageScenario).
	OneOffsPageShaped bool
	// JudgeShaped marks the judge scenario, whose whole content comes from the
	// --shape value (judgeseed.Scenario). Judge tunes the fake Judges and Judges
	// are the records seeded for them.
	JudgeShaped bool
	Judge       *judgeplay.Config
	Judges      []JudgeSeed
	// JudgeRatios is the median work-to-plain ratio the seeded history gives each harness.
	JudgeRatios map[string]float64
	// TicketLogs seeds ticket-log events by ticket address, project:epic/id.
	TicketLogs map[string][]ticketlog.LogEvent
	// Rest seeds the persisted Rest state and records before the server starts
	// (see RestScenario).
	Rest *RestSeed
	// RestShaped marks the rest scenario, whose whole content comes from the
	// --shape value (RestScenario).
	RestShaped bool
	// ClaudeLoginShaped marks the claude-login scenario, whose whole content comes
	// from the --shape value (ClaudeLoginScenario).
	ClaudeLoginShaped bool
	// ClaudeLogin prints Output.ClaudeLogin.
	ClaudeLogin bool
	// ClaudeLoginBlock, when set, blocks the login after the sessions and designs
	// are seeded and queues Queue only once the server shows it.
	ClaudeLoginBlock *ClaudeLoginBlock
	// AppNoticesShaped marks the app-notices scenario (AppNoticesScenario).
	AppNoticesShaped bool
	// SnapshotBuildFile marks a scenario with a build file in AppNoticesDir.
	SnapshotBuildFile bool
	// HiddenCommand is a host command taken off the server's PATH.
	HiddenCommand string
	// EpicDiffShaped marks the epic-diff scenario, whose whole content comes
	// from the --shape value (EpicDiffScenario).
	EpicDiffShaped bool
	// EpicWaitingShaped does the same for epicwaiting.Scenario.
	EpicWaitingShaped bool
	// CleanupListShaped does the same for standalone.CleanupListScenario.
	CleanupListShaped bool
	// SlicePagesShaped and ChatProgressShaped do the same for their packages.
	SlicePagesShaped   bool
	ChatProgressShaped bool
	// BgProgressShaped does the same for BgProgressScenario.
	BgProgressShaped bool
	// SubagentsShaped does the same for SubagentsScenario.
	SubagentsShaped bool
	// OptionPreviewShaped marks the option-preview scenario, whose whole content
	// comes from the --shape value (catalog.OptionPreviewScenario).
	OptionPreviewShaped bool
	// ChatQuestionsShaped does the same for catalog.ChatQuestionsScenario.
	ChatQuestionsShaped bool
	// ClaimCardsShaped does the same for catalog.ClaimCardsScenario.
	ClaimCardsShaped bool
	// TicketWritersShaped does the same for catalog.TicketWritersScenario.
	TicketWritersShaped bool
	// InlineImagesShaped does the same for inlineimages.Scenario.
	InlineImagesShaped bool
	// DevMode seeds a Dev checkout and the fake pnpm in the state the --shape
	// value names (default running); see DevModeShapes and devmode.go.
	DevMode bool
	// DevBuild seeds Dev checkouts and the fake make, go and pnpm in the state the
	// --shape value names (default ready); see DevBuildShapes and package
	// devbuildseed. It needs a Restart with the default Path.
	DevBuild bool
	// HostFiles seeds demo's repo files, second worktree, mock page, second
	// origin and temp folder for the host-files links, in the --shape state
	// (default main-worktree); see HostFilesShapes and hostfiles.go.
	HostFiles bool
}

// WebMode is how far the fixture takes the web setup and sign-in.
type WebMode int

const (
	// WebSignedIn finishes the setup and keeps the login cookie.
	WebSignedIn WebMode = iota
	// WebSetupPending leaves the setup undone.
	WebSetupPending
	// WebSignedOut finishes the setup and drops the login cookie.
	WebSignedOut
)

// ProjectNames is every project the scenario creates, in first-seen order.
func (sc Scenario) ProjectNames() []string {
	names := slices.Clone(sc.Projects)
	for _, e := range sc.Epics {
		if !slices.Contains(names, e.Project) {
			names = append(names, e.Project)
		}
	}
	return names
}

// Recommendation is an investigate recommendation stored on a paused ticket.
type Recommendation struct{ Verb, Diagnosis string }

// SessionSpec is one interactive session a scenario creates once the server is
// up, in order. A prompt makes a chat turn (the scenario turns the fake's chat
// knob on); with the agentfake.ChatSlowMarker the turn never ends.
type SessionSpec struct {
	Project string
	// Harness is empty for Claude.
	Harness string
	Prompt  string
	// Name is the session's name; empty leaves the server's own.
	Name string
	// SettleAfter is the Key of an earlier session this one settles after: it settles in a
	// later wave than that session. Sessions that name none settle together.
	SettleAfter string
	// Dir is the directory the session runs in, with RootToken for the fixture root;
	// empty runs it in the project repo.
	Dir string
	// Workspace is the workspace the settled session is moved to; it must exist (a Steps entry).
	Workspace string
	// Link is the map address the finished session is marked a design session of.
	Link string
	// Next is a Next prompt stored on the session, as a Send next mid-turn leaves it.
	Next string
	// NextImage gives the Next prompt one saved image, the thumbnail of the queued strip.
	NextImage bool
	// NextAttached gives the Next prompt two saved images and two saved files (see imageseed.Queue).
	NextAttached bool
	// NextHeld holds the Next prompt, as Stop or a restore does: nothing sends at the next idle.
	NextHeld bool
	// Deliver sends one controlled prompt that ends in a delivery card.
	Deliver *DeliverStep
	// Read clears the Unread the finished turn (or the crash) raised.
	Read bool
	// Actionable is the reason the session raises with `gx agent actionable`.
	Actionable string
	// Crash makes the fake exit with code 1 once the session is idle.
	Crash bool
	// Control is sent to the fake once the session settled; Failure is the
	// Failure.Kind the session must then show.
	Control *agentfake.Control
	Failure string
	// Plan is the text of a plan file the seeder writes under the fixture's
	// ~/.claude/plans; the session then blocks on Claude's plan dialog for it
	// (and Control is ignored).
	Plan string
	// ThenPrompt is one more chat turn sent after the control, so a reply
	// carries what the control changed.
	ThenPrompt string
	// FinishAfterSeed ends a ChatSlowMarker turn once BgSeed is in, and waits
	// for the Grilling round the seeded lines close with. The server looks for a
	// round only on a status change, so lines added after the turn go unread.
	FinishAfterSeed bool
	// Steps are "/" commands sent once the session is idle, in order.
	Steps []CommandStep
	// ImageSet appends the saved-image messages of the named imageseed.Sets entry.
	ImageSet string
	// Interrupted appends one interrupted turn to the chat (see standalone.InterruptedScenario).
	Interrupted bool
	// Notices are the wire.SessionNotice* kinds written onto the settled session's meta.
	Notices []string
	// Flow is the flow written onto the settled session's meta, with FlowKey the project.
	Flow string
	// FixOf marks the settled session a Fix agent of this ticket address, which
	// offers no History. Model is written onto its meta; it shows while the
	// session has no reply of its own that names a model.
	FixOf, Model string
	// Effort is written onto the settled session's meta, as Model is.
	Effort string
	// HostFilesChat appends the host-files scenario's link messages to the chat.
	HostFilesChat bool
	// HostFilesSecond runs the session in the host-files feature worktree and
	// appends a message naming the file only that worktree has.
	HostFilesSecond bool
	// Rejected says the agent rejects the first prompt (see Scenario.UnknownSkill):
	// the session is settled once it raises the Unknown command Actionable.
	Rejected bool
	// Tokens is the context count the session reports: sent as agentfake.ActionUsage
	// once the session is idle (Claude), or before the turn finishes (Codex).
	Tokens int
	// NoProject clears the project of the settled session's stored meta: a chat with none.
	NoProject bool
	// Finish ends the agent with exit code 0 once the session is idle (Crash exits with 1).
	Finish bool
	// Turns replace the messages in the conversation file of a Finish session
	// once it has exited.
	Turns []closedchatsseed.Turn
	// ExitedAgo backdates the exit of a Finish session.
	ExitedAgo time.Duration
	// LinkedWorktree is the worktree linked to an ExitedAgo session, with
	// RootToken for the fixture root.
	LinkedWorktree string
	// DropDir removes the git worktree at Dir once a Finish session has exited.
	DropDir bool
	// Key records the session's transcript path in Output.Transcripts under this
	// name, and its id and working directory in Output.Filers.
	Key string
	// Ticket is the address of the ticket the session works on (agents create --ticket).
	Ticket string
	// NoTranscript deletes the session's transcript file once it is seeded.
	NoTranscript bool
	// BgSeed writes the session's background tasks into its transcript and task
	// files; BgTasks is the task count the chat read must then show.
	BgSeed  func(now time.Time, p bgtx.Paths) bgtx.Seed
	BgTasks int
	// Gx are gx commands run as the settled session; "$GX_…" session env in an argument is its id.
	Gx [][]string
}

// DeliverStep is one send that ends in a delivery card: Action is the agentfake
// action sent first (ActionUndecided, ActionStall or ActionUnknownSkill), Prompt
// the text sent, and Kind the wire.Delivery* kind the session must then raise.
// The scenario needs a short PromptGrace.
type DeliverStep struct{ Action, Prompt, Kind string }

// Draft is one seeded New Design draft: its text and how many images it holds.
type Draft struct {
	Project, Slug, Idea string
	Images              int
	// AfterStart seeds the draft once the server is up, through the create
	// route. An empty draft cannot be seeded before start: the sweep at server
	// start deletes every empty draft with no live lease.
	AfterStart bool
}

// ChatDraft is one chat draft seeded after the server starts. Folder is a
// ops.ChatDraftFolder* value; Workspace must exist (a Steps entry).
type ChatDraft struct {
	Project, Name, Harness, Model, Effort, Folder, Brief, Workspace string
}

// CommandStep is one "/" command a seeded session runs. Output is the stdout
// the Claude fake writes for it (empty for a command with no output); nil
// sends no control, as for Codex, which writes no output. Turn sends a command
// the fake treats as a chat turn (/compact) and waits for its reply.
type CommandStep struct {
	Prompt string
	Output *string
	Turn   bool
	// Control is sent before the prompt. Blocks says the command leaves the
	// session waiting at a dialog, so the step does not wait for it to idle.
	Control *agentfake.Control
	Blocks  bool
}

// RestartPath is where the fake restart binary sits.
type RestartPath int

const (
	// RestartAtDefault is <root>/restart/bin/gx.
	RestartAtDefault RestartPath = iota
	// RestartAtLaunchd is <root>/launchd/bin/gx, as an installed launchd agent would name it.
	RestartAtLaunchd
	// RestartMissing names a path with no file behind it.
	RestartMissing
)

// DefaultNewVersion is the version the fake restart binary reports unless the spec sets one.
const DefaultNewVersion = "fixture-next"

// RestartSpec is a scenario's fake restart binary.
type RestartSpec struct {
	Path RestartPath
	// Version is what the fake reports as the new version.
	Version string
	// ConfigError makes the config check fail with this message.
	ConfigError string
	// Failing maps a project to its dry-run error; the other projects pass.
	Failing map[string]string
	// Pending maps a project to its pending step count; the others report 0.
	Pending map[string]int
	// Old makes the binary reject restart-check, as a binary older than the command does.
	Old bool
	// Slow is how long restart-check takes, in seconds ("0.5").
	Slow string
	// StartsUp lets the restart bring the server back.
	StartsUp bool
}

// CheckOutput is what the fake prints for the scenario's projects.
func (r RestartSpec) CheckOutput(projects []string) ops.RestartCheckOutput {
	version := r.Version
	if version == "" {
		version = DefaultNewVersion
	}
	out := ops.RestartCheckOutput{Version: version, Config: ops.RestartCheckConfig{OK: r.ConfigError == "", Error: r.ConfigError}}
	for _, name := range projects {
		p := ops.RestartCheckProject{Name: name, OK: true, Files: []string{}, Pending: r.Pending[name]}
		if msg, bad := r.Failing[name]; bad {
			p.OK, p.Error = false, msg
		}
		out.Projects = append(out.Projects, p)
	}
	return out
}

// SlicesMeta is the `slices:` frontmatter of a Design: one entry per epic, each
// with its own name as its branch. Add it to the Design's meta string.
func SlicesMeta(epics ...string) string {
	var out strings.Builder
	out.WriteString("slices:\n")
	for _, e := range epics {
		fmt.Fprintf(&out, "  - epic: %[1]s\n    branch: %[1]s\n", e)
	}
	return out.String()
}

// ImplSlicesMeta is the list of a Design with its one `<design>-impl` Slice.
func ImplSlicesMeta(design string) string { return SlicesMeta(design + "-impl") }
