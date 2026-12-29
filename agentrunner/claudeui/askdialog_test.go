package claudeui

import (
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// require mirrors the few testify calls this file uses; the module has no testify.
var require askRequire

type askRequire struct{}

func (askRequire) NoError(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func (askRequire) Equal(t *testing.T, want, got any) {
	t.Helper()
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("want %#v, got %#v", want, got)
	}
}

func (askRequire) NotEqual(t *testing.T, a, b any) {
	t.Helper()
	if reflect.DeepEqual(a, b) {
		t.Fatalf("both %#v", a)
	}
}

func (askRequire) NotEmpty(t *testing.T, s string) {
	t.Helper()
	if s == "" {
		t.Fatal("empty")
	}
}

func (askRequire) True(t *testing.T, b bool) {
	t.Helper()
	if !b {
		t.Fatal("want true")
	}
}

func (askRequire) False(t *testing.T, b bool) {
	t.Helper()
	if b {
		t.Fatal("want false")
	}
}

const askFooter = "Enter to select · Tab/Arrow keys to navigate · Esc to cancel"

func askScreen(lines ...string) []string {
	return strings.Split(strings.Join(lines, "\n"), "\n")
}

func TestParseAskDialog(t *testing.T) {
	fileRows, err := os.ReadFile("testdata/dialog-askuserquestion.screen.txt")
	require.NoError(t, err)

	threeQ := func(cursorLine string) []string {
		return askScreen(
			"←  ☒ Color  ☐ Toppings  ☐ Name  ✔ Submit  →",
			"",
			"Which toppings?",
			"❯ 1. [ ] Cheese",
			"         Cheese",
			"  2. [✔] Ham",
			"         Ham",
			"  3. [ ] Type something",
			cursorLine,
			"────────────",
			"  4. Chat about this",
			"",
			askFooter,
		)
	}

	tests := []struct {
		name   string
		rows   []string
		ok     bool
		want   AskDialog
		assert func(t *testing.T, d AskDialog)
	}{
		{
			name: "file fixture single select",
			rows: strings.Split(string(fileRows), "\n"),
			ok:   true,
			want: AskDialog{
				Tabs: []AskTab{{Label: "Color"}}, Question: "Which color do you want?",
				Options: []AskOption{{Label: "Red"}, {Label: "Blue"}, {Label: "Type something.", Other: true}},
				Cursor:  AskCursorOption,
			},
		},
		{
			name: "single select with descriptions and chat row",
			rows: askScreen(
				"←  ☐ Color  ☐ Name  ✔ Submit  →",
				"",
				"Which color?",
				"  1. Red",
				"     Red",
				"❯ 2. Blue",
				"     Blue",
				"  3. Type something.",
				"────────────",
				"  4. Chat about this",
				"",
				askFooter,
			),
			ok: true,
			want: AskDialog{
				Tabs: []AskTab{{Label: "Color"}, {Label: "Name"}}, SubmitTab: true, Question: "Which color?",
				Options:    []AskOption{{Label: "Red", Description: "Red"}, {Label: "Blue", Description: "Blue"}, {Label: "Type something.", Other: true}},
				ChatNumber: 4, Cursor: AskCursorOption, CursorIndex: 1,
			},
		},
		{
			name: "multi select, cursor on option",
			rows: threeQ("     Next"),
			ok:   true,
			want: AskDialog{
				Tabs: []AskTab{{Label: "Color", Answered: true}, {Label: "Toppings"}, {Label: "Name"}}, SubmitTab: true,
				Question: "Which toppings?", Multi: true,
				Options: []AskOption{
					{Label: "Cheese", Description: "Cheese"},
					{Label: "Ham", Description: "Ham", Checked: true},
					{Label: "Type something", Other: true},
				},
				Advance: "Next", ChatNumber: 4, Cursor: AskCursorOption,
			},
		},
		{
			name: "multi select, cursor on advance row",
			rows: strings.Split(strings.Replace(strings.Join(threeQ("❯ Submit"), "\n"), "❯ 1.", "  1.", 1), "\n"),
			ok:   true,
			assert: func(t *testing.T, d AskDialog) {
				require.Equal(t, AskCursorAdvance, d.Cursor)
				require.Equal(t, "Submit", d.Advance)
			},
		},
		{
			name: "cursor on chat row",
			rows: strings.Split(strings.Replace(strings.Replace(strings.Join(threeQ("     Next"), "\n"), "❯ 1.", "  1.", 1), "  4. Chat", "❯ 4. Chat", 1), "\n"),
			ok:   true,
			assert: func(t *testing.T, d AskDialog) {
				require.Equal(t, AskCursorChat, d.Cursor)
			},
		},
		{
			name: "other row typed",
			rows: askScreen(
				"←  ☐ Color  ☐ Name  ✔ Submit  →",
				"",
				"Which color?",
				"  1. Red",
				"  2. Blue",
				"❯ 3. Purple",
				"",
				askFooter+" · ctrl+g to edit in Vim",
			),
			ok: true,
			want: AskDialog{
				Tabs: []AskTab{{Label: "Color"}, {Label: "Name"}}, SubmitTab: true, Question: "Which color?",
				Options: []AskOption{{Label: "Red"}, {Label: "Blue"}, {Label: "Purple", Other: true}},
				Cursor:  AskCursorOption, CursorIndex: 2,
			},
		},
		{
			name: "review screen",
			rows: askScreen(
				"←  ☒ Color  ☒ Toppings  ✔ Submit  →",
				"",
				"Review your answers",
				"",
				" ● Which color?",
				"   → Purple",
				" ● Which toppings?",
				"   → Egg, Sausage",
				"",
				"Ready to submit your answers?",
				"",
				"❯ 1. Submit answers",
				"  2. Cancel",
				"",
				askFooter,
			),
			ok: true,
			want: AskDialog{
				Tabs:      []AskTab{{Label: "Color", Answered: true}, {Label: "Toppings", Answered: true}},
				SubmitTab: true, Review: true, Question: "Ready to submit your answers?",
				ReviewItems: []AskReviewItem{{"Which color?", "Purple"}, {"Which toppings?", "Egg, Sausage"}},
				Options:     []AskOption{{Label: "Submit answers"}, {Label: "Cancel"}},
				Cursor:      AskCursorOption,
			},
		},
		{
			name: "wrapped 80 columns with gutter",
			rows: askScreen(
				"← ☐ Strategy  ☐ Window  ✔ Submit →",
				"",
				"│ Which deployment strategy should we",
				"│ use for the release?",
				"",
				"❯ 1. Roll out gradually to a small",
				"     share of users first",
				"     Start with canary traffic and",
				"     widen over a day",
				"  2. Everything at once",
				"     Fastest",
				"  3. Type something.",
				"─────────────",
				"  4. Chat about this",
				"",
				"Enter to select · Tab/Arrow keys to navigate · Esc to",
				"cancel",
			),
			ok: true,
			want: AskDialog{
				Tabs: []AskTab{{Label: "Strategy"}, {Label: "Window"}}, SubmitTab: true,
				Question: "Which deployment strategy should we use for the release?",
				Options: []AskOption{
					{Label: "Roll out gradually to a small", Description: "share of users first Start with canary traffic and widen over a day"},
					{Label: "Everything at once", Description: "Fastest"},
					{Label: "Type something.", Other: true},
				},
				ChatNumber: 4, Cursor: AskCursorOption,
			},
		},
		{
			name: "scrolled 80x16 is unreadable",
			rows: askScreen(
				"↑ 2. Short",
				"❯ 3. Medium",
				"↓ 4. Canary",
				"Enter to select · Tab/Arrow keys to navigate · Esc to",
				"cancel",
			),
		},
		{
			name: "scroll markers with tab bar are unreadable",
			rows: askScreen(
				"←  ☐ Color  ☐ Name  ✔ Submit  →",
				"Which color?",
				"↑ 2. Blue",
				"❯ 3. Green",
				"↓ 4. Type something.",
				askFooter,
			),
		},
		{
			name: "no cursor row is unreadable",
			rows: askScreen("☐ Color", "", "Which color?", "  1. Red", "  2. Type something.", "", askFooter),
		},
		{
			name: "missing tab bar is unreadable",
			rows: askScreen("Which color?", "❯ 1. Red", "  2. Type something.", "", askFooter),
		},
		{
			name: "unknown footer is unreadable",
			rows: askScreen("☐ Color", "", "Which color?", "❯ 1. Red", "  2. Type something.", "", "Press any key to continue"),
		},
		{
			name: "unparsable row after the rule is unreadable",
			rows: askScreen("☐ Color", "", "Which color?", "❯ 1. Red", "  2. Type something.", "────────", "  something else", "", askFooter),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, ok := ParseAskDialog(tt.rows)
			require.Equal(t, tt.ok, ok)
			if !ok {
				require.Equal(t, AskDialog{}, d)
				return
			}
			require.NotEmpty(t, d.ID)
			if tt.assert != nil {
				tt.assert(t, d)
				return
			}
			d.ID = ""
			require.Equal(t, tt.want, d)
		})
	}
}

