package diff

import (
	"cmp"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/rangediff"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/diffwire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketgit"
)

// SessionRef is what the Worktree route needs of a chat.
type SessionRef struct {
	Dir string
	// Name is the chat's name; may be empty.
	Name string
	// NoDiff is true for a session whose entity gets no Show diff: one that runs
	// a Flow (a Design or Triage session), or a builder session.
	NoDiff bool
	// RunTicket is the address of the ticket a Queue agent is running; empty
	// for every other chat.
	RunTicket string
}

// Worktree serves GET /v1/diff/worktree?project=&target=<kind>:<id>.
// A target with nothing to show is a 200 with a Reason, never an error.
func (d *Diff) Worktree(w http.ResponseWriter, r *http.Request) {
	project, repo, ok := d.repoDir(w, r)
	if !ok {
		return
	}
	target := r.URL.Query().Get("target")
	kind, id, found := strings.Cut(target, ":")
	if !found || id == "" {
		http.Error(w, "target must be <kind>:<id>", http.StatusBadRequest)
		return
	}
	targetLabel := d.targetLabel(kind, id)
	tg, reason := d.resolveTarget(project, repo, kind, id)
	if reason == "" && !sameRepo(repo, tg.dir) {
		reason = diffwire.DiffNoWorktree
	}
	if reason != "" {
		wire.WriteJSON(w, diffwire.DiffWorktree{Reason: reason, TargetLabel: targetLabel})
		return
	}
	out, err := d.snapshot(project, repo, tg)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	out.TargetLabel = targetLabel
	wire.WriteJSON(w, out)
}

// targetLabel is the name the page shows for a target: a chat's name, else the id.
// A Design's id is its map name and a ticket's id is its address.
func (d *Diff) targetLabel(kind, id string) string {
	if kind == "chat" {
		if ref, ok := d.Session(id); ok {
			// A Queue agent is named by the ticket it works on.
			if ref.RunTicket != "" {
				return ref.RunTicket
			}
			if ref.Name != "" {
				return ref.Name
			}
		}
	}
	return id
}

// target is a resolved worktree. baseName is what the base is labelled by. An
// empty base means the trunk merge-base, labelled by the trunk.
type target struct {
	dir, base, baseName string
}

// resolveTarget is the worktree of a target, or the reason it has none.
func (d *Diff) resolveTarget(project, repo, kind, id string) (target, string) {
	switch kind {
	case "chat":
		ref, ok := d.Session(id)
		switch {
		case !ok:
			return target{}, diffwire.DiffNoWorktree
		case ref.RunTicket != "":
			return d.ticketTarget(project, repo, ref.RunTicket, true)
		case ref.Dir == "":
			return target{}, diffwire.DiffNoWorktree
		case ref.NoDiff:
			return target{}, diffwire.DiffNoDiff
		}
		return target{dir: ref.Dir}, ""
	case "design":
		p, err := d.DesignWorktree(project, id)
		if err != nil || p == "" {
			return target{}, diffwire.DiffNoWorktree
		}
		return target{dir: p}, ""
	case "ticket":
		return d.ticketTarget(project, repo, id, false)
	}
	return target{}, diffwire.DiffNoDiff
}

