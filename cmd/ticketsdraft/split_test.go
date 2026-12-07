package ticketsdraft

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// sizedPlan is a plan of n tickets, three per writer from 4 tickets up. The
// last ticket gets lastType when it is set.
func sizedPlan(n int, lastType string) string {
	var b strings.Builder
	b.WriteString("tickets:\n")
	for i := range n {
		fmt.Fprintf(&b, "  - slug: t%d\n    title: Thing %d\n    window: 40000\n", i, i)
		if n >= 4 {
			fmt.Fprintf(&b, "    writer: %d\n", i/3+1)
		}
		if i == n-1 && lastType != "" {
			fmt.Fprintf(&b, "    type: %s\n", lastType)
		}
	}
	return b.String()
}

func TestTicketsDraft_SizeEstimateAndLimit(t *testing.T) {
	for _, tc := range []struct {
		name     string
		plan     string
		noDesign bool
		refused  bool
		want     string
	}{
		{name: "3 tickets", plan: sizedPlan(3, ""), want: "estimate: 3 implement tickets, 7 code files, 780 changed lines\n"},
		{name: "21 tickets", plan: sizedPlan(21, ""), want: "estimate: 21 implement tickets, 49 code files, 5460 changed lines\n"},
		{name: "22 tickets", plan: sizedPlan(22, ""), refused: true},
		{name: "blank reason", plan: "no_split_reason: \"  \"\n" + sizedPlan(22, ""), refused: true},
		{name: "reason", plan: "no_split_reason: one rename\n" + sizedPlan(22, ""), want: "estimate: 22 implement tickets, 51 code files, 5720 changed lines\n"},
		{name: "other type does not count", plan: sizedPlan(22, "research"), want: "estimate: 21 implement tickets, 49 code files"},
		{name: "no Design", plan: sizedPlan(22, ""), noDesign: true, want: "estimate: 22 implement tickets, 51 code files"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, planPath, manifest := draftSetup(t, tc.plan)
			d.CommandTree = func() *cobra.Command { return &cobra.Command{Use: "gx"} }
			var out, drafts string
			var err error
			if tc.noDesign {
				out, err = draftOut(t, d, planPath, manifest)
			} else {
				drafts = designMap(t, d)
				out, err = designDraft(t, d, planPath)
			}
			if !tc.refused {
				if err != nil || !strings.Contains(out, tc.want) {
					t.Fatalf("want %q, got err %v\n%s", tc.want, err, out)
				}
				return
			}
			const want = "51 code files, 5720 changed lines, over the limit of 50 code files: split the plan into Slices, or give no_split_reason"
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("want a refusal with %q, got %v\n%s", want, err, out)
			}
			if _, err := os.Stat(drafts); !os.IsNotExist(err) {
				t.Errorf("drafts folder: want not-exist, got %v", err)
			}
		})
	}
}
