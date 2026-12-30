package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/elentok/gx/server/wire"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/gxfixture/coreseed"
	"github.com/elentok/gx/testutil/gxfixture/holderdiag"
	"github.com/elentok/gx/testutil/gxfixture/imageseed"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/testutil/gxfixture/storeseed"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/transcript"
)

const sessionWaitTimeout = 20 * time.Second

// sessionSeeder holds the fixture's session-driving methods, so fixture stays under the
// per-type method limit. It reaches the fixture's fields and methods by embedding.
type sessionSeeder struct{ *fixture }

func sessionsOf(f *fixture) sessionSeeder { return sessionSeeder{f} }

// seedSessions creates the scenario's sessions one at a time, in list order so
// the session list keeps it, then settles them in waves: all at once, except a
// session with a SettleAfter, which settles after the wave of that session. A
// scenario of two dozen sessions waits out one session's start-up, not
// twenty-four.
func (f sessionSeeder) seedSessions(sc scenario) error {
	specs := skipUnavailable(sc.Sessions, f.codex)
	waves, err := settleWaves(specs)
	if err != nil {
		return err
	}
	ids := make([]string, len(specs))
	for i, s := range specs {
		if ids[i], err = f.createSpecSession(sc, s); err != nil {
			return fmt.Errorf("session in %s: %w", s.Project, err)
		}
	}
	for _, wave := range waves {
		errs := make([]error, len(wave))
		var wg sync.WaitGroup
		for j, i := range wave {
			wg.Go(func() {
				err := f.settleSession(specs[i], ids[i])
				if err == nil {
					err = f.runAsSession(ids[i], specs[i].Gx...)
				}
				if err != nil {
					errs[j] = fmt.Errorf("session in %s: %w", specs[i].Project, err)
				}
			})
		}
		wg.Wait()
		if err := errors.Join(errs...); err != nil {
			return err
		}
	}
	return f.seedDeadSessions(sc)
}

// skipUnavailable drops the sessions that cannot start: a Codex session while
// codex is off PATH (the state the missing-harness flows need), and any session
// that settles after a dropped one, transitively.
func skipUnavailable(sc []sessionSpec, codex bool) []sessionSpec {
	var out []sessionSpec
	dropped := map[string]bool{}
	for _, s := range sc {
		if (s.Harness == "codex" && !codex) || (s.SettleAfter != "" && dropped[s.SettleAfter]) {
			if s.Key != "" {
				dropped[s.Key] = true
			}
			continue
		}
		out = append(out, s)
	}
	return out
}

// settleWaves groups session indexes into settle waves, each in list order. A
// session with no SettleAfter is in wave 0; any other is one wave after the
// session it names. That session must be an earlier one in the list, else the
// error names it.
func settleWaves(sessions []sessionSpec) ([][]int, error) {
	depth := make([]int, len(sessions))
	var waves [][]int
	for i, s := range sessions {
		if s.SettleAfter != "" {
			p := slices.IndexFunc(sessions[:i], func(o sessionSpec) bool { return o.Key == s.SettleAfter })
			if p < 0 {
				return nil, fmt.Errorf("session in %s settles after %q, which is not an earlier seeded session", s.Project, s.SettleAfter)
			}
			depth[i] = depth[p] + 1
		}
		if depth[i] == len(waves) {
			waves = append(waves, nil)
		}
		waves[depth[i]] = append(waves[depth[i]], i)
	}
	return waves, nil
}

// seedDeadSessions creates sc.DeadSessions sessions concurrently, then crashes
// every fake that is up, each through the control file of its own conversation.
func (f sessionSeeder) seedDeadSessions(sc scenario) error {
	if sc.DeadSessions == 0 {
		return nil
	}
	errs := make([]error, sc.DeadSessions)
	ids := make([]string, sc.DeadSessions)
	var wg sync.WaitGroup
	for i := range ids {
		wg.Go(func() { ids[i], errs[i] = f.createSession(project, f.repoDir(sc, project), "", "", "") })
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return err
	}
	for _, id := range ids {
		if err := f.waitFor(id, wire.SessionIdle, func(si wire.SessionInfo, _ wire.SessionChatResponse) bool { return si.Status.State == wire.SessionIdle }); err != nil {
			return err
		}
	}
	for _, id := range ids {
		if err := f.controlSender(id, "")(agentfake.Control{Action: agentfake.ActionExit, Code: 1}); err != nil {
			return err
		}
	}
	for _, id := range ids {
		if err := f.waitFor(id, wire.SessionExited, func(si wire.SessionInfo, _ wire.SessionChatResponse) bool {
			return si.Status.State == wire.SessionExited
		}); err != nil {
			return err
		}
	}
	return nil
}

