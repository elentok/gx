package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/elentok/gx/testutil/gxfixture/catalog"
	"github.com/elentok/gx/testutil/gxfixture/fixturectl"
	"github.com/elentok/gx/testutil/gxfixture/usageseed"
)

// opts is what the command line asked for, before the scenario is looked up.
type opts struct {
	gx, fakeClaude, fakeCodex, fakeGH, scenario                 string
	fakeSecurity, prebuiltFakeCodex                             string
	autoAdvance, commandListAge, stallThreshold                 string
	mockDir, shape, now                                         string
	limitsReadInterval, evidenceDir                             string
	configs                                                     []string
	hold, shellEnv, hideCodex, help, webBuild, snapshot, webkit bool
	stableRoot                                                  bool
	// start is `start`: the direct form's flags, run detached.
	start bool
	// stop and open are the name or pid after that subcommand; empty without it.
	stop, open string
	// envOf is the name or pid of `env`, which prints a running fixture's export lines.
	envOf string
	// showSecrets is `env --show-secrets`.
	showSecrets bool
	// replaceQuestion is the name or pid of `replace-question`, and ticket its address.
	replaceQuestion, ticket string
	// add is `add-results <target> <n>` or `add-ready-epic <target> <project>`; nil without it.
	add    []string
	claude []string // `<target> <action> <value>` of `claude`
	gh     []string // `<target> <action> <check>` of `gh`
	// judgeUsage is the --judge-usage values, or those of the `judge-usage`
	// subcommand, whose name or pid is usageTarget.
	judgeUsage  []string
	usageTarget string
	// gxTarget is the name or pid of `gx`, and gxArgs what it passes to gx.
	gxTarget string
	gxArgs   []string
}

// flagDef is one flag. Exactly one of on, value and list is set, and parseArgs
// and usage both read the table, so --help cannot miss a flag.
type flagDef struct {
	name, arg, help string
	on              func(*opts) *bool
	value           func(*opts) *string
	list            func(*opts) *[]string
}

var flagDefs = []flagDef{
	{name: "--help", help: "print this text", on: func(o *opts) *bool { return &o.help }},
	{name: "--hold", help: "freeze the workers until the hold file is deleted", on: func(o *opts) *bool { return &o.hold }},
	{name: "--env", help: "print export lines instead of the JSON; this starts a new fixture, so a running fixture's env comes from `env <pid>`", on: func(o *opts) *bool { return &o.shellEnv }},
	{name: "--hide-codex", help: "take codex off PATH once the scenario is seeded", on: func(o *opts) *bool { return &o.hideCodex }},
	{name: "--shape", arg: "<shape>", help: "pick the seeded state of a shaped scenario", value: func(o *opts) *string { return &o.shape }},
	{name: "--now", arg: "<YYYY-MM-DD>", help: "the day the spend scenario treats as today", value: func(o *opts) *string { return &o.now }},
	{name: "--config", arg: "<dotted.key>=<json>", help: "set a config key; repeatable", list: func(o *opts) *[]string { return &o.configs }},
	{name: "--judge-usage", arg: usageseed.Form, help: "seed a usage reading of the judge scenario; repeatable", list: func(o *opts) *[]string { return &o.judgeUsage }},
	{name: "--mock-dir", arg: "<path>", help: "serve the directory over loopback HTTP", value: func(o *opts) *string { return &o.mockDir }},
	{name: "--evidence-dir", arg: "<path>", help: "copy the server log and store files here before the root is removed", value: func(o *opts) *string { return &o.evidenceDir }},
	{name: "--auto-advance-delay", arg: "<duration>", help: "shorten the run-end countdown", value: func(o *opts) *string { return &o.autoAdvance }},
	{name: "--command-list-age", arg: "<duration>", help: "how long a command list is cached", value: func(o *opts) *string { return &o.commandListAge }},
	{name: "--stall-threshold", arg: "<duration>", help: "shorten the stalled-session threshold", value: func(o *opts) *string { return &o.stallThreshold }},
	{name: "--limits-read-interval", arg: "<duration>", help: "how often the server reads the limits", value: func(o *opts) *string { return &o.limitsReadInterval }},
	{name: "--gx", arg: "<binary>", help: "use this gx instead of building one", value: func(o *opts) *string { return &o.gx }},
	{name: "--web-build", help: "build the web UI before building gx", on: func(o *opts) *bool { return &o.webBuild }},
	{name: "--stable-root", help: "for screen checks and gx mock save: use the one fixed root dir of this machine, so paths are the same each run; waits while another run holds it", on: func(o *opts) *bool { return &o.stableRoot }},
	{name: "--fakeclaude", arg: "<binary>", help: "use this fake claude instead of building one", value: func(o *opts) *string { return &o.fakeClaude }},
	{name: "--fakecodex", arg: "<binary>", help: "install this executable as codex on PATH", value: func(o *opts) *string { return &o.fakeCodex }},
	{name: "--prebuilt-fakecodex", arg: "<binary>", help: "use this fake codex instead of building one, only when the scenario needs codex", value: func(o *opts) *string { return &o.prebuiltFakeCodex }},
	{name: "--fakegh", arg: "<binary>", help: "use this fake gh instead of building one", value: func(o *opts) *string { return &o.fakeGH }},
	{name: "--fakesecurity", arg: "<binary>", help: "use this fake security instead of building one", value: func(o *opts) *string { return &o.fakeSecurity }},
}

