package main

import (
	"errors"
	"fmt"
)

// opts is what the command line asked for, before the scenario is looked up.
type opts struct {
	gx, fakeClaude, fakeCodex, fakeGH, scenario string
	autoAdvance, commandListAge, stallThreshold string
	mockDir, shape                              string
	configs                                     []string
	hold, shellEnv, hideCodex                   bool
	// stop and open are the name or pid after that subcommand; empty without it.
	stop, open string
	// replaceQuestion is the name or pid of `replace-question`, and ticket its address.
	replaceQuestion, ticket string
}

// parseArgs reads the flags and the positional scenario name. It does not look
// the scenario up, so it needs no registry and touches nothing.
func parseArgs(args []string) (opts, error) {
	var o opts
	if len(args) > 0 && (args[0] == "stop" || args[0] == "open") {
		usage := map[string]string{"stop": "<name|pid>", "open": "<scenario|pid>"}
		if len(args) != 2 {
			return opts{}, fmt.Errorf("usage: gxfixture %s %s", args[0], usage[args[0]])
		}
		if args[0] == "open" {
			return opts{open: args[1]}, nil
		}
		return opts{stop: args[1]}, nil
	}
	if len(args) > 0 && args[0] == "replace-question" {
		if len(args) != 3 {
			return opts{}, errors.New("usage: gxfixture replace-question <scenario|pid> <project:epic/NN>")
		}
		return opts{replaceQuestion: args[1], ticket: args[2]}, nil
	}
	bools := map[string]*bool{"--hide-codex": &o.hideCodex, "--hold": &o.hold, "--env": &o.shellEnv}
	values := map[string]*string{
		"--auto-advance-delay": &o.autoAdvance,
		"--command-list-age":   &o.commandListAge,
		"--stall-threshold":    &o.stallThreshold,
		"--mock-dir":           &o.mockDir,
		"--shape":              &o.shape,
		"--gx":                 &o.gx,
		"--fakeclaude":         &o.fakeClaude,
		"--fakecodex":          &o.fakeCodex,
		"--fakegh":             &o.fakeGH,
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if b, ok := bools[arg]; ok {
			*b = true
			continue
		}
		dst, isValue := values[arg]
		if !isValue && arg != "--config" {
			o.scenario = arg
			continue
		}
		if i+1 == len(args) {
			return opts{}, fmt.Errorf("%s needs a value", arg)
		}
		i++
		if isValue {
			*dst = args[i]
		} else {
			o.configs = append(o.configs, args[i])
		}
	}
	return o, nil
}
