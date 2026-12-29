package verifycover

import (
	"strings"
	"testing"

	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/ticketspec"
)

func TestCheck_SplitCoversOverAllSlices(t *testing.T) {
	t.Parallel()
	const spec = "## Verification\n\n**Mock states**\n\n- `01.html`, calm\n- `01.html`, busy\n"
	split := ticketspec.ManifestSplit{Slices: []ticketspec.SliceRecord{
		{Epic: "one"}, {Epic: "two"}, {Epic: "three"},
	}}
	split.Slices[2].Refactor = true
	plan := func(states ...string) ticketspec.VerifyPlan {
		return ticketspec.VerifyPlan{Stories: []ticketspec.PlanStory{{Story: "1", MockStates: states}}}
	}
	designDir := t.TempDir()

	if err := Check(designDir, 1, split, plan("calm"), spec); err != nil {
		t.Fatalf("first Slice: %v", err)
	}
	testutil.Mkdir(t, designDir+"/verify-plans")
	testutil.WriteFile(t, designDir+"/verify-plans", "one.yaml", "stories:\n  - {story: 1, mock_states: [calm]}\n")

	err := Check(designDir, 2, split, plan(), spec)
	if err == nil || !strings.Contains(err.Error(), "- `01.html`, busy") || strings.Contains(err.Error(), "calm") {
		t.Fatalf("last Slice: err = %v, want a refusal naming only the busy line", err)
	}
	if err := Check(designDir, 2, split, plan("busy"), spec); err != nil {
		t.Errorf("last Slice naming the line: %v", err)
	}
}
