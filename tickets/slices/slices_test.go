package slices_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/slices"
	"gopkg.in/yaml.v3"
)

func index() *slices.Index {
	return slices.NewIndex([]slices.Design{
		{Name: "live", IsMap: true, Slices: []slices.Entry{{Epic: "live-impl", Branch: "live-impl"}, {Epic: "live-b", Branch: "live-b"}}},
		{Name: "two-2", Archived: true, IsMap: true, Slices: []slices.Entry{{Epic: "two-2-impl", Branch: "two-impl"}}},
		{Name: "multi", IsMap: false, Slices: []slices.Entry{{Epic: "ignored", Branch: "ignored"}}},
		{Name: "blank", IsMap: true, Slices: []slices.Entry{{Epic: "", Branch: "b"}, {Epic: "blank-impl"}}},
	})
}

func TestBranchesOf_BlankFirstBranch(t *testing.T) {
	list := []slices.Entry{{Epic: "d-impl"}, {Epic: "d-b", Branch: "x"}}
	if got := slices.BranchesOf("d", "b", list, nil); !reflect.DeepEqual(got, []string{"b-impl", "x"}) {
		t.Errorf("BranchesOf(blank first) = %v", got)
	}
}

func writeManifest(t *testing.T, designDir, manifest string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(designDir, "drafts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(slices.ManifestPath(designDir), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestReadPlanned(t *testing.T) {
	t.Run("missing manifest has none and no error", func(t *testing.T) {
		got, err := slices.ReadPlanned(t.TempDir())
		if err != nil || len(got) != 0 {
			t.Errorf("ReadPlanned = %v, %v", got, err)
		}
	})
	t.Run("a directory in place of the file is an error", func(t *testing.T) {
		d := t.TempDir()
		if err := os.MkdirAll(slices.ManifestPath(d), 0o755); err != nil {
			t.Fatal(err)
		}
		if _, err := slices.ReadPlanned(d); err == nil {
			t.Error("want an error")
		}
	})
	t.Run("bad YAML is an error", func(t *testing.T) {
		d := t.TempDir()
		writeManifest(t, d, "slices: [oops\n")
		if _, err := slices.ReadPlanned(d); err == nil {
			t.Error("want an error")
		}
	})
	t.Run("a good manifest gives its entries in order", func(t *testing.T) {
		d := t.TempDir()
		writeManifest(t, d, "slices:\n    - epic: a-impl\n    - epic: a-impl-2\ntickets: []\n")
		got, err := slices.ReadPlanned(d)
		if err != nil || len(got) != 2 || got[0].Epic != "a-impl" || got[1].Epic != "a-impl-2" {
			t.Errorf("ReadPlanned = %+v, %v", got, err)
		}
	})
}

func TestOf_ListElsePlanElseFirstSlice(t *testing.T) {
	planned := func(manifest string) []slices.Entry {
		d := t.TempDir()
		if manifest != "" {
			writeManifest(t, d, manifest)
		}
		got, err := slices.ReadPlanned(d)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	split := "slices:\n    - title: One\n      epic: big-impl-1\n    - title: Two\n      epic: big-impl-2\ntickets: []\n"
	listed := []slices.Entry{{Epic: "other", Branch: "b"}}
	first := []slices.Entry{{Epic: "big-impl", Branch: "big-impl"}}
	for name, c := range map[string]struct {
		planned    []slices.Entry
		branch     string
		list, want []slices.Entry
	}{
		"list":            {planned(split), "big", listed, listed},
		"planned split":   {planned(split), "big", nil, []slices.Entry{{Epic: "big-impl-1", Branch: "big-impl-1"}, {Epic: "big-impl-2", Branch: "big-impl-2"}}},
		"one numbered":    {planned("slices:\n    - epic: big-impl-1\ntickets: []\n"), "big", nil, []slices.Entry{{Epic: "big-impl-1", Branch: "big-impl-1"}}},
		"no Slice name":   {planned("- slug: a\n"), "big", nil, first},
		"no manifest":     {planned(""), "big", nil, first},
		"own branch name": {planned(split), "big-two", nil, []slices.Entry{{Epic: "big-impl-1", Branch: "big-two-impl-1"}, {Epic: "big-impl-2", Branch: "big-two-impl-2"}}},
	} {
		if got := slices.Of("big", c.branch, c.list, c.planned); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: Of = %+v, want %+v", name, got, c.want)
		}
	}
}

func TestIndex_DesignFor_ListedElseUnlisted(t *testing.T) {
	ix := slices.NewIndex([]slices.Design{
		{Name: "live", IsMap: true, Slices: []slices.Entry{{Epic: "live-impl"}, {Epic: "live-b"}}},
		{Name: "fresh", IsMap: true},
		{Name: "plain"},
	})
	for epic, want := range map[string]string{"live-b": "live", "live-impl": "live", "fresh-impl": "fresh"} {
		if got, ok := ix.DesignFor(epic); !ok || got != want {
			t.Errorf("DesignFor(%q) = %q, %v, want %q", epic, got, ok, want)
		}
	}
	for _, epic := range []string{"plain-impl", "nope", "fresh"} {
		if got, ok := ix.DesignFor(epic); ok {
			t.Errorf("DesignFor(%q) = %q, want none", epic, got)
		}
	}
}

func TestUnlistedDesign(t *testing.T) {
	if d, ok := slices.UnlistedDesign("x-impl", true); !ok || d != "x" {
		t.Errorf("map: %q %v", d, ok)
	}
	if _, ok := slices.UnlistedDesign("x-impl", false); ok {
		t.Error("a non-map Design was answered")
	}
	if _, ok := slices.UnlistedDesign("x-part-2", true); ok {
		t.Error("a non-first-Slice name was answered")
	}
}

func TestIndex_ListFirstLastAllAndSlice(t *testing.T) {
	ix := index()
	all := ix.All("live")
	if len(all) != 2 || all[0].Epic != "live-impl" || all[1].Epic != "live-b" {
		t.Fatalf("All = %+v", all)
	}
	all[0].Epic = "changed"
	if ix.All("live")[0].Epic != "live-impl" {
		t.Error("All shares memory with the index")
	}
	if f, _ := ix.First("live"); f.Epic != "live-impl" {
		t.Errorf("First = %+v", f)
	}
	if l, _ := ix.Last("live"); l.Epic != "live-b" {
		t.Errorf("Last = %+v", l)
	}
	if s, ok := ix.Slice("live", "live-b"); !ok || s.Branch != "live-b" {
		t.Errorf("Slice = %+v %v", s, ok)
	}
	if _, ok := ix.Slice("live", "nope"); ok {
		t.Error("Slice found an unlisted epic")
	}
	if _, ok := ix.First("multi"); ok {
		t.Error("a Design that is not a map has a list")
	}
}

func TestIndex_DesignOfFindsLiveArchivedAndRenamedDesigns(t *testing.T) {
	ix := index()
	if c, ok := ix.DesignOf("live-b"); !ok || c != (slices.Claim{Design: "live"}) {
		t.Errorf("live: %+v %v", c, ok)
	}
	if c, ok := ix.DesignOf("two-2-impl"); !ok || c != (slices.Claim{Design: "two-2", Archived: true}) {
		t.Errorf("archived renamed: %+v %v", c, ok)
	}
	if _, ok := ix.DesignOf(""); ok {
		t.Error("an empty epic is indexed")
	}
	if _, ok := ix.DesignOf("ignored"); ok {
		t.Error("a non-map Design's list is indexed")
	}
	if s, ok := ix.Slice("blank", "blank-impl"); !ok || s.Branch != "" {
		t.Errorf("entry without branch not kept: %+v %v", s, ok)
	}
}

func TestBuilders(t *testing.T) {
	if got := slices.FirstEpic("foo-2"); got != "foo-2-impl" {
		t.Errorf("FirstEpic = %q", got)
	}
	if got := slices.FirstBranch("foo"); got != "foo-impl" {
		t.Errorf("FirstBranch = %q", got)
	}
}

func TestIndex_UnlistedAnswersOnlyAMapDesign(t *testing.T) {
	ix := slices.NewIndex([]slices.Design{{Name: "x", IsMap: true}, {Name: "multi", IsMap: false}})
	if d, ok := ix.Unlisted("x-impl"); !ok || d != "x" {
		t.Errorf("x-impl = %q %v", d, ok)
	}
	if d, ok := ix.Unlisted("multi-impl"); ok {
		t.Errorf("multi-impl answered %q for an Initiative epic", d)
	}
	if _, ok := ix.Unlisted("x"); ok {
		t.Error("an epic without the suffix was answered")
	}
}

func TestIndex_ConflictsNameEveryClaimantAndDesignOfIsDeterministic(t *testing.T) {
	ix := slices.NewIndex([]slices.Design{
		{Name: "b", Archived: true, IsMap: true, Slices: []slices.Entry{{Epic: "shared"}}},
		{Name: "z", IsMap: true, Slices: []slices.Entry{{Epic: "shared"}}},
		{Name: "a", IsMap: true, Slices: []slices.Entry{{Epic: "shared"}, {Epic: "solo"}}},
	})
	want := []slices.Conflict{{Epic: "shared", Designs: []slices.Claim{{Design: "a"}, {Design: "z"}, {Design: "b", Archived: true}}}}
	if got := ix.Conflicts(); !reflect.DeepEqual(got, want) {
		t.Errorf("Conflicts = %+v, want %+v", got, want)
	}
	if c, _ := ix.DesignOf("shared"); c != (slices.Claim{Design: "a"}) {
		t.Errorf("DesignOf = %+v, want live a", c)
	}
}

func writeDesign(t *testing.T, fm string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "des")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ticket.md"), []byte("---\n"+fm+"---\n\n# Body\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func readList(t *testing.T, dir string) (string, []slices.Entry) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "ticket.md"))
	if err != nil {
		t.Fatal(err)
	}
	fm, ok := schema.FrontmatterYAML(string(raw))
	if !ok {
		t.Fatalf("no frontmatter:\n%s", raw)
	}
	var wire struct {
		Slices []slices.Entry `yaml:"slices"`
	}
	if err := yaml.Unmarshal([]byte(fm), &wire); err != nil {
		t.Fatal(err)
	}
	return string(raw), wire.Slices
}

