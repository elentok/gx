// Command gxfixture starts one fresh, isolated gx server for a named scenario
// and prints, as one line of JSON, how to reach it. It stops on SIGTERM and
// removes everything it made. It also stops when its parent process dies or
// after two hours, and it runs the server with OS notifications off. It never reads or writes the real HOME, config
// or state: the server and every CLI verb run in a temp HOME and temp XDG dirs.
// When a ready fixture ends it first prints one `gxfixture:` line to stderr
// naming why: the signal, a stop request, a gone parent or the lifetime limit.
//
//	gxfixture [--web-build | --gx <gx binary>] [--fakeclaude <binary>] [--fakecodex <binary>] [--prebuilt-fakecodex <binary>] [--auto-advance-delay <duration>] [--command-list-age <duration>] [--stall-threshold <duration>] <scenario>
//
// --auto-advance-delay shortens the server's run-end countdown (default 10s).
// --command-list-age sets how long the server serves a command list from its cache (GX_COMMAND_LIST_AGE).
// --stall-threshold shortens how long a Working session's transcript may stay untouched before it counts as stalled (default 15m).
// --shape <fresh|stale|past-reset|one-window> picks the seeded limits state of the limits scenario (default fresh).
// --shape <fresh|no-number|fail-claude|fail-both|no-codex|plus|hang|high> picks the seeded limits and the reading fakes' answers of the limits-timed scenario (default fresh).
// --shape <low|hold|past-reset|no-period|no-limit|refused|history> picks the gateway's Spend limit text of the spend-limit scenario (default low).
// --shape <normal|short|empty> picks the seeded budget ledger of the spend scenario (default normal).
// --shape <menu|few-days|stale|past-reset|stats|stats-page> picks the seeded limit history of the limit-burn scenario (default menu).
// --shape <list|all-off|empty|page|paused|missing-project> picks the Schedules and Last runs of the schedules scenario (default list).
// --shape <full|empty> picks the one-offs of the one-offs-page scenario, or whether cleanup-list has quiet work (default full).
// --shape <board|empty|queued|run> picks the Follow-ups page of the judge scenario: ten open follow-ups (six in gx marked urgent) and five results, none, the Ready epic queued behind two running judges, or real text-driven judges over the demo, side and notes projects (default board).
// --shape <merged|running|unstamped|empty|missing-sha|pr|backfill|squashed|stacked> picks the Epic ranges and branches of the epic-diff scenario (default merged).
// --shape <two-blockers|blocker-not-queued|blocker-paused|picker-open|cycle-refusal|release> picks the Waiting epics and blockers of the epic-waiting scenario (default two-blockers).
// --shape <claude|single-task|subagent-with-inner-task|many|timed-out-shell|growing-output> picks the background tasks of the bg-progress scenario (default claude).
// --shape <claude|foreground-running|finished-handback|file-gone|stopped-no-handback|background-returned|nested|starting|finished-no-handback|string-background|file-call|parent-gone|exited|codex-starting|codex-child|codex-null-role|codex-compressed|codex-nested|codex-running-call> picks the subagents of the subagents scenario (default claude).
// --shape <all|multi|wide-long|screen> picks the held question of the option-preview scenario (default all).
// --shape <claude|codex> picks the harness of the claim-cards Design (default claude).
// --shape <writing|planning|question|failed|waiting|codex|published|split|main> picks the writer state of the ticket-writers Design (default writing).
// --shape <default|cases> picks the chats of the inline-images scenario: the four mock chats, or the naming forms (default default).
// --shape <running|off|installing|starting|down|no-checkout> picks the Dev mode state of the dev-mode scenario (default running).
// --shape <main-worktree|no-main-worktree> picks whether demo's trunk is checked out in the host-files scenario (default main-worktree).
// --shape <node-missing|skills-problem|failed-migration|new-version|stacked> picks the app notices of the app-notices scenario (default node-missing); new-version raises its one when the caller writes a build name to the build file in app_notices_dir (empty file: the real build). stacked starts logged out of Claude with a low disk, and the same build file adds the new version.
// --shape live of the cost-per-session scenario makes the server find the jumps itself and send them to the chat capture; --shape rest does that during a Break, so the messages wait.
// `gxfixture start [flags] <scenario>` returns when the fixture is ready and leaves it running, detached: it ends with
// the nearest claude or codex process above `start`, or after two hours. It prints no login secrets. Without --gx it builds a stale web UI first.
// `gxfixture stop <scenario|pid>` requests shutdown for a fixture from the same worktree. `gxfixture open <scenario|pid>` signs the worktree's playwright-cli session in to such a fixture and prints its session facts, without the login secrets. `--snapshot` adds the page snapshot.
// `gxfixture gx <scenario|pid> <gx arguments>` runs the fixture's gx with its server's env in its demo repo (fixturectl.Gx). `gxfixture replace-question` swaps a ticket's open question for a new one (fixturectl.ReplaceQuestion).
// --judge-usage <value> seeds a usage reading of the judge scenario before the server starts; repeatable.
// `gxfixture judge-usage <scenario|pid> <value>...` rewrites the named sources of such a running fixture;
// restart its server to read them.
// `gxfixture gh <scenario|pid> <action> [check]` changes the fake GitHub of a pr-flow fixture and polls the PR.
// --env prints `export` lines (see Output.ShellEnv) instead of the JSON, so a shell can source them.
// --config <dotted.key>=<json> sets a config key, e.g. --config server.web.foo=true; repeatable.
// --mock-dir <path> serves that directory over loopback HTTP and reports its base URL as mock_url.
//
// --help lists the flags and the scenarios.
//
// --fakecodex installs that executable as `codex` next to `claude`; without it codex is on PATH only
// in a scenario that needs it. --prebuilt-fakecodex saves that scenario the build of its fake codex,
// and never puts codex on PATH anywhere else.
// Every scenario has a fake `security` on PATH; --fakesecurity picks the binary.
//
// A binary left out is built with `go build -tags gxfixture` into the fixture's own temp dir, which
// needs the module as the working directory. So `go run ./testutil/gxfixture <scenario>` is the
// one-step build-and-start; nothing is shared with a sibling worktree's run.
package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/testutil/gxfixture/catalog"
	"github.com/elentok/gx/testutil/gxfixture/detach"
	"github.com/elentok/gx/testutil/gxfixture/epicwaiting"
	"github.com/elentok/gx/testutil/gxfixture/evidence"
	"github.com/elentok/gx/testutil/gxfixture/fakebin"
	"github.com/elentok/gx/testutil/gxfixture/fixturectl"
	"github.com/elentok/gx/testutil/gxfixture/lifetime"
	"github.com/elentok/gx/testutil/gxfixture/mockpage"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/testutil/gxfixture/spec/chatprogress"
	"github.com/elentok/gx/testutil/gxfixture/spec/costpersession"
	"github.com/elentok/gx/testutil/gxfixture/spec/epicdiff"
	"github.com/elentok/gx/testutil/gxfixture/spec/inlineimages"
	"github.com/elentok/gx/testutil/gxfixture/spec/judgeseed"
	"github.com/elentok/gx/testutil/gxfixture/spec/oneoffspage"
	"github.com/elentok/gx/testutil/gxfixture/spec/slicepages"
	"github.com/elentok/gx/testutil/gxfixture/spec/standalone"
	"github.com/elentok/gx/testutil/gxfixture/stableroot"
	"github.com/elentok/gx/testutil/gxfixture/usageseed"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "gxfixture:", err)
		os.Exit(1)
	}
}

