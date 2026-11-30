// Package adrguard holds the repo-wide guard on ADR numbers: two ADRs with one
// number make "ADR NNNN" in a prompt or ticket ambiguous.
package adrguard

import (
	"maps"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const adrDir = "../docs/adr"

var numbered = regexp.MustCompile(`^(\d{4})-`)

// clashes returns each group of file names that share an ADR number, ordered by number.
func clashes(names []string) [][]string {
	byNumber := map[string][]string{}
	for _, name := range names {
		if m := numbered.FindStringSubmatch(name); m != nil {
			byNumber[m[1]] = append(byNumber[m[1]], name)
		}
	}
	var out [][]string
	for _, number := range slices.Sorted(maps.Keys(byNumber)) {
		if group := byNumber[number]; len(group) > 1 {
			out = append(out, slices.Sorted(slices.Values(group)))
		}
	}
	return out
}

func TestClashes(t *testing.T) {
	cases := []struct {
		name  string
		names []string
		want  [][]string
	}{
		{name: "unique numbers", names: []string{"0001-a.md", "0002-b.md"}},
		{name: "no number", names: []string{"README.md", "index.md"}},
		{
			name:  "one clash",
			names: []string{"0002-c.md", "0001-a.md", "0002-b.md"},
			want:  [][]string{{"0002-b.md", "0002-c.md"}},
		},
		{
			name:  "two clashes, one of three files",
			names: []string{"0009-d.md", "0003-a.md", "0009-e.md", "0003-b.md", "0003-c.md"},
			want:  [][]string{{"0003-a.md", "0003-b.md", "0003-c.md"}, {"0009-d.md", "0009-e.md"}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := clashes(tc.names); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("clashes(%v) = %v, want %v", tc.names, got, tc.want)
			}
		})
	}
}

func TestNoDuplicateADRNumbers(t *testing.T) {
	entries, err := os.ReadDir(adrDir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if len(names) == 0 {
		t.Fatalf("no files in %s", adrDir)
	}
	for _, group := range clashes(names) {
		t.Errorf("docs/adr files share a number: %s. Rename the newer one to the next free number and update its references.", strings.Join(group, ", "))
	}
}
