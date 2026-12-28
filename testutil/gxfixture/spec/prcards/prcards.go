// Package prcards builds the PR card and Attach PR fixture scenarios. It is a
// sub-package of spec because spec is at its sizeguard limit.
package prcards

import (
	"time"

	"github.com/elentok/gx/server/prflow"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/ghfake"
	"github.com/elentok/gx/testutil/gxfixture/limitseed"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/tickets"
)

const (
	project = limitseed.Project
	design  = "search"
	slice2  = "ticket-search-ui"
	stamp   = "2026-01-01T10:00:00Z"
	done    = "status: open\ncompleted_at: " + stamp + "\n"
)

func addr(epic string) string { return project + ":" + epic }

func ago(d time.Duration) time.Time { return time.Now().Add(-d) }

// sliced makes the pr-flow epic Slice 1 of 2 of a Design, keeping three tickets,
// as the screens of the mock show it.
func sliced(sc spec.Scenario) spec.Scenario {
	sc.Epics[0].Tickets = sc.Epics[0].Tickets[:3]
	sc.Epics = append(sc.Epics,
		spec.Epic{Project: project, Name: design},
		spec.Epic{Project: project, Name: slice2, Tickets: []spec.Ticket{{ID: "01", Slug: "step-1"}}})
	sc.DesignSteps = map[string]string{addr(design): string(tickets.StepBranch)}
	sc.EpicMeta[addr(design)] = "status: open\nkind: map\nslices:\n" +
		"  - epic: " + spec.PRFlowEpic + "\n    branch: " + spec.PRFlowEpic + "\n    title: Index\n" +
		"  - epic: " + slice2 + "\n    branch: " + slice2 + "\n    title: Search box\n"
	sc.EpicMeta[addr(slice2)] = "status: open\nblocked_by: [" + spec.PRFlowEpic + "]\n"
	return sc
}

// ScreenNoPR is a complete Slice with no PR yet.
func ScreenNoPR() spec.Scenario {
	sc := sliced(spec.PRFlowAwaiting())
	// The PR text ticket is the next one after the three kept.
	sc.Behaviour = map[string]string{addr(spec.PRFlowEpic) + "/04": agentfake.BehaviourPRText}
	return sc
}

// ScreenEmpty is a Slice with an open PR and no activity.
func ScreenEmpty() spec.Scenario { return sliced(spec.PRFlowReady()) }

// OpenActivity is a Slice with an open PR and three activity entries.
func OpenActivity() spec.Scenario {
	sc := ScreenEmpty()
	sc.FakeGH.Activity = []prflow.Entry{
		{Time: ago(30 * time.Minute), Kind: prflow.KindPROpened},
		{Time: ago(27 * time.Minute), Kind: prflow.KindMarkedReady},
		{Time: ago(21 * time.Minute), Kind: prflow.KindFlaky, Checks: []string{"e2e"}},
	}
	return sc
}

// ScreenCIFailing is a Slice paused on "CI failing", with its two fix tickets.
func ScreenCIFailing() spec.Scenario {
	full := spec.PRFlowCIFailing()
	all := full.Epics[0].Tickets
	fixes := append([]spec.Ticket(nil), all[len(all)-2:]...)
	sc := sliced(full)
	sc.Epics[0].Tickets = append(sc.Epics[0].Tickets, fixes...)
	return sc
}

