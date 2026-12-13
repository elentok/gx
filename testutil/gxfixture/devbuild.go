package main

import (
	"fmt"
	"path/filepath"

	"github.com/elentok/gx/testutil/gxfixture/devbuildseed"
	"github.com/elentok/gx/testutil/gxfixture/envvarsseed"
	"github.com/elentok/gx/testutil/gxfixture/serverscript"
	"github.com/elentok/gx/testutil/vitefake"
)

// devBuildServerScript is <dev_build_dir>/server. Unlike the migrate scenarios'
// serverscript.Bare it runs the real lifecycle verbs, and %q is the gx they run.
const devBuildServerScript = `#!/bin/sh
dir=$(dirname "$0")
. "$dir/vars"
gx=%q
server_pid() {
	pid=$("$gx" server status | sed -n 's/^pid: //p')
	[ -n "$pid" ] && return 0
	echo "server: not running" >&2
	return 1
}
case "$1" in
pid)
	server_pid || exit 1
	echo "$pid"
	;;
kill)
	server_pid || exit 1
	kill -KILL "$pid" || exit 1
	while kill -0 "$pid" 2>/dev/null; do sleep 0.05; done
	;;
start | stop | restart)
	exec "$gx" server "$1"
	;;
*)
	echo "usage: server pid|kill|start|stop|restart" >&2
	exit 2
	;;
esac
`

// writeDevBuildServerScript runs once the server environment is final, so a
// server the script starts still gets the fakes.
func writeDevBuildServerScript(f *fixture) error {
	return serverscript.Write(devbuildseed.Dir(f.root), fmt.Sprintf(devBuildServerScript, f.gx), f.env)
}

// setupDevBuild lays out the dev-build scenario (see package devbuildseed) and
// leaves the server with no make or go but the fakes. The fake pnpm holds its
// install, so turning Dev mode on never replaces the built web UI. It runs after
// setupRestart, whose binary the fake go names as the install target.
func setupDevBuild(f *fixture, shape string) (config []string, err error) {
	dir := devbuildseed.Dir(f.root)
	config, err = devbuildseed.Setup(dir, shape, restartBinary(f.root))
	if err != nil {
		return nil, err
	}
	bin := devbuildseed.Bin(dir)
	if err := installFakePnpm(f, dir, bin, vitefake.Control{Install: "hold"}); err != nil {
		return nil, err
	}
	path := envvarsseed.HidePathNames(envPath(f.env), filepath.Join(f.root, "hostbin-devbuild"), "make", "go")
	f.env = prependPath(append(f.env, "PATH="+path), bin)
	// A bare `gx server restart` from the printed env must not reach a real make.
	f.cliEnv = append(f.cliEnv,
		"PATH="+envPath(f.env),
		"GX_RESTART_BINARY="+restartBinary(f.root),
		vitefake.ControlEnv+"="+f.devControl)
	return config, nil
}
