package migrations

import (
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/elentok/gx/ralphloop/metrics"
	"github.com/elentok/gx/tokenledger"
)

// Pools reconciled response spend by root, root start date (UTC) and the group
// the ledger assigns the root. A child's spend goes to its root's cohort, and a
// response at or after the cutoff is excluded.
func TestCorrectedClaudeBaselineCohorts(t *testing.T) {
	dirs, root, _ := attrStore(t)
	home, _ := dirs.Home()
	in := filepath.Join(home, "dev", "app")
	outside := filepath.Join(filepath.Dir(home), "elsewhere")

	open := func(cwd, extra, text string) string {
		return `{"type":"user","cwd":` + strconv.Quote(cwd) + `,` + extra + userLine(text) + "}\n"
	}
	design := `{"type":"user","cwd":` + strconv.Quote(in) + `,` + cmdLine("gx-design") + "}\n"
	line := func(ts, id string, out int, extra string) string {
		return fmt.Sprintf(`{"type":"assistant","timestamp":%q,"requestId":"req_%s",%s"message":{"id":"msg_%s","model":"claude-sonnet-4-5","usage":{"input_tokens":0,"output_tokens":%d}}}`+"\n", ts, id, extra, id, out)
	}
	child := func(rootID string) string { return `"sessionId":"` + rootID + `","isSidechain":true,` }

	writeTranscript(t, home, "i-nov14.jsonl", open(in, "", "hello"), line("2026-11-14T10:00:00Z", "a", 1000, ""))
	writeTranscript(t, home, "i-nov21.jsonl", open(in, "", "hello"), line("2026-11-21T23:59:00Z", "b", 2000, ""))
	// Recorded after the root's cohort ended, and copied into a second file.
	writeTranscript(t, home, "i-nov21/subagents/a.jsonl", line("2026-11-22T00:05:00Z", "c", 3000, child("i-nov21")))
	writeTranscript(t, home, "i-nov21/subagents/b.jsonl", line("2026-11-22T00:06:00Z", "c", 3000, child("i-nov21")))
	writeTranscript(t, home, "d-nov20.jsonl", design, line("2026-11-20T10:00:00Z", "d", 4000, ""))
	writeTranscript(t, home, "i-nov22.jsonl", open(in, "", "hello"), line("2026-11-22T00:00:00Z", "e", 2000, ""))
	writeTranscript(t, home, "d-nov22.jsonl", design, line("2026-11-22T09:00:00Z", "f", 4000, ""))
	writeTranscript(t, home, "d-nov27.jsonl", design, line("2026-11-27T23:59:00Z", "g", 8000, ""))
	writeTranscript(t, home, "d-nov28.jsonl", design, line("2026-11-28T00:00:00Z", "h", 5000, ""))
	writeTranscript(t, home, "i-dec7.jsonl", open(in, "", "hello"),
		line("2026-12-07T12:00:00Z", "i", 6000, ""), line("2026-12-08T00:00:00Z", "j", 90000, ""))
	// SDK and out-of-scope roots are Other: in neither group's cohort.
	writeTranscript(t, home, "sdk-nov15.jsonl", open(in, `"entrypoint":"sdk-cli",`, "hello"), line("2026-11-15T10:00:00Z", "k", 7000, ""))
	writeTranscript(t, home, "out-nov23.jsonl", open(outside, "", "hello"), line("2026-11-23T10:00:00Z", "l", 7000, ""))

	attr, err := Attribute(dirs, root)
	if err != nil {
		t.Fatal(err)
	}
	obs, err := metrics.ClaudeObservations(home)
	if err != nil {
		t.Fatal(err)
	}
	cutoff := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	start := map[string]time.Time{}
	spend := map[string]float64{}
	for _, r := range metrics.ReconcileClaudeResponses(obs, time.UTC).Responses {
		if len(r.Roots) != 1 || !r.At.Before(cutoff) {
			continue
		}
		id := r.Roots[0]
		spend[id] += r.CostUSD
		if s, ok := start[id]; !ok || r.At.Before(s) {
			start[id] = r.At
		}
	}
	cohortOf := func(at time.Time) int {
		switch day := at.UTC().Format("2006-01-02"); {
		case day >= "2026-11-14" && day <= "2026-11-21":
			return 0
		case day >= "2026-11-22" && day <= "2026-11-27":
			return 1
		case day >= "2026-11-28" && day <= "2026-12-07":
			return 2
		}
		return -1
	}

	type stat struct {
		n   int
		sum float64
	}
	var inter, pooled [3]stat
	for id, cost := range spend {
		c := cohortOf(start[id])
		if c < 0 {
			continue
		}
		switch attr.Of(id).Group {
		case tokenledger.GroupInteractive:
			inter[c].n++
			inter[c].sum += cost
		case tokenledger.GroupDesign:
			pooled[c].n++
			pooled[c].sum += cost
		}
	}
	wantInter := [3]stat{{2, 0.09}, {1, 0.03}, {1, 0.09}}
	wantDesign := [3]stat{{1, 0.06}, {2, 0.18}, {1, 0.075}}
	for c := range 3 {
		for _, g := range []struct {
			name      string
			got, want stat
		}{{"interactive", inter[c], wantInter[c]}, {"design", pooled[c], wantDesign[c]}} {
			if g.got.n != g.want.n || math.Abs(g.got.sum-g.want.sum) > 1e-9 {
				t.Errorf("cohort %d %s = %d roots / %v USD, want %d / %v", c+1, g.name, g.got.n, g.got.sum, g.want.n, g.want.sum)
				continue
			}
			wantMean := g.want.sum / float64(g.want.n)
			if mean := g.got.sum / float64(g.got.n); math.Abs(mean-wantMean) > 1e-9 {
				t.Errorf("cohort %d %s mean = %v, want %v", c+1, g.name, mean, wantMean)
			}
		}
	}
}
