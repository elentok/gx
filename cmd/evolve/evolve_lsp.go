package evolve

import (
	"cmp"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/elentok/gx/lspcalls"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/slicelookup"
)

// Thresholds of the language-server digest. A rate is only judged on a group
// with at least lspMinCalls calls: one unused symbol is a 100% empty rate.
const (
	lspMinCalls        = 5
	lspEmptyPercent    = 20
	lspFallbackPercent = 20
	lspP95LimitMS      = 10_000
	lspMaxSlowest      = 3
	lspMaxErrorSamples = 3
	lspMaxErrorChars   = 120
)

// LSPRow is one tool and subcommand of the language-server log, in the epic's
// window.
type LSPRow struct {
	Tool       string   `json:"tool"`
	Subcommand string   `json:"subcommand"`
	Calls      int      `json:"calls"`
	OK         int      `json:"ok"`
	Error      int      `json:"error"`
	Timeout    int      `json:"timeout"`
	Empty      int      `json:"empty"`
	FallbackRg int      `json:"fallback_rg"`
	P50MS      int64    `json:"p50_ms"`
	P95MS      int64    `json:"p95_ms"`
	MaxMS      int64    `json:"max_ms"`
	Slowest    []string `json:"slowest,omitempty"`
	Errors     []string `json:"errors,omitempty"`
}

// LSPDigest is what `evolve inputs` reports from the language-server log
// (lsp-calls.jsonl): counts and timings per tool and subcommand, and the
// anomalies code found. The model reads this, never the log.
type LSPDigest struct {
	// Epics are the project:epic addresses whose records count: the epic, and
	// the Design whose drafts made its tickets.
	Epics []string `json:"epics"`
	// NoEpic counts records written before records carried an epic; they are
	// skipped.
	NoEpic    int      `json:"no_epic,omitempty"`
	Checkouts int      `json:"checkouts"`
	Commits   int      `json:"commits"`
	BadLines  int      `json:"bad_lines,omitempty"`
	Rows      []LSPRow `json:"rows,omitempty"`
	// Anomalies are findings, one line each.
	Anomalies []string `json:"anomalies,omitempty"`
	// NotRead says why the log was not read, "" when it was.
	NotRead string `json:"not_read,omitempty"`
}

// buildLSPDigest digests the calls logged under any of epics. It is nil when
// there is no state dir to read.
func buildLSPDigest(stateDir string, epics []string) *LSPDigest {
	if stateDir == "" {
		return nil
	}
	d := &LSPDigest{Epics: epics}
	all, bad, err := lspcalls.Read(stateDir)
	switch {
	case os.IsNotExist(err):
		d.NotRead = "no log at " + lspcalls.Path(stateDir)
		return d
	case err != nil:
		d.NotRead = err.Error()
		return d
	}
	var recs []lspcalls.Record
	for _, r := range all {
		switch {
		case r.Epic == "":
			d.NoEpic++
		case slices.Contains(epics, r.Epic):
			recs = append(recs, r)
		}
	}
	d.BadLines = bad
	cwds, commits := map[string]bool{}, map[string]bool{}
	groups := map[[2]string][]lspcalls.Record{}
	for _, r := range recs {
		cwds[r.Cwd], commits[r.Commit] = true, true
		k := [2]string{r.Tool, r.Subcommand}
		groups[k] = append(groups[k], r)
	}
	d.Checkouts, d.Commits = len(cwds), len(commits)
	keys := slices.SortedFunc(func(yield func([2]string) bool) {
		for k := range groups {
			if !yield(k) {
				return
			}
		}
	}, func(a, b [2]string) int { return cmp.Or(strings.Compare(a[0], b[0]), strings.Compare(a[1], b[1])) })
	for _, k := range keys {
		row := lspRow(k[0], k[1], groups[k])
		d.Rows = append(d.Rows, row)
		d.Anomalies = append(d.Anomalies, lspAnomalies(row)...)
	}
	return d
}

