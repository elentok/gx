package deliver

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/agentrunner/claudeui"
)

// fakePrompter is an in-memory Prompter. starts scripts WaitStart's answers in
// order (false once exhausted); screens scripts Screen's answers in order (the
// last one repeats). Every WaitStart advances clock by the timeout it was given.
type fakePrompter struct {
	clock     time.Time
	starts    []bool
	screens   []string
	calls     []string
	timeouts  []time.Duration
	decisions []claudeui.NudgeDecision
}

func (f *fakePrompter) Submit(text string) error {
	f.calls = append(f.calls, "submit:"+text)
	return nil
}

func (f *fakePrompter) Clear() error {
	f.calls = append(f.calls, "clear")
	return nil
}

func (f *fakePrompter) report(d claudeui.NudgeDecision) { f.decisions = append(f.decisions, d) }

func (f *fakePrompter) SendEnter() error {
	f.calls = append(f.calls, "enter")
	return nil
}

func (f *fakePrompter) WaitStart(timeout time.Duration) (bool, error) {
	f.calls = append(f.calls, "wait")
	f.timeouts = append(f.timeouts, timeout)
	f.clock = f.clock.Add(timeout)
	if len(f.starts) == 0 {
		return false, nil
	}
	started := f.starts[0]
	f.starts = f.starts[1:]
	return started, nil
}

func (f *fakePrompter) Screen() (string, error) {
	if len(f.screens) == 0 {
		return "", nil
	}
	s := f.screens[0]
	if len(f.screens) > 1 {
		f.screens = f.screens[1:]
	}
	return s, nil
}

func (f *fakePrompter) now() time.Time { return f.clock }

// The settle comparison drops a property-based set; it must cover everything
// the strip list removes, and U+1BCA0, which the strip leaves alone.
func TestIgnorable_CoversTheStripList(t *testing.T) {
	for _, rr := range removed {
		for r := rr.lo; r <= rr.hi; r++ {
			if !isIgnorable(r) {
				t.Errorf("U+%04X is in the strip list but not ignorable", r)
			}
		}
	}
	if !isIgnorable(0x1BCA0) {
		t.Error("U+1BCA0 is not ignorable")
	}
}

// boxScreen is a screen with claude's input box holding draft.
func boxScreen(draft string) string {
	rule := strings.Repeat("─", 40)
	return rule + "\n❯ " + draft + "\n" + rule
}

func assertCalls(t *testing.T, got []string, want ...string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("calls = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("calls = %v, want %v", got, want)
		}
	}
}

func TestPromptWithNudge_StartSeenAtOnce(t *testing.T) {
	f := &fakePrompter{starts: []bool{true}, screens: []string{"a"}}
	if err := PromptWithNudge(f, "hi", DefaultNudgeCaps, time.Time{}, f.now, f.report); err != nil {
		t.Fatalf("PromptWithNudge() error = %v", err)
	}
	assertCalls(t, f.calls, "submit:hi", "wait")
	assertDecisions(t, f.decisions)
}

func TestPromptWithNudge_ChangedScreen_NudgesWithEnter(t *testing.T) {
	f := &fakePrompter{starts: []bool{false, true}, screens: []string{"before", "typed"}}
	if err := PromptWithNudge(f, "hi", DefaultNudgeCaps, time.Time{}, f.now, f.report); err != nil {
		t.Fatalf("PromptWithNudge() error = %v", err)
	}
	assertCalls(t, f.calls, "submit:hi", "wait", "enter", "wait")
	assertDecisions(t, f.decisions, claudeui.NudgeEnter)
}

func TestPromptWithNudge_UnchangedScreen_ClearsThenRetypes(t *testing.T) {
	f := &fakePrompter{starts: []bool{false, true}, screens: []string{"empty"}}
	if err := PromptWithNudge(f, "hi", DefaultNudgeCaps, time.Time{}, f.now, f.report); err != nil {
		t.Fatalf("PromptWithNudge() error = %v", err)
	}
	assertCalls(t, f.calls, "submit:hi", "wait", "clear", "clear", "clear", "submit:hi", "wait")
	assertDecisions(t, f.decisions, claudeui.NudgeRetype)
}

