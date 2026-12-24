package mockapprovals

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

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
