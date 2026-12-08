package epicdiff

import (
	gitpkg "github.com/elentok/gx/git"
	"github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/tickets"
)

// EpicDiffStackedFile is the one file of the stacked shape's second epic.
const EpicDiffStackedFile = "src/beta.go"

// epicDiffStackedScenario is an unmerged epic stacked on an epic that gx
// squashed and merged afterwards.
func epicDiffStackedScenario() spec.Scenario {
	done := func(id, slug string) ticket {
		return ticket{ID: id, Slug: slug, Opts: servertest.TicketOpts{Status: "done", DoneAt: epicDiffMergedAt}}
	}
	sc := scenario{EpicMeta: map[string]string{}, Epics: []epic{
		{Project: project, Name: EpicDiffAhead, Tickets: []ticket{done("01", "list-widgets"), done("02", "store-widgets")}},
		{Project: project, Name: EpicDiffStacked, Tickets: []ticket{done("01", "show-widgets")}},
	}}
	sc.EpicMeta[project+":"+EpicDiffStacked] = "status: open\nblocked_by: [" + EpicDiffAhead + "]\n"
	sc.GitSetup = func(git spec.Git, repo string) error {
		s := &epicDiffGit{git: git, repo: repo}
		base := s.sha("main")
		commit := func(epic, id, file string) {
			s.write(file, numbered("// widgets", 10))
			s.commit("Add "+file, merge.TicketTrailerValue(epic, id))
		}
		s.run("checkout", "-q", "-b", EpicDiffAhead)
		commit(EpicDiffAhead, "01", "src/list.go")
		commit(EpicDiffAhead, "02", "src/store.go")
		s.run("checkout", "-q", "-b", EpicDiffStacked)
		commit(EpicDiffStacked, "01", EpicDiffStackedFile)
		s.run("checkout", "-q", "main")
		if s.err == nil {
			s.err = merge.SquashEpicBranch(gitpkg.Repo{Root: repo}, "main", EpicDiffAhead, &tickets.Epic{Name: EpicDiffAhead})
		}
		tip := s.sha(EpicDiffAhead)
		s.run("merge", "--ff-only", "-q", EpicDiffAhead)
		sc.EpicMeta[project+":"+EpicDiffAhead] = epicDiffMergedMeta("range_base: " + base + "\nrange_tip: " + tip + "\n")
		return s.err
	}
	return sc
}