func (f sessionSeeder) createSpecSession(sc scenario, s sessionSpec) (string, error) {
	dir := f.repoDir(sc, s.Project)
	if s.HostFilesSecond {
		dir = f.hostFiles.SecondWorktree
	}
	if s.Dir != "" {
		dir = strings.ReplaceAll(s.Dir, spec.RootToken, f.root)
	}
	id, err := f.createSession(s.Project, dir, s.Prompt, s.Harness, s.Ticket, "--name", s.Name)
	if err == nil && s.Key != "" {
		f.setFiler(s.Key, id, dir)
	}
	return id, err
}

// settleSession drives a created session to the state its spec describes.
func (f sessionSeeder) settleSession(s sessionSpec, id string) error {
	if s.Rejected {
		return f.waitFor(id, "an Unknown command Actionable", func(si wire.SessionInfo, _ wire.SessionChatResponse) bool {
			return si.Actionable.GxRaised && strings.Contains(si.Actionable.Reason, "Unknown command:")
		})
	}
	slow := strings.Contains(s.Prompt, agentfake.ChatSlowMarker)
	// A Codex fake holds its turn until a finish control, so the seeder ends it.
	codexTurn := s.Harness == "codex" && s.Prompt != ""
	sendControl := f.controlSender(id, s.Harness)
	if s.Prompt != "" {
		role := transcript.ChatRoleAgent
		if slow || codexTurn {
			role = transcript.ChatRolePerson
		}
		if err := f.waitTurn(id, "a "+role+" message", !slow && !codexTurn, func(_ wire.SessionInfo, chat wire.SessionChatResponse) bool {
			return slices.ContainsFunc(chat.Messages, func(m wire.SessionChatMessage) bool { return m.Role == role })
		}); err != nil {
			return err
		}
	}
	if codexTurn {
		if s.Tokens > 0 {
			if err := sendControl(agentfake.Control{Action: agentfake.ActionUsage, Tokens: s.Tokens}); err != nil {
				return err
			}
		}
		// The prompt shows in the chat before the turn starts, and a finish sent then is lost.
		if err := f.waitFor(id, wire.SessionWorking, func(si wire.SessionInfo, _ wire.SessionChatResponse) bool {
			return si.Status.State == wire.SessionWorking
		}); err != nil {
			return err
		}
		if err := sendControl(agentfake.Control{Action: agentfake.ActionFinish}); err != nil {
			return err
		}
	}
	state := wire.SessionIdle
	if slow {
		state = wire.SessionWorking
	}
	if err := f.waitFor(id, state, func(si wire.SessionInfo, _ wire.SessionChatResponse) bool { return si.Status.State == state }); err != nil {
		return err
	}
	if s.Link != "" {
		if err := f.linkSession(id, s.Link); err != nil {
			return err
		}
	}
	if s.Actionable != "" {
		if err := f.runAsSession(id, []string{"agent", "actionable", s.Actionable}); err != nil {
			return err
		}
	}
	if s.Tokens > 0 && s.Harness != "codex" {
		if err := sendControl(agentfake.Control{Action: agentfake.ActionUsage, Tokens: s.Tokens}); err != nil {
			return err
		}
		// The control travels on its own FIFO; give it time to land.
		time.Sleep(300 * time.Millisecond)
	}
	control := s.Control
	if s.Plan != "" {
		planPath := filepath.Join(f.root, "home", ".claude", "plans", "fixture-plan.md")
		if err := os.MkdirAll(filepath.Dir(planPath), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(planPath, []byte(s.Plan), 0o644); err != nil {
			return err
		}
		control = &agentfake.Control{Action: agentfake.ActionBlock,
			Dialog: agentfake.PlanDialog(planPath, "Yes, and auto-accept edits", "Yes, and manually approve edits", "Tell Claude what to change")}
	}
	if s.Crash {
		control = &agentfake.Control{Action: agentfake.ActionExit, Code: 1}
	}
	if s.Finish {
		control = &agentfake.Control{Action: agentfake.ActionExit}
	}
	if control != nil {
		if err := sendControl(*control); err != nil {
			return err
		}
		// The control leaves the session busy; the scenario starts once the
		// server shows it Working with the calls in flight.
		if control.Action == agentfake.ActionToolUse {
			if err := f.waitFor(id, "Working with a tool in flight", func(si wire.SessionInfo, chat wire.SessionChatResponse) bool {
				return si.Status.State == wire.SessionWorking && (chat.Current != nil || len(chat.Tasks) > 0)
			}); err != nil {
				return err
			}
		}
	}
	if s.ThenPrompt != "" {
		if err := f.promptAgain(id, s.ThenPrompt); err != nil {
			return err
		}
	}
	for _, st := range s.Steps {
		if err := f.runCommandStep(id, st, sendControl); err != nil {
			return err
		}
	}
	if s.Deliver != nil {
		if err := f.deliverStep(id, *s.Deliver, sendControl); err != nil {
			return err
		}
	}
	if s.Crash || s.Finish {
		if err := f.waitFor(id, wire.SessionExited, func(si wire.SessionInfo, _ wire.SessionChatResponse) bool {
			return si.Status.State == wire.SessionExited
		}); err != nil {
			return err
		}
		if err := f.closeChat(id, s); err != nil {
			return err
		}
	}
	if s.Failure != "" {
		if err := f.waitFor(id, "failure "+s.Failure, func(si wire.SessionInfo, _ wire.SessionChatResponse) bool {
			return si.Failure != nil && si.Failure.Kind == s.Failure
		}); err != nil {
			return err
		}
	}
	if s.Read {
		// The server raises Unread just after the state changes, so clearing it
		// first would leave it raised.
		if err := f.waitFor(id, "Unread", func(si wire.SessionInfo, _ wire.SessionChatResponse) bool { return si.Unread.Unread }); err != nil {
			return err
		}
		if res, err := apiclient.New(server.SocketPath(f.stateD)).Sessions.MarkRead(context.Background(), id); err != nil || res.Refused {
			return fmt.Errorf("mark-read %s: %v (refused %v: %s)", id, err, res.Refused, res.Reason)
		}
	}
	if s.NoProject {
		if err := storeseed.ClearSessionProject(f.sessionDir(id)); err != nil {
			return err
		}
	}
	if s.Workspace != "" {
		if res, err := apiclient.New(server.SocketPath(f.stateD)).Admin.MoveToWorkspace(context.Background(), s.Workspace, id); err != nil || len(res.Results) != 1 || res.Results[0].Status == wire.TargetRefused {
			return fmt.Errorf("move %s to %q: %v %+v", id, s.Workspace, err, res)
		}
	}
	if s.Key != "" || s.NoTranscript {
		if err := f.recordTranscript(id, s); err != nil {
			return err
		}
	}
	if len(s.Notices) > 0 {
		dir := filepath.Join(f.root, "data", "gx", "sessions", id)
		meta, err := sessions.ReadMeta(dir)
		if err != nil {
			return err
		}
		// The fake agent has no composer marker, so the first prompt already raised that notice.
		meta.Notices = slices.Clone(s.Notices)
		if err := sessions.WriteMeta(dir, meta); err != nil {
			return err
		}
	}
	if s.FixOf != "" || s.Model != "" || s.Effort != "" || s.Next != "" {
		dir := f.sessionDir(id)
		meta, err := sessions.ReadMeta(dir)
		if err != nil {
			return err
		}
		meta.FixOf = cmp.Or(s.FixOf, meta.FixOf)
		meta.Model = cmp.Or(s.Model, meta.Model)
		meta.Effort = cmp.Or(s.Effort, meta.Effort)
		if s.Next != "" {
			meta.NextPrompt = &wire.NextPrompt{Text: s.Next, Held: s.NextHeld}
			if s.NextImage {
				meta.NextPrompt.Images = []string{queuedImageID}
				if err := saveQueuedImage(dir); err != nil {
					return err
				}
			}
			if s.NextAttached {
				if err := imageseed.Queue(dir, meta.NextPrompt); err != nil {
					return err
				}
			}
		}
		if err := sessions.WriteMeta(dir, meta); err != nil {
			return err
		}
	}
	if s.Flow != "" {
		dir := filepath.Join(f.root, "data", "gx", "sessions", id)
		meta, err := sessions.ReadMeta(dir)
		if err != nil {
			return err
		}
		meta.Flow, meta.FlowKey = tickets.Flow(s.Flow), s.Project
		if err := sessions.WriteMeta(dir, meta); err != nil {
			return err
		}
	}
	if s.ImageSet != "" {
		return f.seedImageMessages(id, s.Harness, imageseed.Sets[s.ImageSet])
	}
	if s.Interrupted {
		return f.seedInterrupted(id, s.Harness)
	}
	if s.HostFilesChat {
		return f.seedHostFilesChat(id, s.Harness)
	}
	if s.HostFilesSecond {
		return f.seedHostFilesSecondChat(id, s.Harness)
	}
	if s.BgSeed == nil {
		return nil
	}
	if err := f.seedBgProgress(id, s); err != nil || !s.FinishAfterSeed {
		return err
	}
	if err := sendControl(agentfake.Control{Action: agentfake.ActionFinish}); err != nil {
		return err
	}
	// A Design raises the Grilling Actionable; a plain Chat only shows the round's cards.
	return f.waitFor(id, "an idle session waiting on a Grilling round", func(si wire.SessionInfo, c wire.SessionChatResponse) bool {
		return si.Status.State == wire.SessionIdle && (si.Actionable.Grilling || idleWithGrillingRound(si, c))
	})
}

// runAsSession runs each gx command as the agent of session id.
func (f sessionSeeder) runAsSession(id string, commands ...[]string) error {
	for _, args := range commands {
		args = slices.Clone(args)
		for i := range args {
			args[i] = strings.ReplaceAll(args[i], "$"+holder.AgentSessionEnv, id)
		}
		cmd := exec.Command(f.gx, args...)
		cmd.Env = append(slices.Clone(f.env), holder.AgentSessionEnv+"="+id)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("gx %s as %s: %w\n%s", strings.Join(args, " "), id, err, out)
		}
	}
	return nil
}

