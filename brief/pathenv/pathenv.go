// Package pathenv looks programs up on the PATH row of an explicit environment.
package pathenv

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// PathRow is the last PATH= row of vars, the one LookPath reads.
func PathRow(vars []string) (string, bool) {
	row, found := "", false
	for _, kv := range vars {
		if strings.HasPrefix(kv, "PATH=") {
			row, found = kv, true
		}
	}
	return row, found
}

// LookPathIn is a lookup over the PATH row of vars, or fallback when vars has none.
func LookPathIn(vars []string, fallback func(string) (string, error)) func(string) (string, error) {
	if _, found := PathRow(vars); !found {
		return fallback
	}
	return func(program string) (string, error) { return LookPath(vars, program) }
}

// LookPath is exec.LookPath against the PATH entry of env.
func LookPath(env []string, file string) (string, error) {
	row, _ := PathRow(env)
	pathEnv := strings.TrimPrefix(row, "PATH=")
	for _, dir := range filepath.SplitList(pathEnv) {
		if dir == "" {
			continue
		}
		candidate := filepath.Join(dir, file)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return candidate, nil
		}
	}
	return "", &exec.Error{Name: file, Err: exec.ErrNotFound}
}
