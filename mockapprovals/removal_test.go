package mockapprovals

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/ticketlog"
)

func TestRemove_TakesOneLineAndKeepsTheOthers(t *testing.T) {
	path := fixture(t)
	other := approval
	other.Property += "-other"
	for _, a := range []Approval{approval, other} {
		if err := Write(path, a, ticketlog.SourceCLI); err != nil {
			t.Fatal(err)
		}
	}

	if err := Remove(path, approval); err != nil {
		t.Fatal(err)
	}

	events, err := ticketlog.ReadLog(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := Backed(body(t, path), events); len(got) != 1 || got[0] != other {
		t.Errorf("Backed = %+v, want only %+v", got, other)
	}
}

func TestRemovalAnswered(t *testing.T) {
	const part = "type: yes-no\nunit: down | pill\n"
	const pick = "type: options\noptions:\n  - {id: approve, label: Remove}\n  - {id: keep, label: Keep}\nunit: down | pill\n"
	tests := []struct {
		name, block, source, choice string
		huh, want                   bool
	}{
		{name: "yes from the web", block: part, source: ticketlog.SourceWeb, choice: "yes", want: true},
		{name: "approve option from the TUI", block: pick, source: ticketlog.SourceTUI, choice: ApproveOption, want: true},
		{name: "no", block: part, source: ticketlog.SourceWeb, choice: "no"},
		{name: "note alone", block: part, source: ticketlog.SourceWeb},
		{name: "huh", block: part, source: ticketlog.SourceWeb, choice: "yes", huh: true},
		{name: "not the Person", block: part, source: "agent", choice: "yes"},
		{name: "another part", block: "type: yes-no\nunit: down | strip\n", source: ticketlog.SourceWeb, choice: "yes"},
		{name: "whole state", block: "type: yes-no\nunit: down\n", source: ticketlog.SourceWeb, choice: "yes"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			events := []ticketlog.LogEvent{
				{Seq: 1, Type: ticketlog.EventPauseQuestion, Block: tt.block},
				{Seq: 2, Type: ticketlog.EventPauseAnswer, Question: 1, Source: tt.source, Choice: tt.choice, Huh: tt.huh},
			}
			if got := RemovalAnswered(events, "down", "pill"); got != tt.want {
				t.Errorf("RemovalAnswered = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestLoadRemovals_AnAnsweredPartTheMockCannotShow(t *testing.T) {
	screen := mockreview.Screen{File: "m.html", State: "down", Width: "390"}
	for name, tt := range map[string]struct {
		answer     mockreview.Answer
		unfinished bool
		want       bool
	}{
		"keep":                     {answer: mockreview.Answer{Choice: mockreview.KeepBuild}, want: true},
		"fix with a note":          {answer: mockreview.Answer{Choice: mockreview.FixBuild, Note: "drop it"}, want: true},
		"fix with a blank note":    {answer: mockreview.Answer{Choice: mockreview.FixBuild, Note: " "}},
		"unfinished fix with note": {answer: mockreview.Answer{Choice: mockreview.FixBuild, Note: "drop it"}, unfinished: true},
	} {
		t.Run(name, func(t *testing.T) {
			epicDir := filepath.Dir(filepath.Dir(fixture(t)))
			tt.answer.Group = "g1"
			err := mockreview.Update(epicDir, func(d *mockreview.Data) error {
				d.Rounds = []mockreview.Round{{
					Number: 1, Finished: !tt.unfinished, Answers: []mockreview.Answer{tt.answer},
					Groups: []mockreview.Group{{ID: "g1", Screens: []mockreview.GroupScreen{
						{Screen: screen, Unshown: []mockreview.UnshownPart{{Part: "pill", Why: "hidden"}}},
					}}},
				}}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}

			removals, err := LoadRemovals(epicDir, nil)
			if err != nil {
				t.Fatal(err)
			}
			if got := removals.Part(screen, "pill"); got != tt.want {
				t.Errorf("Part = %v, want %v", got, tt.want)
			}
		})
	}
}

// answerLog logs a question about unit on the ticket at path, and its answer.
func answerLog(t *testing.T, path, unit, source, choice string) {
	t.Helper()
	q, err := ticketlog.AppendLog(path, ticketlog.LogEvent{Type: ticketlog.EventPauseQuestion, By: "agent", Summary: "remove?", Handoff: "h", Block: "type: yes-no\nunit: " + unit + "\n"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = ticketlog.AppendLog(path, ticketlog.LogEvent{Type: ticketlog.EventPauseAnswer, By: source, Summary: "answer", Question: q.Seq, Source: source, Choice: choice})
	if err != nil {
		t.Fatal(err)
	}
}

func TestLoadRemovals_AnswersForTheWholeEpic(t *testing.T) {
	first := fixture(t)
	issues := filepath.Dir(first)
	epicDir := filepath.Dir(issues)
	second := filepath.Join(issues, "02-second.md")
	if err := os.WriteFile(second, []byte("---\nid: \"02\"\nstatus: open\ntype: implement\n---\n# Second\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	answerLog(t, first, "down | pill", ticketlog.SourceWeb, "yes")
	answerLog(t, second, "gone", ticketlog.SourceTUI, "yes")
	answerLog(t, second, "down | strip", "agent", "yes")
	answerLog(t, second, "down | badge", ticketlog.SourceWeb, "no")
	kept := mockreview.Screen{File: "m.html", State: "up", Width: "390"}
	err := mockreview.Update(epicDir, func(d *mockreview.Data) error {
		d.Approvals = []mockreview.Approval{
			{Screen: kept, Part: "dot", Property: "part", MockValue: "present", BuiltValue: "absent"},
			{Screen: kept, Part: "tag", Property: "color", MockValue: "red", BuiltValue: "absent"},
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	removals, err := LoadRemovals(epicDir, tickets.LoadEpicAt(epicDir).Tickets)
	if err != nil {
		t.Fatal(err)
	}

	screen := func(state string) mockreview.Screen {
		return mockreview.Screen{File: "m.html", State: state, Width: "390"}
	}
	wide := kept
	wide.Width = "1200"
	for _, tt := range []struct {
		name   string
		screen mockreview.Screen
		part   string
		want   bool
	}{
		{"part answered on another ticket", screen("down"), "pill", true},
		{"same part on another state", screen("up"), "pill", false},
		{"part of a removed state", screen("gone"), "pill", true},
		{"answer not from the Person", screen("down"), "strip", false},
		{"no answer", screen("down"), "badge", false},
		{"kept absent part", kept, "dot", true},
		{"kept absent part on another screen", wide, "dot", false},
		{"kept difference of another property", kept, "tag", false},
	} {
		if got := removals.Part(tt.screen, tt.part); got != tt.want {
			t.Errorf("%s: Part = %v, want %v", tt.name, got, tt.want)
		}
	}
	if !removals.State("gone") || removals.State("down") {
		t.Errorf("State(gone) = %v, State(down) = %v, want true, false", removals.State("gone"), removals.State("down"))
	}
}

func TestRemovesPart(t *testing.T) {
	tests := []struct {
		name        string
		q           ticketlog.Question
		state, part string
		ok          bool
	}{
		{name: "part unit", q: ticketlog.Question{Unit: "down | pill"}, state: "down", part: "pill", ok: true},
		{name: "whole state", q: ticketlog.Question{Unit: "down"}},
		{name: "difference", q: ticketlog.Question{Difference: "down | pill | color"}},
		{name: "no key", q: ticketlog.Question{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			state, part, ok := RemovesPart(tt.q)
			if state != tt.state || part != tt.part || ok != tt.ok {
				t.Errorf("RemovesPart = %q, %q, %v, want %q, %q, %v", state, part, ok, tt.state, tt.part, tt.ok)
			}
		})
	}
}

func TestCheckAsk_AcceptsAStoredPartNoMockCheckLists(t *testing.T) {
	mock := filepath.Join(t.TempDir(), "m.html")
	html := `<body><section data-mock-state="down"><iframe srcdoc='<b data-mock-part="pill"></b><i data-mock-part="strip"></i>'></iframe></section></body>`
	if err := os.WriteFile(mock, []byte(html), 0o644); err != nil {
		t.Fatal(err)
	}
	ticket := "## Mock check\n\n- `" + mock + "`, down, 390px, parts: pill\n"

	if err := CheckAsk("/p", ticket, ticketlog.Question{Unit: "down | strip"}, nil); err != nil {
		t.Errorf("stored part: err = %v", err)
	}
	if err := CheckAsk("/p", ticket, ticketlog.Question{Unit: "down | ghost"}, nil); !errors.Is(err, ErrUnknownUnit) {
		t.Errorf("unknown part: err = %v, want ErrUnknownUnit", err)
	}
}
