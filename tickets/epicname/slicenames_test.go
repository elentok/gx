package epicname_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/epicname"
	sliceslist "github.com/elentok/gx/tickets/slices"
)

func TestSliceNames_OneSliceRefusesTheDesignBranch(t *testing.T) {
	repo := testutil.TempRepo(t)
	testutil.MustGitExported(t, repo, "branch", "two-impl")
	project := t.TempDir()
	data, err := json.Marshal(config.ProjectFile{Repo: &repo})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, config.ProjectFileName), data, 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := epicname.SliceNames(project, "proj", epicname.Design{Name: "d", Branch: "two"}, make([]string, 1))
	if err == nil || !strings.Contains(err.Error(), `epic name "d-impl" is taken: branch "two-impl" exists`) {
		t.Errorf("SliceNames = %q, %v, want a refusal naming branch two-impl", got, err)
	}
}

func TestSliceNames(t *testing.T) {
	entries := func(names ...string) (out []sliceslist.Entry) {
		for _, name := range names {
			out = append(out, sliceslist.Entry{Epic: name})
		}
		return out
	}
	titled := func(title string, names ...string) []sliceslist.Entry {
		out := entries(names...)
		for i := range out {
			out[i].Title = title
		}
		return out
	}
	for _, tc := range []struct {
		name    string
		dirs    []string
		listed  []sliceslist.Entry
		n       int
		titles  []string // replaces n untitled Slices
		want    []string
		wantErr string
	}{
		{name: "one Slice", n: 1, want: []string{"d-impl"}},
		{name: "archived one-Slice name", dirs: []string{".archive/d-impl", "d-impl-1"}, n: 1, want: []string{"d-impl-2"}},
		{name: "split skips a gap's taken numbers", dirs: []string{"d-impl-2"}, n: 3, want: []string{"d-impl-1", "d-impl-3", "d-impl-4"}},
		{name: "past a listed first Slice", listed: entries("d-impl"), dirs: []string{"d-impl"}, n: 2, want: []string{"d-impl", "d-impl-1"}},
		{name: "above the last listed number", listed: entries("d-impl-4"), n: 2, want: []string{"d-impl-4", "d-impl-5"}},
		{name: "duplicate titles fill in plan order", listed: titled("A", "d-impl-1", "d-impl-3"), titles: []string{"A", "B", "A"}, want: []string{"d-impl-1", "d-impl-4", "d-impl-3"}},
		{name: "more listed than plan Slices of a title", listed: titled("A", "d-impl-1", "d-impl-3"), titles: []string{"A", "B"}, wantErr: `the plan has no Slice titled "A", which Design d lists as epic d-impl-3: give a plan Slice that title`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			project := t.TempDir()
			for _, dir := range tc.dirs {
				if err := os.MkdirAll(filepath.Join(project, dir), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			titles := tc.titles
			if titles == nil {
				titles = make([]string, tc.n)
			}
			got, err := epicname.SliceNames(project, "proj", epicname.Design{Name: "d", Branch: "d", Listed: tc.listed}, titles)
			if tc.wantErr != "" {
				if err == nil || err.Error() != tc.wantErr {
					t.Errorf("SliceNames = %q, %v, want error %q", got, err, tc.wantErr)
				}
				return
			}
			if err != nil || !slices.Equal(got, tc.want) {
				t.Errorf("SliceNames = %q, %v, want %q", got, err, tc.want)
			}
		})
	}
}