func run(args []string) (err error) {
	// Read first: a parent that dies later changes it.
	parent, getppid := os.Getppid(), os.Getppid
	d := detach.FromEnv()
	if d != nil {
		parent, getppid = d.Starter, d.Getppid
	}
	o, err := parseArgs(args)
	if err != nil {
		return err
	}
	if o.help {
		fmt.Print(usage())
		return nil
	}
	// The sandbox breaks these four halfway: no browser crash log, a half-done
	// stop. The direct form works there.
	if os.Getenv("CODEX_SANDBOX") == "seatbelt" && (o.start || o.stop != "" || o.open != "" || o.gxTarget != "") {
		return errors.New("this command does not work inside the Codex sandbox; run it again with escalated permissions")
	}
	if o.start {
		return detach.Start(o.shellEnv, args[1:])
	}
	if o.stop != "" {
		return fixturectl.Stop(o.stop)
	}
	if o.envOf != "" {
		return fixturectl.Env(o.envOf, o.showSecrets)
	}
	if o.gxTarget != "" {
		return fixturectl.Gx(o.gxTarget, o.gxArgs)
	}
	if o.open != "" {
		return fixturectl.Open(o.open, o.snapshot, o.webkit)
	}
	if o.replaceQuestion != "" {
		return fixturectl.ReplaceQuestion(o.replaceQuestion, o.ticket)
	}
	if o.claude != nil {
		return fixturectl.Claude(o.claude[0], o.claude[1], o.claude[2])
	}
	if o.gh != nil {
		return fixturectl.GH(o.gh[0], o.gh[1], o.gh[2])
	}
	if o.add != nil {
		return fixturectl.Add(o.add)
	}
	if o.usageTarget != "" {
		return fixturectl.JudgeUsage(o.usageTarget, o.judgeUsage)
	}
	if err := checkBuildFlags(o); err != nil {
		return err
	}
	sc, ok := catalog.Scenarios[o.scenario]
	if !ok {
		return fmt.Errorf("unknown scenario %q; known: %s", o.scenario, strings.Join(catalog.Names(), ", "))
	}
	// Not a shaped scenario: its other shapes are spend-page's limit-burn ones,
	// which also name a "live".
	if o.scenario == "cost-per-session" && o.shape == "live" {
		sc, o.shape = costpersession.Live(), ""
	}
	if o.scenario == "cost-per-session" && o.shape == "rest" {
		sc, o.shape = costpersession.Rest(), ""
	}
	shape, err := checkShape(sc, o.shape)
	if err != nil {
		return err
	}
	if sc.SchedulesShaped {
		sc, _ = spec.SchedulesScenario(shape, time.Now())
	}
	if sc.OneOffsPageShaped {
		sc, _ = oneoffspage.OneOffsPageScenario(shape, time.Now())
	}
	if sc.JudgeShaped {
		sc, _ = judgeseed.Scenario(shape)
	}
	if sc.RestShaped {
		sc, _ = spec.RestScenario(shape)
	}
	if sc.ClaudeLoginShaped {
		sc, _ = spec.ClaudeLoginScenario(shape)
	}
	if sc.AppNoticesShaped {
		sc, _ = spec.AppNoticesScenario(shape)
	}
	if sc.EpicDiffShaped {
		sc, _ = epicdiff.EpicDiffScenario(shape)
	}
	if sc.EpicWaitingShaped {
		sc, _ = epicwaiting.Scenario(shape)
	}
	if sc.CleanupListShaped {
		sc = standalone.CleanupListScenario(shape)
	}
	if sc.SlicePagesShaped {
		sc, _ = slicepages.Scenario(shape)
	}
	if sc.ChatProgressShaped {
		sc, _ = chatprogress.Scenario(shape)
	}
	if sc.BgProgressShaped {
		var built bool
		if sc, built = spec.BgProgressScenario(shape); !built {
			return fmt.Errorf("bg-progress shape %q: shape not built yet", shape)
		}
	}
	if sc.SubagentsShaped {
		var built bool
		if sc, built = spec.SubagentsScenario(shape); !built {
			return fmt.Errorf("subagents shape %q: shape not built yet", shape)
		}
	}
	if sc.OptionPreviewShaped {
		sc, _ = catalog.OptionPreviewScenario(shape)
	}
	if sc.ChatQuestionsShaped {
		sc, _ = catalog.ChatQuestionsScenario(shape)
	}
	if sc.ClaimCardsShaped {
		sc, _ = catalog.ClaimCardsScenario(shape)
	}
	if sc.TicketWritersShaped {
		sc, _ = catalog.TicketWritersScenario(shape)
	}
	if sc.InlineImagesShaped {
		sc, _ = inlineimages.Scenario(shape)
	}
	if sc.SpendLimit {
		sc, _ = catalog.SpendLimitScenario(shape)
	}
	if sc.LimitBurn && shape == "live" {
		sc = limitBurnLive()
	}
	// Before anything is built, so a bad value costs nothing.
	judgeUsage, err := usageseed.Parse(o.judgeUsage)
	if err != nil {
		return err
	}

	// Caught from here on, so a Ctrl-C or kill ends the wait for the root, and
	// while building or seeding still unwinds through the removeAll below
	// instead of leaking the root.
	ctx, stop := lifetime.SignalContext()
	defer stop(nil)
	// The reader of our output may die with the parent. Caught, a write to the
	// broken pipe fails instead of killing the fixture before the removeAll.
	// Notify, not Ignore, so that children do not inherit it.
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)
	// Watched from here on, so building and seeding end with the parent too. Not
	// stop(): it would also restore the signals' default, which kills.
	ctx, end := context.WithCancelCause(ctx)
	defer end(nil)
	go func() {
		if life := lifetime.Watch(ctx, parent, getppid, lifetime.TTL, lifetime.ParentPoll); life != "" {
			if d != nil {
				d.ForceEndAfterLimit()
			}
			end(errors.New(lifetime.EndReason(life, nil, lifetime.TTL)))
		}
	}()
	stableBase := ""
	if o.stableRoot {
		stableBase = stableroot.Base
	}
	root, release, err := stableroot.Claim(ctx, stableBase, func() {
		fmt.Fprintln(os.Stderr, "gxfixture: waiting for the other --stable-root run to end")
	})
	if err != nil {
		return err
	}
	// Deferred first, so the root is gone before the next run can claim it.
	defer release()
	defer removeAll(root)
	defer func() { evidence.Save(root, o.evidenceDir) }()
	stopWatch, watchErr := fixturectl.WatchStop(ctx, root, func() { stop(lifetime.ErrStopRequest) })
	if watchErr == nil {
		defer stopWatch()
	}
	if d != nil {
		d.Root.Store(root)
	}
	removePid, err := fixturectl.WritePidFile(root, o.scenario, watchErr == nil, d != nil)
	if err != nil {
		return err
	}
	defer removePid()
	// d: only `start` builds a stale bundle unasked.
	if o.webBuild || d != nil && o.gx == "" {
		if err := fakebin.BuildWebIfStale("", o.webBuild, os.Stderr, ctx.Done()); err != nil {
			return err
		}
	}
	gxBin, binDir, codex, err := installBinaries(root, o, sc)
	if err != nil {
		return err
	}

	port, err := freePort()
	if err != nil {
		return err
	}
	// The one clock reading of the seeding path.
	now := time.Now()
	if sc.AtSeed != nil {
		sc = sc.AtSeed(now)
	}
	f := newFixture(root, gxBin, binDir, codex)
	f.judgeUsage = judgeUsage
	if err := f.applyScenarioEnv(o, sc); err != nil {
		return err
	}
	stopCapture, err := f.startChatCapture(&o, sc)
	if err != nil {
		return err
	}
	defer stopCapture()
	stopPush, err := startPushService(f, &o, sc)
	if err != nil {
		return err
	}
	defer stopPush()
	if err := f.prepareStore(sc, shape, port, o.configs, now); err != nil {
		return err
	}
	if o.hideCodex {
		if err := os.Remove(filepath.Join(binDir, "codex")); err != nil {
			return err
		}
	}
	if err := f.seedBeforeStart(sc, shape, now); err != nil {
		return err
	}

	rs, err := f.startServer(ctx, sc)
	if rs != nil {
		defer rs.logFile.Close()
	}
	if err != nil {
		return err
	}
	defer f.runShutdown(&err, rs)

	if err := f.loginWeb(ctx, sc, rs); err != nil {
		return err
	}
	s, err := f.seedAfterStart(ctx, o, sc, rs)
	if err != nil {
		return err
	}
	res := f.buildOutput(sc, rs, s, now)
	if res.Pages, err = output.LivePages(ctx, apiclient.New(server.SocketPath(f.stateD)), res.WebURL); err != nil {
		return err
	}
	for name, route := range sc.MockPages {
		res.Pages[name] = res.WebURL + route
	}
	stopStates, err := mockpage.ServeStates(res.Pages, root, sc.MockFiles)
	if err != nil {
		return err
	}
	defer stopStates()
	if o.mockDir != "" {
		stopMock, mockURL, err := mockpage.ServeDir(o.mockDir)
		if err != nil {
			return err
		}
		defer stopMock()
		res.MockURL = mockURL
	}
	// Before the print, so a caller that saw the output can `open` at once.
	if err := fixturectl.WriteOutput(root, res); err != nil {
		return err
	}
	if d != nil {
		err = d.Ready(res)
	} else {
		err = printOutput(o, res)
	}
	if err != nil {
		return err
	}
	return f.waitForEnd(ctx, sc, rs.exited)
}

