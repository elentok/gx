package projects

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/config"
)

// goCacheRoots grants the caches the agent's Go tooling already uses. Keeping
// those paths means gopls, gx checks and the host need no extra cache copies.
func goCacheRoots(dirs config.Dirs) []string {
	env := dirs.Environ()
	home, _ := dirs.Home()
	if resolved, err := filepath.EvalSymlinks(home); err == nil {
		home = resolved
	}
	caches := struct{ GOCACHE, GOMODCACHE string }{dirs.Getenv("GOCACHE"), dirs.Getenv("GOMODCACHE")}
	if caches.GOCACHE == "" || caches.GOMODCACHE == "" {
		if goBin, err := brief.LookPath(env, "go"); err == nil && filepath.IsAbs(goBin) {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, goBin, "env", "-json", "GOCACHE", "GOMODCACHE")
			// The path query does not need to fetch a Go toolchain.
			cmd.Env = append(append([]string{}, env...), "GOTOOLCHAIN=local")
			if out, err := cmd.Output(); err == nil {
				_ = json.Unmarshal(out, &caches)
			}
		}
	}
	var roots []string
	for _, path := range []string{caches.GOCACHE, caches.GOMODCACHE} {
		if !filepath.IsAbs(path) {
			continue
		}
		path = filepath.Clean(path)
		if filepath.Dir(path) == path || path == filepath.Clean(home) {
			continue
		}
		if err := os.MkdirAll(path, 0o700); err != nil {
			continue
		}
		if resolved, err := filepath.EvalSymlinks(path); err == nil && resolved != home && filepath.Dir(resolved) != resolved {
			roots = append(roots, resolved)
		}
	}
	return roots
}
