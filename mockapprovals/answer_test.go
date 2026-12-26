package mockapprovals

import (
	"cmp"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

const (
	answerBody = "# First\n\n## Mock check\n\n- /m/a.html, default, 390px, parts: badge, card\n- /m/a.html, empty, 390px, parts: badge\n\n" +
		"## Mock results\n\n- /m/a.html | default | 390 | badge | fail | web:t | h | badge color\n"
	diffBlock = "type: yes-no\ndifference: \"default | badge | color\"\n"
)

// ask logs a question with block and, when choice or source is set, its answer.
// It returns the question's seq.
func ask(t *testing.T, path, block string) int {
	t.Helper()
	ev, err := ticketlog.AppendLog(path, ticketlog.LogEvent{Type: ticketlog.EventPauseQuestion, Summary: "Keep it?", Block: block})
	if err != nil {
		t.Fatal(err)
	}
	return ev.Seq
}

func answer(t *testing.T, path string, seq int, source, choice string, huh bool) {
	t.Helper()
	ev := ticketlog.LogEvent{Type: ticketlog.EventPauseAnswer, Source: source, How: ticketlog.HowAnswer, Question: seq, Choice: choice, Huh: huh}
	if choice == "" {
		ev.Note = "just a note"
	}
	if _, err := ticketlog.AppendLog(path, ev); err != nil {
		t.Fatal(err)
	}
}

func approvalEvents(t *testing.T, path string) int {
	t.Helper()
	events, err := ticketlog.ReadLog(path)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, ev := range events {
		if ev.Type == ticketlog.EventMockApproval {
			n++
		}
	}
	return n
}

func TestApproveAnswer(t *testing.T) {
	tests := []struct {
		name           string
		block          string
		source, choice string
		huh            bool
		noAnswer       bool
		want           error
	}{
		{name: "web yes", block: diffBlock, source: ticketlog.SourceWeb, choice: "yes"},
		{name: "tui yes", block: diffBlock, source: ticketlog.SourceTUI, choice: "yes"},
		{name: "cli yes", block: diffBlock, source: ticketlog.SourceCLI, choice: "yes", want: ErrNotPerson},
		{name: "no", block: diffBlock, source: ticketlog.SourceWeb, choice: "no", want: ErrNotApproval},
		{name: "huh", block: diffBlock, source: ticketlog.SourceWeb, huh: true, want: ErrNotApproval},
		{name: "note only", block: diffBlock, source: ticketlog.SourceWeb, want: ErrNotApproval},
		{name: "no difference key", block: "type: yes-no\n", source: ticketlog.SourceWeb, choice: "yes", want: ErrNoDifference},
		{name: "unanswered", block: diffBlock, noAnswer: true, want: ErrNoAnswer},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := writeTicket(t, answerBody)
			seq := ask(t, path, tt.block)
			if !tt.noAnswer {
				answer(t, path, seq, tt.source, tt.choice, tt.huh)
			}
			err := ApproveAnswer(path, seq)
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			wantEvents := 0
			if tt.want == nil {
				wantEvents = 1
				if !strings.Contains(body(t, path), "/m/a.html | default | badge | color | question 1") {
					t.Fatalf("no approval line:\n%s", body(t, path))
				}
			} else if strings.Contains(body(t, path), "## Mock approvals") {
				t.Fatalf("a refusal wrote a line:\n%s", body(t, path))
			}
			if got := approvalEvents(t, path); got != wantEvents {
				t.Fatalf("%d approval events, want %d", got, wantEvents)
			}
		})
	}
}

func TestApproveAnswer_UnknownSeq(t *testing.T) {
	path := writeTicket(t, answerBody)
	if err := ApproveAnswer(path, 42); !errors.Is(err, ErrNoAnswer) {
		t.Fatalf("err = %v", err)
	}
}

func TestApproveAnswer_UsedOnce(t *testing.T) {
	path := writeTicket(t, answerBody)
	seq := ask(t, path, diffBlock)
	answer(t, path, seq, ticketlog.SourceWeb, "yes", false)
	if err := ApproveAnswer(path, seq); err != nil {
		t.Fatal(err)
	}
	if err := ApproveAnswer(path, seq); !errors.Is(err, ErrUsed) {
		t.Fatalf("err = %v, want ErrUsed", err)
	}
	if got := approvalEvents(t, path); got != 1 {
		t.Fatalf("%d approval events, want 1", got)
	}
}

