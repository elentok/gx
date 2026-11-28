package ticketsvalidate

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdtest"
)

func TestExecute_TicketsValidate_DanglingBlockedByFails(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cmdtest.WriteEpicTicket(t, dir, "e", "01-first.md", cmdtest.TicketFrontmatter("01", ""))
	path := cmdtest.WriteEpicTicket(t, dir, "e", "02-second.md", cmdtest.TicketFrontmatter("02", "blocked_by:\n  - \"09\"\n"))

	d := testDeps(t, bytes.NewBuffer(nil), bytes.NewBuffer(nil), nil)
	err := execute(t, []string{"tickets", "validate", path}, d)
	if err == nil {
		t.Fatal("expected an error for a blocked_by naming no ticket, got nil")
	}
	if want := `blocked_by "09" names no ticket in this epic`; !strings.Contains(err.Error(), want) {
		t.Errorf("error = %q, want it to contain %q", err, want)
	}
}

func TestExecute_TicketsValidate_QualifiedBlockedBy(t *testing.T) {
	t.Parallel()
	refusal := func(ref, other string) string {
		return `blocked_by "` + ref + `": a ticket may only be blocked by tickets in its own epic; to wait on ` + other + ", run `gx tickets epic set e --blocked-by " + other + "`"
	}
	tests := []struct {
		name string
		ref  string
		want string
	}{
		{name: "epic-qualified", ref: "other/06", want: refusal("other/06", "other")},
		{name: "own project prefix", ref: "PROJECT:other/06", want: refusal("PROJECT:other/06", "other")},
		{name: "whole other epic", ref: "other", want: refusal("other", "other")},
		{name: "other project", ref: "elsewhere:other/06", want: `blocked_by "elsewhere:other/06" names another project (cross-project blocking not supported)`},
		{name: "unknown epic", ref: "nope/06", want: refusal("nope/06", "nope")},
		{name: "unknown ticket", ref: "other/09", want: refusal("other/09", "other")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			cmdtest.WriteEpicTicket(t, dir, "other", "06-target.md", cmdtest.TicketFrontmatter("06", ""))
			ref := strings.ReplaceAll(tt.ref, "PROJECT", filepath.Base(dir))
			path := cmdtest.WriteEpicTicket(t, dir, "e", "02-second.md", cmdtest.TicketFrontmatter("02", "blocked_by:\n  - \""+ref+"\"\n"))

			d := testDeps(t, bytes.NewBuffer(nil), bytes.NewBuffer(nil), nil)
			err := execute(t, []string{"tickets", "validate", path}, d)
			if err == nil || !strings.Contains(err.Error(), strings.ReplaceAll(tt.want, "PROJECT", filepath.Base(dir))) {
				t.Errorf("error = %v, want it to contain %q", err, tt.want)
			}
		})
	}
}

func TestExecute_TicketsValidate_BlockedByCycles(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		files map[string]string // file name -> frontmatter extra
		ids   map[string]string // file name -> id
		path  string
		want  string
	}{
		{
			name:  "two-ticket cycle",
			files: map[string]string{"01-a.md": "blocked_by:\n  - \"02\"\n", "02-b.md": "blocked_by:\n  - \"01\"\n"},
			ids:   map[string]string{"01-a.md": "01", "02-b.md": "02"},
			path:  "01-a.md",
			want:  `blocked_by "02" closes a cycle: 01 → 02 → 01`,
		},
		{
			name:  "blocked by own ancestor",
			files: map[string]string{"01-a.md": "", "01a-fork.md": "parent: \"01\"\nblocked_by:\n  - \"01\"\n"},
			ids:   map[string]string{"01-a.md": "01", "01a-fork.md": "01a"},
			path:  "01a-fork.md",
			want:  `blocked_by "01" closes a cycle: 01a → 01 → 01a`,
		},
		{
			name:  "blocked by own descendant",
			files: map[string]string{"01-a.md": "blocked_by:\n  - \"01a\"\n", "01a-fork.md": "parent: \"01\"\n"},
			ids:   map[string]string{"01-a.md": "01", "01a-fork.md": "01a"},
			path:  "01-a.md",
			want:  `blocked_by "01a" closes a cycle: 01 → 01a → 01`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			paths := map[string]string{}
			for name, extra := range tt.files {
				paths[name] = cmdtest.WriteEpicTicket(t, dir, "e", name, cmdtest.TicketFrontmatter(tt.ids[name], extra))
			}
			d := testDeps(t, bytes.NewBuffer(nil), bytes.NewBuffer(nil), nil)
			err := execute(t, []string{"tickets", "validate", paths[tt.path]}, d)
			if err == nil {
				t.Fatal("expected a cycle error, got nil")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %q, want it to contain %q", err, tt.want)
			}
		})
	}
}

func TestTicketsValidate_ReportsBadEpicLevelBlockedBy(t *testing.T) {
	t.Parallel()
	env, ticketMD := cmdtest.SetupEpicSetProject(t)
	project := filepath.Dir(filepath.Dir(ticketMD))
	path := cmdtest.WriteEpicTicket(t, project, "e", "01-a.md", cmdtest.TicketFrontmatter("01", ""))
	cmdtest.WriteTicketFile(t, ticketMD, "---\nkind: loop\nstatus: open\nblocked_by:\n  - nope\n---\n\n# e\n")

	err := execute(t, []string{"tickets", "validate", path}, Deps{Env: env})
	if want := `ticket.md: epic e: blocked_by unknown-epic: "nope" names no epic in this project`; err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %v, want it to contain %q", err, want)
	}
}

func TestExecute_TicketsValidate_ResolvableBlockedByPasses(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cmdtest.WriteEpicTicket(t, dir, "e", "01-first.md", cmdtest.TicketFrontmatter("01", ""))
	path := cmdtest.WriteEpicTicket(t, dir, "e", "02-second.md", cmdtest.TicketFrontmatter("02", "blocked_by:\n  - \"01\"\n"))

	d := testDeps(t, bytes.NewBuffer(nil), bytes.NewBuffer(nil), nil)
	if err := execute(t, []string{"tickets", "validate", path}, d); err != nil {
		t.Fatalf("validate: %v", err)
	}
}
