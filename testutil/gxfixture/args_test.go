package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/elentok/gx/syshealth"
	"github.com/elentok/gx/testutil/gxfixture/catalog"
	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
)

func TestParseArgs(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		want    opts
		wantErr string
	}{
		{name: "scenario only", args: []string{"ready"}, want: opts{scenario: "ready"}},
		{name: "web build with scenario", args: []string{"--web-build", "ready"}, want: opts{scenario: "ready", webBuild: true}},
		{name: "web build without scenario", args: []string{"--web-build"}, want: opts{webBuild: true}},
		{name: "bool flags", args: []string{"--hide-codex", "--hold", "--env", "ready"}, want: opts{scenario: "ready", hideCodex: true, hold: true, shellEnv: true}},
		{name: "value flags", args: []string{
			"--auto-advance-delay", "1s", "--command-list-age", "2s", "--stall-threshold", "3s",
			"--mock-dir", "/m", "--shape", "stale", "--gx", "/gx", "--fakeclaude", "/fc", "--fakecodex", "/fx", "--prebuilt-fakecodex", "/px", "--fakesecurity", "/fs", "mixed",
		}, want: opts{
			scenario: "mixed", autoAdvance: "1s", commandListAge: "2s", stallThreshold: "3s",
			mockDir: "/m", shape: "stale", gx: "/gx", fakeClaude: "/fc", fakeCodex: "/fx", prebuiltFakeCodex: "/px", fakeSecurity: "/fs",
		}},
		{name: "stable root", args: []string{"--stable-root", "ready"}, want: opts{scenario: "ready", stableRoot: true}},
		{name: "evidence dir", args: []string{"--evidence-dir", "/e", "ready"}, want: opts{scenario: "ready", evidenceDir: "/e"}},
		{name: "repeated config", args: []string{"--config", "a.b=1", "edge", "--config", "c.d=true"}, want: opts{scenario: "edge", configs: []string{"a.b=1", "c.d=true"}}},
		{name: "second name", args: []string{"ready", "mixed"}, wantErr: `unexpected second name "mixed" after "ready"`},
		{name: "second name among flags", args: []string{"--hold", "frobnicate", "--env", "ready"}, wantErr: `unexpected second name "ready" after "frobnicate"`},
		{name: "unknown name is kept for the lookup", args: []string{"nope"}, want: opts{scenario: "nope"}},
		{name: "no args", args: nil, want: opts{}},
		{name: "start takes the direct form's flags", args: []string{"start", "--env", "--shape", "stale", "ready"}, want: opts{start: true, scenario: "ready", shellEnv: true, shape: "stale"}},
		{name: "start refuses a second name", args: []string{"start", "ready", "mixed"}, wantErr: `unexpected second name "mixed" after "ready"`},
		{name: "start takes no verb", args: []string{"start", "stop", "ready"}, wantErr: `unexpected second name "ready" after "stop"`},
		{name: "stop by name", args: []string{"stop", "ready"}, want: opts{stop: "ready"}},
		{name: "stop needs a target", args: []string{"stop"}, wantErr: "usage: gxfixture stop <name|pid>"},
		{name: "gx keeps the whole tail", args: []string{"gx", "ready", "queue", "add", "one", "two", "--help", "--gx", "x"}, want: opts{gxTarget: "ready", gxArgs: []string{"queue", "add", "one", "two", "--help", "--gx", "x"}}},
		{name: "gx needs a target", args: []string{"gx"}, wantErr: "usage: gxfixture gx <scenario|pid> <gx arguments>"},
		{name: "gx needs arguments", args: []string{"gx", "ready"}, wantErr: "usage: gxfixture gx <scenario|pid> <gx arguments>"},
		{name: "env by pid", args: []string{"env", "123"}, want: opts{envOf: "123"}},
		{name: "env with secrets", args: []string{"env", "123", "--show-secrets"}, want: opts{envOf: "123", showSecrets: true}},
		{name: "env needs a target", args: []string{"env"}, wantErr: "usage: gxfixture env <scenario|pid> [--show-secrets]"},
		{name: "env needs a target beside the flag", args: []string{"env", "--show-secrets"}, wantErr: "usage: gxfixture env <scenario|pid> [--show-secrets]"},
		{name: "env rejects extra args", args: []string{"env", "1", "2"}, wantErr: "usage: gxfixture env <scenario|pid> [--show-secrets]"},
		{name: "env rejects an unknown flag", args: []string{"env", "1", "--nope"}, wantErr: "usage: gxfixture env <scenario|pid> [--show-secrets]"},
		{name: "open by name", args: []string{"open", "ready"}, want: opts{open: "ready"}},
		{name: "open with snapshot", args: []string{"open", "ready", "--snapshot"}, want: opts{open: "ready", snapshot: true}},
		{name: "open with webkit", args: []string{"open", "ready", "--webkit"}, want: opts{open: "ready", webkit: true}},
		{name: "open with both flags", args: []string{"open", "ready", "--webkit", "--snapshot"}, want: opts{open: "ready", webkit: true, snapshot: true}},
		{name: "open needs a target", args: []string{"open"}, wantErr: "usage: gxfixture open <scenario|pid>"},
		{name: "replace-question", args: []string{"replace-question", "ready", "demo:epic/02"}, want: opts{replaceQuestion: "ready", ticket: "demo:epic/02"}},
		{name: "claude", args: []string{"claude", "claude-login", "login", "logged-out"}, want: opts{claude: []string{"claude-login", "login", "logged-out"}}},
		{name: "claude needs an action", args: []string{"claude", "claude-login"}, wantErr: "usage: gxfixture claude <scenario|pid> <action> [value]"},
		{name: "claude takes one value", args: []string{"claude", "1", "api", "ok", "x"}, wantErr: "usage: gxfixture claude <scenario|pid> <action> [value]"},
		{name: "claude unknown value", args: []string{"claude", "1", "login", "maybe"}, wantErr: "login: unknown value \"maybe\"\nusage: gxfixture claude <scenario|pid> <action> [value]"},
		{name: "claude unknown action", args: []string{"claude", "1", "nope"}, wantErr: "unknown action \"nope\" (actions: advance, agent-fail, api, auth-method, die, keychain, login, login-ends, restart, sign-in, turn)\nusage: gxfixture claude <scenario|pid> <action> [value]"},
		{name: "claude restart", args: []string{"claude", "1", "restart"}, want: opts{claude: []string{"1", "restart", ""}}},
		{name: "claude restart takes no value", args: []string{"claude", "1", "restart", "now"}, wantErr: "restart: takes no value, got \"now\"\nusage: gxfixture claude <scenario|pid> <action> [value]"},
		{name: "claude sign-in", args: []string{"claude", "1", "sign-in", "bad-code"}, want: opts{claude: []string{"1", "sign-in", "bad-code"}}},
		{name: "claude sign-in unknown mode", args: []string{"claude", "1", "sign-in", "maybe"}, wantErr: "sign-in: unknown value \"maybe\"\nusage: gxfixture claude <scenario|pid> <action> [value]"},
		{name: "claude turn", args: []string{"claude", "1", "turn", "demo:epic/01"}, want: opts{claude: []string{"1", "turn", "demo:epic/01"}}},
		{name: "claude die", args: []string{"claude", "1", "die", "demo:epic/01"}, want: opts{claude: []string{"1", "die", "demo:epic/01"}}},
		{name: "claude agent-fail", args: []string{"claude", "1", "agent-fail", "demo:epic/01", "on"}, want: opts{claude: []string{"1", "agent-fail", "demo:epic/01 on"}}},
		{name: "claude turn needs a target", args: []string{"claude", "1", "turn"}, wantErr: "turn: needs a ticket or a session\nusage: gxfixture claude <scenario|pid> <action> [value]"},
		{name: "claude die needs a ticket", args: []string{"claude", "1", "die"}, wantErr: "die: needs a ticket\nusage: gxfixture claude <scenario|pid> <action> [value]"},
		{name: "claude agent-fail needs on or off", args: []string{"claude", "1", "agent-fail", "demo:epic/01"}, wantErr: "agent-fail: wants <ticket> on|off, got \"demo:epic/01\"\nusage: gxfixture claude <scenario|pid> <action> [value]"},
		{name: "claude agent-fail unknown switch", args: []string{"claude", "1", "agent-fail", "demo:epic/01", "maybe"}, wantErr: "agent-fail: wants <ticket> on|off, got \"demo:epic/01 maybe\"\nusage: gxfixture claude <scenario|pid> <action> [value]"},
		{name: "add-results", args: []string{"add-results", "judge", "50"}, want: opts{add: []string{"add-results", "judge", "50"}}},
		{name: "append-message", args: []string{"append-message", "ready", "s1", "hello"}, want: opts{add: []string{"append-message", "ready", "s1", "hello"}}},
		{name: "gh fail", args: []string{"gh", "pr-flow-ready", "fail", "vet"}, want: opts{gh: []string{"pr-flow-ready", "fail", "vet"}}},
		{name: "gh merge", args: []string{"gh", "1", "merge"}, want: opts{gh: []string{"1", "merge", ""}}},
		{name: "gh needs an action", args: []string{"gh", "1"}, wantErr: "usage: gxfixture gh <scenario|pid> <action> [check]"},
		{name: "gh takes one check", args: []string{"gh", "1", "pass", "a", "b"}, wantErr: "usage: gxfixture gh <scenario|pid> <action> [check]"},
		{name: "gh unknown action", args: []string{"gh", "1", "nope"}, wantErr: "unknown action \"nope\" (actions: close, fail, merge, pass, poll)\nusage: gxfixture gh <scenario|pid> <action> [check]"},
		{name: "gh fail needs a check", args: []string{"gh", "1", "fail"}, wantErr: "fail: needs a check name\nusage: gxfixture gh <scenario|pid> <action> [check]"},
		{name: "gh poll takes no check", args: []string{"gh", "1", "poll", "vet"}, wantErr: "poll: takes no check name, got \"vet\"\nusage: gxfixture gh <scenario|pid> <action> [check]"},
		{name: "append-message needs a text", args: []string{"append-message", "ready", "s1"}, wantErr: "usage: gxfixture append-message <scenario|pid> <session> <text>"},
		{name: "add-ready-epic needs a project", args: []string{"add-ready-epic", "judge"}, wantErr: "usage: gxfixture add-ready-epic <scenario|pid> <project>"},
		{name: "replace-question needs a ticket", args: []string{"replace-question", "ready"}, wantErr: "usage: gxfixture replace-question <scenario|pid> <project:epic/NN>"},
		{name: "repeated judge usage", args: []string{"--judge-usage", "claude-sample:5h=1", "judge", "--judge-usage", "codex-sample:weekly=2"}, want: opts{scenario: "judge", judgeUsage: []string{"claude-sample:5h=1", "codex-sample:weekly=2"}}},
		{name: "judge usage on another scenario", args: []string{"--judge-usage", "claude-sample:5h=1", "ready"}, wantErr: `--judge-usage only applies to the judge scenario, not "ready"`},
		{name: "judge-usage", args: []string{"judge-usage", "judge", "claude-sample:5h=1", "codex-sample:weekly=2"}, want: opts{usageTarget: "judge", judgeUsage: []string{"claude-sample:5h=1", "codex-sample:weekly=2"}}},
		{name: "judge-usage needs a value", args: []string{"judge-usage", "judge"}, wantErr: "usage: gxfixture judge-usage <scenario|pid> <value>..."},
		{name: "missing value", args: []string{"ready", "--gx"}, wantErr: "--gx needs a value"},
		{name: "missing config value", args: []string{"--config"}, wantErr: "--config needs a value"},
		{name: "missing shape value", args: []string{"--shape"}, wantErr: "--shape needs a value"},
		{name: "help", args: []string{"--help"}, want: opts{help: true}},
		{name: "now", args: []string{"--now", "2020-01-15", "spend"}, want: opts{scenario: "spend", now: "2020-01-15"}},
		{name: "fakecodex does not swallow the next flag", args: []string{"--fakecodex", "--hold", "ready"}, wantErr: `--fakecodex needs a binary, got the flag "--hold"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseArgs(tt.args)
			if tt.wantErr != "" {
				if err == nil || err.Error() != tt.wantErr {
					t.Fatalf("err = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestUsage_ListsFlagsAndScenarios(t *testing.T) {
	got := usage()
	for _, want := range []string{"--fakecodex <binary>", "--config <dotted.key>=<json>", "--hold", "--help", "--web-build", "--stable-root", "stop <scenario|pid>", "env <scenario|pid>", "env <pid>", "dirty-trunk", "--judge-usage <source>:<window>=<percent>", "start [flags] <scenario>", "judge-usage <scenario|pid> <value>...", "gx <scenario|pid>", "gh <scenario|pid> <action> [check]", "fail <check>|pass <check>|merge|close|poll"} {
		if !strings.Contains(got, want) {
			t.Errorf("usage lacks %q:\n%s", want, got)
		}
	}
}

func TestCheckBuildFlags(t *testing.T) {
	o := opts{gx: "/gx", webBuild: true}
	want := "--web-build cannot be used with --gx"
	if err := checkBuildFlags(o); err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("checkBuildFlags error = %v, want %q", err, want)
	}
	if err := run([]string{"--web-build", "--gx", "/gx", "unknown-scenario"}); err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("run error = %v, want flag refusal before scenario lookup or builds", err)
	}
}

func TestApplyScenarioEnv_RefusesNowItCannotHonour(t *testing.T) {
	for _, tc := range []struct{ scenario, now, want string }{
		{"spend", "tomorrow", "YYYY-MM-DD"},
		{"empty", "2020-01-15", "only applies to the spend scenario"},
	} {
		err := (&fixture{}).applyScenarioEnv(opts{now: tc.now}, catalog.Scenarios[tc.scenario])
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s --now %s: err = %v, want %q", tc.scenario, tc.now, err, tc.want)
		}
	}
}

func TestInstallBinaries_RefusesFakeCodexThatCannotRun(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "plain")
	if err := os.WriteFile(plain, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for name, path := range map[string]string{"missing": filepath.Join(dir, "nope"), "not executable": plain, "directory": dir} {
		t.Run(name, func(t *testing.T) {
			// gx and fakeclaude are given, so nothing is built.
			o := opts{gx: "/gx", fakeClaude: "/claude", fakeCodex: path}
			_, _, _, err := installBinaries(t.TempDir(), o, scenario{})
			if err == nil || !strings.Contains(err.Error(), "--fakecodex") {
				t.Errorf("err = %v, want it to refuse --fakecodex", err)
			}
		})
	}
}

func TestInstallBinaries_PrebuiltFakeCodex(t *testing.T) {
	dir := t.TempDir()
	stub := func(name string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, nil, 0o755); err != nil {
			t.Fatal(err)
		}
		return path
	}
	// Every binary is given, so nothing is built.
	base := opts{gx: stub("gx"), fakeClaude: stub("claude"), fakeSecurity: stub("security"), prebuiltFakeCodex: stub("prebuilt")}
	explicit := base
	explicit.fakeCodex = stub("explicit")
	for _, tc := range []struct {
		name string
		o    opts
		sc   scenario
		want string // the codex link's target; empty for no codex
	}{
		{name: "codex scenario", o: base, sc: scenario{Codex: true}, want: base.prebuiltFakeCodex},
		{name: "other scenario", o: base},
		{name: "fakecodex wins", o: explicit, sc: scenario{Codex: true}, want: explicit.fakeCodex},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, binDir, codex, err := installBinaries(t.TempDir(), tc.o, tc.sc)
			if err != nil {
				t.Fatal(err)
			}
			if codex != (tc.want != "") {
				t.Errorf("codex = %v, want %v", codex, tc.want != "")
			}
			got, err := os.Readlink(filepath.Join(binDir, "codex"))
			if tc.want == "" {
				if !errors.Is(err, os.ErrNotExist) {
					t.Errorf("codex link = %q, %v, want none", got, err)
				}
			} else if got != tc.want {
				t.Errorf("codex link = %q, %v, want %q", got, err, tc.want)
			}
		})
	}
}

func TestCheckShape_HostFiles(t *testing.T) {
	sc := catalog.Scenarios["host-files"]
	if got, err := checkShape(sc, ""); err != nil || got != "main-worktree" {
		t.Errorf("default = %q, %v, want main-worktree", got, err)
	}
	if got, err := checkShape(sc, "no-main-worktree"); err != nil || got != "no-main-worktree" {
		t.Errorf("no-main-worktree = %q, %v", got, err)
	}
	if _, err := checkShape(sc, "bogus"); err == nil || !strings.Contains(err.Error(), "no-main-worktree") {
		t.Errorf("bogus err = %v, want the known list", err)
	}
}

func TestCheckShape_LimitsTimed(t *testing.T) {
	sc := catalog.Scenarios["limits-timed"]
	if got, err := checkShape(sc, ""); err != nil || got != "fresh" {
		t.Errorf("default = %q, %v, want fresh", got, err)
	}
	for _, shape := range []string{"fresh", "no-number", "fail-claude", "fail-both", "no-codex", "plus", "hang", "high"} {
		if got, err := checkShape(sc, shape); err != nil || got != shape {
			t.Errorf("%s = %q, %v", shape, got, err)
		}
	}
	if _, err := checkShape(sc, "bogus"); err == nil || !strings.Contains(err.Error(), "no-number") {
		t.Errorf("bogus err = %v, want the known list", err)
	}
}

func TestCheckShape_SpendLimit(t *testing.T) {
	sc := catalog.Scenarios["spend-limit"]
	if got, err := checkShape(sc, ""); err != nil || got != "low" {
		t.Errorf("default = %q, %v, want low", got, err)
	}
	for _, shape := range []string{"low", "hold", "past-reset", "no-period", "no-limit", "history"} {
		if got, err := checkShape(sc, shape); err != nil || got != shape {
			t.Errorf("%s = %q, %v", shape, got, err)
		}
	}
	if _, err := checkShape(sc, "bogus"); err == nil || !strings.Contains(err.Error(), "no-period") {
		t.Errorf("bogus err = %v, want the known list", err)
	}
}

func TestCheckShape_DevBuild(t *testing.T) {
	sc := catalog.Scenarios["dev-build"]
	if got, err := checkShape(sc, ""); err != nil || got != "ready" {
		t.Errorf("default = %q, %v, want ready", got, err)
	}
	for _, shape := range []string{"ready", "mismatch", "no-checkout"} {
		if got, err := checkShape(sc, shape); err != nil || got != shape {
			t.Errorf("%s = %q, %v", shape, got, err)
		}
	}
	if _, err := checkShape(sc, "bogus"); err == nil || !strings.Contains(err.Error(), "mismatch") {
		t.Errorf("bogus err = %v, want the known list", err)
	}
	if _, err := checkShape(catalog.Scenarios["empty"], "ready"); err == nil || !strings.Contains(err.Error(), "dev-build") {
		t.Errorf("shape on empty err = %v, want it to name dev-build", err)
	}
}

func TestCheckShape_ShapeOnEmptyNamesClaudeLogin(t *testing.T) {
	if _, err := checkShape(catalog.Scenarios["empty"], "ready"); err == nil || !strings.Contains(err.Error(), "claude-login") {
		t.Errorf("shape on empty err = %v, want it to name claude-login", err)
	}
}

func TestCheckShape_AppNotices(t *testing.T) {
	sc := catalog.Scenarios["app-notices"]
	if got, err := checkShape(sc, ""); err != nil || got != "node-missing" {
		t.Errorf("default = %q, %v, want node-missing", got, err)
	}
	for _, shape := range []string{"node-missing", "skills-problem", "failed-migration", "new-version"} {
		if got, err := checkShape(sc, shape); err != nil || got != shape {
			t.Errorf("%s = %q, %v", shape, got, err)
		}
	}
	if _, err := checkShape(sc, "bogus"); err == nil || !strings.Contains(err.Error(), "skills-problem") {
		t.Errorf("bogus err = %v, want the known list", err)
	}
	if _, err := checkShape(catalog.Scenarios["empty"], "node-missing"); err == nil || !strings.Contains(err.Error(), "app-notices") {
		t.Errorf("shape on empty err = %v, want it to name app-notices", err)
	}
}

// runInSandbox runs the gxfixture binary as a Codex Agent's sandbox would.
func runInSandbox(t *testing.T, env []string, args ...string) {
	t.Helper()
	cmd := fixturetest.FixtureCommand(append(append(os.Environ(), "CODEX_SANDBOX=seatbelt"), env...), args...)
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 1 || !strings.Contains(string(out), "escalated permissions") {
		t.Errorf("%s: err = %v, want exit 1 that asks for escalated permissions:\n%s", args[0], err, out)
	}
}

func TestCodexSandbox_RefusesStartBeforeAnyRoot(t *testing.T) {
	// Short, because the fixture's unix socket lives under it.
	tmp, err := os.MkdirTemp("/tmp", "cx")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(tmp) })

	runInSandbox(t, []string{"TMPDIR=" + tmp}, "start", "--gx", fixturetest.GxBin, "--fakeclaude", fixturetest.FakeBin, "ready")

	if roots, _ := filepath.Glob(filepath.Join(tmp, "gxf*")); len(roots) != 0 {
		t.Errorf("root dirs made: %v", roots)
		// A fixture that did start must not outlive the test.
		_ = fixturetest.FixtureCommand(append(os.Environ(), "TMPDIR="+tmp, "CODEX_SANDBOX="), "stop", "ready").Run()
	}
}

func TestCodexSandbox_ChecksOnlyTheFourVerbs(t *testing.T) {
	// The direct form starts with the variable set.
	r := startWith(t, "ready", []string{"CODEX_SANDBOX=seatbelt"})
	pid := strconv.Itoa(r.PID)

	runInSandbox(t, nil, "gx", pid, "server", "status")
	// No PATH, so an open that is not refused finds no browser to start.
	runInSandbox(t, []string{"PATH="}, "open", pid)
	runInSandbox(t, nil, "stop", pid)

	if !syshealth.PidAlive(r.PID) {
		t.Errorf("the refused stop ended fixture %d", r.PID)
	}
}

func TestCheckShape_DevMode(t *testing.T) {
	sc := catalog.Scenarios["dev-mode"]
	if got, err := checkShape(sc, ""); err != nil || got != "running" {
		t.Errorf("default = %q, %v, want running", got, err)
	}
	for _, shape := range []string{"off", "installing", "starting", "running", "down", "no-checkout"} {
		if got, err := checkShape(sc, shape); err != nil || got != shape {
			t.Errorf("%s = %q, %v", shape, got, err)
		}
	}
	if _, err := checkShape(sc, "bogus"); err == nil {
		t.Error("bogus shape accepted")
	}
}
