// Package rebaselist lists the ticket branches a rebase onto main moves, for
// the rebase and for its confirm, so the two cannot diverge.
package rebaselist

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/wire/rebaseprogress"
	"github.com/elentok/gx/tickets"
)

// Source is the epic to list.
type Source struct {
	Root queue.RootRef
	// Repo is the project's repository, WorktreeDir where its worktrees are.
	Repo, WorktreeDir string
	Epics             []tickets.Epic
	Epic              tickets.Epic
}

// Branches lists every ticket of the epic. Dir is set only for one whose
// worktree and branch exist; a Waiting one is terminal and never moves.
func Branches(src Source) ([]deps.TicketBranch, error) {
	var out []deps.TicketBranch
	for _, t := range src.Epic.Tickets {
		parent, err := tickets.DeriveLeafBase(src.Root.Project, src.Epics, src.Root.Epic, t)
		if err != nil {
			return nil, fmt.Errorf("the base of ticket %s: %w", t.Identifier, err)
		}
		_, branch, wt := worktree.IterationIdentity(src.Root.Epic, t.Identifier, src.WorktreeDir)
		tb := deps.TicketBranch{ID: t.Identifier, Parent: parent, Waiting: t.IsTerminal()}
		if _, err := os.Stat(wt); err == nil && git.RefExists(src.Repo, "refs/heads/"+branch) {
			tb.Dir = wt
		}
		out = append(out, tb)
	}
	return out, nil
}

// Preview is what the "Rebase on main" confirm shows. The remote branch is read
// from origin itself: a tracking ref outlives a branch deleted there.
func Preview(src Source, running []runs.TrackedRun) (*rebaseprogress.RebasePreview, error) {
	branches, err := Branches(src)
	if err != nil {
		return nil, err
	}
	// A settling run is mid-merge; the rebase waits for it and stops nothing.
	live := map[string]bool{}
	for _, t := range running {
		if t.Root == src.Root.String() && !t.Settling {
			live[t.Address] = true
		}
	}
	out := &rebaseprogress.RebasePreview{PRURL: src.Epic.PRURL}
	// Branches keeps the order of the epic's tickets.
	for i, b := range branches {
		address := tickets.Address{Project: src.Root.Project, Epic: src.Root.Epic, ID: b.ID}
		title, isLive := src.Epic.Tickets[i].Title, live[address.String()]
		switch {
		case b.Dir != "" && !b.Waiting:
			out.Tickets = append(out.Tickets, rebaseprogress.RebaseTicket{ID: b.ID, Title: title, Running: isLive})
		case isLive:
			out.Agents = append(out.Agents, rebaseprogress.RebaseAgent{ID: b.ID, Title: title})
		}
	}
	out.RemoteBranch, err = onOrigin(src.Repo, src.Root.Epic)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// onOrigin is false for a repo with no origin, which ls-remote would fail on.
func onOrigin(repo, branch string) (bool, error) {
	remotes, _, err := git.Run(repo, nil, "remote")
	if err != nil || !slices.Contains(strings.Fields(remotes), "origin") {
		return false, err
	}
	tip, err := git.RemoteBranchTip(repo, "origin", branch)
	return tip != "", err
}
