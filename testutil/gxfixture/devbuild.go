package main

import (
	"path/filepath"

	"github.com/elentok/gx/testutil/gxfixture/devbuildseed"
	"github.com/elentok/gx/testutil/vitefake"
)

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
	path := hidePathNames(envPath(f.env), filepath.Join(f.root, "hostbin-devbuild"), "make", "go")
	f.env = prependPath(append(f.env, "PATH="+path), bin)
	return config, nil
}
