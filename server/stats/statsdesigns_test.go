package stats_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire/statspage"
)

// withSlices lists the epics as the Slices of the map file md.
func withSlices(md string, epics ...string) string {
	list := "slices:\n"
	for _, e := range epics {
		list += "  - {epic: " + e + "}\n"
	}
	return strings.Replace(md, "kind: map\n", "kind: map\n"+list, 1)
}

func designMap(step string, completedDaysAgo int, extra string) string {
	return "---\nkind: map\nstatus: done\ndesign_step: " + step + "\ncompleted_at: " + statsStamp(completedDaysAgo) + "\n" + extra + "---\n"
}

func implIssue(id, typ, status, extra, body string) string {
	return "---\nid: \"" + id + "\"\nstatus: " + status + "\ntype: " + typ + "\n" + extra + "---\n\n# " + id + "\n" + body
}

const alphaSaved = `design_gx_version: v1.2.3
design_step_stats:
  spec: {seconds: 100, cost: 1, tokens: 10}
  claim_check: {seconds: 20, cost: 0.5, tokens: 5}
  review: {seconds: 30, cost: 1.5, tokens: 15}
  ticket_writing: {seconds: 50, cost: 3, tokens: 30}
design_writer_stats:
  - {writer: 1, tickets: 3, seconds: 40, cost: 1, peak_context: 1000, tool_calls: 10}
  - {writer: 2, tickets: 1, seconds: 20}
design_faults: {failed_writers: 1, restarted_writers: 0, wrong_claims: 2}
`

// betaSaved is a Design filled in part: no gx version, and a step with no time.
const betaSaved = `design_step_stats:
  spec: {cost: 3, tokens: 20}
design_faults: {failed_writers: 3}
`

func designStatsStore(t *testing.T) (get func(query string) statspage.Stats) {
	t.Helper()
	return statsStore(t, func(store string) {
		const open = "---\nstatus: open\n---\n"
		const friction = "friction:\n  pauses_by_reason:\n    blocked-pane: 1\n"
		rigs.WriteProjectEpic(t, store, "proj", "alpha", withSlices(designMap("done", 1, alphaSaved), "alpha-impl"), nil)
		rigs.WriteProjectEpic(t, store, "proj", "alpha-impl", open, map[string]string{
			// Paused by its log, deviates, above twice its estimate.
			"01-a.md": implIssue("01", "implement", "done",
				"total_tokens: 10\nactual_cost: 2\nactual_context_window: 150000\nprefix_tokens: 50000\nexpected_context_window: 40000\n",
				"\n## Spec deviations\n\n- narrowed the scope\n"),
			"01-a.jsonl": `{"seq":1,"type":"pause.question","summary":"which?"}` + "\n",
			// Paused by its friction stamp (no log), inside its estimate.
			"02-b.md": implIssue("02", "implement", "done",
				friction+"total_tokens: 10\nactual_cost: 4\nactual_context_window: 90000\nexpected_context_window: 40000\n",
				"\n## Spec deviations\n\n- None.\n"),
			"03-review.md": implIssue("03", "code-review", "done", "total_tokens: 10\nactual_cost: 100\n", ""),
			"03a-fix.md":   implIssue("03a", "implement", "done", "parent: \"03\"\ntotal_tokens: 10\nactual_cost: 100\n", ""),
			"04-verify.md": implIssue("04", "verify", "done", "", ""),
			// A fork is not published. Its log wins over its friction stamp.
			"05-fork.md":    implIssue("05", "implement", "done", "parent: \"01\"\n"+friction+"total_tokens: 10\nactual_cost: 6\n", ""),
			"05-fork.jsonl": `{"seq":1,"type":"note","summary":"x"}` + "\n",
		})
		rigs.WriteProjectEpic(t, store, "proj", "beta", withSlices(designMap("branch", 17, betaSaved), "beta-impl"), nil)
		rigs.WriteProjectEpic(t, store, "proj", ".archive/beta-impl", open, map[string]string{
			"01-a.md": implIssue("01", "implement", "done", "total_tokens: 10\nactual_cost: 8\n", "\n## Spec deviations\n\nn/a\n"),
		})
		rigs.WriteProjectEpic(t, store, "other", "gamma", designMap("done", 1, "design_gx_version: v2\n"), nil)
		rigs.WriteProjectEpic(t, store, "proj", "unfinished", designMap("create-tickets", 1, "design_gx_version: v1\n"), nil)
		rigs.WriteProjectEpic(t, store, "proj", "unsaved", designMap("done", 1, ""), nil)
	})
}

