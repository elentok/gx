package ticketsdraft

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/promotecopy"
	"github.com/elentok/gx/tickets/ticketspec"
)

// nameCase is what a draft finds in the project before it picks names.
type nameCase struct {
	branches []string
	trunk    bool     // a trunk commit carries a ticket of demo-impl
	dirs     []string // folders under the project directory
	promote  bool     // an unfinished promote of demo-impl
	mapKeys  string   // extra frontmatter of the map
}

// namedDraft drafts plan in a Design set up as c. It returns the manifest's
// path, which may not exist.
func namedDraft(t *testing.T, plan string, c nameCase) (out, manifest string, err error) {
	t.Helper()
	d, planPath, drafts := splitSetup(t, plan, splitSpec)
	cwd, _ := d.Getwd()
	projectDir := filepath.Dir(filepath.Dir(drafts))
	for _, b := range c.branches {
		testutil.MustGitExported(t, cwd, "branch", b)
	}
	if c.trunk {
		testutil.MustGitExported(t, cwd, "commit", "--allow-empty", "-m", "old\n\nRalph-Loop-Ticket: mine:demo-impl/01-old")
	}
	for _, dir := range c.dirs {
		if err := os.MkdirAll(filepath.Join(projectDir, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if c.promote {
		if err := promotecopy.Save(projectDir, promotecopy.Copy{Name: "demo-impl"}, nil); err != nil {
			t.Fatal(err)
		}
	}
	mapFile := filepath.Join(projectDir, "demo", "ticket.md")
	text := strings.Replace(readFile(t, mapFile), "status: open\n", "status: open\n"+c.mapKeys, 1)
	if err := os.WriteFile(mapFile, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err = designDraft(t, d, planPath)
	return out, filepath.Join(drafts, "manifest.yaml"), err
}

func TestTicketsDraft_SliceNames(t *testing.T) {
	split := sizedPlan(4, "") + twoSlices
	one := sizedPlan(3, "")
	listed := "slices:\n  - epic: demo-impl-1\n    branch: demo-impl-1\n"
	titled1 := "slices:\n  - epic: demo-impl-1\n    branch: demo-impl-1\n    title: Two\n"
	titled := titled1 + "  - epic: demo-impl-2\n    branch: demo-impl-2\n    title: One\n"
	for _, tc := range []struct {
		name, plan string
		c          nameCase
		want       []string
	}{
		{name: "split", plan: split, want: []string{"demo-impl-1", "demo-impl-2"}},
		{name: "split, branch taken", plan: split, c: nameCase{branches: []string{"demo-impl-1"}}, want: []string{"demo-impl-2", "demo-impl-3"}},
		{name: "split, Design branch taken", plan: split, c: nameCase{branches: []string{"demo-two-impl-1"}, mapKeys: "branch_name: demo-two\n"}, want: []string{"demo-impl-2", "demo-impl-3"}},
		{name: "split, one-Slice name held", plan: split, c: nameCase{branches: []string{"demo-impl"}}, want: []string{"demo-impl-1", "demo-impl-2"}},
		{name: "split keeps a listed Slice", plan: split, c: nameCase{mapKeys: listed, dirs: []string{"demo-impl-1"}, branches: []string{"demo-impl-2"}}, want: []string{"demo-impl-1", "demo-impl-3"}},
		{name: "reordered list keeps each title's name", plan: split, c: nameCase{mapKeys: titled, dirs: []string{"demo-impl-1", "demo-impl-2"}}, want: []string{"demo-impl-2", "demo-impl-1"}},
		{name: "one titled listed Slice", plan: split, c: nameCase{mapKeys: titled1, dirs: []string{"demo-impl-1"}}, want: []string{"demo-impl-2", "demo-impl-1"}},
		{name: "one Slice", plan: one, want: []string{"demo-impl"}},
		{name: "one Slice, merged before", plan: one, c: nameCase{trunk: true}, want: []string{"demo-impl-1"}},
		{name: "one Slice, archived", plan: one, c: nameCase{dirs: []string{".archive/demo-impl"}}, want: []string{"demo-impl-1"}},
		{name: "fewer Slices than the list", plan: one, c: nameCase{mapKeys: listed + "  - epic: demo-impl-2\n    branch: demo-impl-2\n", dirs: []string{"demo-impl-1", "demo-impl-2"}}, want: []string{"demo-impl-1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, manifest, err := namedDraft(t, tc.plan, tc.c)
			if err != nil {
				t.Fatalf("draft: %v\n%s", err, out)
			}
			m, err := ticketspec.LoadManifest(manifest)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, s := range m.Slices {
				got = append(got, s.Epic)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("manifest epics = %q, want %q", got, tc.want)
			}
			for i, name := range tc.want {
				line := "slice 1: " + name + ": 3 tickets, 7 code files, 780 changed lines\n"
				if len(tc.want) > 1 {
					line = []string{"slice 1: " + name + ": One: 2 tickets", "slice 2: " + name + ": Two: 2 tickets"}[i]
				}
				if !strings.Contains(out, line) {
					t.Errorf("output lacks %q:\n%s", line, out)
				}
			}
			if len(tc.want) == 1 && !reflect.DeepEqual(m.Slices, []ticketspec.SliceRecord{{Epic: tc.want[0]}}) {
				t.Errorf("one-Slice records = %+v", m.Slices)
			}
			if len(tc.want) == 1 {
				if text := readFile(t, manifest); strings.Contains(text, "title:") || strings.Contains(text, "delivers:") || strings.Contains(text, "slice: ") {
					t.Errorf("a one-Slice manifest holds only epic:\n%s", text)
				}
			}
		})
	}
}

func TestTicketsDraft_ListedTitleMissingFromPlanIsRefused(t *testing.T) {
	keys := "slices:\n  - epic: demo-impl-1\n    branch: demo-impl-1\n    title: Gone\n"
	for name, plan := range map[string]string{
		"retitled":  sizedPlan(4, "") + twoSlices,
		"no slices": sizedPlan(3, ""),
	} {
		t.Run(name, func(t *testing.T) {
			out, manifest, err := namedDraft(t, plan, nameCase{mapKeys: keys, dirs: []string{"demo-impl-1"}})
			if err == nil || !strings.Contains(err.Error(), `"Gone"`) || !strings.Contains(err.Error(), "demo-impl-1") {
				t.Fatalf("want a refusal naming the epic and title, got %v\n%s", err, out)
			}
			if _, err := os.Stat(filepath.Dir(manifest)); !os.IsNotExist(err) {
				t.Errorf("drafts folder: want not-exist, got %v", err)
			}
		})
	}
}

func TestTicketsDraft_HeldSliceNameIsRefused(t *testing.T) {
	for _, tc := range []struct {
		name string
		c    nameCase
		want string
	}{
		{name: "branch", c: nameCase{branches: []string{"demo-impl"}}, want: `branch "demo-impl" exists`},
		{name: "live epic", c: nameCase{dirs: []string{"demo-impl"}}, want: `epic "demo-impl" already exists`},
		{name: "promote", c: nameCase{promote: true}, want: `a promote of "demo-impl" is unfinished`},
		{name: "archive and branch", c: nameCase{dirs: []string{".archive/demo-impl"}, branches: []string{"demo-impl"}}, want: `branch "demo-impl" exists`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, manifest, err := namedDraft(t, sizedPlan(3, ""), tc.c)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want a refusal with %q, got %v\n%s", tc.want, err, out)
			}
			if strings.Contains(err.Error(), "demo-impl-") || strings.Contains(err.Error(), "another name") {
				t.Errorf("the refusal suggests a name: %v", err)
			}
			if _, err := os.Stat(filepath.Dir(manifest)); !os.IsNotExist(err) {
				t.Errorf("drafts folder: want not-exist, got %v", err)
			}
		})
	}
}