func TestAppend_AtStartMiddleAndEndKeepsOtherKeysAndBody(t *testing.T) {
	dir := writeDesign(t, "kind: map\nstatus: open\n")
	for _, step := range []struct {
		pos  int
		epic string
	}{{0, "b"}, {0, "a"}, {2, "d"}, {2, "c"}} {
		if err := slices.Append(dir, step.pos, slices.Entry{Epic: step.epic, Branch: step.epic + "-br"}); err != nil {
			t.Fatalf("Append(%d, %s): %v", step.pos, step.epic, err)
		}
	}
	raw, list := readList(t, dir)
	var order []string
	for _, e := range list {
		order = append(order, e.Epic)
	}
	if !reflect.DeepEqual(order, []string{"a", "b", "c", "d"}) {
		t.Errorf("order = %v", order)
	}
	if list[2].Branch != "c-br" {
		t.Errorf("branch lost: %+v", list[2])
	}
	for _, keep := range []string{"kind: map", "status: open", "# Body"} {
		if !strings.Contains(raw, keep) {
			t.Errorf("%q lost:\n%s", keep, raw)
		}
	}
}

func TestReorder_MovesEntriesWithUnknownKeysAndRefusesABadOrder(t *testing.T) {
	dir := writeDesign(t, "kind: map\nstatus: open\nslices:\n"+
		"  - epic: a\n    extra: kept-a\n"+
		"  - epic: b\n    title: Bee\n    note: kept-b\n"+
		"  - epic: c\n")
	if err := slices.Reorder(dir, []string{"a", "c", "b"}); err != nil {
		t.Fatal(err)
	}
	raw, list := readList(t, dir)
	var order []string
	for _, e := range list {
		order = append(order, e.Epic)
	}
	if !reflect.DeepEqual(order, []string{"a", "c", "b"}) || list[2].Title != "Bee" {
		t.Errorf("list = %+v", list)
	}
	for _, keep := range []string{"extra: kept-a", "note: kept-b", "status: open", "# Body"} {
		if !strings.Contains(raw, keep) {
			t.Errorf("%q lost:\n%s", keep, raw)
		}
	}
	for _, bad := range [][]string{{"a", "c"}, {"a", "c", "x"}} {
		if err := slices.Reorder(dir, bad); err == nil {
			t.Errorf("Reorder(%v) = nil, want an error", bad)
		}
	}
	if again, _ := readList(t, dir); again != raw {
		t.Errorf("a refused order changed the file:\n%s", again)
	}
}

