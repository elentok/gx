package deps

import (
	"runtime"
	"slices"

	"github.com/elentok/gx/harness"
)

// PnpmDirs is pnpm's home when the worktree at cwd uses pnpm, else nothing.
// pnpm writes there during installs and runs, and claude asks about the dir on
// every new session unless the launch adds it up front.
// PNPM_HOME is read from the whole launch env (server env, then launchEnv), so
// an empty row is not skipped past.
func PnpmDirs(cwd string, serverEnv, launchEnv []string, home string) []string {
	if !UsesPnpm(cwd) {
		return nil
	}
	pnpmHome := []string{"PNPM_HOME=" + harness.LookupEnv(slices.Concat(serverEnv, launchEnv), "PNPM_HOME")}
	if d := PnpmHome(pnpmHome, home, runtime.GOOS); d != "" {
		return []string{d}
	}
	return nil
}
