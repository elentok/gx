// Package importguard keeps the CLI commands free of the server. A command that
// imports the root server package drags in the whole server tree, so every
// `gx tickets` call would link, and a later binary split would be impossible.
package importguard

import (
	"os/exec"
	"slices"
	"strings"
	"testing"
)

const serverRoot = "github.com/elentok/gx/server"

// mayReachServer are the packages allowed to depend on the root server
// package. cmd registers serverctl; serverctl runs the server; tui starts one
// through serverctl; cmdtest is the test harness. Shrink this list, never
// grow it. Talk to the server through apiclient, and name its socket with
// server/socketpath.
var mayReachServer = []string{
	"github.com/elentok/gx/cmd",
	"github.com/elentok/gx/cmd/cmdtest",
	"github.com/elentok/gx/cmd/serverctl",
	"github.com/elentok/gx/cmd/tui",
}

func TestCommandsDoNotDependOnServer(t *testing.T) {
	out, err := exec.Command("go", "list", "-f", "{{.ImportPath}}: {{join .Deps \" \"}}", "github.com/elentok/gx/cmd/...").Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	for line := range strings.SplitSeq(strings.TrimSpace(string(out)), "\n") {
		pkg, deps, _ := strings.Cut(line, ": ")
		if slices.Contains(mayReachServer, pkg) {
			continue
		}
		if slices.Contains(strings.Fields(deps), serverRoot) {
			t.Errorf("%s depends on the root server package; use server/socketpath or apiclient instead of importing server", pkg)
		}
	}
}
