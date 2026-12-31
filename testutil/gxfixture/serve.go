package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/server/scratchpad"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/migratefail"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/gxfixture/coreseed"
	"github.com/elentok/gx/testutil/gxfixture/draftseed"
	"github.com/elentok/gx/testutil/gxfixture/fixturectl"
	"github.com/elentok/gx/testutil/gxfixture/lifetime"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/gxfixture/serverenv"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/testutil/gxfixture/storeseed"
	"github.com/elentok/gx/testutil/gxfixture/websignin"
)

// runningServer is the started gx server and what the web login gave the caller.
type runningServer struct {
	cmd      *exec.Cmd
	exited   chan error
	logPath  string
	logFile  *os.File
	webURL   string
	in       websignin.SignIn
	password string
}

// seeded holds the paths and maps that post-start seeding hands to the output.
type seeded struct {
	agentTranscript  string
	checkWaitingFile string
	outsideTreePID   int
	transcripts      map[string]string
	worktreeDiff     *output.WorktreeDiffOutput
}

// startServer launches `gx server` with its output in the log file. The caller closes
// logFile and shuts the server down.
func (f *fixture) startServer(ctx context.Context, sc scenario) (*runningServer, error) {
	rs := &runningServer{cmd: exec.Command(f.gx, "server"), logPath: filepath.Join(f.root, "server.out")}
	rs.cmd.Env = f.env
	logFile, err := os.Create(rs.logPath)
	if err != nil {
		return nil, err
	}
	rs.logFile = logFile
	rs.cmd.Stdout, rs.cmd.Stderr = logFile, logFile
	if sc.DevBuild {
		if err := writeDevBuildServerScript(f); err != nil {
			return rs, err
		}
	}
	if err := serverenv.Write(f.root, f.env); err != nil {
		return rs, err
	}
	if err := rs.cmd.Start(); err != nil {
		return rs, err
	}
	if sc.Migrate || sc.ServerControl {
		if err := f.writeServerControl(rs.cmd.Process.Pid, rs.logPath); err != nil {
			_ = rs.cmd.Process.Kill()
			return rs, err
		}
	}
	rs.exited = make(chan error, 1)
	go func() {
		defer close(rs.exited)
		err := rs.cmd.Wait()
		select {
		case rs.exited <- err:
		case <-ctx.Done():
		}
	}()
	return rs, nil
}

// loginWeb waits for the server and seeds the web login the scenario asks for.
func (f *fixture) loginWeb(ctx context.Context, sc scenario, rs *runningServer) error {
	webURL, setupCode, err := f.waitReady(ctx, rs.exited)
	if err != nil {
		return fmt.Errorf("%w\n%s", err, f.serverOutput())
	}
	rs.webURL = webURL
	if sc.Web != webSetupPending {
		if rs.in, err = websignin.Setup(f.stateD, webURL, setupCode); err != nil {
			return fmt.Errorf("web setup: %w\n%s", err, f.serverOutput())
		}
		rs.password = websignin.Password
	}
	if sc.Web == webSignedOut {
		rs.in.CookieName, rs.in.Cookie = "", ""
	}
	return nil
}

// queueAdd queues one ticket, with its scenario agent if any, through the CLI.
func (f *fixture) queueAdd(sc scenario, addr string) error {
	args := []string{"server", "queue", "add", addr}
	if agent := sc.QueueAgents[addr]; agent != "" {
		args = append(args, "--agent", agent)
	}
	if out, err := coreseed.RunGx(f.gx, f.env, "", args); err != nil {
		return fmt.Errorf("queue %s: %w\n%s", addr, err, out)
	}
	return nil
}