type fixture struct {
	root, gx, hold, store, stateD string
	// env is what the server and its agents run with; cliEnv is the part a
	// CLI verb needs to reach the same server, which is all the output names.
	env, cliEnv []string
	// codex is true when the fake codex is on the fixture PATH.
	codex bool
	// spendDay is --now; empty means the real clock.
	spendDay string
	// judgeUsage is the parsed --judge-usage values.
	judgeUsage []usageseed.Value
	seedRecords
	// restarted is true once the server exited on a web restart: the fixture stays up
	// for the server that restart started, and stops that one at shutdown.
	restarted bool
	// chatCapture is the capture file of a chat-capture scenario; empty elsewhere.
	chatCapture string
	// awaitStartNotice: waitReady also waits for the start notice in chatCapture.
	awaitStartNotice bool
	// pushURL, pushControl and pushCapture are the fake push service of a PushService scenario.
	pushURL, pushControl, pushCapture string
	// devControl is the dev-mode scenario's fake pnpm control file; empty elsewhere.
	devControl string
	// hostFiles is the host-files scenario's printed paths; nil elsewhere.
	hostFiles   *output.HostFilesOutput
	limitsTimed *output.LimitsTimedOutput
}

// readyLimit and readyStep bound waitListening; tests shrink them.
var (
	readyLimit = 30 * time.Second
	readyStep  = 50 * time.Millisecond
)