func designRows(s statspage.Stats) []string {
	out := []string{}
	for _, r := range s.Designs.Rows {
		out = append(out, r.Project+"/"+r.Map)
	}
	return out
}

func wantJSON(t *testing.T, what string, got any, want string) {
	t.Helper()
	b, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != want {
		t.Errorf("%s = %s\nwant %s", what, b, want)
	}
}

func TestStats_DesignRowsAndMediansComeFromTheSavedFieldsAndImplTickets(t *testing.T) {
	t.Parallel()
	s := designStatsStore(t)("?range=30&project=proj")
	wantJSON(t, "rows", designRows(s), `["proj/alpha","proj/beta"]`)
	if len(s.Designs.Rows) != 2 {
		return
	}
	alpha, beta := s.Designs.Rows[0], s.Designs.Rows[1]
	wantJSON(t, "alpha", alpha, `{"project":"proj","map":"alpha","gx_version":"v1.2.3","values":{`+
		`"published_tickets":2,"seconds_per_ticket":100,"cost_per_ticket":3,`+
		`"spec":{"seconds":100,"cost":1,"tokens":10},"claim_check":{"seconds":20,"cost":0.5,"tokens":5},`+
		`"review":{"seconds":30,"cost":1.5,"tokens":15},"ticket_writing":{"seconds":50,"cost":3,"tokens":30},`+
		`"faults":{"failed_writers":1,"restarted_writers":0,"wrong_claims":2},`+
		`"quality":{"paused_share":0.6666666666666666,"deviation_share":0.3333333333333333,"overrun_share":0.5,`+
		`"fixes_per_ticket":0.3333333333333333,"build_cost_per_ticket":4}},`+
		`"writers":[{"writer":1,"tickets":3,"seconds":40,"cost":1,"peak_context":1000,"tool_calls":10},`+
		`{"writer":2,"tickets":1,"seconds":20}]}`)
	wantJSON(t, "beta", beta, `{"project":"proj","map":"beta","before_change":true,"values":{`+
		`"published_tickets":1,"cost_per_ticket":3,`+
		`"spec":{"cost":3,"tokens":20},"claim_check":{},"review":{},"ticket_writing":{},`+
		`"faults":{"failed_writers":3},`+
		`"quality":{"paused_share":0,"deviation_share":0,"fixes_per_ticket":0}}}`)
	// Only alpha has a gx version, so beta is in no median.
	wantJSON(t, "medians", s.Designs.Medians, `{`+
		`"published_tickets":2,"seconds_per_ticket":100,"cost_per_ticket":3,`+
		`"spec":{"seconds":100,"cost":1,"tokens":10},"claim_check":{"seconds":20,"cost":0.5,"tokens":5},`+
		`"review":{"seconds":30,"cost":1.5,"tokens":15},"ticket_writing":{"seconds":50,"cost":3,"tokens":30},`+
		`"faults":{"failed_writers":1,"restarted_writers":0,"wrong_claims":2},`+
		`"quality":{"paused_share":0.6666666666666666,"deviation_share":0.3333333333333333,"overrun_share":0.5,`+
		`"fixes_per_ticket":0.3333333333333333,"build_cost_per_ticket":4}}`)
	wantJSON(t, "writer medians", s.Designs.WriterMedians,
		`{"tickets":2,"seconds":30,"cost":1,"peak_context":1000,"tool_calls":10}`)
}

// pastDesign is a map with no gx version: its spec cost, and writer subagents
// that cost as much when writers is true.
func pastDesign(completedDaysAgo int, specCost string, writers bool, extra string) string {
	saved := "design_step_stats:\n  spec: {cost: " + specCost + "}\n" + extra
	if writers {
		saved += "design_writer_stats:\n  - {writer: 1, cost: " + specCost + "}\n"
	}
	return designMap("done", completedDaysAgo, saved)
}

