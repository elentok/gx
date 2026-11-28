package claudeui

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// screenRows is a captured screen without the newline that ends the file: a
// screen has no row after its last one.
func screenRows(t *testing.T, name string) []string {
	t.Helper()
	rows := dialogRows(t, name)
	return rows[:len(rows)-1]
}

// withPanel draws the diff panel beside rows, its border one cell past the
// widest row.
func withPanel(rows []string) []string {
	width := 0
	for _, r := range rows {
		width = max(width, ansi.StringWidth(r)+1)
	}
	out := make([]string, len(rows))
	for i, r := range rows {
		beside := " p1.txt Do you want to proceed?"
		if i == 0 {
			beside = "        ✕"
		}
		out[i] = r + strings.Repeat(" ", width-ansi.StringWidth(r)) + "│" + beside
	}
	return out
}

const writeAcceptEdits = "Yes, and switch to accept edits (auto-approve file edits and common file commands) for this session (shift+tab)"

func TestDialogReaders_CapturedWriteBesidePanel(t *testing.T) {
	t.Parallel()
	rows := screenRows(t, "panel-write.screen.txt")
	want := []string{"Yes", writeAcceptEdits, "No"}

	v := ReadDialog(rows)
	if v.Kind != DialogPermission || v.Header != "Create file" || !slices.Equal(v.Options, want) {
		t.Fatalf("ReadDialog = %+v, want a Create file permission with options %q", v, want)
	}
	d := ParseDialog(rows)
	if !d.Approvable || d.ID != v.ID || !slices.Equal(d.Options, want) {
		t.Fatalf("ParseDialog = %+v, want approvable, id %q, options %q", d, v.ID, want)
	}
}

func TestParseAskDialog_CapturedBesidePanel(t *testing.T) {
	t.Parallel()
	d, ok := ParseAskDialog(screenRows(t, "panel-question-full.screen.txt"))
	if !ok || d.Question != "Pick one of these?" {
		t.Fatalf("ParseAskDialog = %+v, %v; want the question left of the panel", d, ok)
	}
}

func TestDialogReaders_ReadTheSameBesidePanel(t *testing.T) {
	t.Parallel()
	addDir := []string{"Adding a new directory:", "/some/dir", "❯ Yes, add it", "  No, do not add it"}
	wide := []string{"────", "Bash command", "  echo 漢字漢字", "Do you want to proceed?", "❯ 1. Yes", "  2. No", "Esc to cancel"}
	tests := map[string]struct {
		rows []string
		read func([]string) any
	}{
		"permission": {screenRows(t, "permission-w160.screen.txt"), func(r []string) any { return ParseDialog(r) }},
		"plan":       {screenRows(t, "plan-approval.screen.txt"), func(r []string) any { return ReadDialog(r) }},
		"plan file":  {screenRows(t, "plan-approval.screen.txt"), func(r []string) any { return PlanFilePath(r) }},
		"question": {screenRows(t, "dialog-askuserquestion.screen.txt"), func(r []string) any {
			d, _ := ParseAskDialog(r)
			return d
		}},
		"add directory": {addDir, func(r []string) any {
			d, _ := ParseAddDirDialog(r)
			return d
		}},
		"wide glyphs": {wide, func(r []string) any { return ParseDialog(r) }},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			want := tc.read(tc.rows)
			if reflect.ValueOf(want).IsZero() {
				t.Fatal("nothing read without the panel")
			}
			if got := tc.read(withPanel(tc.rows)); !reflect.DeepEqual(got, want) {
				t.Fatalf("beside the panel = %+v, want %+v", got, want)
			}
		})
	}
}

func TestDialogReaders_UncertainPanelIsUnreadable(t *testing.T) {
	t.Parallel()
	write := screenRows(t, "panel-write.screen.txt")

	broken := slices.Clone(write)
	broken[20] = strings.Replace(broken[20], "│", " ", 1)

	// An idle screen: the panel stops above the input box, under a transcript
	// that quotes a dialog.
	idle := append(slices.Clone(write[:48]), "──────", "❯ ")

	for name, rows := range map[string][]string{"border missing on one row": broken, "idle with panel": idle} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if v := ReadDialog(rows); v.Kind != DialogUnreadable {
				t.Errorf("ReadDialog = %+v, want unreadable", v)
			}
			if d := ParseDialog(rows); d.Header != "" || d.Approvable {
				t.Errorf("ParseDialog = %+v, want the zero Dialog", d)
			}
		})
	}
}

func TestCutPanel_NoHeaderIsNotCut(t *testing.T) {
	t.Parallel()
	rows := withPanel([]string{"a", "b", "c"})
	rows[0] = strings.Replace(rows[0], "✕", "x", 1)
	if got := cutPanel(rows); !slices.Equal(got, rows) {
		t.Fatalf("cutPanel = %q, want the rows unchanged", got)
	}
}
