package forkprogress

import (
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/tickets/ticketlog"
)

const (
	cardFailed = "card.html|card-failed"
	plan       = "# fork\n\n## Recovery plan\n\nThe parent ran flows only; the child records the pass first.\n"
)

var linked = time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)

// inheriting is a parent that got cardFailed from its own parent.
func inheriting() Marker {
	return Marker{Inherited: []string{cardFailed}, Linked: linked}
}

func mustRefuse(t *testing.T, in Input, want string) {
	t.Helper()
	_, err := Check(in)
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %v, want one holding %q", err, want)
	}
}

func mustAccept(t *testing.T, in Input) Marker {
	t.Helper()
	m, err := Check(in)
	if err != nil {
		t.Fatalf("refused: %v", err)
	}
	return m
}

func TestProgress_FirstLinkForksWithNoPlan(t *testing.T) {
	m := mustAccept(t, Input{Unsettled: []string{cardFailed}, Body: "# fork\n"})
	if m.NoProgress != 0 {
		t.Fatalf("NoProgress = %d, want 0", m.NoProgress)
	}
}

func TestProgress_DefectPair(t *testing.T) {
	// 02a recorded no mock result, so card-failed is still unsettled.
	defective := Input{Parent: inheriting(), Unsettled: []string{cardFailed}, Body: "# 02a1\n"}
	mustRefuse(t, defective, "## Recovery plan")
	defective.Body = "# 02a1\n\n## Recovery plan\n\n  \n"
	mustRefuse(t, defective, "## Recovery plan")
	defective.Body = plan
	if m := mustAccept(t, defective); m.NoProgress != 1 {
		t.Fatalf("NoProgress = %d, want 1", m.NoProgress)
	}
	// 02a recorded a pass for card-failed.
	fixed := Input{Parent: inheriting(), Body: "# 02a1\n"}
	if m := mustAccept(t, fixed); m.NoProgress != 0 {
		t.Fatalf("NoProgress = %d, want 0", m.NoProgress)
	}
}

func TestProgress_ThreeLinkChain(t *testing.T) {
	in := Input{Parent: inheriting(), Unsettled: []string{cardFailed}, Body: plan}
	second := mustAccept(t, in) // link 1: no progress, plan allows it once
	second.Inherited, second.Linked = []string{cardFailed}, linked
	in2 := Input{Parent: second, Unsettled: []string{cardFailed}, Body: plan}
	mustRefuse(t, in2, "gx tickets ask") // link 2: no progress again
	in2.Unsettled = nil                  // link 2 settled the state instead
	third := mustAccept(t, in2)
	if third.NoProgress != 0 {
		t.Fatalf("NoProgress = %d, want 0 after a settled link", third.NoProgress)
	}
}

// forkAnswer is a fork-chain question (seq) and its answer (seq+1).
func forkAnswer(seq int, choice, source string, at time.Time) []ticketlog.LogEvent {
	block := "type: options\nfork: chain\noptions:\n- id: approve\n  label: Approve\n- id: reach\n  label: Reach\n"
	return []ticketlog.LogEvent{
		{Seq: seq, Type: ticketlog.EventPauseQuestion, Summary: "stuck", Block: block},
		{Seq: seq + 1, TS: at, Type: ticketlog.EventPauseAnswer, Question: seq, Source: source, Choice: choice},
	}
}

func stuck(events []ticketlog.LogEvent) Input {
	p := inheriting()
	p.NoProgress = 1
	return Input{Parent: p, Unsettled: []string{cardFailed}, Body: "# fork\n", Events: events}
}

func TestProgress_AnswersResetOrUnlock(t *testing.T) {
	later := linked.Add(time.Hour)
	t.Run("a web approval resets the count", func(t *testing.T) {
		m := mustAccept(t, stuck(forkAnswer(1, OptionApprove, ticketlog.SourceWeb, later)))
		if m.NoProgress != 0 || m.Answer != 1 {
			t.Fatalf("marker = %+v, want count 0 and answer 1", m)
		}
	})
	t.Run("an approval from the tui does not reset", func(t *testing.T) {
		mustRefuse(t, stuck(forkAnswer(1, OptionApprove, ticketlog.SourceTUI, later)), "gx tickets ask")
	})
	t.Run("a reach answer from web unlocks one link", func(t *testing.T) {
		m := mustAccept(t, stuck(forkAnswer(1, OptionReach, ticketlog.SourceWeb, later)))
		if m.NoProgress != 2 || m.Answer != 1 {
			t.Fatalf("marker = %+v, want count 2 and answer 1", m)
		}
	})
	t.Run("a reach answer from the tui unlocks", func(t *testing.T) {
		mustAccept(t, stuck(forkAnswer(1, OptionReach, ticketlog.SourceTUI, later)))
	})
	t.Run("a second add on the same answer is refused", func(t *testing.T) {
		in := stuck(forkAnswer(1, OptionReach, ticketlog.SourceWeb, later))
		in.Parent.Answer = 1
		mustRefuse(t, in, "gx tickets ask")
	})
	t.Run("a cli answer unlocks nothing", func(t *testing.T) {
		mustRefuse(t, stuck(forkAnswer(1, OptionReach, ticketlog.SourceCLI, later)), "gx tickets ask")
	})
	t.Run("an answer older than the last link unlocks nothing", func(t *testing.T) {
		mustRefuse(t, stuck(forkAnswer(1, OptionReach, ticketlog.SourceWeb, linked.Add(-time.Hour))), "gx tickets ask")
	})
}

func TestProgress_MarkerRoundTrip(t *testing.T) {
	m := Marker{Inherited: []string{cardFailed, "a.html|x"}, NoProgress: 2, Answer: 5, Linked: linked, OpenDifferences: true}
	got := Parse("# t\n\n## Fork progress\n\n" + Section(m))
	if strings.Join(got.Inherited, ",") != strings.Join(m.Inherited, ",") || got.NoProgress != 2 || got.Answer != 5 || !got.Linked.Equal(linked) || !got.OpenDifferences {
		t.Fatalf("got %+v, want %+v", got, m)
	}
}