func (f *fixture) queueAll(ctx context.Context, sc scenario) error {
	for _, addr := range sc.Queue {
		// A held migration holds the queue verb too; it finishes once the hold is released.
		if sc.MigrateHold {
			args := []string{"server", "queue", "add", addr}
			if agent := sc.QueueAgents[addr]; agent != "" {
				args = append(args, "--agent", agent)
			}
			cmd := exec.CommandContext(ctx, f.gx, args...)
			cmd.Env = f.env
			if err := cmd.Start(); err != nil {
				return fmt.Errorf("queue %s: %w", addr, err)
			}
			go func() { _ = cmd.Wait() }()
			continue
		}
		if err := f.queueAdd(sc, addr); err != nil {
			return err
		}
	}
	return nil
}

// workFixAgent makes the Fix agent of session id read Working. The fake's
// control FIFO is named by the session's conversation id, so only this
// session's fake is armed; then it types a slash prompt and the armed fake
// answers with a turn that never ends. The server refuses the prompt until
// the agent is Idle, so the whole step is retried.
func workFixAgent(ctx context.Context, root string, cl *apiclient.Client, id string) error {
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		tr, err := cl.Sessions.Transcript(ctx, id)
		if err != nil {
			return err
		}
		// Until the fake starts its FIFO is missing; the loop retries.
		p := agentfake.TUIControlPath(filepath.Join(root, "home"), tr.ConversationID)
		if _, err := os.Stat(p); err != nil {
			continue
		}
		if err := agentfake.SendControl(p, agentfake.Control{Action: agentfake.ActionBusy}); err != nil {
			return err
		}
		// The armed fake may already have taken the server's own launch prompt as
		// the turn that never ends; then it is Working and the prompt is refused.
		working, err := sessionWorking(ctx, cl, id)
		if err != nil || working {
			return err
		}
		if _, err := cl.Sessions.Prompt(ctx, wire.SessionPromptRequest{ID: id, Text: "/keep-working"}); err != nil {
			return err
		}
		if working, err = sessionWorking(ctx, cl, id); err != nil || working {
			return err
		}
	}
	return fmt.Errorf("session %s never read Working", id)
}

func sessionWorking(ctx context.Context, cl *apiclient.Client, id string) (bool, error) {
	list, err := cl.Sessions.List(ctx)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(list, func(si wire.SessionInfo) bool {
		return si.ID == id && si.Status.State == wire.SessionWorking
	}), nil
}

// startFixAgents starts the scenario's Fix agents through the API: one per
// FixAgents ticket, and the project-level one for a recorded failed migration.
func (f *fixture) startFixAgents(ctx context.Context, sc scenario) error {
	cl := apiclient.New(server.SocketPath(f.stateD))
	reqs := make([]wire.FixAgentRequest, 0, len(sc.FixAgents)+1)
	for _, addr := range sc.FixAgents {
		reqs = append(reqs, wire.FixAgentRequest{Address: addr})
	}
	if sc.FailedMigration != "" {
		if err := migratefail.Record(f.stateD, sc.FailedMigration, "fixture migration failed"); err != nil {
			return fmt.Errorf("record failed migration: %w", err)
		}
		reqs = append(reqs, wire.FixAgentRequest{Project: sc.FailedMigration})
	}
	for _, req := range reqs {
		res, err := cl.Sessions.FixAgent(ctx, req)
		if err != nil {
			return fmt.Errorf("fix agent %v: %w", req, err)
		}
		if res.Refused {
			return fmt.Errorf("fix agent %v refused: %s", req, res.Message)
		}
		if !slices.Contains(sc.WorkingFixAgents, req.Address) {
			continue
		}
		if err := workFixAgent(ctx, f.root, cl, res.Session.ID); err != nil {
			return fmt.Errorf("work fix agent %s: %w", req.Address, err)
		}
	}
	for addr, slug := range sc.DoneAfterFixAgents {
		project, rest, _ := strings.Cut(addr, ":")
		epicName, id, _ := strings.Cut(rest, "/")
		if err := servertest.WriteTicketFile(f.store, project, epicName, id, slug, servertest.TicketOpts{Status: "done"}); err != nil {
			return fmt.Errorf("finish %s: %w", addr, err)
		}
	}
	return nil
}

