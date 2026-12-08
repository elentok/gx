package ticketgit

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/slicelookup"
)

// ErrTrunkMissing is the one error every caller reports when trunk can't be
// used: it is not a valid branch name or has no local branch.
type ErrTrunkMissing struct {
	Project         string // empty for a repo no project registers
	Repo            string
	Trunk           string
	FromProjectFile bool // false when the trunk was detected from the repo
	Invalid         bool // not a valid branch name
	RemoteOnly      bool // origin/<trunk> exists, the local branch doesn't
}

func (e *ErrTrunkMissing) Error() string {
	subject := fmt.Sprintf("project %q", e.Project)
	if e.Project == "" {
		subject = "repo " + e.Repo
	}
	source := fmt.Sprintf("trunk %q from project.json", e.Trunk)
	if !e.FromProjectFile {
		source = fmt.Sprintf("detected trunk %q", e.Trunk)
	}
	problem := "is not a local branch"
	if e.Invalid {
		problem = "is not a valid branch name"
	}
	msg := fmt.Sprintf("%s: %s %s", subject, source, problem)
	if e.RemoteOnly {
		msg += fmt.Sprintf("; create it with %q", "git branch "+e.Trunk+" origin/"+e.Trunk)
	}
	switch {
	case e.Project == "":
		msg += `; run "gx project add ." then set "trunk" in its project.json`
	case !e.FromProjectFile:
		msg += `; set "trunk" in project.json`
	}
	return msg
}

// Trunk resolves projectDir's trunk in repoRoot: project.json's trunk, else
// (also with no project.json) the repo's detected default. project.json is read
// on every call, never cached, so an edit applies at once; a detected value is never written back.
// The git reads are cached on the ref files they depend on (trunk_cache.go),
// so a repo edit applies at once too.
func Trunk(projectDir, repoRoot string) (string, error) {
	pf, err := config.ReadProjectFile(projectDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("resolve trunk: %w", err)
	}
	if pf.Trunk != nil && *pf.Trunk != "" {
		return checkTrunk(&ErrTrunkMissing{Project: tickets.ProjectName(projectDir), Repo: repoRoot, Trunk: *pf.Trunk, FromProjectFile: true})
	}
	return checkTrunk(&ErrTrunkMissing{Project: tickets.ProjectName(projectDir), Repo: repoRoot, Trunk: remoteDefaultBranch(repoRoot)})
}

// TrunkIn resolves the trunk of dir's repo, finding its project in the ticket
// store at storePath. A repo no project registers uses its detected default,
// still existence-checked.
func TrunkIn(storePath, dir string) (string, error) {
	repo, err := git.FindRepo(dir)
	if err != nil {
		return "", fmt.Errorf("not inside a git repo: %w", err)
	}
	return trunkIn(storePath, repo.Root)
}

// OpenRepoIn is FindRepo with Trunk set from the resolver. A resolver error
// still returns a usable Repo, with an empty Trunk, so callers that can
// degrade keep it; only a FindRepo failure returns no Repo.
func OpenRepoIn(storePath, dir string) (*git.Repo, error) {
	repo, err := git.FindRepo(dir)
	if err != nil {
		return nil, err
	}
	repo.Trunk, err = trunkIn(storePath, repo.Root)
	return repo, err
}

// OpenRepoDirs is OpenRepoIn with the store path read from the config dirs
// holds.
func OpenRepoDirs(dirs config.Dirs, dir string) (*git.Repo, error) {
	cfg, err := dirs.Load()
	if err != nil {
		repo, ferr := git.FindRepo(dir)
		if ferr != nil {
			return nil, ferr
		}
		return repo, err
	}
	return OpenRepoIn(cfg.TicketStore.Path, dir)
}

func trunkIn(storePath, repoRoot string) (string, error) {
	projectDir, err := tickets.ProjectDir(storePath, repoRoot)
	if errors.Is(err, tickets.ErrNoProject) {
		return checkTrunk(&ErrTrunkMissing{Repo: repoRoot, Trunk: remoteDefaultBranch(repoRoot)})
	}
	if err != nil {
		return "", err
	}
	return Trunk(projectDir, repoRoot)
}