func TestStats_BeforeTheChangeUsesPastDesignsWithWritersOfAnyDay(t *testing.T) {
	t.Parallel()
	get := statsStore(t, func(store string) {
		const open = "---\nstatus: open\n---\n"
		add := func(project, name, ticketMD string) {
			rigs.WriteProjectEpic(t, store, project, name, withSlices(ticketMD, name+"-impl"), nil)
			rigs.WriteProjectEpic(t, store, project, name+"-impl", open, map[string]string{
				"01-a.md": implIssue("01", "implement", "done", "total_tokens: 10\nactual_cost: 100\n", ""),
			})
		}
		add("proj", "run", pastDesign(1, "2", true, "design_build_cost: 7\n"))
		add("proj", "old", pastDesign(100, "4", true, ""))
		add("proj", "earlier", pastDesign(1, "40", false, ""))
		add("proj", "lost", designMap("done", 1, ""))
		add("proj", "new", designMap("done", 1, alphaSaved))
		add("other", "elsewhere", pastDesign(1, "40", true, ""))
	})
	d := get("?project=proj").Designs

	var marks []string
	for _, r := range d.Rows {
		if r.BeforeChange {
			marks = append(marks, r.Map+": before")
		} else {
			marks = append(marks, r.Map)
		}
	}
	wantJSON(t, "rows", marks, `["earlier: before","lost: before","new","run: before"]`)
	if len(d.Rows) != 4 {
		return
	}
	wantJSON(t, "no saved numbers", d.Rows[1].Values.Spec, `{}`)
	wantJSON(t, "no saved build cost", d.Rows[1].Values.Quality.BuildCostPerTicket, `null`)
	wantJSON(t, "saved build cost", d.Rows[3].Values.Quality.BuildCostPerTicket, `7`)

	b := d.BeforeChange
	wantJSON(t, "baseline designs", b.Designs, `2`)
	wantJSON(t, "baseline cost per ticket, spec and build",
		[]*float64{b.Medians.CostPerTicket, b.Medians.Spec.Cost, b.Medians.Quality.BuildCostPerTicket}, `[3,3,7]`)
	wantJSON(t, "baseline writers", b.WriterMedians, `{"cost":3}`)
	wantJSON(t, "30 days", get("?range=30&project=proj").Designs.BeforeChange, string(mustJSON(t, b)))
}

// A claim check is measured without a spec mark, so its sum alone is far too
// low to divide by the tickets.
func TestStats_DesignPerTicketNeedsTheSpecStep(t *testing.T) {
	t.Parallel()
	const claimOnly = "design_gx_version: v1\ndesign_step_stats:\n  claim_check: {seconds: 20, cost: 0.5, tokens: 5}\n"
	get := statsStore(t, func(store string) {
		rigs.WriteProjectEpic(t, store, "proj", "alpha", withSlices(designMap("done", 1, claimOnly), "alpha-impl"), nil)
		rigs.WriteProjectEpic(t, store, "proj", "alpha-impl", "---\nstatus: open\n---\n", map[string]string{
			"01-a.md": implIssue("01", "implement", "done", "", ""),
		})
	})
	d := get("").Designs
	wantJSON(t, "rows", len(d.Rows), `1`)
	if len(d.Rows) != 1 {
		return
	}
	for what, v := range map[string]any{"row": d.Rows[0].Values, "medians": d.Medians} {
		wantJSON(t, what, v, `{"published_tickets":1,"spec":{},`+
			`"claim_check":{"seconds":20,"cost":0.5,"tokens":5},"review":{},"ticket_writing":{},"faults":{},`+
			`"quality":{"paused_share":0,"deviation_share":0,"fixes_per_ticket":0}}`)
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestStats_DesignsFollowTheProjectFilterAndRange(t *testing.T) {
	t.Parallel()
	get := designStatsStore(t)
	wantJSON(t, "default range", designRows(get("")), `["other/gamma","proj/alpha"]`)
	wantJSON(t, "30 days", designRows(get("?range=30")), `["other/gamma","proj/alpha","proj/beta"]`)
	wantJSON(t, "other", designRows(get("?range=30&project=other")), `["other/gamma"]`)
}
