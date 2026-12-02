package schema

import (
	"slices"
	"testing"
)

func TestFlowSpec_Design(t *testing.T) {
	t.Parallel()
	spec, err := FlowSpecFor(FlowDesign)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(spec.Steps, DesignStepNames()) || len(spec.Steps) != 8 {
		t.Fatalf("steps = %v", spec.Steps)
	}
	for _, s := range spec.Steps {
		if spec.Labels[s] == "" {
			t.Errorf("no label for %q", s)
		}
	}
	if !spec.IsFinal("branch") || !spec.IsFinal("done") || spec.IsFinal("spec") {
		t.Errorf("final = %v", spec.Final)
	}
	if spec.StepNeedsPerson("spec") {
		t.Error("design has no needs-person steps")
	}
	if spec.Skill != "gx-design" || spec.ContinueArg("gx:m") != "gx:m" {
		t.Errorf("skill %q arg %q", spec.Skill, spec.ContinueArg("gx:m"))
	}
}

// Triage runs no flow any more; the constant stays so old session metadata
// with "flow":"triage" still reads.
func TestFlowSpec_TriageHasNoSpec(t *testing.T) {
	t.Parallel()
	if FlowTriage != "triage" {
		t.Errorf("FlowTriage = %q, want triage", FlowTriage)
	}
	if _, err := FlowSpecFor(FlowTriage); err == nil {
		t.Error("triage has a flow spec; want none")
	}
}

func TestFlow_RefusesUnknown(t *testing.T) {
	t.Parallel()
	if _, err := FlowSpecFor("nope"); err == nil {
		t.Error("unknown flow accepted")
	}
	if err := CheckFlowStep(FlowTriage, "done"); err == nil {
		t.Error("triage step accepted: it has no spec")
	}
	if err := CheckFlowStep(FlowDesign, "verify"); err == nil {
		t.Error("triage step accepted by design")
	}
	if err := CheckFlowStep("nope", "done"); err == nil {
		t.Error("unknown flow step accepted")
	}
}