func TestPromptWithNudge_RetypeCap_ReturnsStuckSubmission(t *testing.T) {
	f := &fakePrompter{screens: []string{"empty"}}
	err := PromptWithNudge(f, "hi", DefaultNudgeCaps, time.Time{}, f.now, f.report)
	if !errors.Is(err, claudeui.ErrStuckSubmission) {
		t.Fatalf("PromptWithNudge() error = %v, want claudeui.ErrStuckSubmission", err)
	}
	assertCalls(t, f.calls, "submit:hi", "wait", "clear", "clear", "clear", "submit:hi", "wait", "clear", "clear", "clear", "submit:hi", "wait")
	assertDecisions(t, f.decisions, claudeui.NudgeRetype, claudeui.NudgeRetype, claudeui.NudgeStuck)
}

// readyPrompter adds a ready-to-type step to fakePrompter; the calls it
// records are "ready".
type readyPrompter struct {
	*fakePrompter
	ready []bool
}

func (r *readyPrompter) ReadyToType() bool {
	r.calls = append(r.calls, "ready")
	ok := r.ready[0]
	if len(r.ready) > 1 {
		r.ready = r.ready[1:]
	}
	return ok
}

func TestPromptWithNudge_ReadyToTypeRunsBeforeTypingAndBeforeTheClear(t *testing.T) {
	f := &readyPrompter{fakePrompter: &fakePrompter{starts: []bool{false, true}, screens: []string{"empty"}}, ready: []bool{true}}
	if err := PromptWithNudge(f, "hi", DefaultNudgeCaps, time.Time{}, f.now, f.report); err != nil {
		t.Fatalf("PromptWithNudge() error = %v", err)
	}
	assertCalls(t, f.calls, "ready", "submit:hi", "wait", "ready", "clear", "clear", "clear", "submit:hi", "wait")
}

func TestClearInput_RunsReadyToTypeBeforeTheClearKeys(t *testing.T) {
	f := &readyPrompter{fakePrompter: &fakePrompter{}, ready: []bool{true}}
	if _, err := ClearInput(f, "hi"); err != nil {
		t.Fatalf("ClearInput() error = %v", err)
	}
	assertCalls(t, f.calls, "ready", "clear", "clear", "clear")
}

func TestClearInput_ReadyGiveUp_DoesNotClear(t *testing.T) {
	f := &readyPrompter{fakePrompter: &fakePrompter{}, ready: []bool{false}}
	_, err := ClearInput(f, "hi")
	if !errors.Is(err, claudeui.ErrStuckSubmission) || !errors.Is(err, claudeui.ErrNotReadyToType) {
		t.Fatalf("ClearInput() error = %v, want claudeui.ErrStuckSubmission wrapping claudeui.ErrNotReadyToType", err)
	}
	assertCalls(t, f.calls, "ready")
}

func TestPromptWithNudge_ReadyGiveUpBeforeTyping_StopsAsStuck(t *testing.T) {
	f := &readyPrompter{fakePrompter: &fakePrompter{screens: []string{"empty"}}, ready: []bool{false}}
	err := PromptWithNudge(f, "hi", DefaultNudgeCaps, time.Time{}, f.now, f.report)
	if !errors.Is(err, claudeui.ErrStuckSubmission) || !errors.Is(err, claudeui.ErrNotReadyToType) {
		t.Fatalf("PromptWithNudge() error = %v, want claudeui.ErrStuckSubmission wrapping claudeui.ErrNotReadyToType", err)
	}
	assertCalls(t, f.calls, "ready")
	assertDecisions(t, f.decisions, claudeui.NudgeStuck)
}

