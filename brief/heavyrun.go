package brief

import (
	"cmp"
	"slices"

	"github.com/elentok/gx/brief/gopkgs"
)

// EnvHeavyRun marks what a heavy run starts.
const EnvHeavyRun = "GX_HEAVY_RUN"

// Marked reports whether env is that of a process started by a check or a heavy
// run. It takes no check lock hold: it would wait for the run that started it.
func Marked(env []string) bool {
	heavy, _ := envValue(env, EnvHeavyRun)
	check, _ := envValue(env, EnvCheckRun)
	return cmp.Or(heavy, check) != ""
}

// heavyRun reports whether a run in dir needs a check lock hold.
func heavyRun(tool Tool, dir string, args []string) bool {
	root, err := GitRoot(dir)
	if err != nil {
		root = dir
	}
	_, goTest := tool.(GoTest)
	return goTest && gopkgs.Heavy(root, dir, args)
}

// holdForRun takes the hold of a heavy run and marks o.Env for its children.
func holdForRun(tool Tool, o *Options, dir string) (release func(), err error) {
	if o.HoldTests == nil || Marked(o.Env) || !heavyRun(tool, dir, o.Args) {
		return func() {}, nil
	}
	if release, err = o.HoldTests(o.Stop); err == nil {
		o.Env = append(slices.Clip(o.Env), EnvHeavyRun+"=1")
	}
	return release, err
}