func lspRow(tool, sub string, recs []lspcalls.Record) LSPRow {
	row := LSPRow{Tool: tool, Subcommand: sub, Calls: len(recs)}
	durations := make([]int64, 0, len(recs))
	for _, r := range recs {
		durations = append(durations, r.DurationMS)
		switch r.Status {
		case lspcalls.StatusOK:
			row.OK++
		case lspcalls.StatusTimeout:
			row.Timeout++
		case lspcalls.StatusEmpty:
			row.Empty++
		default:
			row.Error++
		}
		if r.FallbackRg {
			row.FallbackRg++
		}
		if r.Status == lspcalls.StatusError && len(row.Errors) < lspMaxErrorSamples {
			msg := r.Error
			if len(msg) > lspMaxErrorChars {
				msg = msg[:lspMaxErrorChars] + " ..."
			}
			row.Errors = append(row.Errors, r.Position+": "+msg)
		}
	}
	slices.Sort(durations)
	row.P50MS, row.P95MS, row.MaxMS = percentile(durations, 50), percentile(durations, 95), durations[len(durations)-1]
	slow := slices.Clone(recs)
	// Stable, so equal durations keep log order.
	slices.SortStableFunc(slow, func(a, b lspcalls.Record) int { return cmp.Compare(b.DurationMS, a.DurationMS) })
	for _, r := range slow[:min(len(slow), lspMaxSlowest)] {
		row.Slowest = append(row.Slowest, fmt.Sprintf("%s %dms %s", r.Position, r.DurationMS, r.Status))
	}
	return row
}

// percentile is the nearest-rank percentile of sorted values.
func percentile(sorted []int64, p int) int64 {
	i := (p*len(sorted)+99)/100 - 1
	return sorted[max(0, min(i, len(sorted)-1))]
}

func lspAnomalies(r LSPRow) []string {
	name := r.Tool + " " + r.Subcommand
	var out []string
	if r.Timeout > 0 {
		out = append(out, fmt.Sprintf("%s: %d of %d calls timed out", name, r.Timeout, r.Calls))
	}
	if r.Calls >= lspMinCalls && r.Empty*100 > lspEmptyPercent*r.Calls {
		out = append(out, fmt.Sprintf("%s: %d of %d calls returned nothing (over %d%%)", name, r.Empty, r.Calls, lspEmptyPercent))
	}
	if r.Calls >= lspMinCalls && r.FallbackRg*100 > lspFallbackPercent*r.Calls {
		out = append(out, fmt.Sprintf("%s: %d of %d calls fell back to rg (over %d%%)", name, r.FallbackRg, r.Calls, lspFallbackPercent))
	}
	if r.P95MS > lspP95LimitMS {
		out = append(out, fmt.Sprintf("%s: p95 %dms is over %dms", name, r.P95MS, lspP95LimitMS))
	}
	return out
}

func printLSPDigest(w io.Writer, d *LSPDigest) error {
	if d == nil {
		return nil
	}
	var b strings.Builder
	b.WriteString("\n### LSP calls\n")
	if d.NotRead != "" {
		fmt.Fprintf(&b, "Not read: lsp log (%s)\n", d.NotRead)
		_, err := io.WriteString(w, b.String())
		return err
	}
	calls := 0
	for _, r := range d.Rows {
		calls += r.Calls
	}
	fmt.Fprintf(&b, "lsp epics: %s; %d calls, %d checkouts, %d commits\n",
		strings.Join(d.Epics, ", "), calls, d.Checkouts, d.Commits)
	if d.NoEpic > 0 {
		fmt.Fprintf(&b, "lsp log: skipped %d records with no epic\n", d.NoEpic)
	}
	if d.BadLines > 0 {
		fmt.Fprintf(&b, "lsp log: skipped %d unreadable lines\n", d.BadLines)
	}
	for _, r := range d.Rows {
		fmt.Fprintf(&b, "lsp: %s %s: %d calls, ok %d, error %d, timeout %d, empty %d, fallback_rg %d, p50 %dms, p95 %dms, max %dms\n",
			r.Tool, r.Subcommand, r.Calls, r.OK, r.Error, r.Timeout, r.Empty, r.FallbackRg, r.P50MS, r.P95MS, r.MaxMS)
		fmt.Fprintf(&b, "  slowest: %s\n", strings.Join(r.Slowest, "; "))
		for _, e := range r.Errors {
			fmt.Fprintf(&b, "  error: %s\n", e)
		}
	}
	for _, a := range d.Anomalies {
		fmt.Fprintf(&b, "lsp anomaly: %s\n", a)
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// lspEpics is the epic and, for a Slice, its Design: a Design's drafts run under
// the map epic, before any Slice exists. Every Slice of a Design so shares the
// Design's calls.
func lspEpics(env evolveEnv, t evolveTarget) []string {
	out := []string{t.project + ":" + t.name}
	dir, err := tickets.ProjectDirByName(env.storePath, t.project)
	if err != nil {
		return out
	}
	if design, ok, err := slicelookup.DesignOf(dir, t.name); err == nil && ok && design != t.name {
		out = append(out, t.project+":"+design)
	}
	return out
}