// sleepOrDone waits step, or returns early with the server's exit error or
// ctx's error.
func sleepOrDone(ctx context.Context, exited <-chan error, step time.Duration) error {
	select {
	case err := <-exited:
		return fmt.Errorf("server exited before it answered: %v", err)
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(step):
		return nil
	}
}

// waitListening dials the unix socket until something accepts, the server
// exits, ctx ends or readyLimit passes.
func waitListening(ctx context.Context, socket string, exited <-chan error, deadline time.Time) error {
	for time.Now().Before(deadline) {
		select {
		case err := <-exited:
			return fmt.Errorf("server exited before it answered: %v", err)
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		if conn, err := net.DialTimeout("unix", socket, readyStep); err == nil {
			_ = conn.Close()
			return nil
		}
		if err := sleepOrDone(ctx, exited, readyStep); err != nil {
			return err
		}
	}
	return fmt.Errorf("server did not answer within %s", readyLimit)
}

// waitReady waits for the server socket, then reads the web URL and Setup code
// from the server's API. The Setup code appears once the web listener is up, so
// that read is retried briefly.
func (f *fixture) waitReady(ctx context.Context, exited <-chan error) (webURL, setupCode string, err error) {
	sock := server.SocketPath(f.stateD)
	deadline := time.Now().Add(readyLimit)
	if err := waitListening(ctx, sock, exited, deadline); err != nil {
		return "", "", err
	}
	cl := apiclient.New(sock)
	for time.Now().Before(deadline) {
		if h, herr := cl.Handshake(ctx); herr == nil && h.WebURL != "" {
			if wi, werr := cl.Web.Info(ctx); werr == nil && !wi.Refused && wi.SetupCode != "" {
				if !startNoticeSeen(ctx, f) {
					return "", "", fmt.Errorf("chat capture has no start notice within %s", readyLimit)
				}
				plain, _, _ := strings.Cut(h.WebURL, "?")
				return strings.TrimSuffix(plain, "/"), wi.SetupCode, nil
			}
		}
		if err := sleepOrDone(ctx, exited, readyStep); err != nil {
			return "", "", err
		}
	}
	return "", "", fmt.Errorf("server gave no web URL and Setup code within %s", readyLimit)
}

func (f *fixture) serverOutput() string {
	out, _ := os.ReadFile(filepath.Join(f.root, "server.out"))
	return string(out)
}
