package schema

import (
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/procwatch"
)

func TestPauseRows_EveryKindHasARow(t *testing.T) {
	if err := checkPauseRows(PauseKinds(), pauseRows, graphEventsNotPauses); err != nil {
		t.Fatal(err)
	}
}

func TestPauseRows_GraphEventsNotPausesHoldsExactlyTwo(t *testing.T) {
	want := []PauseReason{PauseBlockedCycle, PauseParentDefect}
	if !slices.Equal(graphEventsNotPauses, want) {
		t.Fatalf("graphEventsNotPauses = %v, want %v", graphEventsNotPauses, want)
	}
	for _, r := range want {
		if _, ok := r.Row(); ok {
			t.Errorf("%s is exempt but has a row", r)
		}
	}
}

func TestCheckPauseRows_FailsOnMissingRow(t *testing.T) {
	kinds := []PauseReason{"fake-missing", "fake-ok", "fake-exempt"}
	rows := map[PauseReason]PauseRow{"fake-ok": {Verbs: []PauseVerb{VerbRetry}}}
	err := checkPauseRows(kinds, rows, []PauseReason{"fake-exempt"})
	if err == nil {
		t.Fatal("want an error")
	}
	if want := "fake-missing: no row"; !strings.Contains(err.Error(), want) {
		t.Errorf("error %q lacks %q", err, want)
	}
	for _, bad := range []string{"fake-ok", "fake-exempt"} {
		if strings.Contains(err.Error(), bad) {
			t.Errorf("error %q names %q", err, bad)
		}
	}
}

func TestPauseRows_TableMatchesSpec(t *testing.T) {
	cases := []struct {
		reason PauseReason
		class  PauseClass
		who    PauseReceiver
		verbs  []PauseVerb
	}{
		{PauseSelfReported, PauseClassAnswer, ReceiverAgent, []PauseVerb{VerbAnswer, VerbResume}},
		{PauseManual, PauseClassAnswer, ReceiverGx, []PauseVerb{VerbResume, VerbStartOver}},
		{PauseDirtyTrunk, PauseClassAnswer, ReceiverGx, []PauseVerb{VerbStashMerge, VerbMergeAgain}},
		{PauseBackgroundTaskGate, PauseClassAnswer, ReceiverGx, []PauseVerb{VerbKeepWaiting, VerbStopTask, VerbRetry, VerbStartOver}},
		{PauseNeedsRebase, PauseClassRepair, "", []PauseVerb{VerbMergeAgain}},
		{PauseCIFailing, PauseClassRepair, "", []PauseVerb{VerbTryAgain}},
		{PausePRTextFailed, PauseClassRepair, "", []PauseVerb{VerbTryAgain}},
		{PausePRForeignConflict, PauseClassRepair, "", []PauseVerb{VerbMergeAgain}},
		{PausePRDirtyTrunk, PauseClassAnswer, ReceiverGx, []PauseVerb{VerbStashMerge, VerbMergeAgain}},
		{PausePRTrunkUpdate, PauseClassRepair, "", []PauseVerb{VerbMergeAgain}},
		{PauseConflictMarkers, PauseClassRepair, "", []PauseVerb{VerbRetry, VerbStartOver}},
		{PauseMockReview, PauseClassAnswer, ReceiverGx, []PauseVerb{VerbRetry}},
	}
	for _, c := range cases {
		row, ok := c.reason.Row()
		if !ok || row.Receiver != c.who || !slices.Equal(row.Verbs, c.verbs) {
			t.Errorf("%s: row = %+v, ok=%v", c.reason, row, ok)
		}
		if c.reason.Class() != c.class {
			t.Errorf("%s: class = %q, want %q", c.reason, c.reason.Class(), c.class)
		}
	}
}

func TestPauseModelMismatch(t *testing.T) {
	r := PauseModelMismatch
	if !r.Valid() || r.Class() != PauseClassAnswer || r.Label() != "Wrong model" {
		t.Errorf("valid=%v class=%q label=%q", r.Valid(), r.Class(), r.Label())
	}
	row, ok := r.Row()
	if !ok || row.Receiver != ReceiverGx || !slices.Equal(row.Verbs, []PauseVerb{VerbResumeOnWorker}) {
		t.Errorf("row = %+v, ok=%v", row, ok)
	}
	if VerbResumeOnWorker.Word() != "resume-on-worker" {
		t.Errorf("word = %q", VerbResumeOnWorker.Word())
	}
}

func TestPauseClassifierOutage(t *testing.T) {
	r := PauseClassifierOutage
	if !r.Valid() || r.Class() != PauseClassRepair || r.Label() != "Classifier gave no verdict" {
		t.Errorf("valid=%v class=%q label=%q", r.Valid(), r.Class(), r.Label())
	}
	row, ok := r.Row()
	if !ok || !slices.Equal(row.Verbs, []PauseVerb{VerbRetry}) {
		t.Errorf("row = %+v, ok=%v", row, ok)
	}
}