func TestPromptWithNudge_ReadyGiveUpBeforeTheClear_StopsAsStuckWithoutClearing(t *testing.T) {
	f := &readyPrompter{fakePrompter: &fakePrompter{screens: []string{"empty"}}, ready: []bool{true, false}}
	err := PromptWithNudge(f, "hi", DefaultNudgeCaps, time.Time{}, f.now, f.report)
	if !errors.Is(err, claudeui.ErrStuckSubmission) {
		t.Fatalf("PromptWithNudge() error = %v, want claudeui.ErrStuckSubmission", err)
	}
	assertCalls(t, f.calls, "ready", "submit:hi", "wait", "ready")
	assertDecisions(t, f.decisions, claudeui.NudgeRetype, claudeui.NudgeStuck)
}

// checkingPrompter adds an input check to fakePrompter; calls it records are
// "clear" and "check".
type checkingPrompter struct {
	*fakePrompter
	empty, known bool
}

func (c *checkingPrompter) CheckInput() (InputCheck, error) {
	c.calls = append(c.calls, "check")
	switch {
	case !c.known:
		return CheckUnreadable, nil
	case c.empty:
		return CheckEmpty, nil
	}
	return CheckHeld, nil
}

func clears(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = "clear"
	}
	return out
}

func TestPromptWithNudge_RetypeClearsWholeInput(t *testing.T) {
	// 3 lines: 2*3-1 presses plus two spare.
	text := "a\nb\nc"
	f := &fakePrompter{starts: []bool{false, true}, screens: []string{"empty"}}
	if err := PromptWithNudge(f, text, DefaultNudgeCaps, time.Time{}, f.now, f.report); err != nil {
		t.Fatalf("PromptWithNudge() error = %v", err)
	}
	want := append([]string{"submit:" + text, "wait"}, clears(7)...)
	want = append(want, "submit:"+text, "wait")
	assertCalls(t, f.calls, want...)
}

func TestPromptWithNudge_RetypeChecksInputAfterClear(t *testing.T) {
	f := &checkingPrompter{fakePrompter: &fakePrompter{starts: []bool{false, true}, screens: []string{"empty"}}, empty: true, known: true}
	if err := PromptWithNudge(f, "hi", DefaultNudgeCaps, time.Time{}, f.now, f.report); err != nil {
		t.Fatalf("PromptWithNudge() error = %v", err)
	}
	want := append([]string{"submit:hi", "wait"}, clears(3)...)
	want = append(want, "check", "submit:hi", "wait")
	assertCalls(t, f.calls, want...)
}

// noInputSettle makes clearWhole check the input once, with no rereads.
func noInputSettle(t *testing.T) {
	t.Helper()
	prev := inputSettleWait
	inputSettleWait = 0
	t.Cleanup(func() { inputSettleWait = prev })
}

func TestPromptWithNudge_NotEmptyAfterClear_IsStuck(t *testing.T) {
	noInputSettle(t)
	f := &checkingPrompter{fakePrompter: &fakePrompter{screens: []string{"empty"}}, known: true}
	err := PromptWithNudge(f, "hi", DefaultNudgeCaps, time.Time{}, f.now, f.report)
	if !errors.Is(err, claudeui.ErrStuckSubmission) {
		t.Fatalf("PromptWithNudge() error = %v, want claudeui.ErrStuckSubmission", err)
	}
	want := append([]string{"submit:hi", "wait"}, clears(3)...)
	want = append(want, "check")
	want = append(want, clears(3)...)
	want = append(want, "check")
	assertCalls(t, f.calls, want...)
	assertDecisions(t, f.decisions, claudeui.NudgeRetype, claudeui.NudgeStuck)
}

// logPrompter is a checkingPrompter that names its logger.
type logPrompter struct {
	*checkingPrompter
	log *slog.Logger
}

func (l *logPrompter) Log() *slog.Logger { return l.log }

