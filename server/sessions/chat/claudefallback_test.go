package chat

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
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

// askLine is the transcript line of an AskUserQuestion call with one question.
func askLine(id, question string, options ...loggedOption) string {
	input, err := json.Marshal(options)
	if err != nil {
		panic(err)
	}
	return `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"` + id +
		`","name":"AskUserQuestion","input":{"questions":[{"question":"` + question + `","options":` + string(input) + `}]}}]}}`
}

func answerLine(id string) string {
	return `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"` + id + `"}]}}`
}

func TestPreviewLog_Match(t *testing.T) {
	t.Parallel()
	options := func(previews ...string) []loggedOption {
		return []loggedOption{{Label: "Sidebar", Preview: previews[0]}, {Label: "Grid", Preview: previews[1]}}
	}
	old := options("old-1", "old-2")
	now := options("new-1", "new-2")
	dialog := claudeui.AskDialog{Question: "Which layout?", Options: []claudeui.AskOption{{Label: "Sidebar"}, {Label: "Grid"}}}
	for name, tc := range map[string]struct {
		lines []string
		want  []loggedOption // nil: no entry is used
	}{
		"one match": {lines: []string{askLine("a", "Which layout?", now...)}, want: now},
		"whitespace and bars differ": {
			lines: []string{askLine("a", `Which  │\nlayout?`, now...)}, want: now,
		},
		"answered older entry with the same labels": {
			lines: []string{askLine("a", "Which layout?", old...), answerLine("a")},
		},
		"answered older entry beside the open one": {
			lines: []string{askLine("a", "Which layout?", old...), answerLine("a"), askLine("b", "Which layout?", now...)}, want: now,
		},
		"unanswered entry with another question": {lines: []string{askLine("a", "Which color?", now...)}},
		"unanswered entry with other labels": {
			lines: []string{askLine("a", "Which layout?", loggedOption{Label: "Sidebar"}, loggedOption{Label: "Stacked"})},
		},
		"unanswered entry with fewer options": {
			lines: []string{askLine("a", "Which layout?", loggedOption{Label: "Sidebar"})},
		},
		"two matches with different previews": {
			lines: []string{askLine("a", "Which layout?", old...), askLine("b", "Which layout?", now...)},
		},
		"two matches with equal previews": {
			lines: []string{askLine("a", "Which layout?", now...), askLine("b", "Which layout?", now...)}, want: now,
		},
		"half-written line": {lines: []string{askLine("a", "Which layout?", now...)[:60]}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "log.jsonl")
			if err := os.WriteFile(path, []byte(strings.Join(tc.lines, "\n")+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			asks, err := readOpenAsks(path)
			if err != nil {
				t.Fatal(err)
			}
			got, ok := matchAsk(asks, dialog)
			if ok != (tc.want != nil) || !reflect.DeepEqual(got.Options, tc.want) {
				t.Errorf("match = %+v, %v; want %+v", got.Options, ok, tc.want)
			}
		})
	}
}

func TestDirDialogCard(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		dialog                 claudeui.DirDialog
		id, title, body, label string
	}{
		"trust": {
			dialog: claudeui.DirDialog{Kind: claudeui.StartupTrust, Dir: "/x/repo", ID: "trust-ab"},
			id:     "trust-ab-3", title: "Trust /x/repo?",
			body:  "Claude Code will be able to read, edit and run files there.",
			label: "Yes, I trust this folder",
		},
		"add directory": {
			dialog: claudeui.DirDialog{Kind: claudeui.StartupAddDir, Dir: "/x/pnpm", ID: "adddir-ab"},
			id:     "adddir-ab-3", title: "Add /x/pnpm?",
			body:  "This session hasn't worked here before. Claude Code will be able to read, edit and run files there.",
			label: "Yes, add it",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			cards := DirDialogCard(c.dialog, 3)
			if len(cards) != 1 || cards[0].ID != c.id || !cards[0].Fallback || cards[0].Source != wire.CardSourceClaudeDialog {
				t.Fatalf("cards = %+v", cards)
			}
			q := cards[0].Questions[0]
			want := []wire.QuestionCardOption{{ID: "1", Label: c.label}, {ID: "2", Label: "No, exit"}}
			if q.Title != c.title || q.Body != c.body || !reflect.DeepEqual(q.Options, want) {
				t.Errorf("question = %+v", q)
			}
		})
	}
}

func TestAddDirShownPath(t *testing.T) {
	t.Parallel()
	real, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	spaced := filepath.Join(real, "My Docs")
	session := filepath.Join(real, "repo")
	for _, dir := range []string{spaced, session} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(real, "link")
	if err := os.Symlink(spaced, link); err != nil {
		t.Fatal(err)
	}
	shown := filepath.Join(real, "MyDocs") // the screen wrapped at the space
	for _, c := range []struct {
		name       string
		candidates []string
		parsed     string
		want       string
	}{
		{"one match with a space", []string{spaced, session}, shown, spaced},
		{"a relative candidate", []string{"../My Docs/"}, shown, spaced},
		{"the resolved form of a symlink", []string{link}, shown, spaced},
		{"the symlink as configured", []string{link + "/"}, link, link},
		{"one path from two candidates", []string{spaced, link}, shown, spaced},
		{"no match", []string{session}, shown, shown},
		{"two different matches", []string{spaced, filepath.Join(real, "MyD ocs")}, shown, shown},
		{"no candidates", nil, shown, shown},
	} {
		if got := addDirShownPath(c.candidates, session, c.parsed); got != c.want {
			t.Errorf("%s: addDirShownPath = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestOwnDir(t *testing.T) {
	t.Parallel()
	real, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	spaced := filepath.Join(real, "My Docs")
	if err := os.Mkdir(spaced, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(real, "link")
	if err := os.Symlink(spaced, link); err != nil {
		t.Fatal(err)
	}
	shown := filepath.Join(real, "MyDocs") // the screen wrapped at the space
	for _, c := range []struct{ name, own, parsed, want string }{
		{"the session folder", spaced, shown, spaced},
		{"reached through a symlink", link, shown, spaced},
		{"another folder", real, shown, shown},
		{"no session folder", "", shown, shown},
	} {
		if got := ownDir(c.own, c.parsed); got != c.want {
			t.Errorf("%s: ownDir = %q, want %q", c.name, got, c.want)
		}
	}
}
