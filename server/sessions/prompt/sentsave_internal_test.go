package prompt

import (
	"encoding/json"
	"testing"

	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/sessions/prompt/dialogkeys"
	"github.com/elentok/gx/server/sessions/prompt/promptimages"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
)

func TestSentEntry_OnlyDesignAndPlainChatSave(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		meta sessions.Meta
		want bool
	}{
		"plain chat": {sessions.Meta{}, true},
		"design":     {sessions.Meta{Flow: "design", Ticket: "proj:map"}, true},
		"triage":     {sessions.Meta{Flow: "triage", FlowKey: "proj"}, false},
		"fix agent":  {sessions.Meta{FixOf: "proj"}, false},
		"ticket":     {sessions.Meta{Ticket: "proj:epic/01"}, false},
	} {
		if _, ok := promptimages.SentEntry(tc.meta, "hi"); ok != tc.want {
			t.Errorf("%s: saves = %v, want %v", name, ok, tc.want)
		}
	}
}

func TestClaudeUpdatedInput_ClickOrder(t *testing.T) {
	held := ops.AskHookRequest{Questions: []ops.AskHookQuestion{{
		Question:    "Which?",
		MultiSelect: true,
		Options:     []ops.AskHookOption{{Label: "A"}, {Label: "B"}},
	}}}
	tests := []struct {
		name    string
		answer  wire.SessionAnswer
		want    string
		refusal string
	}{
		{"Other between picks", wire.SessionAnswer{Choices: []string{"2", "other", "1"}, Text: "mine"}, "B, mine, A", ""},
		{"text without Other goes last", wire.SessionAnswer{Choices: []string{"2", "1"}, Text: "mine"}, "B, A, mine", ""},
		{"Other without text", wire.SessionAnswer{Choices: []string{"other"}}, "", "question 1 needs text for Other"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input, refusal := dialogkeys.ClaudeUpdatedInput(held, []wire.SessionAnswer{tt.answer})
			if refusal != tt.refusal {
				t.Fatalf("refusal = %q, want %q", refusal, tt.refusal)
			}
			if tt.refusal != "" {
				return
			}
			var got struct {
				Answers map[string]string `json:"answers"`
			}
			if err := json.Unmarshal(input, &got); err != nil {
				t.Fatal(err)
			}
			if got.Answers["Which?"] != tt.want {
				t.Fatalf("answer = %q, want %q", got.Answers["Which?"], tt.want)
			}
		})
	}
}

func TestClaudeUpdatedInput_PreviewQuestionTakesNoOther(t *testing.T) {
	t.Parallel()
	held := ops.AskHookRequest{Questions: []ops.AskHookQuestion{{
		Question: "Which?",
		Options:  []ops.AskHookOption{{Label: "A", Preview: "a"}, {Label: "B"}},
	}}}
	for name, answer := range map[string]wire.SessionAnswer{
		"Other":      {Choice: "other", Text: "mine"},
		"typed text": {Text: "mine"},
		"pick+text":  {Choice: "1", Text: "mine"},
	} {
		input, refusal := dialogkeys.ClaudeUpdatedInput(held, []wire.SessionAnswer{answer})
		if want := "question 1 takes only a listed option"; refusal != want || input != nil {
			t.Errorf("%s: input = %s, refusal = %q, want refusal %q", name, input, refusal, want)
		}
	}
}

func TestCodexQuestionText_FallsBackToTheTitle(t *testing.T) {
	tests := []struct {
		name string
		q    wire.QuestionCardQuestion
		want string
	}{
		{"raw text wins", wire.QuestionCardQuestion{Title: "Header: Which?", Question: "Which?"}, "Which?"},
		{"empty raw falls back", wire.QuestionCardQuestion{Title: "Header: Which?"}, "Header: Which?"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := codexQuestionText(tt.q); got != tt.want {
				t.Fatalf("codexQuestionText = %q, want %q", got, tt.want)
			}
		})
	}
}
