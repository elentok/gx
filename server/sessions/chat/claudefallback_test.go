package chat

import (
	"reflect"
	"testing"

	"github.com/elentok/gx/agentrunner/claudeui"
	"github.com/elentok/gx/server/wire"
)

func TestClaudeFallbackCard_Preview(t *testing.T) {
	t.Parallel()
	card := func(question string, highlighted int, text string) wire.QuestionCard {
		return ClaudeFallbackCard(claudeui.AskDialog{
			ID:          "ask-ab",
			Question:    question,
			Options:     []claudeui.AskOption{{Label: "Sidebar"}, {Label: "Grid"}},
			Cursor:      claudeui.AskCursorOption,
			CursorIndex: highlighted,
			Preview:     &claudeui.AskPreview{Highlighted: highlighted, Text: text},
		}, 3)[0]
	}
	first, second := card("Which layout?", 0, "AAA"), card("Which layout?", 1, "BBB")

	q := second.Questions[0]
	want := []wire.QuestionCardOption{{ID: "1", Label: "Sidebar"}, {ID: "2", Label: "Grid", Preview: "BBB"}}
	if q.Kind != "options" || q.Highlighted != "2" || !reflect.DeepEqual(q.Options, want) {
		t.Errorf("question = %+v, want options %+v highlighting 2", q, want)
	}
	if first.ID != second.ID {
		t.Errorf("id changed with the cursor: %q, %q", first.ID, second.ID)
	}
	if other := card("Which color?", 0, "AAA"); other.ID == first.ID {
		t.Errorf("another question kept the id %q", other.ID)
	}
}

func TestClaudeFallbackCard_NormalQuestionKeepsOther(t *testing.T) {
	t.Parallel()
	q := ClaudeFallbackCard(claudeui.AskDialog{
		Question: "Which color?",
		Options:  []claudeui.AskOption{{Label: "red"}, {Label: "Type something.", Other: true}},
	}, 1)[0].Questions[0]
	want := wire.QuestionCardOption{ID: "other", Label: "Other", Text: true}
	if q.Highlighted != "" || len(q.Options) != 2 || q.Options[1] != want {
		t.Errorf("question = %+v, want no highlight and a last option %+v", q, want)
	}
}

func TestAddDirCard(t *testing.T) {
	cards := AddDirCard(claudeui.AddDirDialog{Dir: "/x/pnpm", ID: "adddir-ab"}, 3)
	if len(cards) != 1 || cards[0].ID != "adddir-ab-3" || !cards[0].Fallback {
		t.Fatalf("cards = %+v", cards)
	}
	q := cards[0].Questions[0]
	if q.Title != "Add /x/pnpm?" || len(q.Options) != 2 || q.Options[0].ID != "1" || q.Options[1].Label != "No, exit" {
		t.Errorf("question = %+v", q)
	}
}
