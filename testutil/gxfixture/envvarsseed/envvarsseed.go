// Package envvarsseed lays out the env-vars scenario's side files and builds
// its output object.
package envvarsseed

import (
	"os"
	"path/filepath"

	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/pathshadow"
)

// LogName is the env log's file name under the fixture's root.
const LogName = "env-launches.jsonl"

// Output makes the empty GOCACHE folder and names the scenario's files.
// hostPath is the host's PATH.
func Output(root, hostPath string) (*output.EnvVarsOutput, error) {
	gocache := filepath.Join(root, "gocache")
	if err := os.MkdirAll(gocache, 0o755); err != nil {
		return nil, err
	}
	return &output.EnvVarsOutput{
		LaunchLog:        filepath.Join(root, LogName),
		ClaudeBin:        filepath.Join(root, "bin", "claude"),
		CodexBin:         filepath.Join(root, "bin", "codex"),
		PathWithoutAgent: pathshadow.HidePathNames(hostPath, filepath.Join(root, "hostbin-noagents"), "claude", "codex"),
		GocacheDir:       gocache,
	}, nil
}