func TestParseAskDialog_ReviewLayouts(t *testing.T) {
	const warning = "⚠ Some questions are unanswered"
	tabs := "←  ☒ Color  ☒ Name  ✔ Submit  →"
	items := []string{"", " ● Which color?", "   → Red", ""}
	options := []string{"❯ 1. Submit answers", "  2. Cancel"}
	screen := func(bar string, warn bool, mid []string, tail ...string) []string {
		rows := []string{bar, "", "Review your answers"}
		if warn {
			rows = append(rows, "", warning)
		}
		rows = append(append(append(rows, items...), mid...), options...)
		return append(rows, tail...)
	}
	oldMid := []string{askReviewPrompt, ""}
	oldTail := []string{"", askFooter}
	color := AskReviewItem{"Which color?", "Red"}
	name := AskReviewItem{"Second?", "Yes"}
	first := AskReviewItem{"First?", "Yes"}
	layout := AskReviewItem{"Which layout?", "Stacked"}

	tests := []struct {
		name  string
		rows  []string
		items []AskReviewItem // nil: the screen does not parse
	}{
		{"old layout", screen(tabs, false, oldMid, oldTail...), []AskReviewItem{color}},
		{"old layout with warning", screen(tabs, true, oldMid, oldTail...), []AskReviewItem{color}},
		{"new layout", screen(tabs, false, nil, "", ""), []AskReviewItem{color}},
		{"new layout with warning", screen(tabs, true, nil), []AskReviewItem{color}},
		{"rows after Cancel", screen(tabs, false, nil, "", "Press any key to continue"), nil},
		{"a third option", screen(tabs, false, nil, "  3. Later"), nil},
		{"no tab bar", screen("", false, nil), nil},
		{"tab bar not above the title", append([]string{tabs, "other text"}, screen("", false, nil)...), nil},
		{"old layout without its prompt", screen(tabs, false, nil, oldTail...), nil},
		{"captured control", screenRows(t, "review-question-dialog-control-review.screen.txt"), []AskReviewItem{first, name}},
		{"captured sender", screenRows(t, "review-preview-sender-review.screen.txt"), []AskReviewItem{first, name}},
		{"captured multi", screenRows(t, "review-preview-multi-review.screen.txt"), []AskReviewItem{layout, {"Which color?", "Blue"}, {"Which extras?", "Search"}}},
		{"captured multi unanswered", screenRows(t, "review-preview-multi-review-unanswered.screen.txt"), []AskReviewItem{layout}},
		{"captured beside panel", screenRows(t, "review-panel-preview-review.screen.txt"), []AskReviewItem{layout, {"Which theme?", "Light"}}},
		{"captured beside panel unanswered", screenRows(t, "review-panel-preview-review-unanswered.screen.txt"), []AskReviewItem{layout}},
		{"captured gutter unanswered", screenRows(t, "review-question-dialog-review-unanswered.screen.txt"), []AskReviewItem{
			{"Which checks should run before every merge into the main branch, including the ones that are slow and only run nightly today?", "Unit tests"},
			{"Release now?", "Yes"},
		}},
		{"captured bars", screenRows(t, "review-question-dialog-bars-review.screen.txt"), []AskReviewItem{
			// An answer of only box glyphs reads as empty.
			{"Which separator should the table renderer print between the two columns, given that the examples are and | and that long explanations like this one must wrap at the edge of the narrow chat column without losing text?", ""},
			{"OK?", "Yes"},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, ok := ParseAskDialog(tt.rows)
			require.Equal(t, tt.items != nil, ok)
			if !ok {
				return
			}
			require.True(t, d.Review)
			require.Equal(t, askReviewPrompt, d.Question)
			require.Equal(t, tt.items, d.ReviewItems)
			require.Equal(t, []AskOption{{Label: "Submit answers"}, {Label: "Cancel"}}, d.Options)
			require.Equal(t, AskCursorOption, d.Cursor)
		})
	}
}

