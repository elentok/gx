package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/migrations"
	"github.com/elentok/gx/ralphloop/supervise"
	"github.com/elentok/gx/server/webauth"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/agentfake/codex"
	"github.com/elentok/gx/testutil/gxfixture/browsersession"
	"github.com/elentok/gx/testutil/gxfixture/checkseed"
	"github.com/elentok/gx/testutil/gxfixture/coreseed"
	"github.com/elentok/gx/testutil/gxfixture/devbuildseed"
	"github.com/elentok/gx/testutil/gxfixture/envvarsseed"
	"github.com/elentok/gx/testutil/gxfixture/fakebin"
	"github.com/elentok/gx/testutil/gxfixture/fakegh"
	"github.com/elentok/gx/testutil/gxfixture/limitstimed"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/gxfixture/perfdata"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/testutil/gxfixture/spendlimitseed"
	"github.com/elentok/gx/testutil/gxfixture/storeseed"
	"github.com/elentok/gx/testutil/gxfixture/usageseed"
	"github.com/elentok/gx/testutil/pathshadow"
)

// removeAll retries while a stopped process finishes writing into dir. Go
// marks its module cache read-only, so the dirs are made writable first.
func removeAll(dir string) {
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		testutil.MakeWritable(dir)
		if os.RemoveAll(dir) == nil {
			if _, err := os.Stat(dir); os.IsNotExist(err) {
				return
			}
		}
	}
}

// installBinaries builds or resolves the gx, fakeclaude, fake security and (when wanted) fakecodex
// binaries and lays out the fixture's PATH dir. It returns the resolved gx binary,
// the bin dir and whether codex is installed.
func installBinaries(root string, o opts, sc scenario) (gxBin, binDir string, codex bool, err error) {
	// A codex that cannot run only shows later, as a session that never reaches idle.
	if o.fakeCodex != "" {
		if st, err := os.Stat(o.fakeCodex); err != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0o111 == 0 {
			return "", "", false, fmt.Errorf("--fakecodex %q: not an executable file", o.fakeCodex)
		}
	}
	if sc.LimitsTimed {
		if o.fakeClaude, o.fakeCodex, err = limitstimed.BuildFakes(root, o.shape, fakebin.Build); err != nil {
			return "", "", false, err
		}
	}
	if sc.SpendLimit {
		o.fakeCodex = ""
		if o.fakeClaude, err = spendlimitseed.BuildFakes(root, fakebin.Build); err != nil {
			return "", "", false, err
		}
	}
	if gxBin, err = fakebin.Build(o.gx, filepath.Join(root, "gx"), "github.com/elentok/gx"); err != nil {
		return "", "", false, err
	}
	binDir = filepath.Join(root, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return "", "", false, err
	}
	fakeBin, err := fakebin.Build(o.fakeClaude, filepath.Join(binDir, "claude"), "github.com/elentok/gx/testutil/agentfake/cmd/fakeclaude")
	if err != nil {
		return "", "", false, err
	}
	if filepath.Base(fakeBin) != "claude" || filepath.Dir(fakeBin) != binDir {
		if err := os.Symlink(fakeBin, filepath.Join(binDir, "claude")); err != nil {
			return "", "", false, err
		}
	}
	// Without the flag codex stays off PATH, which is how a host without Codex looks. A scenario that
	// needs codex has it anyway; --hide-codex takes it off PATH once the scenario is seeded.
	fakeCodexBin := o.fakeCodex
	if fakeCodexBin != "" || sc.Codex {
		if fakeCodexBin == "" {
			fakeCodexBin = o.prebuiltFakeCodex
		}
		if fakeCodexBin, err = fakebin.Build(fakeCodexBin, filepath.Join(root, "codex"), "github.com/elentok/gx/testutil/agentfake/cmd/fakecodex"); err != nil {
			return "", "", false, err
		}
		if err := os.Symlink(fakeCodexBin, filepath.Join(binDir, "codex")); err != nil {
			return "", "", false, err
		}
	}
	// The bin dir is first on PATH, so this gh is the one the server and its agents run.
	if sc.FakeGH != nil {
		if err := fakebin.Install(binDir, "gh", o.fakeGH, filepath.Join(root, "ghbin"), "github.com/elentok/gx/testutil/ghfake/cmd/gh"); err != nil {
			return "", "", false, err
		}
	}
	// In every scenario, so that no fixture reaches the real keychain.
	if err := fakebin.Install(binDir, "security", o.fakeSecurity, filepath.Join(root, "securitybin"), "github.com/elentok/gx/testutil/claudefake/cmd/security"); err != nil {
		return "", "", false, err
	}
	// Agent hooks run a bare `gx`; it must be the build under test, not the host's.
	if err := os.Symlink(gxBin, filepath.Join(binDir, "gx")); err != nil {
		return "", "", false, err
	}
	return gxBin, binDir, fakeCodexBin != "", nil
}