func TestPauseProcessStorm(t *testing.T) {
	r := PauseProcessStorm
	if !r.Valid() || r.Class() != PauseClassRepair || r.Label() == "" {
		t.Errorf("valid=%v class=%q label=%q", r.Valid(), r.Class(), r.Label())
	}
	row, ok := r.Row()
	if !ok || !slices.Equal(row.Verbs, []PauseVerb{VerbRetry, VerbStartOver}) {
		t.Errorf("row = %+v, ok=%v", row, ok)
	}
}

func TestPauseRow_APausedJudgeIsOnlyRetried(t *testing.T) {
	for _, reason := range append(PauseKinds(), graphEventsNotPauses...) {
		judge := Ticket{Type: TypeJudge, Status: StatusPaused, PauseReason: reason}
		row, ok := judge.PauseRow()
		if !ok || !slices.Equal(row.Verbs, []PauseVerb{VerbRetry}) || judge.RecoveryVerb() != "retry" {
			t.Errorf("judge %s: row = %+v, ok=%v, recovery verb %q", reason, row, ok, judge.RecoveryVerb())
		}
	}
	other := Ticket{Type: TypeImplement, Status: StatusPaused, PauseReason: PauseManual}
	row, ok := other.PauseRow()
	if !ok || !slices.Equal(row.Verbs, []PauseVerb{VerbResume, VerbStartOver}) {
		t.Errorf("implement: row = %+v, ok=%v", row, ok)
	}
}

func TestJudgeRefusal_NamesOnlyRetryOnAPausedJudge(t *testing.T) {
	t.Parallel()
	paused := Ticket{Type: TypeJudge, Status: StatusPaused, PauseReason: PauseSelfReported}
	if got, want := paused.JudgeRefusal("p:e/01"), "p:e/01 is a paused judge; use retry"; got != want {
		t.Errorf("paused judge = %q, want %q", got, want)
	}
	for name, other := range map[string]Ticket{
		"open judge":   {Type: TypeJudge, Status: StatusOpen},
		"paused other": {Type: TypePrompt, Status: StatusPaused, PauseReason: PauseSelfReported},
	} {
		if got := other.JudgeRefusal("p:e/01"); got != "" {
			t.Errorf("%s = %q, want no refusal", name, got)
		}
	}
}

func TestProcessStormReason(t *testing.T) {
	got := ProcessStormReason(procwatch.Storm{
		Descendants: 812, Limit: 3000, Rule: procwatch.RuleHardCeiling,
		Names: []procwatch.NameCount{{Name: "sleep", Count: 14}, {Name: "sh", Count: 6}},
	})
	for _, want := range []string{"812", "3000", "hard ceiling", "sleep 14, sh 6",
		"cannot recover alone: a retry would run the same code and storm again"} {
		if !strings.Contains(got, want) {
			t.Errorf("reason %q lacks %q", got, want)
		}
	}
}

func TestPausedAskingAndForRepair(t *testing.T) {
	cases := []struct {
		reason         PauseReason
		asking, repair bool
	}{
		{PauseSelfReported, true, false},
		{PauseManual, false, true},
		{PauseDirtyTrunk, false, true},
		{PauseMockReview, false, false},
		{PauseIterationError, false, true},
	}
	for _, c := range cases {
		tk := Ticket{Status: StatusPaused, PauseReason: c.reason}
		if tk.PausedAsking() != c.asking || tk.PausedForRepair() != c.repair {
			t.Errorf("%s: asking=%v repair=%v", c.reason, tk.PausedAsking(), tk.PausedForRepair())
		}
	}
}

func TestPauseVerbs_EveryVerbHasWordLabelAndTooltip(t *testing.T) {
	words := map[string]PauseVerb{}
	for v, info := range pauseVerbs {
		if info.Word == "" || info.Label == "" || info.Tooltip == "" {
			t.Errorf("verb %q: word %q label %q tooltip %q", v, info.Word, info.Label, info.Tooltip)
		}
		if other, dup := words[info.Word]; dup {
			t.Errorf("verbs %q and %q share word %q", v, other, info.Word)
		}
		words[info.Word] = v
		if got, ok := VerbOfWord(info.Word); !ok || got != v {
			t.Errorf("VerbOfWord(%q) = %q, %v; want %q", info.Word, got, ok, v)
		}
	}
	for r, row := range pauseRows {
		for _, v := range row.Verbs {
			if _, ok := pauseVerbs[v]; !ok {
				t.Errorf("%s lists unknown verb %q", r, v)
			}
		}
	}
}