func TestApproveAnswer_OptionsApproveID(t *testing.T) {
	path := writeTicket(t, answerBody)
	seq := ask(t, path, "type: options\ndifference: \"default | badge | color\"\noptions:\n  - id: approve\n    label: Keep it\n  - id: fix\n    label: Fix it\n")
	answer(t, path, seq, ticketlog.SourceWeb, "approve", false)
	if err := ApproveAnswer(path, seq); err != nil {
		t.Fatal(err)
	}
}

func TestTypedRefusalsAreDistinct(t *testing.T) {
	errs := []error{ErrNoAnswer, ErrNotApproval, ErrNoDifference, ErrUsed, ErrNotPerson}
	seen := map[string]bool{}
	for _, e := range errs {
		if seen[e.Error()] {
			t.Fatalf("duplicate refusal text %q", e)
		}
		seen[e.Error()] = true
		for _, o := range errs {
			if e != o && errors.Is(e, o) {
				t.Fatalf("%v is %v", e, o)
			}
		}
	}
}

func TestRemoveUnit(t *testing.T) {
	tests := []struct {
		name           string
		unit           string
		source, choice string
		want           error
		wantMockCheck  string // a substring that must be gone
		keepMockCheck  string // a substring that must stay
	}{
		{name: "whole state", unit: "empty", source: ticketlog.SourceWeb, choice: "yes", wantMockCheck: "empty", keepMockCheck: "default"},
		{name: "one part", unit: "default | card", source: ticketlog.SourceTUI, choice: "yes", wantMockCheck: "card", keepMockCheck: "parts: badge"},
		{name: "cli", unit: "empty", source: ticketlog.SourceCLI, choice: "yes", want: ErrNotPerson, keepMockCheck: "empty"},
		{name: "no", unit: "empty", source: ticketlog.SourceWeb, choice: "no", want: ErrNotApproval, keepMockCheck: "empty"},
		{name: "not listed", unit: "ghost", source: ticketlog.SourceWeb, choice: "yes", want: ErrUnknownUnit, keepMockCheck: "empty"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := writeTicket(t, answerBody)
			seq := ask(t, path, "type: yes-no\nunit: \""+tt.unit+"\"\n")
			answer(t, path, seq, tt.source, tt.choice, false)
			if err := RemoveUnit(path, seq); !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			section := strings.SplitN(body(t, path), "## Mock results", 2)[0]
			if tt.wantMockCheck != "" && strings.Contains(section, tt.wantMockCheck) {
				t.Fatalf("%q still listed:\n%s", tt.wantMockCheck, section)
			}
			if !strings.Contains(section, tt.keepMockCheck) {
				t.Fatalf("%q was removed:\n%s", tt.keepMockCheck, section)
			}
		})
	}
}

func TestRemoveUnit_OldForm(t *testing.T) {
	const oldBody = "# First\n\n## Mock check\n\n- Mock file: `/m/a.html`\n- States: `default` at 390px; `empty` at 390px\n- Parts this ticket builds: `badge`, `card`\n\n## Mock results\n\n"
	tests := []struct {
		name, unit string
		gone, kept []string
	}{
		{name: "one part", unit: "default | card", gone: []string{"default, 390px, parts: badge, card"}, kept: []string{"default, 390px, parts: badge", "empty, 390px, parts: badge, card"}},
		{name: "whole state", unit: "empty", gone: []string{"empty"}, kept: []string{"default, 390px, parts: badge, card"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := writeTicket(t, oldBody)
			seq := ask(t, path, "type: yes-no\nunit: \""+tt.unit+"\"\n")
			answer(t, path, seq, ticketlog.SourceWeb, "yes", false)
			if err := RemoveUnit(path, seq); err != nil {
				t.Fatal(err)
			}
			section := strings.SplitN(body(t, path), "## Mock results", 2)[0]
			for _, g := range tt.gone {
				if strings.Contains(section, g) {
					t.Fatalf("%q still listed:\n%s", g, section)
				}
			}
			for _, k := range tt.kept {
				if !strings.Contains(section, k) {
					t.Fatalf("%q missing:\n%s", k, section)
				}
			}
		})
	}
}