// checkTrunk returns candidate.Trunk when it names an existing local branch,
// else candidate itself filled in as the error.
func checkTrunk(candidate *ErrTrunkMissing) (string, error) {
	trunk := candidate.Trunk
	if !validBranchName(trunk) {
		candidate.Invalid = true
		return "", candidate
	}
	if refExists(candidate.Repo, "refs/heads/"+trunk) {
		return trunk, nil
	}
	candidate.RemoteOnly = refExists(candidate.Repo, "refs/remotes/origin/"+trunk)
	return "", candidate
}

// ProjectRepoRoot is the root of the project's registered repo, or "" when the
// project has none or the repo is gone.
func ProjectRepoRoot(storePath, project string) string {
	projectDir, err := tickets.ProjectDirByName(storePath, project)
	if err != nil {
		return ""
	}
	pf, err := config.ReadProjectFile(projectDir)
	if err != nil || pf.Repo == nil {
		return ""
	}
	repo, err := git.FindRepo(*pf.Repo)
	if err != nil {
		return ""
	}
	return repo.Root
}

// BranchExists reports whether repo has a local branch of that name. It is
// cached on the ref files, so a listing can ask once per epic.
func BranchExists(repo, branch string) bool {
	return refExists(repo, "refs/heads/"+branch)
}

// PlainFolder is the folder of a "vcs: none" project such as scratch, or "" when
// the project has a VCS or the folder is gone.
func PlainFolder(pf config.ProjectFile) string {
	if pf.VCS == nil || *pf.VCS != config.VCSNone || pf.Repo == nil {
		return ""
	}
	if info, err := os.Stat(*pf.Repo); err != nil || !info.IsDir() {
		return ""
	}
	return *pf.Repo
}

// TrunkCheckout is the directory a design session runs in: the repo root of a
// normal repo, or the worktree with trunk checked out in a bare one. A "vcs: none"
// project has no trunk, so it is the project's folder. It is empty
// when the project, its repo, its trunk or the trunk's worktree is missing, so
// callers fall back to asking.
func TrunkCheckout(storePath, project string) string {
	projectDir, err := tickets.ProjectDirByName(storePath, project)
	if err != nil {
		return ""
	}
	pf, err := config.ReadProjectFile(projectDir)
	if err != nil || pf.Repo == nil {
		return ""
	}
	if dir := PlainFolder(pf); dir != "" {
		return dir
	}
	repo, err := git.FindRepo(*pf.Repo)
	if err != nil {
		return ""
	}
	if !repo.IsBare {
		return repo.Root
	}
	trunk, err := Trunk(projectDir, repo.Root)
	if err != nil {
		return ""
	}
	wts, err := git.ListWorktrees(*repo)
	if err != nil {
		return ""
	}
	for _, wt := range wts {
		if !wt.IsBare && wt.Branch == trunk {
			return wt.Path
		}
	}
	return ""
}

// EpicSpecPath names the spec of the epic at epicPath, or "" when there is
// none. A repo spec (docs/specs/<epic>.md, or <map>.md for a <map>-impl epic)
// is named repo-relative, the epic's own spec.md by its store path.
func EpicSpecPath(epicPath string) string {
	epic := filepath.Base(epicPath)
	projectDir := filepath.Dir(epicPath)
	store := filepath.Dir(projectDir)

	if checkout := TrunkCheckout(store, filepath.Base(projectDir)); checkout != "" {
		slugs := []string{epic}
		// A spec path is best effort: an unreadable project reads as no Design.
		if design, ok, _ := slicelookup.DesignOf(projectDir, epic); ok {
			slugs = append(slugs, design)
		}
		for _, slug := range slugs {
			rel := filepath.Join("docs", "specs", slug+".md")
			if fileExists(filepath.Join(checkout, rel)) {
				return rel
			}
		}
	}
	if own := filepath.Join(epicPath, "spec.md"); fileExists(own) {
		return own
	}
	return ""
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
