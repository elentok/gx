package schema

import (
	"strings"
	"testing"
)

func TestMockRowVerdict(t *testing.T) {
	allowed := []string{"a", "b", "c"}
	pass := func(p string) MockPartResult { return MockPartResult{Part: p, Verdict: "pass"} }
	for _, tc := range []struct {
		name    string
		got     []MockPartResult
		want    string
		pending bool
	}{
		{name: "two of three recorded", got: []MockPartResult{pass("a"), pass("b")}, pending: true},
		{name: "all pass", got: []MockPartResult{pass("a"), pass("b"), pass("c")}, want: "pass"},
		{name: "approved fail passes", got: []MockPartResult{pass("a"), pass("b"), {Part: "c", Verdict: "fail"}}, want: "pass"},
		{name: "unapproved fail", got: []MockPartResult{pass("a"), pass("b"), {Part: "c", Verdict: "fail", Unapproved: []string{"c colour"}}}, want: "fail"},
		{name: "unchecked", got: []MockPartResult{pass("a"), pass("b"), {Part: "c", Verdict: "unchecked", Note: "x"}}, want: "unchecked"},
		{name: "part outside the set is ignored", got: []MockPartResult{pass("a"), pass("b"), pass("c"), {Part: "z", Verdict: "fail", Unapproved: []string{"z x"}}}, want: "pass"},
	} {
		verdict, _, ok := MockRowVerdict(allowed, tc.got)
		if ok == tc.pending || verdict != tc.want {
			t.Errorf("%s: verdict %q ok %v, want %q pending %v", tc.name, verdict, ok, tc.want, tc.pending)
		}
	}
}

func TestCheckMockPart_NamesTheAllowedParts(t *testing.T) {
	if err := CheckMockPart([]string{"a", "b"}, "c"); err == nil || !strings.Contains(err.Error(), "allowed parts: a, b") {
		t.Errorf("err = %v, want the allowed parts named", err)
	}
	if err := CheckMockPart([]string{"a"}, "a"); err != nil {
		t.Errorf("err = %v for an allowed part", err)
	}
}

func TestUnitRecordCommand(t *testing.T) {
	mock := UnitRecordCommand("<addr>", MockStatesKey("open"))
	if !strings.Contains(mock, "gx tickets mock add <addr>") || !strings.Contains(mock, "--state open") || strings.Contains(mock, "--mock-label") {
		t.Errorf("mock unit command = %q", mock)
	}
	if got, want := UnitRecordCommand("<addr>", "Story 1"), "gx tickets verified add <addr> --unit 'Story 1' --verdict <pass|fail|unchecked> --note '<note>'"; got != want {
		t.Errorf("story command = %q, want %q", got, want)
	}
}
