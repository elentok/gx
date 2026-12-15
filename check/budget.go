package check

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/testbudgets"
)

// budgetsFile is the committed per-package time budget, relative to the repo root.
const budgetsFile = testbudgets.File

// loadBudgets reads the budgets file; nil with no error means there is none.
func loadBudgets(root string) (*testbudgets.Budgets, error) {
	data, err := os.ReadFile(filepath.Join(root, budgetsFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", budgetsFile, err)
	}
	b, err := testbudgets.Parse(data)
	if err != nil {
		return nil, err
	}
	return &b, nil
}

// packageSeconds sums the seconds of the leaf tests of this run's `gx brief
// go-test` calls, per package. A parent whose subtests ran is not counted.
func (r *runner) packageSeconds(kind string) (map[string]float64, error) {
	durations := map[string]int64{}
	err := brief.ScanIndex(r.dataDir, r.runID, func(l brief.IndexEntry) {
		if l.CheckRun != r.runID || l.CheckKind != kind || l.Tool != "go-test" {
			return
		}
		maps.Copy(durations, l.TestDurations)
	})
	if err != nil {
		return nil, err
	}
	parents := map[string]bool{}
	for name := range durations {
		for i, c := range name {
			if c == '/' {
				parents[name[:i]] = true
			}
		}
	}
	var tool brief.GoTest
	sums := map[string]float64{}
	for name, ms := range durations {
		if parents[name] {
			continue
		}
		pkg, _ := tool.SplitTestName(name)
		sums[pkg] += float64(ms) / 1000
	}
	return sums, nil
}

// enforceBudget fails a passing full test run in which a package's tests
// together took longer than its budget, or in which an override is stale.
// On a loaded machine it only warns.
func (r *runner) enforceBudget(res *KindResult) {
	if r.mode != ModeFull || res.Status != StatusPass {
		return
	}
	budgets, err := loadBudgets(r.root)
	if err != nil {
		res.Status, res.Tail = StatusFail, []string{err.Error()}
		return
	}
	if budgets == nil || budgets.Default <= 0 {
		return
	}
	sums, err := r.packageSeconds(res.Kind)
	if err != nil {
		res.Status, res.Tail = StatusFail, []string{err.Error()}
		return
	}
	var msgs []string
	for pkg, s := range sums {
		if limit := budgets.For(pkg); s > limit {
			msgs = append(msgs, fmt.Sprintf("package %s tests took %.2fs, over its %.0fs budget", pkg, s, limit))
		}
	}
	// An override whose package would fit the default with 25% headroom only
	// hides growth. A package absent from the run is not judged.
	for pkg := range budgets.Packages {
		if s, ok := sums[pkg]; ok && s*1.25 <= budgets.Default {
			msgs = append(msgs, fmt.Sprintf("package %s tests took %.2fs, within the %.0fs default: delete the override for %s from %s", pkg, s, budgets.Default, pkg, budgetsFile))
		}
	}
	if len(msgs) == 0 {
		return
	}
	slices.Sort(msgs)
	if load := r.loadAvg(); highLoad(load) {
		res.Warnings = append(res.Warnings, fmt.Sprintf("test budget findings under high load (load %.2f): %s", load, strings.Join(msgs, "; ")))
		return
	}
	res.Status, res.Tail = StatusFail, msgs
}
