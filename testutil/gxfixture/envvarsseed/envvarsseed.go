// Package envvarsseed lays out the env-vars scenario's side files and builds
// its output object.
package envvarsseed

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/elentok/gx/testutil/gxfixture/output"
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
		PathWithoutAgent: HidePathNames(hostPath, filepath.Join(root, "hostbin-noagents"), "claude", "codex"),
		GocacheDir:       gocache,
	}, nil
}

// HidePathNames is path with no command of those names on it. A directory that
// holds one is replaced by a directory under shadowRoot of symlinks to
// everything else in it, which keeps git and the other tools beside it
// reachable.
func HidePathNames(path, shadowRoot string, names ...string) string {
	var out []string
	for i, dir := range filepath.SplitList(path) {
		holds := slices.ContainsFunc(names, func(name string) bool {
			_, err := os.Lstat(filepath.Join(dir, name))
			return err == nil
		})
		if !holds {
			out = append(out, dir)
			continue
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		shadow := filepath.Join(shadowRoot, strconv.Itoa(i))
		if os.MkdirAll(shadow, 0o755) != nil {
			continue
		}
		for _, e := range entries {
			if !slices.Contains(names, e.Name()) {
				_ = os.Symlink(filepath.Join(dir, e.Name()), filepath.Join(shadow, e.Name()))
			}
		}
		out = append(out, shadow)
	}
	return strings.Join(out, string(os.PathListSeparator))
}
