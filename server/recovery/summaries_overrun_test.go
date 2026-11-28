package recovery

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/ralphloop/metrics"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

func TestRecordGxSummary_ContextOverrun(t *testing.T) {
	tests := []struct {
		name   string
		budget string
		want   string
	}{
		{"over budget carries the ratio", "20000", "context overrun: work 50000 of 20000 expected (2.5x)"},
		{"within budget is unchanged", "25000", "none recorded"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home, scratchDir := t.TempDir(), t.TempDir()
			testutil.WriteFile(t, filepath.Join(home, ".claude", "projects", "cwd"), "s1.jsonl",
				`{"type":"assistant","timestamp":"2026-01-02T03:04:05Z","message":{"usage":{"input_tokens":10000}}}`+"\n"+
					`{"type":"assistant","timestamp":"2026-01-02T03:04:06Z","message":{"usage":{"input_tokens":60000}}}`+"\n")
			ticketPath := filepath.Join(scratchDir, "01-x.md")
			ticket := "---\nid: \"01\"\nstatus: claimed\ntype: implement\nexpected_context_window: " + tt.budget + "\nsession_ids: [s1]\n---\nBody.\n"
			if err := os.WriteFile(ticketPath, []byte(ticket), 0o644); err != nil {
				t.Fatal(err)
			}

			err := RecordGxSummary(scratchDir, tickets.Address{Project: "p", Epic: "e", ID: "01"}, ticketPath,
				metrics.SessionHomes{Claude: home}, "/fake/cwd", "s1", time.Now())
			if err != nil {
				t.Fatal(err)
			}

			raw, err := os.ReadFile(ticketPath)
			if err != nil {
				t.Fatal(err)
			}
			got := schema.ParseIterationSummaries(schema.ParseBody(string(raw)))
			if len(got) != 1 || got[0].WentWrong != tt.want {
				t.Errorf("summaries = %+v, want one entry with went wrong %q", got, tt.want)
			}
		})
	}
}