func TestRemoveUnit_KeepsStylingFacts(t *testing.T) {
	const notes = "### Styling facts\n\n- States: the dialog dims the page\n- Parts this ticket builds: status, dialog"
	path := writeTicket(t, "# First\n\n## Mock check\n\n- /m/a.html, default, 390px, parts: badge\n- /m/a.html, empty, 390px, parts: badge\n\n"+notes+"\n")
	seq := ask(t, path, "type: yes-no\nunit: \"empty\"\n")
	answer(t, path, seq, ticketlog.SourceWeb, "yes", false)
	if err := RemoveUnit(path, seq); err != nil {
		t.Fatal(err)
	}
	want := "- /m/a.html, default, 390px, parts: badge\n\n" + notes
	if got := schema.Section(body(t, path), mockCheckHeading); got != want {
		t.Fatalf("Mock check = %q, want %q", got, want)
	}
}

func TestRemoveUnit_UsedOnce(t *testing.T) {
	path := writeTicket(t, answerBody)
	seq := ask(t, path, "type: yes-no\nunit: \"empty\"\n")
	answer(t, path, seq, ticketlog.SourceWeb, "yes", false)
	if err := RemoveUnit(path, seq); err != nil {
		t.Fatal(err)
	}
	if err := RemoveUnit(path, seq); !errors.Is(err, ErrUsed) {
		t.Fatalf("err = %v, want ErrUsed", err)
	}
}

func TestRemoveUnit_QuestionWithoutUnit(t *testing.T) {
	path := writeTicket(t, answerBody)
	seq := ask(t, path, diffBlock)
	answer(t, path, seq, ticketlog.SourceWeb, "yes", false)
	if err := RemoveUnit(path, seq); !errors.Is(err, ErrNoDifference) {
		t.Fatalf("err = %v", err)
	}
}

// noFixtureProject is a project whose repo trunk holds no testutil/gxfixture.
func noFixtureProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	testutil.WriteFile(t, dir, "project.json", fmt.Sprintf(`{"repo": %q}`, testutil.TempRepo(t)))
	return dir
}

func TestCheckAsk(t *testing.T) {
	path := writeTicket(t, answerBody+"- /m/t.html | default | 80 | row | fail | tree:t | h | row color; row width\n")
	for _, block := range []string{"type: yes-no\ndifference: \"default | row | width\"\n", "type: yes-no\nunit: \"empty\"\n"} {
		answer(t, path, ask(t, path, block), ticketlog.SourceWeb, "no", false)
	}
	events, _ := ticketlog.ReadLog(path)
	exempt := noFixtureProject(t)
	tests := []struct {
		name    string
		project string
		q       ticketlog.Question
		want    error
	}{
		{name: "no key", q: ticketlog.Question{}},
		{name: "fork chain", q: ticketlog.Question{Fork: true}, want: ErrForkQuestion},
		{name: "unknown difference", q: ticketlog.Question{Difference: "default | badge | size"}, want: ErrUnknownDifference},
		{name: "unknown unit", q: ticketlog.Question{Unit: "ghost"}, want: ErrUnknownUnit},
		{name: "both keys", q: ticketlog.Question{Difference: "x", Unit: "empty"}, want: ErrBothKeys},
		{name: "listed unit", q: ticketlog.Question{Unit: "default | card"}},
		{name: "web difference", q: ticketlog.Question{Difference: "default | badge | color"}, want: ErrDifferenceWaits},
		{name: "terminal difference", q: ticketlog.Question{Difference: "default | row | color"}},
		{name: "web difference without the gx fixture", project: exempt, q: ticketlog.Question{Difference: "default | badge | color"}},
		{name: "declined unit", q: ticketlog.Question{Unit: "empty"}, want: ErrDeclined},
		{name: "declined terminal difference", q: ticketlog.Question{Difference: "default | row | width"}, want: ErrDeclined},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := CheckAsk(cmp.Or(tt.project, "/p"), body(t, path), tt.q, events); !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}