// ticketTarget is the iteration worktree of a claimed or paused ticket. A
// tracked run supplies the base it branched from. Without one, a paused ticket
// derives it (a Queue agent, which needs a run, does not).
func (d *Diff) ticketTarget(project, repo, address string, needRun bool) (target, string) {
	none := target{}
	addr, err := tickets.ParseAddress(address, tickets.AddressContext{Project: project})
	if err != nil || addr.Project != project {
		return none, diffwire.DiffNoWorktree
	}
	epics, err := d.Epics(project)
	if err != nil {
		return none, diffwire.DiffNoWorktree
	}
	epic, tk := findTicket(epics, addr)
	if tk.Path == "" {
		return none, diffwire.DiffNoWorktree
	}
	dir, ok := worktree.LiveIterationPath(d.WorktreeDir, project, addr.Epic, tk.Identifier, schema.Status(tk.Status))
	if !ok {
		return none, diffwire.DiffNoWorktree
	}
	// A stacked ticket is labelled by its blocker, an unstacked one by the feature branch.
	blocker, blockerBranch := stackedOn(project, epics, epic, tk)
	if base, ok := d.Run(addr.String()); ok && base != "" {
		return target{dir: dir, base: base, baseName: cmp.Or(blocker, addr.Epic)}, ""
	}
	if needRun || !sameRepo(repo, dir) {
		return none, diffwire.DiffNoWorktree
	}
	if blockerBranch != "" {
		if base, err := git.MergeBase(dir, "HEAD", blockerBranch); err == nil {
			return target{dir: dir, base: base, baseName: blocker}, ""
		}
	}
	base, err := git.MergeBase(dir, "HEAD", addr.Epic)
	if err != nil {
		return none, diffwire.DiffNoWorktree
	}
	return target{dir: dir, base: base, baseName: addr.Epic}, ""
}

// findTicket is addr's epic and ticket; a ticket with no Path was not found.
func findTicket(epics []tickets.Epic, addr tickets.Address) (epic tickets.Epic, tk tickets.Ticket) {
	for _, e := range epics {
		if e.Name != addr.Epic {
			continue
		}
		epic = e
		for _, c := range e.Tickets {
			if c.Identifier == addr.ID {
				tk = c
			}
		}
	}
	return epic, tk
}

// stackedOn is the address and iteration branch of the blocker tk is stacked on,
// both empty for an unstacked ticket.
func stackedOn(project string, epics []tickets.Epic, epic tickets.Epic, tk tickets.Ticket) (address, branch string) {
	leaf, _ := tickets.DeriveLeafBase(project, epics, epic.Name, tk)
	if leaf == "" {
		return "", ""
	}
	for _, c := range epic.Tickets {
		if c.Identifier == leaf {
			address = tickets.Address{Project: project, Epic: epic.Name, ID: leaf}.String()
			branch = worktree.IterationBranch(epic.Name, leaf)
		}
	}
	return address, branch
}

func short(sha string) string { return sha[:min(7, len(sha))] }

// sameRepo reports whether dir is a live checkout sharing repo's object store,
// where the snapshot objects would be found.
func sameRepo(repo, dir string) bool {
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return false
	}
	_, want, err := git.GitDirs(repo)
	if err != nil {
		return false
	}
	_, got, err := git.GitDirs(dir)
	if err != nil {
		return false
	}
	return realPath(want) == realPath(got)
}

func realPath(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}

// currentBranch is dir's branch, or "" on a detached HEAD: git prints "HEAD" or
// the lookup fails.
func currentBranch(dir string) string {
	branch, err := git.CurrentBranch(dir)
	if err != nil || branch == "HEAD" {
		return ""
	}
	return branch
}

func (d *Diff) snapshot(project, repo string, tg target) (diffwire.DiffWorktree, error) {
	dir, base, baseName := tg.dir, tg.base, tg.baseName
	if base == "" {
		projectDir, err := tickets.ProjectDirByName(d.TicketStore, project)
		if err != nil {
			return diffwire.DiffWorktree{}, err
		}
		trunk, err := ticketgit.Trunk(projectDir, repo)
		if err != nil {
			return diffwire.DiffWorktree{}, err
		}
		if base, err = git.MergeBase(dir, "HEAD", trunk); err != nil {
			return diffwire.DiffWorktree{}, err
		}
		baseName = trunk
	}
	head, err := git.RevParse(dir, "HEAD")
	if err != nil {
		return diffwire.DiffWorktree{}, err
	}
	snap, err := rangediff.SnapshotWorktree(dir)
	if err != nil {
		return diffwire.DiffWorktree{}, err
	}
	return diffwire.DiffWorktree{
		Branch: currentBranch(dir), BaseSHA: base, BaseLabel: baseName + "@" + short(base), HeadSHA: head,
		SnapshotSHA: snap.SHA, Uncommitted: snap.Dirty, LeftOut: snap.LeftOut,
	}, nil
}