func TestParseAskDialogIDIgnoresAnswersAndCursor(t *testing.T) {
	screen := func(cursor1, cursor2, box, other string) []string {
		return askScreen(
			"←  ☐ Toppings  ✔ Submit  →",
			"",
			"Which toppings?",
			cursor1+"1. "+box+" Cheese",
			cursor2+"2. "+box+" "+other,
			"     Next",
			askFooter,
		)
	}
	a, ok := ParseAskDialog(screen("❯ ", "  ", "[ ]", "Type something"))
	require.True(t, ok)
	b, ok := ParseAskDialog(screen("  ", "❯ ", "[✔]", "Sausage"))
	require.True(t, ok)
	require.Equal(t, a.ID, b.ID)

	c, ok := ParseAskDialog(strings.Split(strings.Replace(strings.Join(screen("❯ ", "  ", "[ ]", "Type something"), "\n"), "Which", "What", 1), "\n"))
	require.True(t, ok)
	require.NotEqual(t, a.ID, c.ID)
}

func TestParseAskDialog_Preview(t *testing.T) {
	// onOption is a one-question screen with the cursor on the highlighted option.
	onOption := func(question, tab string, p AskPreview, options ...string) AskDialog {
		d := AskDialog{Tabs: []AskTab{{Label: tab}}, Question: question, Cursor: AskCursorOption, CursorIndex: p.Highlighted, Preview: &p}
		for _, o := range options {
			d.Options = append(d.Options, AskOption{Label: o})
		}
		return d
	}
	onChat := func(d AskDialog) AskDialog {
		d.Cursor, d.CursorIndex = AskCursorChat, 0
		return d
	}
	multi := func(d AskDialog, tabs ...AskTab) AskDialog {
		d.Tabs, d.SubmitTab = tabs, true
		return d
	}
	layout := func(p AskPreview) AskDialog {
		return onOption("Which layout?", "Layout", p, "Sidebar", "Stacked", "Grid")
	}
	twoLayouts := func(p AskPreview) AskDialog {
		return onOption("Which layout?", "Layout", p, "Sidebar", "Stacked")
	}
	chatRow := onChat(layout(AskPreview{Highlighted: 2, Text: "CCC-only"}))
	extras := []AskTab{{Label: "Layout"}, {Label: "Color"}, {Label: "Extras"}}
	wide := func(n int) string { return strings.TrimSpace(strings.Repeat("wide ", n)) }

	captures := map[string]AskDialog{
		"preview-single":   layout(AskPreview{Text: "AAA-line1\nAAA-line2"}),
		"preview-chat-row": chatRow,
		"preview-notes":    layout(AskPreview{Highlighted: 1, Text: "BBB-line1\nBBB-line2", Note: "my note 1", NoteOpen: true}),
		"preview-multi-q1": multi(twoLayouts(AskPreview{Text: "AAA-one"}), extras...),
		"preview-multi-q2": multi(onOption("Which color?", "", AskPreview{Text: "RED-box"}, "Red", "Blue"),
			AskTab{Label: "Layout", Answered: true}, extras[1], extras[2]),
		"panel-preview-chat-row": chatRow,
		"panel-preview-notes":    layout(AskPreview{Highlighted: 1, Text: "BBB-line1\nBBB-line2", Note: "42 jk note", NoteOpen: true}),
		"panel-preview-notes-multi": multi(onOption("Which theme?", "", AskPreview{Text: "LLL-only", Note: "why", NoteOpen: true}, "Light", "Dark"),
			AskTab{Label: "Layout", Answered: true}, AskTab{Label: "Theme"}),
		"question-dialog-preview-1": twoLayouts(AskPreview{Text: strings.Join([]string{
			"┌──────┬──────────────────────────┐",
			"│ nav  │ main content             │",
			"│      │ │ quoted gutter line     │",
			"└──────┴──────────────────────────┘",
		}, "\n")}),
		"question-dialog-preview-2": twoLayouts(AskPreview{
			Highlighted: 1,
			Text:        strings.Repeat(wide(14)+"\n", 7) + wide(13) + "\n│ trailing bar │",
		}),
		"question-dialog-control-preview": twoLayouts(AskPreview{Text: "┌────┐\n│ a  │\n└────┘"}),
	}
	for name, want := range captures {
		t.Run(name, func(t *testing.T) {
			d, ok := ParseAskDialog(screenRows(t, "ask-"+name+".screen.txt"))
			require.True(t, ok)
			d.ID = ""
			require.Equal(t, want, d)
		})
	}

	screen := func(footer string, mid ...string) []string {
		return askScreen(append(append([]string{" ☐ Layout", "", "Which layout?", ""}, mid...), "", footer)...)
	}
	const footer = "Enter to select · ↑/↓ to navigate · n to add notes · Esc to cancel"
	option := "❯ 1. One    ┌───────┐"
	box := "  2. Two    │ ↑ up  │"
	bottom := "            └───────┘"
	tail := []string{"", "            Notes: a long", "            note", "", "───────", "  Chat about this"}
	body := func(rows ...string) []string { return screen(footer, append(rows, tail...)...) }

	t.Run("preview text may look like a scroll marker, a note may wrap", func(t *testing.T) {
		d, ok := ParseAskDialog(body(option, box, bottom))
		require.True(t, ok)
		require.Equal(t, AskPreview{Text: "↑ up", Note: "a long note"}, *d.Preview)
	})
	t.Run("options below the box", func(t *testing.T) {
		d, ok := ParseAskDialog(body(option, box, bottom, "  3. Three"))
		require.True(t, ok)
		require.Equal(t, []AskOption{{Label: "One"}, {Label: "Two"}, {Label: "Three"}}, d.Options)
	})

	for name, rows := range map[string][]string{
		"no cursor":          body(strings.Replace(option, "❯", " ", 1), box, bottom),
		"two option cursors": body(option, strings.Replace(box, "  2", "❯ 2", 1), bottom),
		"scroll marker":      body(option, box, bottom, "↓ 2 more"),
		"no box":             body("❯ 1. One", "  2. Two"),
		"no bottom border":   body(option, box),
		"short box row":      body(option, "  2. Two    │ x │", bottom),
		"cut box row":        body(option, "  2. Two    ├─ ✂ ─┤", bottom),
		"narrow bottom":      body(option, box, "            └─────┘"),
		"no notes row":       screen(footer, option, box, bottom, "", "───────", "  Chat about this"),
		"no chat row":        screen(footer, option, box, bottom, "", "            Notes: x", "", "───────"),
	} {
		t.Run(name, func(t *testing.T) {
			_, ok := ParseAskDialog(rows)
			require.False(t, ok)
		})
	}
}

