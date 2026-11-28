// Package devbuildseed lays out the dev-build scenario in <root>/devbuild: two
// Dev checkouts, and a fake make and a fake go that a flow steers through files
// beside them:
//
//	make.exit      absent: make holds. Present: make exits with the code in it.
//	make.out       make prints the whole file, then every appended part while it
//	               runs, and prints all of it before it exits.
//	make.stubborn  present at start: make also starts a child that ignores SIGTERM
//	               and holds the output, and writes its pid to make.child.
//	make.calls     written by make: one line per start, "<pid> <cwd> <args>".
//	bin/make       renamed away by a flow: make is not found on the server's PATH.
//	go.target      what `go list` prints.
//	go.fail        present: `go list` prints the file to stderr and exits 1.
//	go.hold        present: `go list` waits until it is removed.
//	go.calls       written by go: one line per start, as make.calls.
//
// A control stays until the flow changes it, and every wait also ends when the
// directory is gone, so no fake outlives the fixture.
package devbuildseed

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Dir is the scenario's directory under the fixture's root.
func Dir(root string) string { return filepath.Join(root, "devbuild") }

// Bin is the directory of the fakes inside dir, for the server's PATH.
func Bin(dir string) string { return filepath.Join(dir, "bin") }

const fakeMakeBody = `#!/bin/sh
dir=$(cd "$(dirname "$0")/.." && pwd)
if [ "$*" != install ]; then
	echo "fake make: unexpected $*" >&2
	exit 2
fi
if [ -e "$dir/make.stubborn" ]; then
	# Ignored before the fork, so no SIGTERM can reach the child first.
	trap '' TERM
	sh -c 'while [ -d "$1" ]; do sleep 0.05; done' sh "$dir" &
	trap - TERM
	echo $! > "$dir/make.child"
fi
echo "$$ $(pwd -P) $*" >> "$dir/make.calls"
printed=0
flush() {
	[ -f "$dir/make.out" ] || return 0
	size=$(($(wc -c < "$dir/make.out")))
	[ "$size" -gt "$printed" ] || return 0
	tail -c +$((printed + 1)) "$dir/make.out" | head -c $((size - printed))
	printed=$size
}
while [ -d "$dir" ]; do
	# Read before the flush, so output written ahead of the exit code is printed.
	code=$(cat "$dir/make.exit" 2>/dev/null)
	flush
	[ -n "$code" ] && exit "$code"
	sleep 0.05
done
exit 1
`

const fakeGoBody = `#!/bin/sh
dir=$(cd "$(dirname "$0")/.." && pwd)
if [ "$1" != list ]; then
	echo "fake go: unexpected $*" >&2
	exit 2
fi
echo "$$ $(pwd -P) $*" >> "$dir/go.calls"
while [ -d "$dir" ] && [ -e "$dir/go.hold" ]; do sleep 0.05; done
if [ -e "$dir/go.fail" ]; then
	cat "$dir/go.fail" >&2
	exit 1
fi
cat "$dir/go.target"
`

// Setup writes the checkouts, the fakes and go.target into dir for one of
// spec.DevBuildShapes, and returns the config that points the server at the
// first checkout. restartBinary is what a restart starts.
func Setup(dir, shape, restartBinary string) (config []string, err error) {
	for _, name := range []string{"checkout", "checkout-2"} {
		// A stale install, so Dev mode runs the fake pnpm's held one.
		if err := WriteCheckout(filepath.Join(dir, name), true); err != nil {
			return nil, err
		}
	}
	if err := os.MkdirAll(Bin(dir), 0o755); err != nil {
		return nil, err
	}
	for name, body := range map[string]string{"make": fakeMakeBody, "go": fakeGoBody} {
		if err := os.WriteFile(filepath.Join(Bin(dir), name), []byte(body), 0o755); err != nil {
			return nil, err
		}
	}
	target := restartBinary
	if shape == "mismatch" {
		target = filepath.Join(dir, "gobin", "gx")
	}
	if err := os.WriteFile(filepath.Join(dir, "go.target"), []byte(target+"\n"), 0o644); err != nil {
		return nil, err
	}
	if shape == "no-checkout" {
		return nil, nil
	}
	return []string{"server.web.dev-dir=" + filepath.Join(dir, "checkout")}, nil
}

// WriteCheckout writes a Dev checkout at dir. stale makes node_modules older
// than pnpm-lock.yaml, so Dev mode installs.
func WriteCheckout(dir string, stale bool) error {
	webui := filepath.Join(dir, "webui")
	if err := os.MkdirAll(filepath.Join(webui, "node_modules"), 0o755); err != nil {
		return err
	}
	for name, body := range map[string]string{"package.json": "{}\n", "pnpm-lock.yaml": "lockfileVersion: '9.0'\n"} {
		if err := os.WriteFile(filepath.Join(webui, name), []byte(body), 0o644); err != nil {
			return err
		}
	}
	lockAge, modulesAge := -time.Hour, time.Duration(0)
	if stale {
		lockAge, modulesAge = 0, -time.Hour
	}
	now := time.Now()
	for name, age := range map[string]time.Duration{"pnpm-lock.yaml": lockAge, "node_modules": modulesAge} {
		at := now.Add(age)
		if err := os.Chtimes(filepath.Join(webui, name), at, at); err != nil {
			return fmt.Errorf("age %s: %w", name, err)
		}
	}
	return nil
}
