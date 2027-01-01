package ticketlog

import (
	"slices"
	"strings"
	"testing"
)

const multiBlock = "type: multi-select\noptions:\n  - {id: a, label: A}\n  - {id: b, label: B}\n"

func TestParseQuestionBlock_MultiSelect(t *testing.T) {
	t.Parallel()
	q, err := ParseQuestionBlock(multiBlock + "recommended: [A, b]\n")
	if err != nil || q.Kind != QuestionMultiSelect || !slices.Equal(q.RecommendedIDs, []string{"a", "b"}) || q.Recommended != "" {
		t.Fatalf("got %+v, %v", q, err)
	}
	if _, err := ParseQuestionBlock(multiBlock); err != nil {
		t.Fatalf("recommended is optional: %v", err)
	}
	for name, block := range map[string]string{
		"unknown id":      multiBlock + "recommended: [c]\n",
		"empty id":        multiBlock + "recommended: [\"\"]\n",
		"scalar":          multiBlock + "recommended: a\n",
		"one option":      "type: multi-select\noptions:\n  - {id: a, label: A}\n",
		"list on options": "type: options\noptions:\n  - {id: a, label: A}\n  - {id: b, label: B}\nrecommended: [a]\n",
	} {
		if _, err := ParseQuestionBlock(block); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestParseQuestion_TicketRefusesMultiSelect(t *testing.T) {
	t.Parallel()
	body := questionBody("Which?", multiBlock)
	if _, err := ParseQuestionStrict(body); err == nil || !strings.Contains(err.Error(), "chat cards only") {
		t.Errorf("strict: got %v", err)
	}
	if q := ParseQuestionLenient(body); q.Kind != QuestionText || q.Summary != "Which?" {
		t.Errorf("lenient: got %+v", q)
	}
	if q := QuestionOfEvent(LogEvent{Summary: "Which?", Block: multiBlock}); q.Kind != QuestionText {
		t.Errorf("event: got %+v", q)
	}
}
