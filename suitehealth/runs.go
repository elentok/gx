package suitehealth

import (
	"cmp"
	"fmt"
	"io"
	"slices"

	"github.com/elentok/gx/check"
)

// Runs prints the last n gx check runs of project, oldest first, each failed
// one with its failed kinds, their check logs and failing tests.
func Runs(dataDir, project string, n int, w io.Writer) int {
	recs, err := check.ReadRecords(dataDir, project)
	if err != nil {
		fmt.Fprintf(w, "brief failures: %v\n", err)
		return ExitCantRun
	}
	if len(recs) == 0 {
		fmt.Fprintf(w, "brief: no gx check run recorded for project %s\n", project)
		return ExitCantRun
	}
	for _, r := range recs[max(0, len(recs)-n):] {
		status := "FAIL"
		switch r.Exit {
		case check.ExitPass:
			status = "PASS"
		case check.ExitNone:
			status = "SKIP"
		}
		fmt.Fprintf(w, "%s %s %s %s\n", r.Time, r.Scope, cmp.Or(r.Branch, "-"), status)
		for _, k := range r.Kinds {
			if k.Status == check.StatusFail {
				printFailedKind(w, k)
			}
		}
	}
	return ExitPass
}

func printFailedKind(w io.Writer, k check.KindRecord) {
	fmt.Fprintf(w, "  %s %s\n", k.Kind, k.Log)
	var printed []string
	for _, name := range k.Failed {
		if slices.Contains(printed, name) {
			continue
		}
		printed = append(printed, name)
		if slices.Contains(k.Slow, name) {
			name += " (slow)"
		}
		fmt.Fprintf(w, "    %s\n", name)
	}
}
