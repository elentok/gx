// Package serverscript writes the `server` script with which a flow controls a
// fixture's server process.
package serverscript

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// shellName matches the environment names a shell can export; others (bash
// functions, say) are left out of the script's environment.
var shellName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// Bare is the script for a bare `gx server`; format it with the gx binary and
// the log path.
const Bare = `#!/bin/sh
dir=$(dirname "$0")
case "$1" in
pid)
	cat "$dir/pid"
	;;
kill)
	pid=$(cat "$dir/pid")
	kill -KILL "$pid" 2>/dev/null
	while kill -0 "$pid" 2>/dev/null; do sleep 0.05; done
	;;
start)
	. "$dir/vars"
	[ -f "$dir/override" ] && . "$dir/override"
	nohup %q server >>%q 2>&1 </dev/null &
	echo $! >"$dir/pid"
	;;
*)
	echo "usage: server pid|kill|start" >&2
	exit 2
	;;
esac
`

// Write writes script as dir/server, and beside it the vars file with the
// server's environment env, which the script sources.
func Write(dir, script string, env []string) error {
	var vars strings.Builder
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		if !shellName.MatchString(k) {
			continue
		}
		fmt.Fprintf(&vars, "export %s='%s'\n", k, strings.ReplaceAll(v, "'", `'\''`))
	}
	if err := os.WriteFile(filepath.Join(dir, "vars"), []byte(vars.String()), 0o600); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "server"), []byte(script), 0o755)
}
