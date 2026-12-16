package slices_test

import (
	"reflect"
	"testing"

	"github.com/elentok/gx/tickets/slices"
	"gopkg.in/yaml.v3"
)

func TestCoverage_Problems(t *testing.T) {
	ok := slices.Coverage{Title: "t", Delivers: "d", Stories: []string{"1"}}
	tests := []struct {
		name string
		c    slices.Coverage
		want []string
	}{
		{"valid", ok, nil},
		{"all missing", slices.Coverage{}, []string{"lacks title and delivers and stories or refactor: true"}},
		{"only delivers missing", slices.Coverage{Title: "t", Stories: []string{"1"}}, []string{"lacks delivers"}},
		{"blank title", slices.Coverage{Title: "  ", Delivers: "d", Refactor: true}, []string{"lacks title"}},
		{"refactor with stories", slices.Coverage{Title: "t", Delivers: "d", Refactor: true, Stories: []string{"1"}},
			[]string{"is refactor: true and also lists stories"}},
		{"bad story number", slices.Coverage{Title: "t", Delivers: "d", Stories: []string{"x"}}, []string{`has a bad story number "x"`}},
		{"multi-line delivers", slices.Coverage{Title: "t", Delivers: "a\nb", Stories: []string{"1"}}, []string{"delivers must be one line"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.c.Problems(); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Problems() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCoverage_WholeSpecEntryHasNoStoredProblems(t *testing.T) {
	e := slices.Entry{Epic: "a", Branch: "a"}
	if !e.WholeSpec() || !e.Coverage.Empty() {
		t.Fatal("an entry with no coverage must be whole-spec")
	}
	d := slices.Design{Name: "d", IsMap: true, Slices: []slices.Entry{e}}
	live := map[string]bool{"a": true}
	if got := slices.Validate([]slices.Design{d}, live, nil, nil); len(got) != 0 {
		t.Errorf("whole-spec entry reported problems: %v", got)
	}
}

func TestEntry_YAMLKeys(t *testing.T) {
	e := slices.Entry{
		Epic: "e", Branch: "b",
		Coverage: slices.Coverage{Title: "t", Stories: []string{"1"}, Refactor: true, Delivers: "d"},
		Needs:    []string{"n"},
	}
	out, err := yaml.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	want := "epic: e\nbranch: b\ntitle: t\nstories:\n    - \"1\"\nrefactor: true\ndelivers: d\nneeds:\n    - \"n\"\n"
	if string(out) != want {
		t.Errorf("yaml =\n%s\nwant\n%s", out, want)
	}
	var back slices.Entry
	if err := yaml.Unmarshal(out, &back); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back, e) {
		t.Errorf("round trip = %+v, want %+v", back, e)
	}
}