// queueAfterUsage queues the tickets that wait for the server's first usage sample.
func (f *fixture) queueAfterUsage(sc scenario) error {
	sampleFile := "usage-sample.json"
	if sc.CodexUsage {
		sampleFile = "usage-sample-codex.json"
	}
	sample := filepath.Join(f.root, "state", "gx", sampleFile)
	deadline := time.Now().Add(30 * time.Second)
	for _, err := os.Stat(sample); err != nil; _, err = os.Stat(sample) {
		if time.Now().After(deadline) {
			return fmt.Errorf("no usage sample at %s", sample)
		}
		time.Sleep(100 * time.Millisecond)
	}
	for _, addr := range sc.QueueAfterUsage {
		if err := f.queueAdd(sc, addr); err != nil {
			return err
		}
	}
	return nil
}

// seedAfterStart seeds what needs the running server: queue, agents, sessions and designs.
func (f *fixture) seedAfterStart(ctx context.Context, o opts, sc scenario, rs *runningServer) (s seeded, err error) {
	// The earlier run goes first so no held worker holds its slot.
	for _, addr := range sc.RanOnClaude {
		if err := storeseed.SeedRanOnClaude(f.store, f.root, addr); err != nil {
			return s, err
		}
	}
	// --hold freezes every worker as running until the caller removes the hold file.
	if o.hold || sc.Hold {
		if err := os.WriteFile(f.hold, nil, 0o644); err != nil {
			return s, err
		}
	}
	if !sc.QueueAfterSessions {
		if err := f.queueAll(ctx, sc); err != nil {
			return s, err
		}
	}
	if err := runSteps(f, sc.Steps); err != nil {
		return s, err
	}
	if err := draftseed.Late(ctx, f.stateD, sc.Drafts); err != nil {
		return s, err
	}
	if err := draftseed.Chat(ctx, f.stateD, sc.ChatDrafts); err != nil {
		return s, err
	}
	if sc.Scratchpad != "" {
		if _, err := scratchpad.New(f.stateD).Save(ops.ScratchpadSaveRequest{Text: sc.Scratchpad}); err != nil {
			return s, err
		}
	}
	if err := f.startFixAgents(ctx, sc); err != nil {
		return s, err
	}
	if len(sc.QueueAfterUsage) > 0 {
		if err := f.queueAfterUsage(sc); err != nil {
			return s, err
		}
	}
	if sc.AgentProcs {
		if err := f.tieAgentProcesses(ctx); err != nil {
			return s, err
		}
	}
	if sc.OutsideTree > 0 {
		// Started by the fixture, not the server, so no agent's tree holds it.
		if s.outsideTreePID, err = agentfake.SpawnDescendants(sc.OutsideTree, 1); err != nil {
			return s, err
		}
	}
	if sc.Spend {
		if s.agentTranscript, err = f.agentTranscript(ctx); err != nil {
			return s, err
		}
	}
	if sc.CheckWaiting {
		if s.checkWaitingFile, err = writeCheckWaiting(ctx, f); err != nil {
			return s, err
		}
	}
	if err := sessionsOf(f).seedSessions(sc); err != nil {
		return s, err
	}
	if sc.QueueAfterSessions && sc.ClaudeLoginBlock == nil {
		if err := f.queueAll(ctx, sc); err != nil {
			return s, err
		}
	}
	if err := runSteps(f, sc.StepsAfterSessions); err != nil {
		return s, err
	}
	if err := f.seedDesigns(ctx, sc); err != nil {
		return s, err
	}
	if b := sc.ClaudeLoginBlock; b != nil {
		if err := fixturectl.BlockClaudeLogin(ctx, server.SocketPath(f.stateD), *spec.ClaudeLoginOutput(f.root), *b); err != nil {
			return s, err
		}
		if err := f.queueAll(ctx, sc); err != nil {
			return s, err
		}
	}
	if sc.TokenPoll {
		if s.transcripts, err = f.liveTranscripts(ctx); err != nil {
			return s, err
		}
	}
	if len(f.keyedTranscripts) > 0 {
		s.transcripts = maps.Clone(f.keyedTranscripts)
	}
	if sc.PostStart != nil {
		s.worktreeDiff, err = sc.PostStart(output.PostStartEnv{
			Root: f.root, Repo: filepath.Join(f.root, "repo"), Store: f.store, StateDir: f.stateD, Git: f.git, WebURL: rs.webURL,
			Gx:   func(dir string, args ...string) ([]byte, error) { return coreseed.RunGx(f.gx, f.env, dir, args) },
			Star: func(key string) error { return websignin.Star(f.stateD, rs.webURL, rs.in, key) },
		}.WithClient(ctx, apiclient.New(server.SocketPath(f.stateD))))
		if err != nil {
			return s, fmt.Errorf("post-start: %w", err)
		}
	}
	return s, nil
}

