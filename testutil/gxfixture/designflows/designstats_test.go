package designflows

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/statsdesigns"
)

func TestDesignStatsScenario_StatsReturnTheSeededTotals(t *testing.T) {
	t.Parallel()
	r := start(t, "design-stats")
	var st wire.Stats
	if err := json.Unmarshal([]byte(r.Gx(t, "server", "stats", "--json")), &st); err != nil {
		t.Fatal(err)
	}
	d := st.Designs
	// The rows and medians compare as JSON, where an absent value is no key.
	same := func(name string, got any, want string) {
		t.Helper()
		b, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		if string(b) != want {
			t.Errorf("%s =\n%s\nwant\n%s", name, b, want)
		}
	}
	rows := map[string]statsdesigns.StatsDesignRow{}
	for _, row := range d.Rows {
		rows[row.Map] = row
	}
	if len(rows) != 6 {
		t.Fatalf("rows = %+v, want 6 Designs", d.Rows)
	}
	past := rows["past-writers"]
	if !past.BeforeChange || past.GxVersion != "" || past.Values.Spec.Cost == nil ||
		past.Values.Quality.BuildCostPerTicket == nil || len(past.Writers) != 1 {
		t.Errorf("past-writers = %+v, want a filled Design from before the change", past)
	}
	// past-solo and past-lost ran no writers, so the medians are past-writers' own.
	base := d.BeforeChange
	if base.Designs != 1 {
		t.Errorf("before change designs = %d, want 1", base.Designs)
	}
	same("before change medians", base.Medians, marshal(t, past.Values))
	if len(past.Writers) == 1 {
		w := past.Writers[0]
		w.Writer = 0
		same("before change writer medians", base.WriterMedians, marshal(t, w))
	}
	if solo := rows["past-solo"].Values.Spec; solo.Tokens == nil || past.Values.Spec.Tokens == nil || *solo.Tokens == *past.Values.Spec.Tokens {
		t.Errorf("past-solo spec = %+v, want tokens that differ from past-writers", solo)
	}
	same("past-lost spec", rows["past-lost"].Values.Spec, `{}`)
	same("past-lost ticket writing", rows["past-lost"].Values.TicketWriting, `{}`)
	same("stats-alpha", rows["stats-alpha"], `{"project":"demo","map":"stats-alpha","gx_version":"v1.2.3",`+
		`"values":{"published_tickets":2,"seconds_per_ticket":100,"cost_per_ticket":3,`+
		`"spec":{"seconds":100,"cost":1,"tokens":10000},"claim_check":{"seconds":20,"cost":0.5,"tokens":5000},`+
		`"review":{"seconds":30,"cost":1.5,"tokens":15000},"ticket_writing":{"seconds":50,"cost":3,"tokens":30000},`+
		`"faults":{"failed_writers":1,"restarted_writers":1,"refused_hand_ins":0,"spec_redrafts":1,"review_findings":3,"scope_findings":1,"wrong_claims":2},`+
		`"quality":{"paused_share":0,"deviation_share":0.5,"overrun_share":0.5,"fixes_per_ticket":0.5,"build_cost_per_ticket":3}},`+
		`"writers":[{"writer":1,"tickets":1,"seconds":40,"cost":2,"peak_context":90000,"tool_calls":30},`+
		`{"writer":2,"tickets":1,"seconds":20,"cost":1,"peak_context":50000,"tool_calls":10}]}`)
	same("stats-beta version", rows["stats-beta"].GxVersion, `"v1.2.4"`)
	same("stats-beta claim check", rows["stats-beta"].Values.ClaimCheck, `{}`)
	same("stats-gamma", rows["stats-gamma"], `{"project":"demo","map":"stats-gamma","before_change":true,`+
		`"values":{"published_tickets":1,"cost_per_ticket":3,`+
		`"spec":{"cost":3,"tokens":20000},"claim_check":{},"review":{},"ticket_writing":{},`+
		`"faults":{"failed_writers":3},`+
		`"quality":{"paused_share":0,"deviation_share":0,"fixes_per_ticket":0}}}`)
	m := d.Medians
	same("median time and cost per ticket", []*float64{m.SecondsPerTicket, m.CostPerTicket, m.Quality.BuildCostPerTicket}, `[80,2.5,2]`)
	same("writer medians", d.WriterMedians, `{"tickets":1,"seconds":40,"cost":2,"peak_context":70000,"tool_calls":20}`)
	text := r.Gx(t, "server", "stats")
	for _, want := range []string{
		"demo:stats-alpha (gx v1.2.3)", "demo:stats-gamma (before the change)", "writers: not available",
		"demo:past-writers (before the change)",
		"before the change: medians of 1 Designs that ran writer subagents",
		"demo:past-lost (before the change)\n    published tickets 1, per ticket: time not available",
		"spec: time not available, cost not available, tokens not available",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("text lacks %q:\n%s", want, text)
		}
	}
	r.Stop(t)
}

func marshal(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