// usage is the --help text.
func usage() string {
	var b strings.Builder
	b.WriteString(`usage: gxfixture [flags] <scenario>
       gxfixture start [flags] <scenario>  (returns when the fixture is ready and leaves it running; prints no login secrets)
       gxfixture stop <scenario|pid>
       gxfixture env <scenario|pid> [--show-secrets]  (prints the export lines of a running fixture; starts nothing; --show-secrets adds the login cookie, password and TOTP secret)
       gxfixture open <scenario|pid> [--snapshot] [--webkit]  (--snapshot also prints the page snapshot; --webkit signs in WebKit and blocks service workers)
       gxfixture gx <scenario|pid> <gx arguments>  (runs the fixture's gx in its demo repo; "server logs" reads the server log)
       gxfixture replace-question <scenario|pid> <project:epic/NN>
       gxfixture add-results <scenario|pid> <n>
       gxfixture add-ready-epic <scenario|pid> <project>
       gxfixture append-message <scenario|pid> <session> <text>
       gxfixture claude <scenario|pid> <action> [value]
         sign-in ok|hold-link|hold-code|bad-code|refused-code|fail|no-link
       go run ./testutil/gxfixture claude <pid> restart  (restarts the fixture's server)
       gxfixture judge-usage <scenario|pid> <value>...
       gxfixture gh <scenario|pid> <action> [check]  (changes the fake GitHub of a pr-flow fixture and polls the PR)
         fail <check>|pass <check>|merge|close|poll
flags:
`)
	for _, f := range flagDefs {
		fmt.Fprintf(&b, "  %s\n      %s\n", strings.TrimSpace(f.name+" "+f.arg), f.help)
	}
	fmt.Fprintf(&b, "\nscenarios: %s\n", strings.Join(catalog.Names(), ", "))
	return b.String()
}

