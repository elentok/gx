package spec

import (
	"slices"
	"testing"
)

func TestHoldTriage_KeepsTheShapesKnobs(t *testing.T) {
	t.Parallel()
	for _, shape := range []string{"verify", "route"} {
		sc, _ := TriageScenario(shape)
		want := 0
		if sc.TriageAgent != nil {
			want = sc.TriageAgent.VerifyBatch
		}
		HoldTriage(&sc)
		if !sc.TriageAgent.HoldAtStep || sc.TriageAgent.VerifyBatch != want {
			t.Errorf("%s: config = %+v, want HoldAtStep with VerifyBatch %d", shape, *sc.TriageAgent, want)
		}
	}
}

func TestTriageScenario_OldEpicsSeedsNoBacklogInProjectGx(t *testing.T) {
	t.Parallel()
	sc, ok := TriageScenario("old-epics")
	if !ok {
		t.Fatal("no old-epics shape")
	}
	for _, e := range sc.Epics {
		if e.Project != oldEpicsProject {
			t.Errorf("epic %s is in project %s, want %s", e.Name, e.Project, oldEpicsProject)
		}
		if meta := sc.EpicMeta[e.Project+":"+e.Name]; slices.Contains([]string{"status: open\nkind: backlog\n"}, meta) {
			t.Errorf("epic %s is a backlog", e.Name)
		}
	}
	if len(sc.Triage) != 1 || len(sc.Steps) != 1 {
		t.Errorf("triage seeds = %d, steps = %d, want one Triage started", len(sc.Triage), len(sc.Steps))
	}
}
