package designstats

import (
	"slices"
	"testing"
	"time"
)

func at(sec int) time.Time {
	return time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC).Add(time.Duration(sec) * time.Second)
}

func testAgent(kind agentKind, id string, secs ...int) agent {
	a := agent{kind: kind, id: id}
	for _, s := range secs {
		a.lines = append(a.lines, activity{at: at(s)})
	}
	return a
}

func TestDetectSteps_ClaimChecks(t *testing.T) {
	t.Parallel()
	agents := []agent{
		testAgent(subagentKind("claim check pass 1"), "c1", 10, 20),
		testAgent(subagentKind("claim check pass 2"), "c2", 30, 40),
		testAgent(subagentKind("explore the repo"), "other", 10, 20),
	}
	got := DetectSteps(agents, marks{}).ClaimAgents
	if want := []string{"c1", "c2"}; !slices.Equal(got, want) {
		t.Errorf("ClaimAgents = %v, want %v", got, want)
	}
}

func TestDetectSteps_SpecGrillsAreClippedToTheSpecStep(t *testing.T) {
	t.Parallel()
	first := testAgent(specAgent, "s1", 100, 110, 200, 210)
	first.lines[2].afterWait = true // a wait inside a run: 110..200
	second := testAgent(specAgent, "s2", 300, 320)
	m := marks{spec: at(100), review: at(310), end: at(400)}

	got := DetectSteps([]agent{first, second}, m).SpecGrills
	want := []Span{
		{at(110), at(200)}, // the wait
		{at(210), at(300)}, // the gap between the two runs
	}
	if !slices.Equal(got, want) {
		t.Errorf("SpecGrills = %v, want %v", got, want)
	}

	// A review mark that cuts the gap short clips the window.
	m.review = at(250)
	got = DetectSteps([]agent{first, second}, m).SpecGrills
	want = []Span{{at(110), at(200)}, {at(210), at(250)}}
	if !slices.Equal(got, want) {
		t.Errorf("clipped SpecGrills = %v, want %v", got, want)
	}
}
