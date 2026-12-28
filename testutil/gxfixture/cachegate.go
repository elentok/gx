package main

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/testutil/gxfixture/fakebin"
)

// gateDir sits outside the project repo, so the trunk stays clean.
func gateDir(f *fixture) string { return filepath.Join(f.root, "gate") }

// setupFakeGo writes <gate dir>/bin/go and bin/ps and puts the bin first on
// the server's PATH. A flow holds a build by creating <gate dir>/go-hold and
// releases it by removing the file; go-started marks a held command and
// go-clean.log holds a `go clean` that ran.
func (f *fixture) setupFakeGo() error {
	return f.putBinFirst(map[string]string{"go": fakebin.GoBody, "ps": fakebin.PsBody})
}

// putBinFirst writes the scripts into <gate dir>/bin and puts that bin first on the server's PATH.
func (f *fixture) putBinFirst(scripts map[string]string) error {
	bin := filepath.Join(gateDir(f), "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		return err
	}
	for name, body := range scripts {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			return err
		}
	}
	f.env = prependPath(f.env, bin)
	return nil
}

// prependPath returns env with bin first on its PATH.
func prependPath(env []string, bin string) []string {
	return append(env, "PATH="+bin+string(os.PathListSeparator)+envPath(env))
}

// envPath is the PATH a process started with env gets: the last entry wins.
func envPath(env []string) string {
	path := ""
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			path = v
		}
	}
	return path
}
