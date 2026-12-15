package sched

import (
	"cmp"
	"errors"
	"fmt"
	"log/slog"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/agentrunner/claudeui"
	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/ralphloop"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/agent/agentargs"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/ralphloop/notify"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/ralphloop/supervise"
	"github.com/elentok/gx/ralphloop/supervise/startprompt"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/server/broker"
	"github.com/elentok/gx/server/budget"
	harnesschoice "github.com/elentok/gx/server/harness"
	"github.com/elentok/gx/server/index"
	"github.com/elentok/gx/server/judgepace"
	"github.com/elentok/gx/server/judges"
	"github.com/elentok/gx/server/merge"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/queue"
	srvrecovery "github.com/elentok/gx/server/recovery"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/sessions/blockreport"
	"github.com/elentok/gx/server/settings"
	"github.com/elentok/gx/server/ticketwrite"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// LaunchHost is what the launcher needs from the server: the base derivation
// and the delay, which the claim loop shares.
type LaunchHost interface {
	// ResolveBase derives where t starts from; see the root's base rules.
	ResolveBase(addr tickets.Address, t tickets.Ticket, repo string, epics []tickets.Epic) (ref, stamp, leaf string, err error)
	// CommitlessRef is the ref a commitless ticket reads at.
	CommitlessRef(addr tickets.Address, t tickets.Ticket, repo string, epics []tickets.Epic) (string, error)
	// MergeTargetTip is the tip of the branch addr merges into.
	MergeTargetTip(addr tickets.Address, repo string) (string, error)
	// StalledNudgeDelay is how long an idle agent with no report waits for its nudge.
	StalledNudgeDelay() time.Duration
}

// LauncherDeps is what a Launcher is built from.
type LauncherDeps struct {
	Log      *slog.Logger
	Host     LaunchHost
	Projects *projects.Registry
	Recovery *srvrecovery.Recovery
	Sessions *sessions.Manager
	Settings *settings.Holder
	Registry *runs.Registry
	Guards   *runs.Guards
	Events   *broker.Broker
	Index    *index.Index
	Budget   *budget.Budget
	Writer   *ticketwrite.Writer
	Harness  *harnesschoice.Harness
	Landing  *merge.Landing
	Merger   *merge.Merger
	OneOffs  *queue.OneOffs
	Chat     *notify.ServerChat
	// Progress receives each merged epic ticket for the next Progress message.
	Progress *ProgressTimer
	// Blocks reports a Queue agent's block that no card answers; nil is off.
	Blocks *blockreport.Reporter
	// Judges holds what each Judge ticket judges.
	Judges *judges.Judges
	// Pace records each Judge start.
	Pace *judgepace.Pace
	// Socket is the server's socket, which a Judge's tools call back on.
	Socket string
	// ClaudeVersion reads the claude release a Judge would run under env; nil
	// is harness.ClaudeVersion.
	ClaudeVersion func(env []string) string
}

// Launcher claims a ticket, starts its agent and settles the run when the
// agent ends.
type Launcher struct {
	LauncherDeps
	// launching tracks the launch goroutines the claim loop starts.
	launching sync.WaitGroup
	// chatWatches holds, per ticket address, the channel that ends its chat watch.
	chatWatches sync.Map
}

// NewLauncher returns a launcher over d.
func NewLauncher(d LauncherDeps) *Launcher { return &Launcher{LauncherDeps: d} }

// trunkConflictNote tells a trunk-conflict agent what the one-off skill does
// not: it works in the target's own checkout, where a commit would be the
// person's to make.
const trunkConflictNote = "This is a trunk-conflict ticket. You are in the checkout of the merge target. " +
	"Resolve the conflict markers in the files the ticket lists, keeping both sides' intent. " +
	"Leave the files uncommitted: do not commit, stash, reset or switch branches."

// launchNote is what the agent is told on top of the skill command.
func launchNote(t tickets.Ticket, cwd string) string {
	var note string
	switch {
	case t.Type == string(schema.TypeTrunkConflict):
		note = trunkConflictNote
	case t.Type == string(schema.TypePRText):
		// The ticket body names the epic, worktree and skill; gx-pr-text reads it.
	case t.IsVerify():
		if head, err := git.RevParse(cwd, "HEAD"); err == nil {
			note = srvrecovery.VerifyResumeNote(t, head)
		}
	default:
		note = srvrecovery.InvestigatePrompt(t)
	}
	notes := []string{note, srvrecovery.NoAnswerNote(t), srvrecovery.SummariesNote(t)}
	return strings.Join(slices.DeleteFunc(notes, func(s string) bool { return s == "" }), "\n\n")
}

// evolveDirs are the dirs a retro's `gx tickets` verbs write to outside the
// ticket's own epic: the follow-ups epic and the gx project's ticket dir.
// A dir that does not resolve is left out; the verb then fails with its own error.
func (l *Launcher) evolveDirs(ticket tickets.Address) []string {
	var dirs []string
	if d, err := l.Recovery.FollowUpsEpicPath(ticket.Project); err == nil {
		dirs = append(dirs, d)
	}
	if d, err := l.Projects.Dir("gx"); err == nil {
		dirs = append(dirs, d)
	}
	return dirs
}

// pnpmDirs is pnpm's home when the worktree at cwd uses pnpm, else nothing.
// pnpm writes there during installs and runs, and claude asks about the dir on
// every new session unless the launch adds it up front.
// PNPM_HOME is read from the whole launch env (server env, then launchEnv), so
// an empty row is not skipped past.
func pnpmDirs(cwd string, serverEnv, launchEnv []string, home string) []string {
	if !deps.UsesPnpm(cwd) {
		return nil
	}
	pnpmHome := []string{"PNPM_HOME=" + harness.LookupEnv(slices.Concat(serverEnv, launchEnv), "PNPM_HOME")}
	if d := deps.PnpmHome(pnpmHome, home, runtime.GOOS); d != "" {
		return []string{d}
	}
	return nil
}

// agentEnv adds ticket and agent settings after the agent env variables.
func agentEnv(vars []string, t tickets.Ticket, addr tickets.Address, agentKind agent.AgentKind) []string {
	env := append(slices.Clone(vars), projects.AgentEnv+"="+string(agentKind))
	if t.Type == string(schema.TypeInvestigate) {
		env = append(env, wire.InvestigateEnv+"="+addr.String())
	}
	if agentKind == agent.AgentClaude && t.Type == string(schema.TypeVerify) && schema.IsPartBody(t.Body) {
		env = append(env, agent.ShortCacheEnv()...)
	}
	return env
}

// launch starts one's agent in cwd. Its Codex sandbox gets one.ScratchDir, the
// project dir where the epic's tickets live.
func (l *Launcher) launch(deps deps.Deps, ticket tickets.Address, one ralphloop.OneIteration, cwd string) (runs.Run, error) {
	t, agentKind := one.Ticket, one.Agent
	vars := l.Projects.LaunchVariablesLogged(ticket.Project)
	// Every runner lookup uses the iteration label, not the ticket address.
	label, _, _ := worktree.IterationIdentity(ticket.Epic, ticket.ID, "")
	// A server stop ends the launch prompt's wait, which Serve would otherwise
	// sit out before it can finish.
	ctx := one.Context
	var spec agentrunner.StartOptions
	var prompt string
	var err error
	if isJudge(t) {
		spec, prompt, err = l.judgeSpec(ticket, one, cwd, vars)
	} else {
		spec, prompt, err = l.loopSpec(deps, ticket, one, cwd, vars)
	}
	if err != nil {
		return runs.Run{}, err
	}
	retry := func() {
		if l.Registry.RetryLaunch(ticket.String()) {
			l.Events.Publish(wire.EventTicketChanged, ticket.String())
		}
	}
	starts := 0
	var launchedAt time.Time // of the latest start, the one that yields the session
	start := func() (agentrunner.Session, error) {
		if isJudge(t) {
			if err := l.Judges.Records.ClearSession(ticket); err != nil {
				return agentrunner.Session{}, err
			}
		}
		launchedAt = supervise.ClockOf(deps)
		l.Registry.MarkAgentStart(ticket.String(), launchedAt)
		if starts++; starts > 1 {
			retry()
		} else {
			l.setLaunchStep(ticket.String(), runs.StepStartingAgent)
		}
		mark := func(part string) { l.Registry.MarkLaunch(ticket.String(), part) }
		opts := spec
		opts.Mark, opts.NoAdopt = mark, true
		opts.Label, opts.Epic, opts.Cwd = label, ticket.Epic, cwd
		opts.Kind = agentrunner.Kind(agentKind)
		send := prompt
		if opts.ResumeSessionID != "" {
			send = cmp.Or(one.ResumePrompt, prompt)
		}
		launched, err := startprompt.StartAndPrompt(agentrunner.WithLaunchMark(ctx, mark), deps.Runner, opts, send, startprompt.Hooks{
			OnNudge: func(attempt int, decision string) {
				l.LogEvent(ticket, runlog.Event{Type: string(events.PromptNudged), Label: label, Attempt: attempt, Reason: decision})
			},
			OnStarted:     func() { l.setLaunchStep(ticket.String(), runs.StepSendingPrompt) },
			OnRetry:       retry,
			RefreshSkills: deps.RefreshSkills,
			OnRefresh: func(err error) {
				startprompt.LogRefresh(label, err, func(ev runlog.Event) { l.LogEvent(ticket, ev) })
			},
			// A name-taken failure is logged by the caller below.
			OnFail: func(attempt int, kind events.Kind, err error) {
				if kind == events.AgentPromptStalled {
					l.LogEvent(ticket, runlog.Event{Type: string(events.LaunchFailed), Kind: string(kind), Label: label, Attempt: attempt, Reason: err.Error(), Screen: claudeui.ScreenOf(err)})
				}
			},
		})
		return launched.Session, err
	}
	session, err := start()
	if err != nil && ctx.Err() != nil {
		// Cut off by the stop: close what came up, and skip the cold-start retry.
		if session.Label != "" {
			if serr := deps.Runner.Stop(session); serr != nil {
				l.Log.Warn("stop launch cut off by shutdown", "ticket", ticket.String(), "err", serr)
			}
		}
		return runs.Run{}, err
	}
	if err != nil && spec.ResumeSessionID != "" && !errors.Is(err, agentrunner.ErrLabelTaken) {
		// The conversation may be gone or unreadable: the agent starts over
		// from the ticket's latest round and handoff. A session that came up
		// before the error is stopped so only one of the two attempts lives.
		l.Log.Warn("resume failed, cold-starting", "ticket", ticket.String(), "session", spec.ResumeSessionID, "err", err)
		if session.Label != "" {
			_ = deps.Runner.Stop(session)
		}
		spec.ResumeSessionID = ""
		session, err = start()
	}
	if errors.Is(err, agentrunner.ErrLabelTaken) {
		if h := l.labelHolder(deps.Runner, ticket, label, err); h.stale {
			if serr := deps.Runner.Stop(h.Session); serr != nil {
				l.Log.Warn("close stale holder", "ticket", ticket.String(), "pane", h.ID, "err", serr)
			} else {
				l.LogEvent(ticket, runlog.Event{Type: string(events.StalePaneClosed), Label: label, Pane: h.ID, Cwd: h.cwd, Reason: string(h.State)})
				session, err = start()
			}
		}
	}
	if errors.Is(err, agentrunner.ErrLabelTaken) {
		taken := &nameTakenError{reason: l.labelHolder(deps.Runner, ticket, label, err).describe(), err: err}
		l.LogEvent(ticket, runlog.Event{Type: string(events.LaunchFailed), Kind: string(events.AgentNameTaken), Label: label, Reason: taken.Error()})
		return runs.Run{}, taken
	}
	if err != nil {
		return runs.Run{}, err
	}
	path := "cold-start"
	if spec.ResumeSessionID != "" {
		path = "resumed"
	}
	l.LogEvent(ticket, runlog.Event{
		Type: string(events.IterationStarted), Agent: agentKind, Label: label, Cwd: cwd,
		AgentSession: session.SessionID, Path: path, TargetTip: one.TargetTip,
	})
	if timings, ok := l.Registry.EndLaunch(ticket.String()); ok {
		ev := runlog.Event{
			Type: string(events.LaunchTimed), Label: label, Path: path, Total: timings.Total(),
			WorktreeStep: timings.Worktree, DepsStep: timings.Deps, SetupStep: timings.Setup, AgentStep: timings.Agent, PromptStep: timings.Prompt,
			AgentParts: timings.AgentParts, PromptParts: timings.PromptParts,
		}
		if tr, found := l.Registry.Tracked(ticket.String()); found {
			ev.ClaimedAt = tr.StartedAt
		}
		l.LogEvent(ticket, ev)
	}
	run := runs.Run{Address: ticket.String(), Agent: string(agentKind), Runner: deps.Runner.Name(), Session: session, Model: one.Model, Effort: one.Effort, LaunchedAt: launchedAt}
	if isJudge(t) && agentKind == agent.AgentCodex {
		run.CodexHome = l.Judges.Records.CodexHome(ticket)
	}
	return run, nil
}

// loopSpec is the launch of a loop agent: the launch options of its own, which
// launch completes, and the skill command it is prompted with.
func (l *Launcher) loopSpec(deps deps.Deps, ticket tickets.Address, one ralphloop.OneIteration, cwd string, vars []string) (agentrunner.StartOptions, string, error) {
	t, agentKind := one.Ticket, one.Agent
	var extraDirs []string
	if t.Type == string(schema.TypeEvolve) {
		extraDirs = l.evolveDirs(ticket)
	}
	if agentKind == agent.AgentCodex {
		extraDirs = append(extraDirs, l.Projects.CodexRoots(ticket.Project, vars...)...)
	}
	extraDirs = append(extraDirs, pnpmDirs(cwd, l.Projects.ServerEnv(), vars, deps.SessionHomes.Claude)...)
	resumeID := one.ResumeSessionID
	if agentKind == agent.AgentCodex && !l.CodexRolloutExists(cwd, resumeID) {
		resumeID = ""
	}
	agentsCfg := l.Projects.AgentsConfig(ticket.Project)
	args := agentargs.AgentArgs(agentKind, cwd, one.ScratchDir, ticket.Epic, one.Model, one.Effort, agentsCfg.CodexPassEnvOn(), extraDirs...)
	args = withContextNote(args, agentKind, t.Type)
	args = harness.WritableDirectoryArgs(agentrunner.Kind(agentKind), args, agentsCfg.WritableDirectories, deps.SessionHomes.Claude, deps.SessionHomes.Codex, cwd)
	prompt := srvrecovery.LaunchPrompt(agentKind, srvrecovery.LaunchSkill(t), ticket.String())
	args, noteFile, err := l.applyLaunchNote(ticket, launchNote(t, cwd), agentKind == agent.AgentCodex, args)
	if err != nil {
		return agentrunner.StartOptions{}, "", err
	}
	if resumeID != "" {
		// A resumed Codex keeps the sentence it was first launched with.
		noteFile = ""
	}
	return agentrunner.StartOptions{
		Args:            args,
		Env:             agentEnv(vars, t, ticket, agentKind),
		ResumeSessionID: resumeID,
		NoteFile:        noteFile,
	}, prompt, nil
}

// setLaunchStep moves the run's launch step and tells clients to re-snapshot
// when it changed.
func (l *Launcher) setLaunchStep(address string, step runs.LaunchStep) {
	if l.Registry.SetLaunchStep(address, step) {
		l.Events.Publish(wire.EventTicketChanged, address)
	}
}

// dropReservation gives back a launch reservation and, when it removed the
// run, publishes at once: the epic card list is cached per event, so without
// it the cards keep the launch step until the pause write publishes.
func dropReservation(l *Launcher, address string, startedAt time.Time) {
	if l.Registry.DeleteStarted(address, startedAt) {
		l.Events.Publish(wire.EventTicketChanged, address)
	}
}

// CodexRolloutExists reports whether Codex has a rollout for session id under
// cwd. An empty id has none.
func (l *Launcher) CodexRolloutExists(cwd, id string) bool {
	if id == "" {
		return false
	}
	home, err := l.Projects.CodexHome()
	if err != nil {
		return false
	}
	ok, err := codexsession.VerifyIdentityIn(home, cwd, id)
	return err == nil && ok
}

// AnsweredSession is the last agent session of a ticket whose latest question
// has an answer, "" for any other ticket. Call it before the claim: claiming
// clears the answered state.
func AnsweredSession(t tickets.Ticket) string {
	st, err := schema.ParseTicket(t.Path)
	if err != nil || len(st.SessionIDs) == 0 {
		return ""
	}
	evs, err := ticketlog.ReadLog(t.Path)
	if err != nil || !ticketlog.Answered(st.Status, evs) {
		return ""
	}
	return st.SessionIDs[len(st.SessionIDs)-1]
}

// LogEvent appends ev to ticket's run log, best effort.
func (l *Launcher) LogEvent(ticket tickets.Address, ev runlog.Event) {
	dir, err := l.Projects.Dir(ticket.Project)
	if err != nil {
		return
	}
	ev.Ticket, ev.Address = ticket.ID, ticket.String()
	_ = runlog.AppendEvent(dir, ticket.Epic, ev)
}

// nameTakenError is a launch whose label a holder gx may not close still
// has; reason names that holder.
type nameTakenError struct {
	reason string
	err    error
}

func (e *nameTakenError) Error() string { return e.err.Error() + ": " + e.reason }
func (e *nameTakenError) Unwrap() error { return e.err }

// labelHolder is the live session holding a launch's label.
type labelHolder struct {
	agentrunner.Session
	agentrunner.Status
	cwd   string
	found bool
	// stale: no other run tracks it and it is not mid-turn, so nothing is
	// lost by closing it.
	stale bool
}

func (h labelHolder) describe() string {
	if !h.found {
		return "holder not found"
	}
	return fmt.Sprintf("held by pane %s (cwd %s, status %s)", h.ID, cmp.Or(h.cwd, "unknown"), h.State)
}

// labelHolder finds who holds label after Start failed with takenErr. Only
// a runner whose error sets HolderCwd says the holder's cwd. The launching ticket's own registry
// entry has no session yet, so it never counts as tracking the holder.
func (l *Launcher) labelHolder(r agentrunner.Runner, ticket tickets.Address, label string, takenErr error) labelHolder {
	var h labelHolder
	var taken *agentrunner.LabelTakenError
	if errors.As(takenErr, &taken) {
		h.cwd = taken.HolderCwd
	}
	sess, ok, err := r.Find(label)
	if err != nil || !ok {
		return h
	}
	h.Session, h.found = sess, true
	// A holder whose status call fails as dead cannot be mid-turn; any other
	// status error leaves it unjudged and open.
	h.Status, err = r.Status(sess)
	if err != nil && !errors.Is(err, agentrunner.ErrHolderDead) {
		return h
	}
	tracked := slices.ContainsFunc(l.Registry.List(), func(t runs.TrackedRun) bool {
		// Each project has its own runner, so labels and session ids repeat
		// across projects.
		other, _ := tickets.ParseAddress(t.Address, tickets.AddressContext{})
		return other.Project == ticket.Project && t.Address != ticket.String() &&
			(t.Session.Label == sess.Label || (sess.ID != "" && t.Session.ID == sess.ID))
	})
	h.stale = !tracked && (err != nil || h.Waiting())
	return h
}
