package schema

import "testing"

func TestStepLabels(t *testing.T) {
	want := map[string]string{
		"chart": "Charting", "tickets": "Tickets by type", "spec": "Spec", "spec_grilling": "Spec grilling",
		"claim_check": "Claim check", "review": "Spec review", "findings_grilling": "Findings grilling",
		"ticket_writing": "Creating tickets", "implementation": "Implementation", "code_review": "Code review",
		"code_review_fixes": "Code review fixes", "verify": "Verify", "verify_fixes": "Verify fixes",
		"merge": "Merge", "conflict_resolution": "Conflict resolution", "ci_fix": "CI fix", "retro": "Retro",
	}
	for key, label := range want {
		if got := StepLabel(key); got != label {
			t.Errorf("StepLabel(%q) = %q, want %q", key, got, label)
		}
	}
	if len(DesignStepKeys) != 8 || len(SliceStepKeys) != 8 {
		t.Errorf("got %d design and %d slice keys, want 8 each", len(DesignStepKeys), len(SliceStepKeys))
	}
}

func TestStepKeyOfReported(t *testing.T) {
	want := map[DesignStep]string{
		StepChart: "chart", StepResolveTickets: "tickets", StepSpec: "spec",
		StepReview: "review", StepGrillFindings: "findings_grilling", StepCreateTickets: "ticket_writing",
	}
	for step, key := range want {
		if got, ok := StepKeyOfReported(step); !ok || got != key {
			t.Errorf("StepKeyOfReported(%q) = %q, %v; want %q", step, got, ok, key)
		}
	}
	for _, step := range []DesignStep{StepBranch, StepDone, "bogus"} {
		if got, ok := StepKeyOfReported(step); ok {
			t.Errorf("StepKeyOfReported(%q) = %q, want no key", step, got)
		}
	}
}