func coveredEntries() []slices.Entry {
	return []slices.Entry{
		{Epic: "a", Branch: "a", Title: "Read side", Stories: []string{"1", "36a"}, Delivers: "The list can be read."},
		{Epic: "b", Branch: "b", Title: "Move", Refactor: true, Delivers: "The loader moved."},
	}
}

func TestAppend_WritesTheCoverageFieldsAndTheyReadBack(t *testing.T) {
	dir := writeDesign(t, "kind: map\n")
	for i, e := range coveredEntries() {
		if err := slices.Append(dir, i, e); err != nil {
			t.Fatal(err)
		}
	}
	if raw, list := readList(t, dir); !reflect.DeepEqual(list, coveredEntries()) {
		t.Errorf("list = %+v\n%s", list, raw)
	}
	hand := writeDesign(t, "kind: map\nslices: [{epic: a, stories: [1, 2]}]\n")
	if _, list := readList(t, hand); len(list) != 1 || !reflect.DeepEqual(list[0].Stories, []string{"1", "2"}) {
		t.Errorf("unquoted stories = %+v", list)
	}
}

func TestAppend_AWholeSpecEntryWritesOnlyEpicAndBranch(t *testing.T) {
	dir := writeDesign(t, "kind: map\n")
	if err := slices.Append(dir, 0, slices.Entry{Epic: "a", Branch: "a"}); err != nil {
		t.Fatal(err)
	}
	raw, _ := readList(t, dir)
	for _, key := range []string{"title:", "stories:", "refactor:", "delivers:"} {
		if strings.Contains(raw, key) {
			t.Errorf("%q written:\n%s", key, raw)
		}
	}
}

