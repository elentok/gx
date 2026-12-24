package ticketlog

import (
	"strings"
	"testing"
)

func TestRenderRounds_NoRoundsIsEmpty(t *testing.T) {
	events := []LogEvent{{Seq: 1, Type: EventPausePermission, Decision: "allow"}}
	if got := RenderRounds(events); got != "" {
		t.Errorf("RenderRounds = %q, want empty", got)
	}
	if got := RenderRounds(nil); got != "" {
		t.Errorf("RenderRounds(nil) = %q, want empty", got)
	}
}

func TestRenderRounds_OpenRoundShowsQuestionBlockAndHandoff(t *testing.T) {
	events := []LogEvent{{
		Seq: 1, Type: EventPauseQuestion, Summary: "Pick a store?", Text: "Details here.",
		Block: "type: yes-no", Handoff: "Resume at step 3.",
	}}
	want := "Pause rounds\n" +
		"1. open: Pick a store?\n" +
		"   Details here.\n" +
		"   type: yes-no\n" +
		"   Handoff:\n" +
		"   Resume at step 3.\n"
	if got := RenderRounds(events); got != want {
		t.Errorf("RenderRounds =\n%s\nwant\n%s", got, want)
	}
}

func TestRenderRounds_NotesThatPicturesAreOnTheWeb(t *testing.T) {
	ev := LogEvent{Seq: 1, Type: EventPauseQuestion, Summary: "Remove it?"}
	if got := RenderRounds([]LogEvent{ev}); strings.Contains(got, "web") {
		t.Errorf("RenderRounds without pictures =\n%s\nwant no web note", got)
	}
	ev.Pictures = &QuestionPictures{}
	if got := RenderRounds([]LogEvent{ev}); !strings.Contains(got, "pictures are on the web") {
		t.Errorf("RenderRounds with pictures =\n%s\nwant a web note", got)
	}
}

func TestRenderRounds_AnsweredRoundShowsAnswer(t *testing.T) {
	events := []LogEvent{
		{Seq: 1, Type: EventPauseQuestion, Summary: "Which?", Text: "body"},
		{Seq: 2, Type: EventPauseAnswer, Question: 1, Choice: "a", Note: "go"},
	}
	want := "Pause rounds\n" +
		"1. answered: Which?\n" +
		"   body\n" +
		"   answer: a - go\n"
	if got := RenderRounds(events); got != want {
		t.Errorf("RenderRounds =\n%s\nwant\n%s", got, want)
	}
}

func TestRenderRounds_FreeTextAnswerIsShown(t *testing.T) {
	events := []LogEvent{
		{Seq: 1, Type: EventPauseQuestion, Summary: "Which?", Text: "body"},
		{Seq: 2, Type: EventPauseAnswer, Question: 1, Text: "use the proposed fix"},
	}
	want := "Pause rounds\n" +
		"1. answered: Which?\n" +
		"   body\n" +
		"   answer: use the proposed fix\n"
	if got := RenderRounds(events); got != want {
		t.Errorf("RenderRounds =\n%s\nwant\n%s", got, want)
	}
}

func TestRenderRounds_ClosedRoundShowsReason(t *testing.T) {
	events := []LogEvent{
		{Seq: 1, Type: EventPauseQuestion, Summary: "Which?"},
		{Seq: 2, Type: EventPauseClosed, Question: 1, Reason: "ticket dropped"},
	}
	want := "Pause rounds\n1. closed: Which?\n   closed: ticket dropped\n"
	if got := RenderRounds(events); got != want {
		t.Errorf("RenderRounds =\n%s\nwant\n%s", got, want)
	}
}

func TestRenderRounds_ThreeRoundsEarlierOnesAreOneLine(t *testing.T) {
	events := []LogEvent{
		{Seq: 1, Type: EventPauseQuestion, Summary: "First?", Text: "first detail"},
		{Seq: 2, Type: EventPauseAnswer, Question: 1, Choice: "yes"},
		{Seq: 3, Type: EventPauseQuestion, Summary: "Second?", Text: "second detail"},
		{Seq: 4, Type: EventPauseClosed, Question: 3},
		{Seq: 5, Type: EventPauseQuestion, Summary: "Third?", Text: "third detail"},
	}
	want := "Pause rounds\n" +
		"1. answered: First? -> answer: yes\n" +
		"2. closed: Second? -> closed\n" +
		"3. open: Third?\n" +
		"   third detail\n"
	got := RenderRounds(events)
	if got != want {
		t.Errorf("RenderRounds =\n%s\nwant\n%s", got, want)
	}
	if strings.Contains(got, "first detail") || strings.Contains(got, "second detail") {
		t.Errorf("earlier rounds must be one line, got:\n%s", got)
	}
}
