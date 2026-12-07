package epicname_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/elentok/gx/tickets/epicname"
	sliceslist "github.com/elentok/gx/tickets/slices"
)

func TestSliceNames(t *testing.T) {
	entries := func(names ...string) (out []sliceslist.Entry) {
		for _, name := range names {
			out = append(out, sliceslist.Entry{Epic: name})
		}
		return out
	}
	for _, tc := range []struct {
		name   string
		dirs   []string
		listed []sliceslist.Entry
		n      int
		want   []string
	}{
		{name: "one Slice", n: 1, want: []string{"d-impl"}},
		{name: "archived one-Slice name", dirs: []string{".archive/d-impl", "d-impl-1"}, n: 1, want: []string{"d-impl-2"}},
		{name: "split skips a gap's taken numbers", dirs: []string{"d-impl-2"}, n: 3, want: []string{"d-impl-1", "d-impl-3", "d-impl-4"}},
		{name: "past a listed first Slice", listed: entries("d-impl"), dirs: []string{"d-impl"}, n: 2, want: []string{"d-impl", "d-impl-1"}},
		{name: "above the last listed number", listed: entries("d-impl-4"), n: 2, want: []string{"d-impl-4", "d-impl-5"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			project := t.TempDir()
			for _, dir := range tc.dirs {
				if err := os.MkdirAll(filepath.Join(project, dir), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			got, err := epicname.SliceNames(project, "proj", epicname.Design{Name: "d", Branch: "d", Listed: tc.listed}, tc.n)
			if err != nil || !slices.Equal(got, tc.want) {
				t.Errorf("SliceNames = %q, %v, want %q", got, err, tc.want)
			}
		})
	}
}
