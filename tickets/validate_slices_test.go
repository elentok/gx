package tickets

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const noSlices = ""

// design writes a kind: map Design entry file; list is raw `slices:` lines.
func writeDesign(t *testing.T, base, name, list string) {
	t.Helper()
	writeFileAt(t, filepath.Join(base, name, "ticket.md"), "---\nkind: map\nstatus: open\n"+list+"---\n\n# "+name+"\n")
}

func writeLoopEpic(t *testing.T, base, name string) {
	t.Helper()
	writeFileAt(t, filepath.Join(base, name, "ticket.md"), "---\nkind: loop\nstatus: open\n---\n\n# "+name+"\n")
}

func writeFileAt(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func list(entries ...string) string {
	return "slices:\n  - " + strings.Join(entries, "\n  - ") + "\n"
}

func TestValidateProject_SliceList(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		setup func(t *testing.T, live, archive string)
		want  []string // empty: passes
	}{
		{"valid store", func(t *testing.T, live, _ string) {
			writeDesign(t, live, "alpha", list("{epic: alpha-impl, branch: alpha-impl}"))
			writeLoopEpic(t, live, "alpha-impl")
		}, nil},
		{"listed epic missing", func(t *testing.T, live, _ string) {
			writeDesign(t, live, "alpha", list("{epic: alpha-impl, branch: alpha-impl}", "{epic: alpha-two, branch: alpha-two}"))
			writeLoopEpic(t, live, "alpha-impl")
		}, []string{`"alpha-two"`, `Design "alpha"`}},
		{"epic listed by two Designs", func(t *testing.T, live, _ string) {
			writeDesign(t, live, "alpha", list("{epic: shared, branch: s}"))
			writeDesign(t, live, "beta", list("{epic: shared, branch: s}"))
			writeLoopEpic(t, live, "shared")
		}, []string{`epic "shared" is listed by Design "alpha" and also by Design "beta"`, `epic "shared" is listed by Design "beta" and also by Design "alpha"`}},
		{"first Slice unlisted", func(t *testing.T, live, _ string) {
			writeDesign(t, live, "alpha", noSlices)
			writeLoopEpic(t, live, "alpha-impl")
		}, []string{`"alpha-impl"`, `Design "alpha"`}},
		{"numbered list beside a live impl epic", func(t *testing.T, live, _ string) {
			writeDesign(t, live, "alpha", list("{epic: alpha-impl-1, branch: alpha-impl-1}"))
			writeLoopEpic(t, live, "alpha-impl-1")
			writeLoopEpic(t, live, "alpha-impl")
		}, nil},
		{"numbered list beside an archived impl epic", func(t *testing.T, live, archive string) {
			writeDesign(t, live, "alpha", list("{epic: alpha-impl-1, branch: alpha-impl-1}"))
			writeLoopEpic(t, live, "alpha-impl-1")
			writeLoopEpic(t, archive, "alpha-impl")
		}, nil},
		{"planned numbered Slice beside an impl epic", func(t *testing.T, live, _ string) {
			writeDesign(t, live, "alpha", noSlices)
			writeFileAt(t, filepath.Join(live, "alpha", "drafts", "manifest.yaml"), "slices:\n    - epic: alpha-impl-1\ntickets: []\n")
			writeLoopEpic(t, live, "alpha-impl")
		}, nil},
		{"entry lacks branch", func(t *testing.T, live, _ string) {
			writeDesign(t, live, "alpha", list("{epic: alpha-impl}"))
			writeLoopEpic(t, live, "alpha-impl")
		}, []string{`Design "alpha"`, "entry 1 lacks branch"}},
		{"entry lacks epic", func(t *testing.T, live, _ string) {
			writeDesign(t, live, "alpha", list("{branch: b}"))
		}, []string{"entry 1 lacks epic"}},
		{"archived Design with archived Slice", func(t *testing.T, _, archive string) {
			writeDesign(t, archive, "alpha", list("{epic: alpha-impl, branch: alpha-impl}"))
			writeLoopEpic(t, archive, "alpha-impl")
		}, nil},
		{"archived Design with missing Slice", func(t *testing.T, _, archive string) {
			writeDesign(t, archive, "alpha", list("{epic: alpha-impl, branch: alpha-impl}"))
		}, []string{`"alpha-impl"`, `Design "alpha"`}},
		{"archived impl epic without Design", func(t *testing.T, _, archive string) {
			writeLoopEpic(t, archive, "orphan-impl")
		}, nil},
		{"Design without impl epic or list", func(t *testing.T, live, _ string) {
			writeDesign(t, live, "alpha", noSlices)
		}, nil},
		{"Initiative epic named multi-impl beside an unrelated multi", func(t *testing.T, live, _ string) {
			writeFileAt(t, filepath.Join(live, "multi-impl", "ticket.md"), "---\nkind: initiative\nstatus: open\n---\n\n# multi-impl\n")
			writeDesign(t, live, "multi", noSlices)
		}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			tc.setup(t, root, filepath.Join(root, ".archive"))
			err := ValidateProject(root)
			if len(tc.want) == 0 {
				if err != nil {
					t.Fatalf("ValidateProject: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatal("ValidateProject passed, want a slice error")
			}
			for _, want := range tc.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("err = %q, want it to contain %q", err, want)
				}
			}
		})
	}
}

func TestValidateTickets_IgnoresBrokenSliceList(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeDesign(t, root, "alpha", list("{epic: gone, branch: gone}"))
	ticket := filepath.Join(root, "other", "issues", "01-a.md")
	writeFileAt(t, filepath.Join(root, "other", "ticket.md"), "---\nkind: loop\nstatus: open\n---\n\n# other\n")
	writeFileAt(t, ticket, "---\nid: \"01\"\nstatus: open\ntype: implement\n---\n\n# A\n")
	if err := ValidateTickets(root, []string{ticket}); err != nil {
		t.Fatalf("ValidateTickets: %v", err)
	}
	if err := ValidateTickets(root, []string{filepath.Join(root, "alpha", "ticket.md")}); err == nil {
		t.Fatal("ValidateTickets on the Design's entry file passed, want the slice error")
	}
}