func TestClearInput_NeverEmpty_LogsTheCaptureAndIsInputNotEmpty(t *testing.T) {
	noInputSettle(t)
	var buf bytes.Buffer
	log := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo}))
	f := &logPrompter{checkingPrompter: &checkingPrompter{fakePrompter: &fakePrompter{screens: []string{"STUCK-DRAFT"}}, known: true}, log: log}
	_, err := ClearInput(f, "hi")
	if !errors.Is(err, claudeui.ErrInputNotEmpty) {
		t.Fatalf("ClearInput() error = %v, want claudeui.ErrInputNotEmpty", err)
	}
	if out := buf.String(); !strings.Contains(out, "STUCK-DRAFT") {
		t.Fatalf("log = %q, want the pane capture", out)
	}
}

func TestClearInput_IdenticalScreensHoldingGxText_IsHungPane(t *testing.T) {
	noInputSettle(t)
	f := &checkingPrompter{fakePrompter: &fakePrompter{screens: []string{"header\n" + boxScreen("do the thing please") + "\nfooter"}}, known: true}
	_, err := ClearInput(f, "do the thing please")
	var hung *claudeui.HungPaneError
	if !errors.As(err, &hung) || !errors.Is(err, agentrunner.ErrNotDelivered) {
		t.Fatalf("ClearInput() error = %v, want claudeui.HungPaneError wrapping ErrNotDelivered", err)
	}
	assertScreenIsData(t, err, "❯ do the thing please")
}

// assertScreenIsData wants a one-line error that carries line as screen data.
func assertScreenIsData(t *testing.T, err error, line string) {
	t.Helper()
	if msg := err.Error(); strings.Contains(msg, "\n") || strings.Contains(msg, line) {
		t.Errorf("error = %q, want one line with no screen text", msg)
	}
	if screen := claudeui.ScreenOf(fmt.Errorf("wrapped: %w", err)); !strings.Contains(screen, line) {
		t.Errorf("ScreenOf() = %q, want %q", screen, line)
	}
}

func TestClearInput_NotHung(t *testing.T) {
	noInputSettle(t)
	tests := map[string]struct {
		screens []string
		text    string
	}{
		"screen changes between rounds": {[]string{"> do the thing", "> do the thing please"}, "do the thing"},
		"input does not hold gx's text": {[]string{"someone else's draft"}, "do the thing"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := &checkingPrompter{fakePrompter: &fakePrompter{screens: tt.screens}, known: true}
			_, err := ClearInput(f, tt.text)
			var hung *claudeui.HungPaneError
			if errors.As(err, &hung) || !errors.Is(err, claudeui.ErrInputNotEmpty) {
				t.Fatalf("ClearInput() error = %v, want plain claudeui.ErrInputNotEmpty", err)
			}
			if !errors.Is(err, claudeui.ErrStuckSubmission) {
				t.Errorf("ClearInput() error = %v, want claudeui.ErrStuckSubmission", err)
			}
			assertScreenIsData(t, err, tt.screens[len(tt.screens)-1])
		})
	}
}

func TestClearInput_EmptyOnTheExtraRound_Succeeds(t *testing.T) {
	noInputSettle(t)
	f := &lateClearPrompter{fakePrompter: &fakePrompter{}, emptyFrom: 2}
	if confirmed, err := ClearInput(f, "hi"); err != nil || !confirmed {
		t.Fatalf("ClearInput() = %v, %v, want the extra round to clear it", confirmed, err)
	}
	assertCalls(t, f.calls, clears(6)...)
}

// sequencePrompter answers each input check with the next entry of reads.
type sequencePrompter struct {
	*fakePrompter
	reads []InputCheck
}

func (s *sequencePrompter) CheckInput() (InputCheck, error) {
	s.calls = append(s.calls, "check")
	r := s.reads[0]
	if len(s.reads) > 1 {
		s.reads = s.reads[1:]
	}
	return r, nil
}

