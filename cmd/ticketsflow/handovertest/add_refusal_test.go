package handovertest_test

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdtest"
	ticketscmd "github.com/elentok/gx/cmd/tickets"
	"github.com/elentok/gx/testutil"
	"github.com/spf13/cobra"
)

func TestTicketsAddBody_ClaimMissAndFileOverlapInOneRefusal(t *testing.T) {
	const body = "# X\n\n## What to build\n\nSee `docs/new.md`.\n\n## Where to look\n\n`docs/shared.md`\n"
	store := cmdtest.IsolateTicketStore(t)
	repo, _ := testutil.TempRepoWithLinkedWorktree(t, "other")
	project := cmdtest.AddProject(t, store, "mine", repo)
	epic := filepath.Join(project, "epic")
	cmdtest.WriteEpicTicket(t, project, "epic", "01-old.md", cmdtest.TicketFrontmatter("01", "")+"# Old\n\n## Where to look\n\n`docs/shared.md`\n")
	testutil.EnsureEpicTicketMD(t, epic)
	env := mockEnv(t, repo, &bytes.Buffer{})
	// Not runTickets: add lints claims only with a command tree.
	gx := ticketscmd.New(ticketscmd.Deps{Env: env, CommandTree: func() *cobra.Command { return &cobra.Command{Use: "gx"} }})
	args := []string{"tickets", "add", "mine:epic", "--slug", "new-thing", "--body", body}

	err := cmdtest.Run(t, env, args, gx)
	if err == nil || !strings.Contains(err.Error(), "checkout lacks") || !strings.Contains(err.Error(), "both name docs/shared.md") {
		t.Errorf("err = %v, want the claim miss and the file overlap", err)
	}
	err = cmdtest.Run(t, env, append(args, "--allow-file-overlap"), gx)
	if err == nil || !strings.Contains(err.Error(), "checkout lacks") || strings.Contains(err.Error(), "both name") {
		t.Errorf("with --allow-file-overlap: err = %v, want the claim miss only", err)
	}
	if files, _ := filepath.Glob(filepath.Join(epic, "issues", "*")); len(files) != 1 {
		t.Errorf("a refused add wrote %v", files)
	}
}