func TestParseAskDialogIDIgnoresPreviewAndNote(t *testing.T) {
	parse := func(name string) AskDialog {
		d, ok := ParseAskDialog(screenRows(t, "ask-"+name+".screen.txt"))
		require.True(t, ok)
		return d
	}
	a := parse("preview-single")
	for _, name := range []string{"preview-chat-row", "preview-notes", "panel-preview-notes"} {
		require.Equal(t, a.ID, parse(name).ID)
	}
	require.NotEqual(t, a.ID, parse("preview-multi-q2").ID)
}

func TestParseAskDialogTitledSingle(t *testing.T) {
	base := screenRows(t, "ask-title-single.screen.txt")
	// moved puts the ❯ on the row that starts with prefix.
	moved := func(prefix string) []string {
		rows := slices.Clone(base)
		for i, r := range rows {
			switch {
			case strings.HasPrefix(r, "  ❯ "):
				rows[i] = "    " + r[len("  ❯ "):]
			case strings.HasPrefix(r, prefix):
				rows[i] = "  ❯ " + r[len("    "):]
			}
		}
		return rows
	}

	d, ok := ParseAskDialog(base)
	require.True(t, ok)
	require.Equal(t, "The full `make test` failed twice, each time on a different timing flake. Both tests pass when run alone, and the whole `nativerunner` package passes alone with `-race`. Release v0.59.4 anyway?", d.Question)
	require.Equal(t, []AskTab{{Label: "Release"}}, d.Tabs)
	require.Equal(t, 4, len(d.Options))
	require.Equal(t, "Release anyway (Recommended)", d.Options[0].Label)
	require.Equal(t, "Run make test once more", d.Options[1].Label)
	require.Equal(t, "Another ~15 min. A third failure would make the load flakes more likely.", d.Options[1].Description)
	require.Equal(t, AskOption{Label: "Type something else", Other: true}, d.Options[3])
	require.Equal(t, AskCursorOption, d.Cursor)
	require.Equal(t, 0, d.CursorIndex)
	require.False(t, d.Multi)
	require.True(t, d.Preview == nil)

	second, ok := ParseAskDialog(moved("    2. "))
	require.True(t, ok)
	require.Equal(t, 1, second.CursorIndex)
	require.Equal(t, d.ID, second.ID)
	other, ok := ParseAskDialog(moved("    4. "))
	require.True(t, ok)
	require.Equal(t, 3, other.CursorIndex)
	require.Equal(t, d.ID, other.ID)

	drop := func(match func(string) bool) []string {
		return slices.DeleteFunc(slices.Clone(base), match)
	}
	title := slices.IndexFunc(base, func(r string) bool { return strings.Contains(r, "Ask · ") })
	require.True(t, title > 0)
	rule := title - 1
	for strings.TrimSpace(base[rule]) == "" {
		rule--
	}
	for name, rows := range map[string][]string{
		"no title row":  slices.Delete(slices.Clone(base), title, title+1),
		"no rule above": slices.Delete(slices.Clone(base), rule, rule+1),
		"no cursor row": drop(func(r string) bool { return strings.HasPrefix(r, "  ❯ ") }),
		"scroll marker": append(slices.Clone(base[:5]), append([]string{"  ↓ more"}, base[5:]...)...),
		"unknown footer": append(slices.Clone(base[:len(base)-1]),
			"  ↑/↓ to navigate · Enter to select"),
		"no options": drop(func(r string) bool {
			return slices.ContainsFunc([]string{"1. ", "2. ", "3. ", "4. "}, func(n string) bool { return strings.Contains(r, n) })
		}),
	} {
		t.Run(name, func(t *testing.T) {
			_, ok := ParseAskDialog(rows)
			require.False(t, ok)
		})
	}
}

func TestReadDialogAskUserQuestionNotApprovable(t *testing.T) {
	raw, err := os.ReadFile("testdata/dialog-askuserquestion.screen.txt")
	require.NoError(t, err)
	require.False(t, ReadDialog(strings.Split(string(raw), "\n")).Approvable())
}
