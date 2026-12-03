package cmd

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/cmd/cmdbase"
)

// commandGroups lists the argument path of c and of every command under it that
// has subcommands.
func commandGroups(c *cobra.Command, path []string) [][]string {
	if !c.HasSubCommands() {
		return nil
	}
	groups := [][]string{path}
	for _, sub := range c.Commands() {
		groups = append(groups, commandGroups(sub, append(slices.Clone(path), sub.Name()))...)
	}
	return groups
}

// runnableGroups run something when bare, so the bare check skips them.
var runnableGroups = []string{
	"", "agents", "brief", "evolve", "rest", "server", "server build",
	"server epics", "server stats", "tickets", "tickets draft", "worktrees",
}

func TestExecute_EveryCommandGroupRefusesUnknownSubcommand(t *testing.T) {
	t.Parallel()
	deps := func(out *bytes.Buffer) Deps {
		return Deps{Env: cmdbase.Env{Stdout: out, Stderr: bytes.NewBuffer(nil)}}
	}

	var names []string
	for _, path := range commandGroups(newRootCmd(deps(&bytes.Buffer{})), nil) {
		name := strings.Join(path, " ")
		names = append(names, name)

		err := execute(append(slices.Clone(path), "nosuch"), deps(&bytes.Buffer{}))
		// brief takes a tool name and `tickets draft` an epic, so each refuses
		// with its own error.
		if name == "brief" || name == "tickets draft" {
			if err == nil {
				t.Errorf("gx %s nosuch: want an error", name)
			}
		} else if err == nil || !strings.Contains(err.Error(), "unknown command") {
			t.Errorf("gx %s nosuch: err = %v, want unknown command", name, err)
		}
		if slices.Contains(runnableGroups, name) {
			continue
		}
		var out bytes.Buffer
		if err := execute(slices.Clone(path), deps(&out)); err != nil || !strings.Contains(out.String(), "Usage:") {
			t.Errorf("gx %s: err = %v, out = %q, want help", name, err, out.String())
		}
	}
	for _, want := range []string{"tickets summary", "designs", "completion"} {
		if !slices.Contains(names, want) {
			t.Errorf("no group %q among %q", want, names)
		}
	}
}
