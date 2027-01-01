package prompt

import (
	"testing"

	"github.com/elentok/gx/server/wire"
)

func TestRoundPrompt_MultiSelectListsThePickedLabels(t *testing.T) {
	t.Parallel()
	qs := []wire.QuestionCardQuestion{{
		Kind: "multi-select", Label: "1", Title: "Extras",
		Options: []wire.QuestionCardOption{{ID: "a", Label: "Logs"}, {ID: "b", Label: "Docs"}, {ID: "c", Label: "Tests"}},
	}}
	got := roundPrompt(qs, []wire.SessionAnswer{{Choices: []string{"a", "c"}}}, "")
	if want := "Q1 - Extras: Logs, Tests"; got != want {
		t.Errorf("prompt = %q; want %q", got, want)
	}
}
