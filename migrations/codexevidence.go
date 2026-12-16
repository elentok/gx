package migrations

import (
	"path/filepath"
	"strings"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/spendcollect"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tokenledger"
)

// CodexEvidence maps the root thread id of each gx Codex session the projects
// at roots record to its group. A session whose data names no group is left
// out, so its rollout stays Other until later evidence shows up.
func CodexEvidence(dirs config.Dirs, roots []string) (map[string]string, error) {
	groups, _ := codexEvidence(dirs, roots)
	return groups, nil
}

// CodexSpendEvidence is CodexEvidence plus the project half: the gx project of
// each Codex session the projects at roots record, and the checkout lookup for
// a rollout outside gx. It walks the projects once.
func CodexSpendEvidence(dirs config.Dirs, roots []string) (map[string]string, spendcollect.ProjectEvidence) {
	groups, projects := codexEvidence(dirs, roots)
	// A ticket store that cannot be read leaves the records without a step; the
	// next changed tick tries again.
	var c sliceCache
	_, steps, _ := c.get(ClaudeCollect{Dirs: dirs, Roots: roots})
	return groups, spendcollect.ProjectEvidence{Roots: projects, Checkout: CheckoutProjects(roots), Steps: steps}
}

func codexEvidence(dirs config.Dirs, roots []string) (groups, projects map[string]string) {
	groups, projects = map[string]string{}, map[string]string{}
	for _, root := range roots {
		if _, err := config.ReadProjectFile(root); err != nil {
			continue
		}
		attr, err := Attribute(dirs, root)
		if err != nil {
			// Another project's broken tickets must not fail this project's run.
			continue
		}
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
