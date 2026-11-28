package brief

import "errors"

// WebBuild wraps `make web-build` of the checkout.
type WebBuild struct{}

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

// Parse groups type errors as `brief tsc` does. Any other failure (install,
// Vite) yields no units, so the report falls back to the raw head of the output.
func (WebBuild) Parse(out []byte, exit int) Outcome {
	if exit == 0 {
		return Outcome{Units: 1, Summary: "web UI built"}
	}
	return Tsc{}.Parse(out, exit)
}

func (WebBuild) RerunArgs([]string, []Unit) []string { return nil }

func (WebBuild) NarrowArgs([]string, string) []string { return nil }

func (WebBuild) SplitTestName(name string) (string, string) { return noSplit(name) }
