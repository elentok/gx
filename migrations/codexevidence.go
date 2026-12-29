package migrations

import (
	"log/slog"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/spendcollect"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tokenledger"
)

// CodexSpendEvidence returns the map of the root thread id of each gx Codex
// session the projects at roots record to its group, and the project evidence:
// the gx project of each such session and the checkout lookup for a rollout
// outside gx. It walks the projects once. A session whose data names no group
// is left out, so its rollout stays Other until later evidence shows up.
func CodexSpendEvidence(dirs config.Dirs, roots []string) (map[string]string, spendcollect.ProjectEvidence) {
	return codexSpendEvidence(dirs, roots, newEvidenceRun(nil))
}

// CodexSpendEvidence is the package function reading through the cache, which
// the caller has just Refreshed.
func (e *EvidenceCache) CodexSpendEvidence(dirs config.Dirs, roots []string) (map[string]string, spendcollect.ProjectEvidence) {
	return codexSpendEvidence(dirs, roots, &evidenceRun{cache: e, current: true})
}

// codexSpendEvidence is CodexSpendEvidence reading through run.
func codexSpendEvidence(dirs config.Dirs, roots []string, run *evidenceRun) (map[string]string, spendcollect.ProjectEvidence) {
	c := ClaudeCollect{Dirs: dirs, Roots: roots}
	groups, projects := codexEvidence(run.attributions(c))
	_, steps, err := run.sliceTickets(c)
	if err != nil {
		// Not returned: the records only lack a step, and the rest still counts.
		slog.Warn("Codex spend evidence has no Slice steps; the next tick retries", "err", err)
	}
	return groups, spendcollect.ProjectEvidence{Roots: projects, Checkout: CheckoutProjects(roots), Steps: steps}
}

func codexEvidence(attrs []Attributions) (groups, projects map[string]string) {
	groups, projects = map[string]string{}, map[string]string{}
	for _, attr := range attrs {
		for id, e := range attr.entries {
			if e.harness != string(harness.Codex) {
				continue
			}
			at := attr.Of(id)
			if at.Group != "" && at.Group != tokenledger.GroupOther {
				groups[id] = at.Group
			}
			if at.Project != "" {
				projects[id] = at.Project
			}
		}
	}
	return groups, projects
}

// CheckoutProjects returns a lookup from a working folder to the gx project
// whose checkout or worktree holds it, or "" when none does. A folder that is
// gone still resolves when it sits under a known checkout or worktree path;
// the folder's base name is never a guess. roots are the project directories
// of the ticket store.
func CheckoutProjects(roots []string) func(cwd string) string {
	type holder struct{ path, project string }
	var holders []holder
	for _, root := range roots {
		pf, err := config.ReadProjectFile(root)
		if err != nil || pf.Repo == nil || *pf.Repo == "" {
			continue
		}
		name := tickets.ProjectName(root)
		holders = append(holders, holder{filepath.Clean(*pf.Repo), name})
		repo, err := git.FindRepo(*pf.Repo)
		if err != nil {
			continue
		}
		holders = append(holders, holder{filepath.Clean(repo.LinkedWorktreeDir()), name})
		if wts, err := git.ListWorktrees(*repo); err == nil {
			for _, wt := range wts {
				holders = append(holders, holder{filepath.Clean(wt.Path), name})
			}
		}
	}
	return func(cwd string) string {
		cwd = filepath.Clean(cwd)
		best, project := 0, ""
		for _, h := range holders {
			if len(h.path) > best && (cwd == h.path || strings.HasPrefix(cwd, h.path+string(filepath.Separator))) {
				best, project = len(h.path), h.project
			}
		}
		return project
	}
}
