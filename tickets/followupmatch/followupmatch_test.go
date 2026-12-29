package followupmatch

import (
	"testing"

	"github.com/elentok/gx/tickets"
)

func problem(text string) tickets.Ticket {
	return tickets.Ticket{Title: "Flaky flows", Body: "# Flaky flows\n\n## Problem\n\n" + text + "\n"}
}

func TestMentionsAny(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		text, name string
		want       bool
	}{
		{"flows 189, 245 and 88 fail", "88. Phone, Agents page", true},
		{"flows 189, 245, and 88 fail", "245. Phone", true},
		{"Flow 189 fails", "189", true},
		{"run chat-images.e2e.ts 189 245", "245. Chat images", true},
		{"run chat-images.e2e.ts:12 189", "189", true},
		{`"88. Phone, Agents page" fails`, "88", true},
		{"flow 88 fails", "1. Menu (+88 +89)", true},
		{"flows 189 and 245 fail", "89", false},
		{"flows 189 and 245 fail", "18. Disk", false},
		{"88 times out of 189 runs", "88", false},
		{"the Agents page flakes", "describe › the Agents page (mobile)", true},
		{"the Agents page flakes", "Agents page › shows usage", true},
		{"a 2. step", "describe › 2.", false},
		{"TestStable flakes", "TestStable", true},
	} {
		if got := MentionsAny(problem(tc.text), tc.name); got != tc.want {
			t.Errorf("MentionsAny(%q, %q) = %v, want %v", tc.text, tc.name, got, tc.want)
		}
	}
}

func TestMentionsAny_GoNamesInEvidence(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		section, text, name string
		want                bool
	}{
		{"Evidence", "- TestStable failed", "TestStable", true},
		{"Evidence", "- teststable failed", "TestStable", true},
		{"Evidence", "- TestStable/sub failed", "TestStable", true},
		{"Evidence", "- example.com/s.TestStable failed", "TestStable", true},
		{"Evidence", "- FuzzParse, ExampleRun failed", "ExampleRun", true},
		{"Evidence", "- TestFooBar failed", "TestFoo", false},
		{"Evidence", "- see disk.e2e.ts", "disk.e2e.ts", false},
		{"Problem", "TestFooBar flakes", "TestFoo", true},
		{"Notes", "- TestStable failed", "TestStable", false},
	} {
		tk := tickets.Ticket{Title: "Flaky", Body: "# Flaky\n\n## " + tc.section + "\n\n" + tc.text + "\n"}
		if got := MentionsAny(tk, tc.name); got != tc.want {
			t.Errorf("MentionsAny(%s %q, %q) = %v, want %v", tc.section, tc.text, tc.name, got, tc.want)
		}
		if got := NamesAny(tk, tc.name); got != tc.want {
			t.Errorf("NamesAny(%s %q, %q) = %v, want %v", tc.section, tc.text, tc.name, got, tc.want)
		}
	}
}

// An archived follow-up is shared by every ticket made from it, so a flow number
// in it says nothing about which of them covers the flow.
func TestNamesAny_IgnoresFlowNumbers(t *testing.T) {
	t.Parallel()
	followUp := problem("flow 88, TestStable")
	if NamesAny(followUp, "88", "88. Phone") {
		t.Error("matched by flow number")
	}
	if !NamesAny(followUp, "TestStable") {
		t.Error("not matched by name")
	}
}

func TestMadeMentionsAny(t *testing.T) {
	t.Parallel()
	made := tickets.Ticket{Title: "Fix flow 7", Body: "# Fix flow 7\n\n" +
		"## What to build\n\n### From x\n\nMake flow 12 wait.\n\nOut of scope: flow 34.\n\n" +
		"## Test seams\n\nRun disk.e2e.ts 56.\n\n## Acceptance criteria\n\nflow 78\n"}
	for _, tc := range []struct {
		name string
		want bool
	}{
		{"7", true}, {"12", true}, {"56", true}, {"34", false}, {"78", false},
		{"disk.e2e.ts", true},
	} {
		if got := MadeMentionsAny(made, tc.name); got != tc.want {
			t.Errorf("MadeMentionsAny(%q) = %v, want %v", tc.name, got, tc.want)
		}
	}
}