func TestRename_KeepsTheCoverageFields(t *testing.T) {
	dir := writeDesign(t, "kind: map\n")
	if err := slices.Append(dir, 0, coveredEntries()[0]); err != nil {
		t.Fatal(err)
	}
	if err := slices.Rename(dir, "a", "z"); err != nil {
		t.Fatal(err)
	}
	want := coveredEntries()[0]
	want.Epic = "z"
	if raw, list := readList(t, dir); !reflect.DeepEqual(list, []slices.Entry{want}) {
		t.Errorf("list = %+v\n%s", list, raw)
	}
}

func TestRename_NeedsFollowTheNewName(t *testing.T) {
	dir := writeDesign(t, "kind: map\nslices: [{epic: a}, {epic: b, needs: [a]}, {epic: c, needs: [a, b]}]\n")
	if err := slices.Rename(dir, "a", "z"); err != nil {
		t.Fatal(err)
	}
	want := []slices.Entry{{Epic: "z"}, {Epic: "b", Needs: []string{"z"}}, {Epic: "c", Needs: []string{"z", "b"}}}
	if raw, list := readList(t, dir); !reflect.DeepEqual(list, want) {
		t.Errorf("list = %+v\n%s", list, raw)
	}
}

func TestClone_NeedsShareNoMemory(t *testing.T) {
	list := []slices.Entry{{Epic: "b", Needs: []string{"a"}}}
	slices.Clone(list)[0].Needs[0] = "changed"
	if list[0].Needs[0] != "a" {
		t.Errorf("the input's needs = %q", list[0].Needs)
	}
}

