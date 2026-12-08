package epicdiff

import (
	gitpkg "github.com/elentok/gx/git"
	"github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/tickets"
)

// EpicDiffSquashedFiles are the files of the squashed shape's range, one per ticket.
var EpicDiffSquashedFiles = []string{"src/list.go", "src/store.go"}

// epicDiffSquashedScenario is a merged epic whose branch was squashed before the merge.
func epicDiffSquashedScenario() spec.Scenario {
	done := func(id, slug string) ticket {
		return ticket{ID: id, Slug: slug, Opts: servertest.TicketOpts{Status: "done", DoneAt: epicDiffMergedAt}}
	}
	sc := scenario{EpicMeta: map[string]string{}, Epics: []epic{
		{Project: project, Name: EpicDiffMap},
		{Project: project, Name: EpicDiffEpic, Tickets: []ticket{done("01", "list-widgets"), done("02", "store-widgets")}},
	}}
	sc.GitSetup = func(git spec.Git, repo string) error {
		s := &epicDiffGit{git: git, repo: repo}
		base := s.sha("main")
		s.run("checkout", "-q", "-b", EpicDiffEpic)
		for i, id := range []string{"01", "02"} {
			s.write(EpicDiffSquashedFiles[i], numbered("// widgets", 10))
			s.commit("Add "+EpicDiffSquashedFiles[i], merge.TicketTrailerValue(EpicDiffEpic, id))
		}
		s.run("checkout", "-q", "main")
		if s.err == nil {
			s.err = merge.SquashEpicBranch(gitpkg.Repo{Root: repo}, "main", EpicDiffEpic, &tickets.Epic{Name: EpicDiffEpic})
		}
		tip := s.sha(EpicDiffEpic)
		s.run("merge", "--ff-only", "-q", EpicDiffEpic)
		s.run("branch", "-q", "-D", EpicDiffEpic)
		sc.EpicMeta[project+":"+EpicDiffMap] = epicDiffMergedMeta("kind: map\n" + spec.ImplSlicesMeta(EpicDiffMap))
		sc.EpicMeta[project+":"+EpicDiffEpic] = epicDiffMergedMeta("range_base: " + base + "\nrange_tip: " + tip + "\n")
		return s.err
	}
	return sc
}