func runSteps(f *fixture, steps [][]string) error {
	for _, args := range steps {
		if out, err := coreseed.RunGx(f.gx, f.env, "", args); err != nil {
			return fmt.Errorf("gx %s: %w\n%s", strings.Join(args, " "), err, out)
		}
	}
	return nil
}

// seedDesigns makes the plain, opened and linked design sessions.
func (f *fixture) seedDesigns(ctx context.Context, sc scenario) error {
	// Plain sessions are made before openDesigns, which then starts the newer
	// run, but linked after it: a map with a live design session makes `designs
	// open` return that one instead of starting another.
	plain := make(map[string]string)
	for _, addr := range sc.LinkedDesigns {
		id, err := sessionsOf(f).createSession(project, filepath.Join(f.root, "repo"), "hello", "", "")
		if err != nil {
			return err
		}
		plain[addr] = id
	}
	for _, addr := range sc.OpenDesigns {
		if err := f.openDesign(ctx, sc, addr); err != nil {
			return err
		}
	}
	for addr, id := range plain {
		if err := f.linkSession(id, addr); err != nil {
			return err
		}
	}
	return nil
}

func (f *fixture) openDesign(ctx context.Context, sc scenario, addr string) error {
	out, err := coreseed.RunGx(f.gx, f.env, "", []string{"designs", "open", addr, "--json"})
	if err != nil {
		return fmt.Errorf("open design %s: %w\n%s", addr, err, out)
	}
	var res wire.SessionResult
	if err := json.Unmarshal(out, &res); err != nil || res.Session == nil {
		return fmt.Errorf("open design %s: no session in %s", addr, out)
	}
	// The step moves while the opening turn still runs, so that turn's end finds the map past its
	// step and the handoff fires. After the wait the run end would already be behind it.
	if step, ok := sc.AdvanceSteps[addr]; ok {
		if out, err := coreseed.RunGx(f.gx, f.env, "", []string{"tickets", "set", addr, "--design-step", step}); err != nil {
			return fmt.Errorf("advance %s to %s: %w\n%s", addr, step, err, out)
		}
	}
	// The opening prompt is still running when `designs open` returns. A control the test sends
	// meanwhile (Block) is overwritten when that turn ends.
	seeder := sessionsOf(f)
	id := res.Session.ID
	if sc.ClaudeLogin {
		// The fixture sends another prompt, so wait for the opening reply and the fake's turn end.
		err = seeder.waitTurn(id, "idle after its opening Grilling round", true, idleWithGrillingRound)
	} else {
		// Idle shows before the opening prompt is sent. A seed appends to the transcript, so it
		// also needs the turn's reply; a held turn never ends.
		endsTurn := sc.DesignSeeds[addr] != nil && !sc.DesignHold
		err = seeder.waitTurn(id, "past its opening turn", endsTurn, func(si wire.SessionInfo, _ wire.SessionChatResponse) bool {
			return si.Status.State != wire.SessionStarting && (sc.DesignHold || si.Status.State != wire.SessionWorking)
		})
	}
	if err != nil {
		return fmt.Errorf("open design %s: %w", addr, err)
	}
	if slices.Contains(sc.AutoAdvanceOff, addr) {
		// Not the CLI verb: its on|off arg validation rejects the session id.
		if res, err := apiclient.New(server.SocketPath(f.stateD)).Sessions.SetAutoAdvance(ctx, id, false); err != nil || res.Refused {
			return fmt.Errorf("auto-advance off for %s: %v %+v", addr, err, res)
		}
	}
	if seed := sc.DesignSeeds[addr]; seed != nil {
		if err := seeder.seedBgProgress(id, spec.SessionSpec{BgSeed: seed}); err != nil {
			return fmt.Errorf("seed usage of %s: %w", addr, err)
		}
	}
	return nil
}

