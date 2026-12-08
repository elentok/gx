package catalog

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/gxfixture/spec"
)

func init() {
	Scenarios["review-bundle"] = reviewBundleScenario()
}

// reviewBundleScenario holds two all-done epics, each with enough implement
// tickets for two Spec ranges, so `gx tickets review-bundle` can be checked on
// each epic's branch. The second epic was renamed: its branch, which its ticket
// lines name, differs from its folder.
func reviewBundleScenario() scenario {
	const implementTickets = 14
	const renamed, renamedBranch = "renamed-epic", "first-name-epic"
	done := func(id, slug, typ string) ticket {
		return ticket{ID: id, Slug: slug, Opts: servertest.TicketOpts{Type: typ, Status: "done", DoneAt: "2026-02-10T11:00:00Z"}}
	}
	var tickets []ticket
	for n := 1; n <= implementTickets; n++ {
		tickets = append(tickets, done(fmt.Sprintf("%02d", n), fmt.Sprintf("part-%d", n), "implement"))
	}
	tickets = append(tickets, done("15", "review", "code-review"), done("16", "filed-after-the-review", "investigate"))

	epics := []struct{ name, branch string }{{"bundle-epic", "bundle-epic"}, {renamed, renamedBranch}}
	return scenario{
		Epics: []epic{
			{Project: project, Name: epics[0].name, Tickets: tickets},
			{Project: project, Name: renamed, Tickets: tickets},
		},
		EpicMeta: map[string]string{project + ":" + renamed: "status: open\nbranch_name: " + renamedBranch + "\n"},
		GitSetup: func(git spec.Git, repo string) error {
			// commit writes one file under the branch's own folder and commits it.
			commit := func(branch, name, message string) error {
				path := filepath.Join(branch, name+".go")
				if err := os.MkdirAll(filepath.Join(repo, branch), 0o755); err != nil {
					return err
				}
				if err := os.WriteFile(filepath.Join(repo, path), []byte("package demo // "+name+"\n"), 0o644); err != nil {
					return err
				}
				if err := git(repo, "add", path); err != nil {
					return err
				}
				return git(repo, "commit", "-q", "-m", message)
			}
			for _, e := range epics {
				if err := git(repo, "checkout", "-q", "-b", e.branch, "main"); err != nil {
					return err
				}
				for n := 1; n <= implementTickets; n++ {
					id := fmt.Sprintf("%02d", n)
					message := "Build part " + id + "\n\n" + merge.TicketTrailerKey + ": " + project + ":" + merge.TicketTrailerValue(e.branch, id)
					if err := commit(e.branch, "t"+id, message); err != nil {
						return err
					}
				}
				if err := commit(e.branch, "no_ticket", "A commit with no ticket line"); err != nil {
					return err
				}
				if err := git(repo, "checkout", "-q", "main"); err != nil {
					return err
				}
			}
			return nil
		},
	}
}
