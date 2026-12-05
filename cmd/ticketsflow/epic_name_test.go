package ticketsflow

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/git/history"
	"github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicwrite"
	"github.com/elentok/gx/tickets/promotecopy"
)

// mergeOldEpicTicket commits an earlier epic's ticket onto the repo's trunk,
// with the Ralph-Loop-Ticket trailer value a merging stamps.
func mergeOldEpicTicket(t *testing.T, repo, trailer string) {
	t.Helper()
	testutil.WriteFile(t, repo, "old-"+strings.NewReplacer(":", "-", "/", "-").Replace(trailer)+".txt", "old\n")
	testutil.CommitAll(t, repo, "old epic ticket")
	if err := history.AppendTrailer(repo, merge.TicketTrailerKey, trailer); err != nil {
		t.Fatalf("AppendTrailer: %v", err)
	}
}

func TestRunTicketsEpicAdd_RefusesNameUsedBefore(t *testing.T) {
	cwd, project := setupEpicAddProject(t)
	mergeOldEpicTicket(t, cwd, "mine:old/01")
	mergeOldEpicTicket(t, cwd, "legacy/01")
	testutil.MustGitExported(t, cwd, "branch", "branched")

	for _, tc := range []struct{ arg, wantErr string }{
		{"mine:old", `was used before`},
		{"mine:legacy", `was used before`},
		{"mine:branched", `branch "branched" exists`},
	} {
		err := runTicketsEpicAdd(config.DirsFrom(envFor(t)), cwd, tc.arg, "loop", "open", "", &bytes.Buffer{})
		if err == nil || !strings.Contains(err.Error(), tc.wantErr) || !strings.Contains(err.Error(), "-2") {
			t.Errorf("%s: err = %v, want containing %q and a -2 suggestion", tc.arg, err, tc.wantErr)
		}
		if _, statErr := os.Stat(filepath.Join(project, strings.TrimPrefix(tc.arg, "mine:"))); statErr == nil {
			t.Errorf("%s: refusal wrote an epic directory", tc.arg)
		}
	}
	if err := runTicketsEpicAdd(config.DirsFrom(envFor(t)), cwd, "mine:old-2", "loop", "open", "", &bytes.Buffer{}); err != nil {
		t.Errorf("old-2: %v, want created", err)
	}
}

func TestRunTicketsEpicAdd_ArchivedNameRefusalHintsUnarchive(t *testing.T) {
	cwd, project := setupEpicAddProject(t)
	if err := os.MkdirAll(filepath.Join(tickets.ArchiveDir(project), "gone"), 0o755); err != nil {
		t.Fatal(err)
	}
	err := runTicketsEpicAdd(config.DirsFrom(envFor(t)), cwd, "mine:gone", "loop", "open", "", &bytes.Buffer{})
	if err == nil {
		t.Fatal("want a refusal")
	}
	for _, want := range []string{"in the archive", "gx server epics unarchive mine:gone", "another name"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("err = %v, want containing %q", err, want)
		}
	}
}

func TestRunTicketsEpicAdd_MilestoneDesignRefusesExistingImpl(t *testing.T) {
	cwd, project := setupEpicAddProject(t)
	testutil.EnsureEpicTicketMD(t, filepath.Join(project, "init-m1-impl"))

	fields := epicwrite.EpicFields{Kind: "map", Initiative: "init", Milestone: "m1"}
	err := runTicketsEpicAddFields(config.DirsFrom(envFor(t)), cwd, "mine:init-m1", fields, "", &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), `"init-m1-impl"`) {
		t.Errorf("err = %v, want refusal naming init-m1-impl", err)
	}
	if _, statErr := os.Stat(filepath.Join(project, "init-m1")); statErr == nil {
		t.Error("refusal wrote an epic directory")
	}
}

func TestExecute_TicketsEpicNextName(t *testing.T) {
	cwd, _ := setupEpicAddProject(t)
	mergeOldEpicTicket(t, cwd, "mine:follow-ups-2026-11-12/01")
	if _, err := runIn(t, cwd, "tickets", "epic", "add", "mine:follow-ups-2026-11-12-2", "--kind", "loop"); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct{ arg, want string }{
		{"mine:fresh", "mine:fresh\n"},
		{"mine:follow-ups-2026-11-12", "mine:follow-ups-2026-11-12-3\n"},
	} {
		out, err := runIn(t, cwd, "tickets", "epic", "next-name", tc.arg)
		if err != nil || out != tc.want {
			t.Errorf("next-name %s = (%q, %v), want %q", tc.arg, out, err, tc.want)
		}
	}
}

func TestExecute_TicketsAdd_RefusesANameHeldByAnUnfinishedPromote(t *testing.T) {
	cwd, project := setupEpicAddProject(t)
	if err := promotecopy.Save(project, promotecopy.Copy{Name: "held"}, nil); err != nil {
		t.Fatal(err)
	}
	add := func(name string) error {
		_, err := runIn(t, cwd, "tickets", "add", "mine:"+name, "--slug", "x", "--body", "# X\n")
		return err
	}
	for _, name := range []string{"held", "held-design"} {
		if err := add(name); err == nil || !strings.Contains(err.Error(), promotecopy.Dir(project, "held")) {
			t.Errorf("%s: err = %v, want the copy path", name, err)
		}
		if _, statErr := os.Stat(filepath.Join(project, name)); !os.IsNotExist(statErr) {
			t.Errorf("%s: refusal made an epic folder: %v", name, statErr)
		}
	}
	if exists, err := promotecopy.Exists(project, "held"); err != nil || !exists {
		t.Errorf("copy exists = %v, %v, want kept", exists, err)
	}

	// A half-done promote may have made the epic: adding to it stays allowed.
	if err := os.MkdirAll(filepath.Join(project, "held", "issues"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := add("held"); err != nil {
		t.Errorf("add to existing epic: %v", err)
	}
}

func TestRunTicketsEpicAdd_RefusesANameHeldByAnUnfinishedPromote(t *testing.T) {
	cwd, project := setupEpicAddProject(t)
	if err := promotecopy.Save(project, promotecopy.Copy{Name: "held"}, nil); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"held", "held-design"} {
		err := runTicketsEpicAdd(config.DirsFrom(envFor(t)), cwd, "mine:"+name, "loop", "open", "", &bytes.Buffer{})
		if err == nil || !strings.Contains(err.Error(), `promote of "held" is unfinished`) {
			t.Errorf("%s: err = %v, want held", name, err)
		}
		if _, statErr := os.Stat(filepath.Join(project, name)); statErr == nil {
			t.Errorf("%s: refusal wrote an epic directory", name)
		}
	}
	out, err := runIn(t, cwd, "tickets", "epic", "next-name", "mine:held")
	if err != nil || !strings.Contains(out, "held-2") {
		t.Errorf("next-name = %q, %v, want held-2", out, err)
	}
}