// parseArgs reads the flags and the positional scenario name. It does not look
// the scenario up, so it needs no registry and touches nothing.
func parseArgs(args []string) (opts, error) {
	// Before the flag loop: every word after the target is gx's, --help included.
	if len(args) > 0 && args[0] == "gx" {
		target, gxArgs, err := fixturectl.ParseGxArgs(args[1:])
		return opts{gxTarget: target, gxArgs: gxArgs}, err
	}
	if len(args) > 0 && args[0] == "open" {
		target, snapshot, webkit, err := fixturectl.ParseOpenArgs(args[1:])
		return opts{open: target, snapshot: snapshot, webkit: webkit}, err
	}
	if len(args) > 0 && args[0] == "env" {
		target, showSecrets, err := fixturectl.ParseEnvArgs(args[1:])
		return opts{envOf: target, showSecrets: showSecrets}, err
	}
	if len(args) > 0 && args[0] == "stop" {
		if len(args) != 2 {
			return opts{}, errors.New("usage: gxfixture stop <name|pid>")
		}
		return opts{stop: args[1]}, nil
	}
	if len(args) > 0 && args[0] == "replace-question" {
		if len(args) != 3 {
			return opts{}, errors.New("usage: gxfixture replace-question <scenario|pid> <project:epic/NN>")
		}
		return opts{replaceQuestion: args[1], ticket: args[2]}, nil
	}
	if len(args) > 0 && args[0] == "claude" {
		claude, err := fixturectl.ParseClaudeArgs(args[1:])
		return opts{claude: claude}, err
	}
	if len(args) > 0 && args[0] == "gh" {
		gh, err := fixturectl.ParseGHArgs(args[1:])
		return opts{gh: gh}, err
	}
	if len(args) > 0 && (args[0] == "add-results" || args[0] == "add-ready-epic") {
		if len(args) != 3 {
			return opts{}, fmt.Errorf("usage: gxfixture %s <scenario|pid> <%s>", args[0], map[string]string{"add-results": "n", "add-ready-epic": "project"}[args[0]])
		}
		return opts{add: args}, nil
	}
	if len(args) > 0 && args[0] == "append-message" {
		_, _, _, err := fixturectl.ParseAppendMessageArgs(args[1:])
		return opts{add: args}, err
	}
	if len(args) > 0 && args[0] == "judge-usage" {
		if len(args) < 3 {
			return opts{}, errors.New("usage: gxfixture judge-usage <scenario|pid> <value>...")
		}
		return opts{usageTarget: args[1], judgeUsage: args[2:]}, nil
	}
	if len(args) > 0 && args[0] == "start" {
		o, err := parseScenarioArgs(args[1:])
		o.start = err == nil
		return o, err
	}
	return parseScenarioArgs(args)
}

// parseScenarioArgs reads the direct form: flags and one scenario name.
func parseScenarioArgs(args []string) (opts, error) {
	var o opts
	for i := 0; i < len(args); i++ {
		arg := args[i]
		n := slices.IndexFunc(flagDefs, func(f flagDef) bool { return f.name == arg })
		if n < 0 {
			// A mistyped or unknown verb lands here, and must start no fixture.
			if o.scenario != "" {
				return opts{}, fmt.Errorf("unexpected second name %q after %q", arg, o.scenario)
			}
			o.scenario = arg
			continue
		}
		f := flagDefs[n]
		if f.on != nil {
			*f.on(&o) = true
			continue
		}
		if i+1 == len(args) {
			return opts{}, fmt.Errorf("%s needs a value", arg)
		}
		i++
		if (arg == "--fakecodex" || arg == "--prebuilt-fakecodex") && strings.HasPrefix(args[i], "--") {
			return opts{}, fmt.Errorf("%s needs a binary, got the flag %q", arg, args[i])
		}
		if f.value != nil {
			*f.value(&o) = args[i]
		} else {
			list := f.list(&o)
			*list = append(*list, args[i])
		}
	}
	if o.judgeUsage != nil && o.scenario != "judge" && !o.help {
		return opts{}, fmt.Errorf("--judge-usage only applies to the judge scenario, not %q", o.scenario)
	}
	return o, nil
}

func checkBuildFlags(o opts) error {
	if o.webBuild && o.gx != "" {
		return errors.New("--web-build cannot be used with --gx because the supplied binary already embeds its UI")
	}
	return nil
}