func idleWithGrillingRound(si wire.SessionInfo, chat wire.SessionChatResponse) bool {
	return si.Status.State == wire.SessionIdle && slices.ContainsFunc(chat.Questions, func(card wire.QuestionCard) bool {
		return card.Source == wire.CardSourceRound
	})
}

// buildOutput assembles what the fixture prints.
func (f *fixture) buildOutput(sc scenario, rs *runningServer, s seeded, now time.Time) output.Output {
	res := output.Output{SeededAt: now, WebURL: rs.webURL, CookieName: rs.in.CookieName, Cookie: rs.in.Cookie, Password: rs.password, TOTPSecret: rs.in.TOTPSecret, TOTPStep: rs.in.TOTPStep, StateDir: f.stateD, Socket: server.SocketPath(f.stateD), HoldFile: f.hold, Env: f.cliEnv, Gx: f.gx, DiskDir: f.diskDir(), HealthDir: f.healthDir(), LogFile: rs.logPath, AgentTranscript: s.agentTranscript, CheckWaitingFile: s.checkWaitingFile, OutsideTreePID: s.outsideTreePID}
	if sc.RateLimitFromUsage {
		res.RateLimitReleaseFile = f.rateLimitReleaseFile()
	}
	if sc.HoldLateFinishScan {
		res.LateFinishScanHoldFile = f.lateFinishScanHold()
	}
	f.addScenarioOutput(&res, sc, s.transcripts)
	res.WorktreeDiff = s.worktreeDiff
	return res
}

func printOutput(o opts, res output.Output) error {
	if o.shellEnv {
		fmt.Print(res.ShellEnv())
		return nil
	}
	out, err := json.Marshal(res)
	if err != nil {
		return err
	}
	fmt.Println(string(out))
	return nil
}

// waitForEnd blocks until ctx ends: the fixture is told to stop, its parent dies
// or the TTL passes. A server that exits on its own is an error unless the
// scenario stops it itself.
func (f *fixture) waitForEnd(ctx context.Context, sc scenario, exited <-chan error) error {
	select {
	case <-ctx.Done():
	case err := <-exited:
		// A migrate scenario's flow kills and starts the server itself (migrate.go);
		// a cache-gate flow stops it to run gx brief go-clean-cache without one.
		if sc.Restart == nil && !sc.Migrate && !sc.ServerControl && !sc.FakeGo && !sc.ServerStops {
			why := fmt.Sprint(err)
			// Status 0 does not tell a restart from a stop.
			if err == nil {
				why = "by itself with status 0, as on a restart or a stop, but the scenario declares neither:" +
					" set Restart (a restart spec with StartsUp: true brings the server back) for a restart," +
					" or ServerStops or ServerControl for a flow that stops and starts the server itself"
			}
			return fmt.Errorf("server exited: %s\n%s", why, f.serverOutput())
		}
		f.restarted = true
		<-ctx.Done()
	}
	fmt.Fprintln(os.Stderr, "gxfixture: stopping:", lifetime.EndReason("", context.Cause(ctx), lifetime.TTL))
	return nil
}

// runShutdown joins the shutdown error onto err.
func (f *fixture) runShutdown(err *error, rs *runningServer) {
	*err = errors.Join(*err, f.shutdown(rs.cmd, rs.exited))
}