func TestClearInput_UndecidedReads(t *testing.T) {
	// A wait no test reaches, polled with no pause: the reads alone end the poll.
	wait, poll := inputSettleWait, inputSettlePoll
	inputSettleWait, inputSettlePoll = time.Hour, 0
	t.Cleanup(func() { inputSettleWait, inputSettlePoll = wait, poll })

	tests := map[string]struct {
		reads     []InputCheck
		confirmed bool
		checks    int
	}{
		"then empty":                 {[]InputCheck{CheckRedrawing, CheckEmpty}, true, 2},
		"then not empty, then empty": {[]InputCheck{CheckRedrawing, CheckHeld, CheckEmpty}, true, 3},
		"unstyled is not polled":     {[]InputCheck{CheckUnreadable, CheckEmpty}, false, 1},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := &sequencePrompter{fakePrompter: &fakePrompter{}, reads: tt.reads}
			confirmed, err := ClearInput(f, "hi")
			if err != nil || confirmed != tt.confirmed {
				t.Fatalf("ClearInput() = %v, %v, want %v, nil", confirmed, err, tt.confirmed)
			}
			want := clears(3)
			for range tt.checks {
				want = append(want, "check")
			}
			assertCalls(t, f.calls, want...)
		})
	}
}

func TestClearInput_NeverDecided_IsUnconfirmedWithoutError(t *testing.T) {
	noInputSettle(t)
	f := &sequencePrompter{fakePrompter: &fakePrompter{}, reads: []InputCheck{CheckRedrawing}}
	confirmed, err := ClearInput(f, "hi")
	if err != nil || confirmed {
		t.Fatalf("ClearInput() = %v, %v, want unconfirmed, nil", confirmed, err)
	}
	assertCalls(t, f.calls, append(clears(3), "check")...)
}

func TestPromptWithNudge_UnstyledRead_CountAloneDecides(t *testing.T) {
	f := &checkingPrompter{fakePrompter: &fakePrompter{starts: []bool{false, true}, screens: []string{"empty"}}}
	if err := PromptWithNudge(f, "hi", DefaultNudgeCaps, time.Time{}, f.now, f.report); err != nil {
		t.Fatalf("PromptWithNudge() error = %v", err)
	}
	assertDecisions(t, f.decisions, claudeui.NudgeRetype)
}

func TestPromptWithNudge_NeverPressesCtrlC(t *testing.T) {
	noInputSettle(t)
	f := &checkingPrompter{fakePrompter: &fakePrompter{screens: []string{"empty"}}, known: true}
	_ = PromptWithNudge(f, "a\nb", DefaultNudgeCaps, time.Time{}, f.now, f.report)
	for _, c := range f.calls {
		if c != "submit:a\nb" && c != "wait" && c != "clear" && c != "check" {
			t.Errorf("unexpected call %q: only typing, clearing and checks are allowed", c)
		}
	}
}

func TestPromptWithNudge_NudgeCap_ReturnsStartTimeout(t *testing.T) {
	f := &fakePrompter{screens: []string{"1", "2", "3", "4", "5"}}
	err := PromptWithNudge(f, "hi", DefaultNudgeCaps, time.Time{}, f.now, f.report)
	if !errors.Is(err, claudeui.ErrStartTimeout) || errors.Is(err, claudeui.ErrStuckSubmission) {
		t.Fatalf("PromptWithNudge() error = %v, want claudeui.ErrStartTimeout only", err)
	}
	assertCalls(t, f.calls, "submit:hi", "wait", "enter", "wait", "enter", "wait", "enter", "wait")
	assertDecisions(t, f.decisions, claudeui.NudgeEnter, claudeui.NudgeEnter, claudeui.NudgeEnter, claudeui.NudgeTimeout)
}

func TestPromptWithNudge_NilReport(t *testing.T) {
	f := &fakePrompter{screens: []string{"empty"}}
	if err := PromptWithNudge(f, "hi", DefaultNudgeCaps, time.Time{}, f.now, nil); !errors.Is(err, claudeui.ErrStuckSubmission) {
		t.Fatalf("PromptWithNudge() error = %v, want claudeui.ErrStuckSubmission", err)
	}
}

