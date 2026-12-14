package check

import (
	"os"
	"strings"
	"testing"

	"github.com/elentok/gx/testutil"
)

// fallbackRun commits affectedModule plus extra, then change, and runs an
// affected run since the first commit. It returns the affected line and
// whether the run asked for the exclusive (full) path.
func fallbackRun(t *testing.T, checks string, extra, change map[string]string) (string, bool) {
	t.Helper()
	repo := repoWithChecks(t, checks)
	for name, body := range affectedModule {
		testutil.WriteFile(t, repo, name, body)
	}
	for name, body := range extra {
		testutil.WriteFile(t, repo, name, body)
	}
	testutil.CommitAll(t, repo, "module")
	for name, body := range change {
		testutil.WriteFile(t, repo, name, body)
	}
	testutil.CommitAll(t, repo, "change")
	full := false
	res, err := Run(Options{Dir: repo, DataDir: t.TempDir(), StateDir: t.TempDir(), Kinds: []string{"test"}, Mode: ModeSince, Since: "HEAD~1", Affected: true, Env: os.Environ(),
		OnFull: func() string { full = true; return "" }})
	if err != nil {
		t.Fatal(err)
	}
	return res.Affected, full
}

func TestAffectedFallbackDefaultFiles(t *testing.T) {
	const checks = `{"test":{"full":"FOO=1 scripts/t.sh"}}`
	extra := map[string]string{"scripts/t.sh": "#!/bin/sh\ntrue\n"}
	for name, body := range map[string]string{
		"go.mod":          affectedModule["go.mod"] + "\n// edit\n",
		"go.sum":          "x\n",
		".gx/checks.json": `{"test":{"full":"FOO=1 scripts/t.sh"}}` + "\n",
		"scripts/t.sh":    "#!/bin/sh\ntrue\n# edit\n",
	} {
		got, full := fallbackRun(t, checks, extra, map[string]string{name: body})
		if !strings.HasPrefix(got, "affected: fell back to the full test command ("+name+" changed") || !full {
			t.Errorf("%s: got %q, full=%v", name, got, full)
		}
	}
}

func TestAffectedFallbackWhenGoListFails(t *testing.T) {
	// An unknown flag in GOFLAGS makes `go list` exit non-zero.
	t.Setenv("GOFLAGS", "-bogusflag")
	got, full := fallbackRun(t, `{"test":{"full":"true"}}`, nil, map[string]string{"leaf/leaf.go": "package leaf\n\nfunc L() int { return 2 }\n"})
	if !strings.HasPrefix(got, "affected: fell back to the full test command (go list failed: ") || !full {
		t.Errorf("got %q, full=%v", got, full)
	}
}

func TestAffectedFallbackConfigGlob(t *testing.T) {
	got, full := fallbackRun(t, `{"test":{"full":"true","fallback":["docs/**"]}}`, nil, map[string]string{"docs/a/b.md": "x\n"})
	if want := `affected: fell back to the full test command (docs/a/b.md changed (matches fallback glob "docs/**"))`; got != want || !full {
		t.Errorf("got %q, full=%v, want %q", got, full, want)
	}
}

func TestAffectedFallbackTestutilDoesNotFallBack(t *testing.T) {
	got, full := fallbackRun(t, `{"test":{"full":"true"}}`, nil, map[string]string{"testutil/tu/tu.go": "package tu\n\nfunc U() int { return 2 }\n"})
	if full || !strings.HasPrefix(got, "affected: picked") {
		t.Errorf("got %q, full=%v", got, full)
	}
}

func TestAffectedFallbackNoScriptInFullCommand(t *testing.T) {
	got, full := fallbackRun(t, `{"test":{"full":"true"}}`, nil, map[string]string{"other/other.go": "package other\n\nfunc O() int { return 2 }\n"})
	if full || got != "affected: picked ./other" {
		t.Errorf("got %q, full=%v", got, full)
	}
}

func TestAffectedFallbackGlobMapAddsPackages(t *testing.T) {
	got, full := fallbackRun(t, `{"test":{"full":"true","affected-map":{"docs/**":["./helper","other"]}}}`, nil, map[string]string{"docs/x.md": "x\n"})
	if want := "affected: picked ./helper ./other"; got != want || full {
		t.Errorf("got %q, full=%v, want %q", got, full, want)
	}
}
