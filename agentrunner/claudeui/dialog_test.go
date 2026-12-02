package claudeui

import (
	"os"
	"strings"
	"testing"
)

func dialogRows(t *testing.T, name string) []string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(string(b), "\n")
}

func TestReadDialog_Goldens(t *testing.T) {
	tests := []struct {
		file     string
		kind     DialogKind
		header   string
		options  int
		plainYes bool
	}{
		{"permission-w160.screen.txt", DialogPermission, "Bash command", 4, true},
		{"dialog-edit.screen.txt", DialogPermission, "Edit file", 3, true},
		{"dialog-create.screen.txt", DialogPermission, "Create file", 3, true},
		{"dialog-read.screen.txt", DialogPermission, "Read file", 3, true},
		{"dialog-unknown.screen.txt", DialogPermission, "Frobnicate widget", 2, true},
		{"dialog-askuserquestion.screen.txt", DialogUnreadable, "", 0, false},
		{"plan-approval.screen.txt", DialogPlan, "", 3, false},
	}
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			d := ReadDialog(dialogRows(t, tt.file))
			if d.Kind != tt.kind || d.Header != tt.header || len(d.Options) != tt.options || d.PlainYes != tt.plainYes {
				t.Fatalf("got kind=%q header=%q options=%d plainYes=%v, want %q %q %d %v",
					d.Kind, d.Header, len(d.Options), d.PlainYes, tt.kind, tt.header, tt.options, tt.plainYes)
			}
			if (d.ID != "") != (tt.kind != DialogUnreadable) {
				t.Fatalf("ID %q does not match kind %q", d.ID, d.Kind)
			}
			if tt.kind != DialogUnreadable && d.Cursor != 0 {
				t.Fatalf("cursor = %d, want 0", d.Cursor)
			}
		})
	}
}

func TestReadDialog_CursorOnOptionTwo(t *testing.T) {
	rows := dialogRows(t, "permission-w160.screen.txt")
	for i, r := range rows {
		switch {
		case strings.Contains(r, "❯ 1."):
			rows[i] = strings.Replace(r, "❯ 1.", "  1.", 1)
		case strings.Contains(r, "2."):
			rows[i] = strings.Replace(r, "  2.", "❯ 2.", 1)
		}
	}
	if d := ReadDialog(rows); d.Cursor != 1 {
		t.Fatalf("cursor = %d, want 1", d.Cursor)
	}
}

func TestReadDialog_BashBody(t *testing.T) {
	d := ReadDialog(dialogRows(t, "permission-w160.screen.txt"))
	want := "Remove nonexistent file if present and echo marker rm -f gxwf-nonexistent.txt && echo gxwf-done"
	if d.Body != want {
		t.Fatalf("body = %q, want %q", d.Body, want)
	}
}

func TestReadDialog_IDIgnoresTipCwdAndFooter(t *testing.T) {
	rows := dialogRows(t, "permission-w160.screen.txt")
	base := ReadDialog(rows).ID

	var varied []string
	for _, r := range rows {
		switch {
		case strings.Contains(r, "Tip:"):
			r = " Tip: something else entirely"
		case strings.Contains(r, "Esc to cancel"):
			r = " Esc to cancel · Tab to amend · ctrl+e to explain"
		case strings.Contains(r, "Bash command"):
			varied = append(varied, r, " cwd: /somewhere/else")
			continue
		}
		varied = append(varied, r)
	}
	if got := ReadDialog(varied).ID; got != base {
		t.Fatalf("ID changed with tip/cwd/footer: %q vs %q", got, base)
	}
}

func TestReadDialog_WordWrappedBodyKeepsIDAndText(t *testing.T) {
	tail := []string{"Do you want to proceed?", "❯ 1. Yes", "  2. No", "Esc to cancel"}
	wide := ReadDialog(append([]string{"────", "Bash command", "  rg --files --hidden ./internal/some/deep/path ./other"}, tail...))
	narrow := ReadDialog(append([]string{"────", "Bash command", "  rg --files --hidden", "  ./internal/some/deep/path ./other"}, tail...))
	if !wide.Approvable() || narrow.Body != wide.Body || narrow.ID != wide.ID {
		t.Fatalf("narrow = %+v, wide = %+v; want the same body and ID", narrow, wide)
	}
}

