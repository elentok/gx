package epicwrite

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/slices"
)

func TestCreateEpic_WaitsForProjectMigration(t *testing.T) {
	requireWaitsForProjectMigration(t, func(t *testing.T, root string) (string, func() error) {
		project := filepath.Join(root, "proj")
		writeFile(t, filepath.Join(project, "project.json"), "{}")
		return project, func() error {
			_, err := CreateEpic(t.TempDir(), project, "new-epic", EpicFields{Kind: tickets.KindLoop}, "")
			return err
		}
	})
}

func TestParseEpicFields_RefusesPRFields(t *testing.T) {
	for _, key := range []string{"pr_number: 7", "pr_url: https://example.com/pr/7", "archived_at: 2026-01-02T03:04:05Z", "archived_workspace: w", "branch_name: foo", "range_base: abc", "range_tip: abc", "ready_follow_ups: true", "removable_blockers: [one]"} {
		_, err := ParseEpicFields("kind: loop\n" + key + "\n")
		if err == nil || !strings.Contains(err.Error(), "server-stamped") {
			t.Errorf("%s: err = %v, want server-stamped refusal", key, err)
		}
	}
}

func TestCreateEpic_ThirteenthBacklogRefusesAndWritesNothing(t *testing.T) {
	root := t.TempDir()
	conv := t.TempDir()
	// Maps, loops and archived backlogs do not count toward the cap.
	for _, name := range []string{"m", "l"} {
		kind := tickets.KindMap
		if name == "l" {
			kind = tickets.KindLoop
		}
		if _, err := CreateEpic(conv, root, name, EpicFields{Kind: kind, Status: "open"}, ""); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(root, ".archive", "old", "ticket.md"), "---\nkind: backlog\nstatus: open\n---\n# old\n")
	for i := 0; i < tickets.MaxBacklogs; i++ {
		name := "backlog-" + string(rune('a'+i))
		if _, err := CreateEpic(conv, root, name, EpicFields{Kind: tickets.KindBacklog, Status: "open"}, ""); err != nil {
			t.Fatalf("backlog %d: %v", i+1, err)
		}
	}

	_, err := CreateEpic(conv, root, "one-too-many", EpicFields{Kind: tickets.KindBacklog, Status: "open"}, "")
	if err == nil || !strings.Contains(err.Error(), "backlogs") {
		t.Fatalf("err = %v, want the backlog-limit refusal", err)
	}
	if _, statErr := os.Stat(filepath.Join(root, "one-too-many")); statErr == nil {
		t.Error("refusal wrote an epic directory")
	}
	if _, err := CreateEpic(conv, root, "another-loop", EpicFields{Kind: tickets.KindLoop}, ""); err != nil {
		t.Errorf("a loop at the backlog cap: %v", err)
	}
}