func assertDecisions(t *testing.T, got []claudeui.NudgeDecision, want ...claudeui.NudgeDecision) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("decisions = %v, want %v", got, want)
	}
}

func TestPromptWithNudge_CallerCaps(t *testing.T) {
	caps := NudgeCaps{Grace: time.Second, Nudges: 2, Retypes: 1}
	f := &fakePrompter{screens: []string{"empty", "typed", "typed"}}
	err := PromptWithNudge(f, "hi", caps, time.Time{}, f.now, f.report)
	if !errors.Is(err, claudeui.ErrStartTimeout) {
		t.Fatalf("PromptWithNudge() error = %v, want claudeui.ErrStartTimeout", err)
	}
	assertCalls(t, f.calls, "submit:hi", "wait", "enter", "wait", "clear", "clear", "clear", "submit:hi", "wait")
	for _, got := range f.timeouts {
		if got != caps.Grace {
			t.Fatalf("WaitStart timeouts = %v, want %v each", f.timeouts, caps.Grace)
		}
	}

	f = &fakePrompter{screens: []string{"empty"}}
	err = PromptWithNudge(f, "hi", caps, time.Time{}, f.now, f.report)
	if !errors.Is(err, claudeui.ErrStuckSubmission) {
		t.Fatalf("PromptWithNudge() error = %v, want claudeui.ErrStuckSubmission", err)
	}
	assertCalls(t, f.calls, "submit:hi", "wait", "clear", "clear", "clear", "submit:hi", "wait")
}

func TestPromptWithNudge_HonoursDeadline(t *testing.T) {
	f := &fakePrompter{screens: []string{"1", "2", "3", "4"}}
	deadline := f.clock.Add(DefaultNudgeCaps.Grace + 5*time.Second)
	err := PromptWithNudge(f, "hi", DefaultNudgeCaps, deadline, f.now, f.report)
	if !errors.Is(err, claudeui.ErrStartTimeout) {
		t.Fatalf("PromptWithNudge() error = %v, want claudeui.ErrStartTimeout", err)
	}
	want := []time.Duration{DefaultNudgeCaps.Grace, 5 * time.Second}
	if len(f.timeouts) != len(want) || f.timeouts[0] != want[0] || f.timeouts[1] != want[1] {
		t.Fatalf("WaitStart timeouts = %v, want %v", f.timeouts, want)
	}
}

func TestPromptWithNudge_ExpiredDeadline_NeverSubmits(t *testing.T) {
	f := &fakePrompter{screens: []string{"a"}}
	err := PromptWithNudge(f, "hi", DefaultNudgeCaps, f.clock.Add(-time.Second), f.now, f.report)
	if !errors.Is(err, claudeui.ErrStartTimeout) {
		t.Fatalf("PromptWithNudge() error = %v, want claudeui.ErrStartTimeout", err)
	}
	assertCalls(t, f.calls)
	assertDecisions(t, f.decisions, claudeui.NudgeTimeout)
}

// lateClearPrompter shows the input empty only from the given check on, as an
// agent that redraws a moment after the clear keys.
type lateClearPrompter struct {
	*fakePrompter
	emptyFrom, checks int
}

func (c *lateClearPrompter) CheckInput() (InputCheck, error) {
	c.checks++
	if c.checks >= c.emptyFrom {
		return CheckEmpty, nil
	}
	return CheckHeld, nil
}

func TestClearInput_WaitsForTheRedraw(t *testing.T) {
	f := &lateClearPrompter{fakePrompter: &fakePrompter{}, emptyFrom: 3}
	if _, err := ClearInput(f, "hi"); err != nil {
		t.Fatalf("ClearInput() error = %v, want the late redraw accepted", err)
	}
}