func TestReadDialog_IDIgnoresAutoBlockCountdown(t *testing.T) {
	tail := []string{"Do you want to proceed?", "❯ 1. Yes", "  2. No", "Esc to cancel"}
	at := func(cmd, left string) DialogView {
		rows := []string{"────", "Bash command", "  " + cmd, "  This shell -c script runs rm and could not be checked",
			"  ⚠ Claude Code will automatically block this request in " + left + ", to avoid holding up an unattended session"}
		return ReadDialog(append(rows, tail...))
	}
	first, later := at("rm -rf /x", "1:19"), at("rm -rf /x", "0:28")
	if !first.Approvable() || first.ID != later.ID {
		t.Fatalf("ID changed with the countdown: %q vs %q", first.ID, later.ID)
	}
	if !strings.Contains(first.Body, "1:19") {
		t.Fatalf("body %q lost the countdown", first.Body)
	}
	if other := at("rm -rf /y", "1:19"); other.ID == first.ID {
		t.Fatal("ID did not change when the command changed")
	}
}

func TestReadDialog_IDChangesWithBody(t *testing.T) {
	rows := dialogRows(t, "permission-w160.screen.txt")
	base := ReadDialog(rows).ID

	var changed []string
	for _, r := range rows {
		changed = append(changed, strings.ReplaceAll(r, "echo gxwf-done", "echo other"))
	}
	if got := ReadDialog(changed).ID; got == base {
		t.Fatalf("ID did not change when the command changed: %q", got)
	}
}

func TestReadDialog_OptionOneMustBeExactlyYes(t *testing.T) {
	rows := dialogRows(t, "permission-w160.screen.txt")
	for i, r := range rows {
		rows[i] = strings.Replace(r, "1. Yes", "1. Yes, always", 1)
	}
	if d := ReadDialog(rows); d.Approvable() {
		t.Fatal("option 1 other than \"Yes\" must not be approvable")
	}
}

func TestReadDialog_WrappedOptionRows(t *testing.T) {
	tests := map[string]struct{ file, always string }{
		"80 columns":  {"permission-wrapped-w80.screen.txt", "Yes, and always allow access to /private/tmp/claude-501/scratchpad/wf/perm from this project"},
		"120 columns": {"permission-wrapped-w120.screen.txt", "Yes, and always allow access to /private/tmp/claude-501/scratchpad/workflows/with/a/much/deeper/directory/tree/for/wrapping/at/wide/terminals/perm from this project"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			rows := dialogRows(t, tc.file)
			v := ReadDialog(rows)
			want := []string{
				"Yes",
				tc.always,
				"Yes, and switch to auto mode · auto mode handles these prompts for you",
				"No",
			}
			if strings.Join(v.Options, "|") != strings.Join(want, "|") {
				t.Fatalf("options = %q, want %q", v.Options, want)
			}
			if !v.Approvable() || v.ID == "" {
				t.Fatalf("cursor=%d id=%q, want an approvable dialog", v.Cursor, v.ID)
			}
		})
	}
}

func TestReadDialog_PlanHintRowIsNotLabel(t *testing.T) {
	v := ReadDialog(dialogRows(t, "plan-approval.screen.txt"))
	if got := v.Options[2]; got != "Tell Claude what to change" {
		t.Fatalf("option 3 = %q", got)
	}
}

func TestReadDialog_StrayRowEndsList(t *testing.T) {
	rows := []string{
		" Do you want to proceed?",
		" ❯ 1. Yes",
		"   2. No",
		" stray row",
		"   3. Never",
	}
	if v := ReadDialog(rows); len(v.Options) != 2 {
		t.Fatalf("options = %q, want 2", v.Options)
	}
}

func TestPlanFilePath_OneRowOrWrappedOntoTheNext(t *testing.T) {
	t.Parallel()
	const want = "~/.claude/plans/plan-a-b.md"
	for name, rows := range map[string][]string{
		"one row": {"x", "   ctrl+g to edit in Nvim · " + want},
		"wrapped": {"x", "   ctrl+g to edit in Vim ·", "   " + want},
		"absent":  {"x"},
	} {
		got := PlanFilePath(rows)
		if (name == "absent") != (got == "") || (name != "absent" && got != want) {
			t.Errorf("%s: path = %q", name, got)
		}
	}
}