func newFixture(root, gxBin, binDir string, codex bool) *fixture {
	f := &fixture{
		root:   root,
		gx:     gxBin,
		hold:   filepath.Join(root, "hold"),
		store:  filepath.Join(root, "data", "gx", "tickets"),
		stateD: filepath.Join(root, "state", "gx"),
		codex:  codex,
	}
	f.env, f.cliEnv = isolatedEnv(root, binDir)
	return f
}

// applyScenarioEnv adds the server env the flags and the scenario ask for.
func (f *fixture) applyScenarioEnv(o opts, sc scenario) (err error) {
	if o.autoAdvance != "" {
		if _, err := time.ParseDuration(o.autoAdvance); err != nil {
			return fmt.Errorf("--auto-advance-delay: %w", err)
		}
		f.env = append(f.env, "GX_AUTO_ADVANCE_DELAY="+o.autoAdvance)
	}
	if o.commandListAge != "" {
		if _, err := time.ParseDuration(o.commandListAge); err != nil {
			return fmt.Errorf("--command-list-age: %w", err)
		}
		f.env = append(f.env, "GX_COMMAND_LIST_AGE="+o.commandListAge)
	}
	if err := checkNow(o.now, sc); err != nil {
		return err
	}
	if o.now != "" {
		f.spendDay = o.now
		f.env = append(f.env, spendNowEnv+"="+o.now)
	}
	if sc.Commands != nil {
		data, err := json.Marshal(sc.Commands)
		if err != nil {
			return err
		}
		path := filepath.Join(f.root, "agentfake-commands.json")
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return err
		}
		f.env = append(f.env, agentfake.CommandsFileEnv+"="+path)
	}
	if sc.ModelFakes {
		f.env = append(f.env, agentfake.ModelQueryLogEnv+"="+filepath.Join(f.root, "model-queries.jsonl"))
	}
	stallThreshold := o.stallThreshold
	if stallThreshold == "" {
		stallThreshold = sc.StallThreshold
	}
	if stallThreshold != "" {
		if _, err := time.ParseDuration(stallThreshold); err != nil {
			return fmt.Errorf("--stall-threshold: %w", err)
		}
		f.env = append(f.env, "GX_STALL_THRESHOLD="+stallThreshold)
	}
	if f.env, err = limitstimed.AddInterval(f.env, o.limitsReadInterval, sc.LimitsTimed, o.shape); err != nil {
		return err
	}
	if sc.FastPacing {
		f.env = append(f.env, "GX_FAST_PACING=1")
	}
	if sc.HoldLateFinishScan {
		if err := os.WriteFile(f.lateFinishScanHold(), nil, 0o644); err != nil {
			return err
		}
		f.env = append(f.env, "GX_HOLD_LATE_FINISH_SCAN="+f.lateFinishScanHold())
	}
	if sc.UnknownSkill {
		f.env = append(f.env, agentfake.TUIUnknownSkillEnv+"=1")
	}
	if sc.UnknownUntilInstalled {
		f.env = append(f.env, agentfake.TUIUnknownUntilInstalledEnv+"=1")
	}
	for _, kv := range sc.Env {
		f.env = append(f.env, strings.ReplaceAll(kv, spec.RootToken, f.root))
	}
	if name := sc.HiddenCommand; name != "" {
		// The last PATH wins over isolatedEnv's.
		f.env = append(f.env, "PATH="+filepath.Join(f.root, "bin")+string(os.PathListSeparator)+
			pathshadow.HidePathNames(hostPathWithoutCodex(f.root), filepath.Join(f.root, "hostbin-no"+name), name))
	}
	return nil
}