func TestCreateEpic_InitiativeKind(t *testing.T) {
	root := t.TempDir()
	conv := t.TempDir()
	if _, err := CreateEpic(conv, root, "flag", EpicFields{Kind: tickets.KindInitiative, Status: "open"}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := CreateEpic(conv, root, "body", EpicFields{Status: "open"}, "---\nkind: initiative\n---\n# x\n"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"flag", "body"} {
		e := tickets.LoadEpicTicketMD(filepath.Join(root, name))
		if !e.IsInitiative || e.IsMap || e.IsBacklog || e.HoldsLoopWork() {
			t.Errorf("%s: IsInitiative=%v IsMap=%v IsBacklog=%v HoldsLoopWork=%v", name, e.IsInitiative, e.IsMap, e.IsBacklog, e.HoldsLoopWork())
		}
	}
	_, err := CreateEpic(conv, root, "bad", EpicFields{Kind: "nope"}, "")
	if err == nil || !strings.Contains(err.Error(), "initiative") {
		t.Errorf("bad kind err = %v, want it to name initiative", err)
	}
}

func TestCreateEpic_MapInitiativeAndMilestone(t *testing.T) {
	root := t.TempDir()
	conv := t.TempDir()
	if _, err := CreateEpic(conv, root, "m1", EpicFields{Kind: tickets.KindMap, Initiative: "x", Milestone: "y"}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := CreateEpic(conv, root, "m2", EpicFields{Kind: tickets.KindMap}, "---\ninitiative: x\nmilestone: y\n---\n# m\n"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"m1", "m2"} {
		e := tickets.LoadEpicTicketMD(filepath.Join(root, name))
		if e.Initiative != "x" || e.Milestone != "y" {
			t.Errorf("%s: initiative=%q milestone=%q", name, e.Initiative, e.Milestone)
		}
	}
	refusals := []struct {
		name   string
		fields EpicFields
		body   string
	}{
		{"conflict", EpicFields{Kind: tickets.KindMap, Initiative: "a"}, "---\ninitiative: b\n---\n"},
		{"loop", EpicFields{Kind: tickets.KindLoop, Milestone: "y"}, ""},
		{"backlog", EpicFields{Kind: tickets.KindBacklog, Initiative: "x"}, ""},
		{"initiative", EpicFields{Kind: tickets.KindInitiative, Milestone: "y"}, ""},
		{"body-loop", EpicFields{Kind: tickets.KindLoop}, "---\ninitiative: x\n---\n"},
	}
	for _, tc := range refusals {
		if _, err := CreateEpic(conv, root, "r-"+tc.name, tc.fields, tc.body); err == nil {
			t.Errorf("%s: want a refusal", tc.name)
		}
		if _, statErr := os.Stat(filepath.Join(root, "r-"+tc.name)); statErr == nil {
			t.Errorf("%s: refusal wrote an epic directory", tc.name)
		}
	}
}

func TestCreateEpic_FirstSliceAppendsEntryAndStampsOnce(t *testing.T) {
	root := t.TempDir()
	conv := t.TempDir()
	if _, err := CreateEpic(conv, root, "m", EpicFields{Kind: tickets.KindMap}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := CreateEpic(conv, root, "m-impl", EpicFields{Kind: tickets.KindLoop}, ""); err != nil {
		t.Fatal(err)
	}
	m := tickets.LoadEpicTicketMD(filepath.Join(root, "m"))
	if want := []slices.Entry{{Epic: "m-impl", Branch: "m-impl"}}; !reflect.DeepEqual(m.Slices, want) {
		t.Errorf("Slices = %+v, want %+v", m.Slices, want)
	}
	stamped := m.CompletedAt
	if stamped.IsZero() {
		t.Fatal("first Slice left completed_at unset")
	}

	// A later Slice (not the first-Slice name) stamps nothing and appends nothing.
	if _, err := CreateEpic(conv, root, "m-impl-2", EpicFields{Kind: tickets.KindLoop}, ""); err != nil {
		t.Fatal(err)
	}
	m = tickets.LoadEpicTicketMD(filepath.Join(root, "m"))
	if len(m.Slices) != 1 || !m.CompletedAt.Equal(stamped) {
		t.Errorf("later Slice changed the Design: slices=%+v completed_at=%v", m.Slices, m.CompletedAt)
	}
}

func TestEpicAdd_CorruptMapManifest(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "m", "ticket.md"), "---\nkind: map\n---\n")
	manifest := filepath.Join(root, "m", "drafts", "manifest.yaml")
	writeFile(t, manifest, "slices: [\n")

	_, err := CreateEpic(t.TempDir(), root, "m-impl", EpicFields{Kind: tickets.KindLoop}, "")

	if err == nil || !strings.Contains(err.Error(), manifest) {
		t.Errorf("err = %v, want the parse error of %s", err, manifest)
	}
}

func TestCreateEpic_SplitFirstSlice(t *testing.T) {
	conv := t.TempDir()
	setup := func(frontmatter, manifest string) string {
		root := t.TempDir()
		writeFile(t, filepath.Join(root, "big", "ticket.md"), "---\nkind: map\nbranch_name: big-two\n"+frontmatter+"---\n")
		if manifest != "" {
			writeFile(t, filepath.Join(root, "big", "drafts", "manifest.yaml"), manifest)
		}
		return root
	}
	add := func(root, name string) tickets.Epic {
		if _, err := CreateEpic(conv, root, name, EpicFields{Kind: tickets.KindLoop}, ""); err != nil {
			t.Fatal(err)
		}
		return tickets.LoadEpicTicketMD(filepath.Join(root, "big"))
	}

	planned := setup("", "slices:\n    - epic: big-impl-1\n    - epic: big-impl-2\ntickets: []\n")
	if d := add(planned, "big-impl"); len(d.Slices) != 0 || !d.CompletedAt.IsZero() {
		t.Errorf("planned: big-impl changed the Design: slices=%+v completed_at=%v", d.Slices, d.CompletedAt)
	}
	d := add(planned, "big-impl-1")
	if want := []slices.Entry{{Epic: "big-impl-1", Branch: "big-two-impl-1"}}; !reflect.DeepEqual(d.Slices, want) || d.CompletedAt.IsZero() {
		t.Errorf("planned first: slices=%+v completed_at=%v, want %+v and a stamp", d.Slices, d.CompletedAt, want)
	}

	list := "slices:\n  - epic: big-impl-1\n    branch: b1\n"
	listed := setup(list, "")
	if d := add(listed, "big-impl"); len(d.Slices) != 1 || !d.CompletedAt.IsZero() {
		t.Errorf("listed: big-impl changed the Design: slices=%+v completed_at=%v", d.Slices, d.CompletedAt)
	}
	if d := add(listed, "big-impl-1"); len(d.Slices) != 1 || d.CompletedAt.IsZero() {
		t.Errorf("listed first: slices=%+v completed_at=%v, want one entry and a stamp", d.Slices, d.CompletedAt)
	}
}

func TestCreateEpic_InitiativeEpicAppendsNothing(t *testing.T) {
	root := t.TempDir()
	conv := t.TempDir()
	if _, err := CreateEpic(conv, root, "multi", EpicFields{Kind: tickets.KindInitiative}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := CreateEpic(conv, root, "multi-impl", EpicFields{Kind: tickets.KindLoop}, ""); err != nil {
		t.Fatal(err)
	}
	d := tickets.LoadEpicTicketMD(filepath.Join(root, "multi"))
	if len(d.Slices) != 0 || !d.CompletedAt.IsZero() {
		t.Errorf("initiative changed: slices=%+v completed_at=%v", d.Slices, d.CompletedAt)
	}
}

func TestCreateEpic_FailedAppendRemovesTheEpic(t *testing.T) {
	root := t.TempDir()
	conv := t.TempDir()
	if _, err := CreateEpic(conv, root, "m", EpicFields{Kind: tickets.KindMap}, ""); err != nil {
		t.Fatal(err)
	}
	// Corrupt the list so the append fails.
	path := filepath.Join(root, "m", "ticket.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(raw), "---\n\n", "slices: nope\n---\n\n", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := CreateEpic(conv, root, "m-impl", EpicFields{Kind: tickets.KindLoop}, ""); err == nil {
		t.Fatal("want the append error")
	}
	if _, err := os.Stat(filepath.Join(root, "m-impl")); !os.IsNotExist(err) {
		t.Errorf("failed append left the epic: %v", err)
	}
}

func TestUpdateEpicFields_InitiativeKindNeverChanges(t *testing.T) {
	root := t.TempDir()
	conv := t.TempDir()
	for name, kind := range map[string]string{"ini": tickets.KindInitiative, "lp": tickets.KindLoop} {
		if _, err := CreateEpic(conv, root, name, EpicFields{Kind: kind, Status: "open"}, ""); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ name, to, current string }{{"ini", tickets.KindLoop, "initiative"}, {"lp", tickets.KindInitiative, "loop"}} {
		path := filepath.Join(root, tc.name, "ticket.md")
		before, _ := os.ReadFile(path)
		err := UpdateEpicFields(path, EpicUpdate{Kind: &tc.to})
		if err == nil || !strings.Contains(err.Error(), "kind: "+tc.current) {
			t.Errorf("%s: err = %v, want a refusal naming kind: %s", tc.name, err, tc.current)
		}
		if after, _ := os.ReadFile(path); string(after) != string(before) {
			t.Errorf("%s: refusal changed the file", tc.name)
		}
	}
}

func TestCreateEpic_RejectsCallerCreatedAtAndWritesNothing(t *testing.T) {
	root := t.TempDir()
	fields := EpicFields{Kind: tickets.KindLoop, CreatedAt: time.Now()}

	_, err := CreateEpic(t.TempDir(), root, "x", fields, "")
	if err == nil || !strings.Contains(err.Error(), "server-stamped") {
		t.Fatalf("err = %v, want server-stamped refusal", err)
	}
	if _, statErr := os.Stat(filepath.Join(root, "x")); statErr == nil {
		t.Error("refusal wrote an epic directory")
	}
}
