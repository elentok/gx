package catalog

import (
	"os"
	"path/filepath"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/gxfixture/spec"
)

// squashMergeScenario is a complete, unmerged epic with auto-merge off whose
// branch has one commit per ticket, so its merge squashes it.
func squashMergeScenario() scenario {
	const name = "squash-epic"
	return scenario{
		Epics: []epic{{Project: project, Name: name, Tickets: []ticket{
			{ID: "01", Slug: "first", Opts: servertest.TicketOpts{Status: "done"}},
			{ID: "02", Slug: "second", Opts: servertest.TicketOpts{Status: "done"}},
		}}},
		EpicMeta: map[string]string{project + ":" + name: "status: open\nauto_merge: false\ncompleted_at: 2026-01-02T10:00:00Z\n"},
		GitSetup: func(git spec.Git, repo string) error {
			if err := git(repo, "checkout", "-b", name); err != nil {
				return err
			}
			for _, id := range []string{"01", "02"} {
				file := id + ".txt"
				if err := os.WriteFile(filepath.Join(repo, file), []byte(id), 0o644); err != nil {
					return err
				}
				if err := git(repo, "add", file); err != nil {
					return err
				}
				if err := git(repo, "commit", "-m", "work "+id, "-m", "Ralph-Loop-Ticket: "+project+":"+name+"/"+id); err != nil {
					return err
				}
			}
			return git(repo, "checkout", "main")
		},
	}
}