// prepareStore sets up the scenario's side dirs, writes the config and seeds
// and commits the ticket store.
func (f *fixture) prepareStore(sc scenario, shape string, port int, configs []string, now time.Time) error {
	if sc.DevMode {
		devConfig, err := setupDevMode(f, shape)
		if err != nil {
			return err
		}
		sc.Config = append(slices.Clone(sc.Config), devConfig...)
	}
	if err := f.setupDisk(); err != nil {
		return err
	}
	if err := f.setupHealth(sc.RealProcesses); err != nil {
		return err
	}
	// Any scenario that cleans needs the fake ps: the real one sees the `go test` running this fixture.
	if sc.FakeGo || sc.DiskLow {
		if err := f.setupFakeGo(); err != nil {
			return err
		}
	}
	if sc.FakeGH != nil {
		env, err := f.gh().Setup(sc.FakeGH)
		if err != nil {
			return err
		}
		f.env = append(f.env, env...)
	}
	if sc.FakeNpm {
		if err := f.setupFakeNpm(sc.FailingNpm); err != nil {
			return err
		}
	}
	if sc.ForkHooks {
		if err := os.MkdirAll(forkHookDir(f), 0o755); err != nil {
			return err
		}
		f.env = append(f.env, "GX_FORK_HOOK_DIR="+forkHookDir(f))
	}
	if sc.Restart != nil {
		if err := f.setupRestart(*sc.Restart, sc.ProjectNames()); err != nil {
			return err
		}
	}
	if sc.Judge != nil && sc.Judge.Text != nil {
		// Text-driven judges run for real, so follow-ups of this store start one.
		// Before setupMigrate, whose server script copies f.env.
		f.env = slices.DeleteFunc(f.env, func(kv string) bool { return kv == "GX_NO_JUDGING=1" })
	}
	if sc.Migrate {
		if err := f.setupMigrate(sc.MigrateHold); err != nil {
			return err
		}
	}
	// Last, so the fakes come first on PATH.
	if sc.DevBuild {
		devConfig, err := setupDevBuild(f, shape)
		if err != nil {
			return err
		}
		sc.Config = append(slices.Clone(sc.Config), devConfig...)
	}
	if err := coreseed.WriteConfig(f.root, port, sc.RecentlyFinished, append(slices.Clone(sc.Config), configs...)); err != nil {
		return err
	}
	if err := f.seed(sc, now); err != nil {
		return err
	}
	if sc.StoreSeed != nil {
		if err := sc.StoreSeed(f.store, f.stateD); err != nil {
			return err
		}
	}
	if sc.HostFiles {
		if err := (hostFilesFixture{f}).setup(shape); err != nil {
			return fmt.Errorf("host files: %w", err)
		}
	}
	// The server migrates on every start. The seed is already in the current
	// shape, so only the migrate scenarios leave steps pending.
	if !sc.Migrate {
		for _, p := range sc.ProjectNames() {
			if err := migrations.WriteAppliedExcept(filepath.Join(f.store, p), sc.PendingMigrations...); err != nil {
				return err
			}
		}
	}
	for rel, body := range sc.Files {
		path := filepath.Join(f.root, strings.ReplaceAll(rel, spec.RootToken+"/", ""))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			return err
		}
	}
	if sc.Ledger != nil {
		if err := f.seedLedger(sc.Ledger); err != nil {
			return err
		}
	}
	// The migration's steps read the store's git log.
	if err := f.commitStore(); err != nil {
		return fmt.Errorf("commit store: %w", err)
	}
	return nil
}

func (f *fixture) gh() fakegh.GH { return fakegh.GH{Root: f.root, Git: f.git} }

// forkHookDir sits outside the project repo, so the trunk stays clean.
func forkHookDir(f *fixture) string { return filepath.Join(f.root, "fork-hooks") }

// addScenarioOutput fills the Output fields that only some scenarios have.
func (f *fixture) addScenarioOutput(res *output.Output, sc scenario, transcripts map[string]string) {
	if sc.FakeGo || sc.FakeNpm {
		res.GateDir = gateDir(f)
	}
	if sc.ForkHooks {
		res.ForkHookDir = forkHookDir(f)
	}
	if sc.FakeGH != nil {
		res.GHState, res.Origin = f.gh().State(), f.gh().Origin()
	}
	res.ConfigFile = configFile(f.root)
	res.DevControlFile = f.devControl
	res.ChatCapture = f.chatCapture
	res.PushServiceURL, res.PushControl, res.PushCapture = f.pushURL, f.pushControl, f.pushCapture
	res.Transcripts = transcripts
	res.TaskFiles = f.taskFiles
	res.Filers, res.Subagents, res.HostFiles = f.filers, f.subagents, f.hostFiles
	if sc.LimitBurn {
		res.CodexSessionsDir = filepath.Join(f.root, "home", ".codex", "sessions")
	}
	if sc.Restart != nil {
		res.RestartDir = restartDir(f.root)
	}
	if sc.Migrate || sc.ServerControl {
		res.MigrateDir = f.migrateDir()
	}
	if sc.Judge != nil && sc.Judge.Text != nil {
		res.JudgeHook = coreseed.JudgeConfig(f.root, sc.Judge).Text.HookFile
	}
	res.JudgeRatios = sc.JudgeRatios
	if sc.DevBuild {
		res.DevBuildDir = devbuildseed.Dir(f.root)
	}
	if sc.Commands != nil && len(sc.Commands.Entries) > 0 {
		res.FeatureWorktree = filepath.Join(f.root, "repo", ".worktrees", "feature")
	}
	if sc.ModelFakes {
		home := filepath.Join(f.root, "home")
		res.ModelFakes = &output.ModelFakesOutput{
			FakeConfig: filepath.Join(f.root, "agentfake-commands.json"),
			QueryLog:   filepath.Join(f.root, "model-queries.jsonl"),
			ClaudeDir:  filepath.Dir(agentfake.TUILaunchLogPath(home, "x")),
			CodexDir:   filepath.Dir(codex.CodexLaunchLogPath(filepath.Join(home, ".codex"), "x")),
		}
	}
	if sc.EnvVars {
		res.EnvVars, _ = envvarsseed.Output(f.root, hostPathWithoutCodex(f.root))
	}
	if sc.ClaudeLogin {
		res.ClaudeLogin = spec.ClaudeLoginOutput(f.root)
	}
	res.AppNoticesDir = spec.AppNoticesOutputDir(f.root, sc)
	res.LimitsTimed = f.limitsTimed
	res.Repo = filepath.Join(f.root, "repo")
	res.PID = os.Getpid()
	if cwd, err := os.Getwd(); err == nil {
		res.BrowserSession, _, _ = browsersession.Current(cwd) // "" leaves it out
		res.Worktree = cwd
	}
}

