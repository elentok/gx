package ticketspec

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	epicslices "github.com/elentok/gx/tickets/slices"
	"gopkg.in/yaml.v3"
)

func TestCheckSlices_Coverage(t *testing.T) {
	plan := func(first epicslices.Coverage) DraftPlan {
		return DraftPlan{
			Tickets: []DraftTicket{{Slug: "a", Type: "implement"}, {Slug: "b", Type: "implement"}},
			Slices: []DraftSlice{
				{Coverage: first, Tickets: []string{"a"}},
				{Coverage: epicslices.Coverage{Title: "Two", Delivers: "Second.", Stories: []string{"2"}}, Tickets: []string{"b"}},
			},
		}
	}
	ok := epicslices.Coverage{Title: "One", Delivers: "First.", Stories: []string{"1"}}
	with := func(edit func(*epicslices.Coverage)) epicslices.Coverage {
		c := ok
		edit(&c)
		return c
	}
	tests := []struct {
		name    string
		first   epicslices.Coverage
		stories []string
		want    string
	}{
		{"valid", ok, []string{"1", "2"}, ""},
		{"missing title", with(func(c *epicslices.Coverage) { c.Title = "" }), nil, "Slice 1: lacks title"},
		{"missing delivers", with(func(c *epicslices.Coverage) { c.Delivers = "" }), nil, `Slice 1 "One": lacks delivers`},
		{"multi-line delivers", with(func(c *epicslices.Coverage) { c.Delivers = "a\nb" }), nil, `Slice 1 "One": delivers must be one line`},
		{"no stories, no refactor", with(func(c *epicslices.Coverage) { c.Stories = nil }), nil, `Slice 1 "One": lacks stories or refactor: true`},
		{"refactor with stories", with(func(c *epicslices.Coverage) { c.Refactor = true }), nil, `Slice 1 "One": is refactor: true and also lists stories`},
		{"bad story number", with(func(c *epicslices.Coverage) { c.Stories = []string{"x"} }), nil, `Slice 1 "One": has a bad story number "x"`},
		{"story not in spec", ok, []string{"2"}, `Slice 1 "One": story 1 is not in the spec`},
		{"story in no Slice", ok, []string{"1", "2", "3"}, "story 3 is in no Slice"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := plan(tc.first).CheckSlices(tc.stories)
			switch {
			case tc.want == "" && err != nil:
				t.Fatalf("CheckSlices = %v, want nil", err)
			case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
				t.Fatalf("CheckSlices = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestSliceYAML_Keys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "manifest.yaml")
	if err := os.WriteFile(path, []byte(splitManifest), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := LoadManifest(path)
	if err != nil {
		t.Fatalf("LoadManifest: %v", err)
	}
	if got := m.Slices[0].Title + "|" + m.Slices[0].Delivers + "|" + strings.Join(m.Slices[0].Stories, ","); got != "One|First.|1" {
		t.Fatalf("slice 1 = %q", got)
	}
	if !m.Slices[1].Refactor {
		t.Fatalf("slice 2 refactor lost: %+v", m.Slices[1])
	}
	out, err := yaml.Marshal(ManifestSplit{Slices: m.Slices})
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"title: One", "delivers: First.", "stories:", "refactor: true"} {
		if !strings.Contains(string(out), key) {
			t.Errorf("marshalled slices lack %q:\n%s", key, out)
		}
	}

	draft, err := yaml.Marshal(DraftSlice{Tickets: []string{"a"}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(draft), "title") {
		t.Errorf("an empty title is written:\n%s", draft)
	}
}
