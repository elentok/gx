package claudeui

import (
	"reflect"
	"testing"
)

// The expected dialogs hold every text field, so any panel text that leaks into
// one fails the case.
func TestParseAskDialog_CapturedBesidePanel(t *testing.T) {
	t.Parallel()

	other := func(label string) AskOption { return AskOption{Label: label, Other: true} }
	// single is a single-select question with the cursor on its first option.
	single := func(question string, chat int, options ...AskOption) AskDialog {
		return AskDialog{Question: question, Options: options, ChatNumber: chat, Cursor: AskCursorOption}
	}
	withTabs := func(d AskDialog, submit bool, tabs ...AskTab) AskDialog {
		d.Tabs, d.SubmitTab = tabs, submit
		return d
	}

	language, checks, release := AskTab{Label: "Language"}, AskTab{Label: "Checks"}, AskTab{Label: "Release"}
	checked := AskTab{Label: "Checks", Answered: true}
	checkOptions := func(unitChecked bool) []AskOption {
		return []AskOption{
			{Label: "Unit tests", Description: "Fast, run on every package and report coverage for each changed file in the pull request.", Checked: unitChecked},
			{Label: "Lint", Description: "golangci-lint with the repo config"},
			{Label: "End to end browser flows against a throwaway fixture server with seeded tickets", Description: "Slow"},
			other("Type something"),
		}
	}
	multi := func(question, advance string, chat int, options ...AskOption) AskDialog {
		d := single(question, chat, options...)
		d.Multi, d.Advance = true, advance
		return d
	}
	const checksQ = "Which checks should run before every merge into the main branch, including the ones that are slow and only run nightly today?"
	checkedNext := multi(checksQ, "Next", 5, checkOptions(true)...)
	checkedNext.Cursor = AskCursorAdvance

	width := withTabs(single(
		"Which of these two options should the width probe pick, knowing that this question is long enough to wrap at the edge of the narrow chat column beside the panel?", 4,
		AskOption{Label: "Alpha", Description: "The first of the two, with a description that is also long enough to wrap beside the diff panel at this width, we hope."},
		AskOption{Label: "Beta", Description: "Second"},
		other("Type something."),
	), false, AskTab{Label: "Width"})

	tests := map[string]AskDialog{
		"single": withTabs(single(
			"Which storage engine should the new background indexing service use for its persistent queue, given that it must survive restarts, handle concurrent writers from several worker processes, and stay easy to inspect by hand during an incident?", 4,
			AskOption{Label: "SQLite in WAL mode with a single writer goroutine and batched commits", Description: "Keeps one file on disk, supports ad hoc queries with the sqlite3 shell, and needs no extra daemon, but writers must be serialised through one connection to avoid busy errors."},
			AskOption{Label: "Plain files", Description: "One JSON file per job in a directory. Easy to inspect, but listing gets slow when the queue grows past a few thousand entries."},
			other("Type something."),
		), false, AskTab{Label: "Storage"}),
		"multi-q1": withTabs(single("Which language?", 4,
			AskOption{Label: "Go", Description: "Compiled"},
			AskOption{Label: "Rust", Description: "Also compiled"},
			other("Type something."),
		), true, language, checks, release),
		"multi-q2":         withTabs(multi(checksQ, "Next", 5, checkOptions(false)...), true, language, checks, release),
		"multi-q2-checked": withTabs(checkedNext, true, language, checked, release),
		"multi-q3": withTabs(single("Release now?", 4,
			AskOption{Label: "Yes", Description: "Tag it"},
			AskOption{Label: "No", Description: "Wait"},
			other("Type something."),
		), true, language, checked, release),
		"full": withTabs(multi("Pick all that apply?", "Submit", 4,
			AskOption{Label: "Alpha", Description: "a"},
			AskOption{Label: "Beta", Description: "b"},
			other("Type something"),
		), true, AskTab{Label: "Full"}),
		"full-panel": withTabs(single("Pick one of these?", 4,
			AskOption{Label: "Alpha", Description: "a"},
			AskOption{Label: "Beta", Description: "b"},
			other("Type something."),
		), false, AskTab{Label: "Full"}),
		"w150": width,
		"w250": width,
		// Known losses: the question and descriptions drop │, and a word longer
		// than the column splits, its rest landing in the description.
		"bars": withTabs(single(
			"Which separator should the table renderer print between the two columns, given that the examples are and | and that long explanations like this one must wrap at the edge of the narrow chat column without losing text?", 5,
			AskOption{Label: "│", Description: "Box drawing light vertical which looks like this: a b c and keeps wrapping across the edge so we can see how a very long description with bars behaves here too"},
			AskOption{Label: "│ leading bar label", Description: "starts with a bar"},
			AskOption{Label: "Supercalifragilisticexpialidocious_identifier_without_any_spaces_that_is_longer_than_the_whole_left_colum", Description: "n_of_the_screen_when_the_panel_is_open_ABCDEFGHIJKLMNOPQRSTUVWXYZ long"},
			other("Type something."),
		), true, AskTab{Label: "Pipe"}, AskTab{Label: "OK"}),
	}
	for name, want := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, ok := ParseAskDialog(screenRows(t, "panel-question-"+name+".screen.txt"))
			got.ID = ""
			if !ok || !reflect.DeepEqual(got, want) {
				t.Fatalf("ParseAskDialog = %v %#v, want %#v", ok, got, want)
			}
		})
	}
}