// seedBeforeStart seeds what must exist before the server starts: old logins,
// limits, limit burn and spend data, plus the env that goes with them.
func (f *fixture) seedBeforeStart(sc scenario, shape string, now time.Time) (err error) {
	// The running server has no test clock, so the old logins are written first.
	if len(sc.ExtraLogins) > 0 {
		if err := os.MkdirAll(f.stateD, 0o700); err != nil {
			return err
		}
	}
	for i, ago := range sc.ExtraLogins {
		if _, err := webauth.SeedWebLogin(f.stateD, fmt.Sprintf("gxfixture browser %d", i+1), now.Add(-ago)); err != nil {
			return fmt.Errorf("seed web login: %w", err)
		}
	}

	if sc.Limits {
		if err := f.seedLimits(shape, now); err != nil {
			return fmt.Errorf("seed limits: %w", err)
		}
	}
	if sc.LimitsTimed {
		if f.env, f.limitsTimed, err = limitstimed.Seed(f.stateD, f.root, shape, f.env, now); err != nil {
			return fmt.Errorf("seed timed limits: %w", err)
		}
	}
	if sc.SpendLimit {
		if f.env, f.limitsTimed, err = spendlimitseed.Seed(f.stateD, f.root, shape, f.env, now); err != nil {
			return fmt.Errorf("seed spend limit: %w", err)
		}
	}
	if err := spendlimitseed.SeedGateway(f.stateD, f.root, sc.GatewaySpend, now); err != nil {
		return err
	}
	if sc.LimitBurn {
		if err := f.seedLimitBurn(shape, now); err != nil {
			return fmt.Errorf("seed limit burn: %w", err)
		}
		f.env = append(f.env, "GX_USAGE_POLL_INTERVAL="+limitBurnUsagePollInterval)
	}
	if sc.RateLimitFromUsage {
		// The short usage poll lets the server see the window's reset well inside the flow's wait.
		f.env = append(f.env, "GX_RATE_LIMIT_BUFFER=1s", "GX_USAGE_POLL_INTERVAL="+limitBurnUsagePollInterval, supervise.RateLimitReleaseFileEnv+"="+f.rateLimitReleaseFile())
	}
	if err := storeseed.SeedSchedules(f.stateD, f.store, sc, now); err != nil {
		return fmt.Errorf("seed schedules: %w", err)
	}
	if err := storeseed.SeedRest(f.stateD, sc); err != nil {
		return fmt.Errorf("seed rest: %w", err)
	}
	if err := storeseed.SeedLeftoverRuns(f.stateD, f.store, f.root, f.git, sc, now); err != nil {
		return fmt.Errorf("seed leftover runs: %w", err)
	}
	if sc.PromptGrace != "" {
		f.env = append(f.env, "GX_PROMPT_GRACE="+sc.PromptGrace)
	}
	if sc.TokenPoll || sc.ClaudePoll {
		f.env = append(f.env, "GX_TOKEN_POLL_INTERVAL="+liveTokenPollInterval)
	}
	if sc.Spend {
		if err := f.seedSpend(shape, now); err != nil {
			return fmt.Errorf("seed spend: %w", err)
		}
		f.env = append(f.env, "GX_BUDGET_POLL_INTERVAL="+spendPollInterval)
	}
	if sc.CheckRecords != "" {
		if err := checkseed.Seed(filepath.Join(f.root, "data", "gx"), "demo", sc.CheckRecords, now); err != nil {
			return fmt.Errorf("seed check records: %w", err)
		}
	}
	if sc.WebPerf != nil {
		if err := perfdata.Seed(f.stateD, sc.WebPerf(), now); err != nil {
			return fmt.Errorf("seed web performance: %w", err)
		}
	}
	if err := usageseed.Write(f.stateD, f.judgeUsage, now); err != nil {
		return fmt.Errorf("seed judge usage: %w", err)
	}
	return nil
}