func TestValidate_CoverageRecords(t *testing.T) {
	entry := func(epic string, e slices.Entry) slices.Entry {
		e.Epic, e.Branch = epic, epic
		return e
	}
	full := slices.Entry{Title: "t", Stories: []string{"1"}, Delivers: "d"}
	cases := []struct {
		name string
		list []slices.Entry
		want []string
	}{
		{"clean split", coveredEntries(), nil},
		{"whole spec", []slices.Entry{entry("a", slices.Entry{})}, nil},
		{"no title", []slices.Entry{entry("a", slices.Entry{Refactor: true, Delivers: "d"})},
			[]string{`Design "d": slices entry 1 lacks title`}},
		{"no delivers", []slices.Entry{entry("a", slices.Entry{Title: "t", Refactor: true})},
			[]string{`Design "d": slices entry 1 lacks delivers`}},
		{"no stories and no refactor", []slices.Entry{entry("a", slices.Entry{Title: "t", Delivers: "d"})},
			[]string{`Design "d": slices entry 1 lacks stories or refactor: true`}},
		{"refactor with stories", []slices.Entry{entry("a", slices.Entry{Title: "t", Stories: []string{"1"}, Refactor: true, Delivers: "d"})},
			[]string{`Design "d": slices entry 1 is refactor: true and also lists stories`}},
		{"bad story numbers", []slices.Entry{entry("a", slices.Entry{Title: "t", Stories: []string{"0", "2", "36A", "36ab"}, Delivers: "d"})},
			[]string{
				`Design "d": slices entry 1 has a bad story number "0"`,
				`Design "d": slices entry 1 has a bad story number "36A"`,
				`Design "d": slices entry 1 has a bad story number "36ab"`,
			}},
		{"shared story", []slices.Entry{entry("a", full), entry("b", full)},
			[]string{`Design "d": story "1" is listed by slices entry 1 and entry 2`}},
	}
	for _, c := range cases {
		live := map[string]bool{}
		for _, e := range c.list {
			live[e.Epic] = true
		}
		var got []string
		for _, p := range slices.Validate([]slices.Design{{Name: "d", IsMap: true, Slices: c.list}}, live, nil, nil) {
			got = append(got, p.Msg)
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestIndex_AllCopiesTheStories(t *testing.T) {
	ix := slices.NewIndex([]slices.Design{{Name: "d", IsMap: true, Slices: coveredEntries()}})
	ix.All("d")[0].Stories[0] = "9"
	if got := ix.All("d")[0].Stories[0]; got != "1" {
		t.Errorf("Stories[0] = %q, All shares memory with the index", got)
	}
}

func TestAppend_RefusesAListedEpicAndABadPosition(t *testing.T) {
	dir := writeDesign(t, "kind: map\nslices: [{epic: a, branch: a}]\n")
	if err := slices.Append(dir, 1, slices.Entry{Epic: "a", Branch: "x"}); err == nil {
		t.Error("a listed epic was appended")
	}
	if err := slices.Append(dir, 5, slices.Entry{Epic: "b"}); err == nil {
		t.Error("a position past the end was accepted")
	}
	if _, list := readList(t, dir); len(list) != 1 {
		t.Errorf("list changed: %+v", list)
	}
}

func TestRemove_DropsOnlyTheNamedEntryAndIgnoresAMissingOne(t *testing.T) {
	dir := writeDesign(t, "kind: map\nslices: [{epic: a, branch: a}, {epic: b, branch: b}]\n")
	if err := slices.Remove(dir, "a"); err != nil {
		t.Fatal(err)
	}
	if err := slices.Remove(dir, "zzz"); err != nil {
		t.Fatal(err)
	}
	raw, list := readList(t, dir)
	if !reflect.DeepEqual(list, []slices.Entry{{Epic: "b", Branch: "b"}}) {
		t.Errorf("list = %+v", list)
	}
	if !strings.Contains(raw, "kind: map") || !strings.Contains(raw, "# Body") {
		t.Errorf("other content lost:\n%s", raw)
	}
	if err := slices.Remove(writeDesign(t, "kind: map\n"), "a"); err != nil {
		t.Errorf("a Design without a list: %v", err)
	}
}

func TestFirstOf(t *testing.T) {
	if d, ok := slices.FirstOf("m-impl"); !ok || d != "m" {
		t.Errorf("FirstOf(m-impl) = %q, %v", d, ok)
	}
	for _, name := range []string{"-impl", "m", "m-design"} {
		if _, ok := slices.FirstOf(name); ok {
			t.Errorf("FirstOf(%q) answered", name)
		}
	}
}

func TestAppend_TwoGoroutinesKeepBothEntries(t *testing.T) {
	dir := writeDesign(t, "kind: map\n")
	var wg sync.WaitGroup
	for _, epic := range []string{"a", "b"} {
		wg.Go(func() {
			if err := slices.Append(dir, 0, slices.Entry{Epic: epic}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if _, list := readList(t, dir); len(list) != 2 {
		t.Errorf("list = %+v, want both entries", list)
	}
}