func TestPromptWithNudge_Settle_ChangedScreen_PressesEnterEarly(t *testing.T) {
	f := &fakePrompter{starts: []bool{false, true}, screens: []string{"before", "typed"}}
	caps := DefaultNudgeCaps
	caps.Settle = 3 * time.Second
	if err := PromptWithNudge(f, "hi", caps, time.Time{}, f.now, f.report); err != nil {
		t.Fatalf("PromptWithNudge() error = %v", err)
	}
	assertCalls(t, f.calls, "submit:hi", "wait", "enter", "wait")
	if f.timeouts[0] != 3*time.Second {
		t.Fatalf("first wait = %v, want 3s", f.timeouts[0])
	}
}

func TestPromptWithNudge_Settle_UnchangedScreen_WaitsOutGraceInSettleSteps(t *testing.T) {
	f := &fakePrompter{starts: []bool{false, true}, screens: []string{"same"}}
	caps := DefaultNudgeCaps
	caps.Settle = 3 * time.Second
	if err := PromptWithNudge(f, "hi", caps, time.Time{}, f.now, f.report); err != nil {
		t.Fatalf("PromptWithNudge() error = %v", err)
	}
	assertCalls(t, f.calls, "submit:hi", "wait", "wait")
	if f.timeouts[1] != caps.Settle {
		t.Fatalf("second wait = %v, want %v", f.timeouts[1], caps.Settle)
	}
}

// A text that shows up late (an image paste) gets its Enter at the next
// Settle look, not after the whole grace.
func TestPromptWithNudge_Settle_LateScreenChange_PressesEnterAtTheNextLook(t *testing.T) {
	f := &fakePrompter{starts: []bool{false, false, true}, screens: []string{"before", "before", "typed"}}
	caps := DefaultNudgeCaps
	caps.Settle = 3 * time.Second
	if err := PromptWithNudge(f, "hi", caps, time.Time{}, f.now, f.report); err != nil {
		t.Fatalf("PromptWithNudge() error = %v", err)
	}
	assertCalls(t, f.calls, "submit:hi", "wait", "wait", "enter", "wait")
}

// inputPrompter adds a scripted input check to fakePrompter: each CheckInput
// answers the next entry of empties (the last one repeats).
type inputPrompter struct {
	*fakePrompter
	empties []bool
}

func (f *inputPrompter) CheckInput() (InputCheck, error) {
	e := f.empties[0]
	if len(f.empties) > 1 {
		f.empties = f.empties[1:]
	}
	if e {
		return CheckEmpty, nil
	}
	return CheckHeld, nil
}

// Claude swallows two Enters in a row (the first strips invisible chars): the
// nudge looks at the input after each settle and presses again, not after the
// whole grace.
func TestPromptWithNudge_Settle_SwallowedNudgeEnter_PressesAgainAtTheNextLook(t *testing.T) {
	f := &inputPrompter{
		fakePrompter: &fakePrompter{starts: []bool{false, false, true}, screens: []string{"before", boxScreen("hi")}},
		empties:      []bool{false},
	}
	caps := DefaultNudgeCaps
	caps.Settle = 3 * time.Second
	if err := PromptWithNudge(f, "hi", caps, time.Time{}, f.now, f.report); err != nil {
		t.Fatalf("PromptWithNudge() error = %v", err)
	}
	assertCalls(t, f.calls, "submit:hi", "wait", "enter", "wait", "enter", "wait")
	if f.timeouts[2] != caps.Settle {
		t.Fatalf("wait after the second Enter = %v, want %v", f.timeouts[3], caps.Settle)
	}
	assertDecisions(t, f.decisions, claudeui.NudgeEnter, claudeui.NudgeEnter)
}

type imagePrompter struct {
	*fakePrompter
	images int
}

func (f *imagePrompter) ImageCount() int { return f.images }