// LaterSlice is a Design whose second Slice is complete, unmerged and has no
// PR, behind a complete first Slice that is not queued.
func LaterSlice() spec.Scenario {
	const first, second = "search-index", "search-box"
	sc := spec.PRFlowAwaiting()
	sc.Behaviour = nil
	finished := []spec.Ticket{{ID: "01", Slug: "step-1", Opts: servertest.TicketOpts{Status: "done"}}}
	sc.DesignSteps = map[string]string{addr(design): string(tickets.StepBranch)}
	sc.EpicMeta = map[string]string{
		addr(design): "status: open\nkind: map\nslices:\n" +
			"  - epic: " + first + "\n    branch: " + first + "\n    title: Index\n" +
			"  - epic: " + second + "\n    branch: " + second + "\n    title: Search box\n    needs: [" + first + "]\n",
		addr(first):  done,
		addr(second): done + "blocked_by: [" + first + "]\n",
	}
	sc.Epics = []spec.Epic{
		{Project: project, Name: design},
		{Project: project, Name: first, Tickets: finished},
		{Project: project, Name: second, Tickets: finished},
	}
	sc.GitSetup = func(git spec.Git, repo string) error {
		if err := spec.CommitOnBranch(git, repo, first, "index.txt", "index"); err != nil {
			return err
		}
		return spec.CommitOnBranch(git, repo, second, "box.txt", "box")
	}
	return sc
}

// AttachKinds holds one epic of each kind Attach PR tells apart. The queued
// "running" epic is held by its fake agent.
func AttachKinds() spec.Scenario {
	sc := spec.PRFlowReady()
	open := servertest.TicketOpts{Status: "open"}
	finished := servertest.TicketOpts{Status: "done"}
	one := func(name string, opts servertest.TicketOpts) spec.Epic {
		return spec.Epic{Project: project, Name: name, Tickets: []spec.Ticket{{ID: "01", Slug: "step-1", Opts: opts}}}
	}
	merging := func(name string, opts servertest.TicketOpts) spec.Epic {
		e := one(name, finished)
		opts.Type = "merge"
		e.Tickets = append(e.Tickets, spec.Ticket{ID: "02", Slug: "merge", Opts: opts})
		return e
	}
	sc.Epics = []spec.Epic{
		// First: the fake gh seeding reads the first epic.
		one("has-pr", finished),
		one(tickets.OneOffsEpic, open),
		{Project: project, Name: "a-map"},
		one("a-backlog", open),
		{Project: project, Name: "an-initiative"},
		one("a-draft", open),
		one("a-merged", finished),
		one("running", open),
		merging("merge-open", open),
		merging("merge-claimed", servertest.TicketOpts{Status: "claimed", ClaimedAt: stamp}),
	}
	sc.EpicMeta = map[string]string{
		addr("has-pr"):            done + "pr_number: 412\npr_url: " + spec.PRFlowURL + "\n",
		addr(tickets.OneOffsEpic): "status: open\n",
		addr("a-map"):             "status: open\nkind: map\n",
		addr("a-backlog"):         "status: open\nkind: backlog\n",
		addr("an-initiative"):     "status: open\nkind: initiative\n",
		addr("a-draft"):           "status: draft\n",
		addr("a-merged"):          done + "merged_at: " + stamp + "\n",
		addr("running"):           "status: open\n",
		addr("merge-open"):        done,
		addr("merge-claimed"):     done,
	}
	sc.FakeGH.State.PRs[0].Head = "has-pr"
	sc.GitSetup = func(git spec.Git, repo string) error {
		for _, name := range []string{"has-pr", "running", "merge-open", "merge-claimed"} {
			if err := spec.CommitOnBranch(git, repo, name, name+".txt", name); err != nil {
				return err
			}
		}
		return nil
	}
	sc.Queue = []string{addr("running")}
	sc.Hold = true
	return sc
}

// MergedPR is an epic whose PR is merged on GitHub and stamped merged, with the
// activity its PR card lists.
func MergedPR() spec.Scenario {
	sc := spec.PRFlowReady()
	sc.FakeGH.State.PRs[0] = merged(sc.FakeGH.State.PRs[0])
	sc.EpicMeta[addr(spec.PRFlowEpic)] += "merged_at: " + stamp + "\n"
	sc.FakeGH.Activity = []prflow.Entry{
		{Time: ago(30 * time.Minute), Kind: prflow.KindPROpened},
		{Time: ago(20 * time.Minute), Kind: prflow.KindMarkedReady},
		{Time: ago(10 * time.Minute), Kind: prflow.KindPRMerged},
	}
	return sc
}

func merged(p ghfake.PR) ghfake.PR {
	p.State = "MERGED"
	return p
}
