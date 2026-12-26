package brief

import (
	"errors"
	"io"
)

type WebBuild struct{ noRerun }

func (WebBuild) Name() string { return "web-build" }

// Plan runs the make target at the git root, wherever brief was called from.
func (WebBuild) Plan(env []string, dir string, args []string) (Invocation, error) {
	if len(args) > 0 {
		return Invocation{}, errors.New("web-build takes no arguments")
	}
	root, err := GitRoot(dir)
	if err != nil {
		return Invocation{}, err
	}
	exe, err := LookPath(env, "make")
	if err != nil {
		return Invocation{}, errors.New("make not found on PATH")
	}
	return Invocation{Bin: exe, Argv: []string{"web-build"}, Dir: root}, nil
}

// Parse groups type errors as `brief tsc` does; install or Vite errors have none.
func (WebBuild) Parse(out []byte, exit int) Outcome {
	if exit == 0 {
		return Outcome{Units: 1, Summary: "web UI built"}
	}
	return Tsc{}.Parse(out, exit)
}

// Report prints the error lines of a failed step's output; cuts name log.
func (b WebBuild) Report(w io.Writer, out []byte, log string) {
	units := b.Parse(out, 1).Failures
	renderUnitsTrimmed(w, units, renderOpts{maxFull: maxFullUnits, hint: func(Unit) string { return log }})
	if len(units) == 0 {
		rawHead(w, out, log)
	}
}