// A send with images shows its chips before the text, so the swallowed first
// Enter is still seen and the settle Enter fires.
func TestPromptWithNudge_Settle_ImageChipBeforeTheText_PressesTheSettleEnter(t *testing.T) {
	f := &imagePrompter{
		fakePrompter: &fakePrompter{starts: []bool{false, false, true}, screens: []string{"before", boxScreen("[Image #1] hi")}},
		images:       1,
	}
	caps := DefaultNudgeCaps
	caps.Settle = 3 * time.Second
	if err := PromptWithNudge(f, "hi", caps, time.Time{}, f.now, f.report); err != nil {
		t.Fatalf("PromptWithNudge() error = %v", err)
	}
	assertCalls(t, f.calls, "submit:hi", "wait", "enter", "wait", "enter", "wait")
}

// An emptied input means the Enter landed and the turn is only slow to start:
// no more Enters, and the rest of the grace is waited out.
func TestPromptWithNudge_Settle_EmptyInputAfterNudgeEnter_WaitsOutGrace(t *testing.T) {
	f := &inputPrompter{
		fakePrompter: &fakePrompter{starts: []bool{false, false, true}, screens: []string{"before", boxScreen("")}},
		empties:      []bool{true},
	}
	caps := DefaultNudgeCaps
	caps.Settle = 3 * time.Second
	if err := PromptWithNudge(f, "hi", caps, time.Time{}, f.now, f.report); err != nil {
		t.Fatalf("PromptWithNudge() error = %v", err)
	}
	assertCalls(t, f.calls, "submit:hi", "wait", "enter", "wait", "wait")
	if got := f.timeouts[2]; got != caps.Grace-caps.Settle {
		t.Fatalf("last wait = %v, want %v", got, caps.Grace-caps.Settle)
	}
}

func TestPromptWithNudge_Settle_NudgeEnterCap(t *testing.T) {
	f := &inputPrompter{
		fakePrompter: &fakePrompter{screens: []string{"before", boxScreen("hi")}},
		empties:      []bool{false},
	}
	caps := DefaultNudgeCaps
	caps.Settle = 3 * time.Second
	caps.Nudges = 1
	err := PromptWithNudge(f, "hi", caps, time.Time{}, f.now, f.report)
	if !errors.Is(err, claudeui.ErrStartTimeout) {
		t.Fatalf("PromptWithNudge() error = %v, want claudeui.ErrStartTimeout", err)
	}
	enters := 0
	for _, c := range f.calls {
		if c == "enter" {
			enters++
		}
	}
	if enters != settleEnterCap {
		t.Fatalf("enters = %d, want %d", enters, settleEnterCap)
	}
}

// A draft that is not gx's text may be a person's: no extra Enter.
func TestPromptWithNudge_Settle_ForeignDraft_NoExtraEnter(t *testing.T) {
	f := &inputPrompter{
		fakePrompter: &fakePrompter{starts: []bool{false, false, true}, screens: []string{"before", boxScreen("someone else's draft")}},
		empties:      []bool{false},
	}
	caps := DefaultNudgeCaps
	caps.Settle = 3 * time.Second
	if err := PromptWithNudge(f, "hi", caps, time.Time{}, f.now, f.report); err != nil {
		t.Fatalf("PromptWithNudge() error = %v", err)
	}
	assertCalls(t, f.calls, "submit:hi", "wait", "enter", "wait", "wait")
}

func TestPromptWithNudge_Settle_PastePlaceholder_CountsAsOurs(t *testing.T) {
	f := &inputPrompter{
		fakePrompter: &fakePrompter{starts: []bool{false, false, true}, screens: []string{"before", boxScreen("[Pasted text #1 +1 lines]")}},
		empties:      []bool{false},
	}
	caps := DefaultNudgeCaps
	caps.Settle = 3 * time.Second
	if err := PromptWithNudge(f, "a long\nprompt", caps, time.Time{}, f.now, f.report); err != nil {
		t.Fatalf("PromptWithNudge() error = %v", err)
	}
	assertCalls(t, f.calls, "submit:a long\nprompt", "wait", "enter", "wait", "enter", "wait")
}