// recordTranscript notes the Claude session's transcript path under its Key, and
// removes the file for a NoTranscript session.
func (f sessionSeeder) recordTranscript(id string, s sessionSpec) error {
	var path string
	var err error
	if s.Harness == "codex" {
		path, err = f.chatFilePath(id, s.Harness)
	} else {
		path, err = f.claudeTranscriptPath(id)
	}
	if err != nil {
		return err
	}
	if s.Key != "" {
		f.setKeyedTranscript(s.Key, path)
	}
	if s.NoTranscript && s.BgSeed == nil {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func (f sessionSeeder) claudeTranscriptPath(id string) (string, error) {
	raw, err := coreseed.RunGx(f.gx, f.env, "", []string{"agents", "chat", id, "--json"})
	if err != nil {
		return "", fmt.Errorf("chat %s: %w\n%s", id, err, raw)
	}
	var chat wire.SessionChatResponse
	if err := json.Unmarshal(raw, &chat); err != nil || chat.ConversationID == "" {
		return "", fmt.Errorf("session %s has no conversation id in %s", id, raw)
	}
	list, err := apiclient.New(server.SocketPath(f.stateD)).Sessions.List(context.Background())
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(list, func(x wire.SessionInfo) bool { return x.ID == id })
	if i < 0 {
		return "", fmt.Errorf("session %s is not listed", id)
	}
	return transcript.PathIn(filepath.Join(f.root, "home"), list[i].Dir, chat.ConversationID), nil
}

func (f sessionSeeder) sessionDir(id string) string {
	return filepath.Join(f.root, "data", "gx", "sessions", id)
}

// waitTurn waits until ready holds and, when endsTurn, the fake's own turn is
// over (the server's Idle can predate it). A timeout always names the fake's
// pid-file status and the agent reply count.
func (f sessionSeeder) waitTurn(id, what string, endsTurn bool, ready func(wire.SessionInfo, wire.SessionChatResponse) bool) error {
	var last wire.SessionChatResponse
	err := f.waitFor(id, what, func(si wire.SessionInfo, chat wire.SessionChatResponse) bool {
		last = chat
		return ready(si, chat) && (!endsTurn || agentfake.TurnEndedIn(f.env, f.sessionDir(id), agentReplies(chat)) == nil)
	})
	if err != nil {
		return agentfake.TurnTimeoutIn(err, f.env, f.sessionDir(id), agentReplies(last))
	}
	return nil
}

func agentReplies(chat wire.SessionChatResponse) int {
	return len(slices.DeleteFunc(slices.Clone(chat.Messages), func(m wire.SessionChatMessage) bool { return m.Role != transcript.ChatRoleAgent }))
}

// controlSender sends a control to the fake of session id. The fake's control
// FIFO is named by its conversation id, not gx's session id, so each call reads
// the id from the session's meta.
func (f sessionSeeder) controlSender(id, harness string) func(agentfake.Control) error {
	return func(c agentfake.Control) error {
		if harness == "codex" {
			return f.sendCodexControl(id, c)
		}
		conv, err := f.conversationID(id)
		if err != nil {
			return err
		}
		return agentfake.SendTUIControl(filepath.Join(f.root, "home"), conv, c)
	}
}

// sendCodexControl re-reads the meta until its id has a running fake: the fake
// Codex picks its own id, so the meta first holds a placeholder that never gets
// a FIFO.
func (f sessionSeeder) sendCodexControl(id string, c agentfake.Control) error {
	var path string
	err := agentfake.SendControlWhenReady(func() (string, bool) {
		m, err := sessions.ReadMeta(f.sessionDir(id))
		if err != nil || m.ConversationID == "" {
			return path, false
		}
		dir := agentfake.TestDir(m.ConversationID)
		path = filepath.Join(dir, m.ConversationID+".ctl")
		// The ready file outlives the program; the FIFO does not.
		_, readyErr := os.Stat(agentfake.ProgramReadyPath(dir, m.ConversationID))
		_, ctlErr := os.Stat(path)
		return path, readyErr == nil && ctlErr == nil
	}, c)
	if err != nil {
		return fmt.Errorf("session %s: %w", id, err)
	}
	return nil
}

// conversationID reads the session's conversation id from its meta, which is
// also the fake's id. The id can change after the first report, so each call
// reads it again, and an empty one is waited for.
func (f sessionSeeder) conversationID(id string) (string, error) {
	dir := f.sessionDir(id)
	for deadline := time.Now().Add(sessionWaitTimeout); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		if m, err := sessions.ReadMeta(dir); err == nil && m.ConversationID != "" {
			return m.ConversationID, nil
		}
	}
	return "", fmt.Errorf("session %s: no conversation id in its meta", id)
}

// prompt sends text to the session. The server's status lags the fake's turn,
// so under load it can still report "working" after the reply landed; a
// session-not-idle refusal is retried until the session settles.
func (f sessionSeeder) prompt(id, text string) error {
	deadline := time.Now().Add(sessionWaitTimeout)
	for {
		out, err := coreseed.RunGx(f.gx, f.env, "", []string{"agents", "prompt", id, text})
		if err == nil {
			return nil
		}
		if !strings.Contains(string(out), "session-not-idle") || time.Now().After(deadline) {
			return fmt.Errorf("prompt %s: %w\n%s", id, err, out)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// promptAgain sends text as another chat turn and waits for its reply.
func (f sessionSeeder) promptAgain(id, text string) error {
	var before wire.SessionChatResponse
	if out, err := coreseed.RunGx(f.gx, f.env, "", []string{"agents", "chat", id, "--json"}); err == nil {
		_ = json.Unmarshal(out, &before)
	}
	// The control travels on its own FIFO; give it time to land before the turn.
	time.Sleep(300 * time.Millisecond)
	if err := f.prompt(id, text); err != nil {
		return err
	}
	return f.waitTurn(id, "a reply to "+text, true, func(si wire.SessionInfo, chat wire.SessionChatResponse) bool {
		return si.Status.State == wire.SessionIdle && agentReplies(chat) > agentReplies(before)
	})
}

// deliverStep sends the control, then the prompt, and waits for the delivery card.
// The prompt command may fail or wait out the grace while the card forms, so
// its result is not read: the session's Actionable is the proof.
func (f sessionSeeder) deliverStep(id string, d spec.DeliverStep, sendControl func(agentfake.Control) error) error {
	if err := sendControl(agentfake.Control{Action: d.Action}); err != nil {
		return err
	}
	// The control travels on its own FIFO; give it time to land before the send.
	time.Sleep(300 * time.Millisecond)
	_ = f.prompt(id, d.Prompt)
	return f.waitFor(id, "the "+d.Kind+" delivery card", func(si wire.SessionInfo, _ wire.SessionChatResponse) bool {
		return si.Actionable.Kind == d.Kind
	})
}

// runCommandStep sends one "/" command and waits until the chat shows it (and
// its output entry, when the step has output).
func (f sessionSeeder) runCommandStep(id string, st commandStep, sendControl func(agentfake.Control) error) error {
	if st.Turn {
		return f.promptAgain(id, st.Prompt)
	}
	if st.Output != nil {
		if err := sendControl(agentfake.Control{Action: agentfake.ActionCommandOutput, Message: *st.Output}); err != nil {
			return err
		}
		// The control travels on its own FIFO; give it time to land.
		time.Sleep(300 * time.Millisecond)
	}
	if st.Control != nil {
		if err := sendControl(*st.Control); err != nil {
			return err
		}
		time.Sleep(300 * time.Millisecond)
	}
	if st.Blocks {
		return f.prompt(id, st.Prompt)
	}
	count := func(chat wire.SessionChatResponse, kind string) int {
		return len(slices.DeleteFunc(slices.Clone(chat.Messages), func(m wire.SessionChatMessage) bool {
			return m.Kind != kind || (kind == transcript.ChatKindCommand && m.Text != st.Prompt)
		}))
	}
	var before wire.SessionChatResponse
	if out, err := coreseed.RunGx(f.gx, f.env, "", []string{"agents", "chat", id, "--json"}); err == nil {
		_ = json.Unmarshal(out, &before)
	}
	if err := f.prompt(id, st.Prompt); err != nil {
		return err
	}
	wantOutput := st.Output != nil && strings.TrimSpace(*st.Output) != ""
	return f.waitFor(id, "the "+st.Prompt+" entries", func(si wire.SessionInfo, chat wire.SessionChatResponse) bool {
		return si.Status.State == wire.SessionIdle &&
			count(chat, transcript.ChatKindCommand) > count(before, transcript.ChatKindCommand) &&
			(!wantOutput || count(chat, transcript.ChatKindOutput) > count(before, transcript.ChatKindOutput))
	})
}

// repoDir is the repo root the project's sessions run in.
func (f sessionSeeder) repoDir(sc scenario, project string) string {
	if f.hostFiles != nil {
		return f.hostFiles.Repo
	}
	if slices.Contains(sc.OwnRepos, project) {
		return filepath.Join(f.root, project+"-repo")
	}
	return filepath.Join(f.root, "repo")
}

// waitFor polls the session until ok accepts its list row and chat.
func (f sessionSeeder) waitFor(id, what string, ok func(wire.SessionInfo, wire.SessionChatResponse) bool) error {
	// In-process calls: this loop runs for every seeded session, and a spawned
	// gx per poll dominated the scenario's start-up.
	cl := apiclient.New(server.SocketPath(f.stateD))
	for deadline := time.Now().Add(sessionWaitTimeout); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		ctx := context.Background()
		list, err := cl.Sessions.List(ctx)
		if err != nil {
			continue
		}
		i := slices.IndexFunc(list, func(si wire.SessionInfo) bool { return si.ID == id })
		if i < 0 {
			continue
		}
		chat, _ := cl.Sessions.Chat(ctx, id)
		if ok(list[i], chat) {
			return nil
		}
	}
	return fmt.Errorf("session %s never reached %s%s", id, what, holderdiag.StartFailureState(f.root, id))
}

// createSession starts a session in dir and returns its id. The harness is
// Claude when empty.
func (f sessionSeeder) createSession(project, dir, prompt, harness, ticket string, extra ...string) (string, error) {
	args := append([]string{"agents", "create", "--project", project, "--dir", dir, "--json"}, extra...)
	if ticket != "" {
		args = append(args, "--ticket", ticket)
	}
	if prompt != "" {
		args = append(args, "--prompt", prompt)
	}
	if harness != "" {
		args = append(args, "--harness", harness)
	}
	out, err := coreseed.RunGx(f.gx, f.env, "", args)
	if err != nil {
		return "", fmt.Errorf("create session in %s: %w\n%s%s", project, err, out, holderdiag.StartFailureState(f.root, ""))
	}
	var res struct {
		Session struct {
			ID string `json:"id"`
		} `json:"session"`
	}
	if err := json.Unmarshal(out, &res); err != nil || res.Session.ID == "" {
		return "", fmt.Errorf("create session in %s: no session id in %s", project, out)
	}
	return res.Session.ID, nil
}
