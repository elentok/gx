// Package epicname is the rule for which names a new epic may take. Every
// command that creates an epic uses it, so the rule lives in one place.
package epicname

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
	"github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/promotecopy"
	"github.com/elentok/gx/tickets/ticketgit"
)

// maxSuffix bounds Next's search: base, base-2 … base-N.
const maxSuffix = 99

// Taken says why name can't be a new epic of the project at projectDir, or ""
// when it is free. A name is taken when an unfinished promote holds it
// (promotecopy.Held), when its epic directory exists, when an
// archived epic has it, when the project's repo has a branch of that name, or
// when trunk has a commit whose Ralph-Loop-Ticket trailer names it. The last
// three outlive a merged epic's directory: reusing the name would give new
// tickets the addresses of merged ones, and the merge check would read the old
// trailers as theirs. A project with no repo, or a repo whose trunk can't be
// resolved, skips the git checks.
func Taken(projectDir, project, name string) (string, error) {
	archived, err := tickets.ArchivedEpicNames(projectDir)
	if err != nil {
		return "", err
	}
	return takenIn(projectDir, project, name, archived, Except{})
}

// Except names what TakenExcept leaves out of the check.
type Except struct {
	// Copy is the saved copy whose names count as free.
	Copy string
	// Folder is an epic folder that does not take its name.
	Folder string
	// Branch is a branch that does not take its name.
	Branch string
}

// TakenExcept is Taken for a promote, which holds its own names.
func TakenExcept(projectDir, project, name string, except Except) (string, error) {
	archived, err := tickets.ArchivedEpicNames(projectDir)
	if err != nil {
		return "", err
	}
	return takenIn(projectDir, project, name, archived, except)
}

// takenIn is Taken with the archived epic names already read.
func takenIn(projectDir, project, name string, archived map[string]bool, except Except) (string, error) {
	if why, err := held(projectDir, name, except); err != nil || why != "" {
		return why, err
	}
	if archived[name] {
		return fmt.Sprintf("epic %q already exists in the archive; to reuse it run `gx server epics unarchive %s:%s`", name, project, name), nil
	}
	repo := repoRoot(projectDir)
	if repo == "" {
		return "", nil
	}
	if name != except.Branch {
		if why := branchHeld(repo, name, name); why != "" {
			return why, nil
		}
	}
	trunk, err := ticketgit.Trunk(projectDir, repo)
	if err != nil {
		return "", nil
	}
	sha, err := history.TrailerPrefixCommit(repo, trunk, merge.TicketTrailerKey, project+":"+name+"/", name+"/")
	if err != nil {
		return "", err
	}
	if sha != "" {
		return fmt.Sprintf("epic name %q was used before: %s has its merged tickets (commit %.9s)", name, trunk, sha), nil
	}
	return "", nil
}

// held says why an unfinished promote or an epic directory holds name, or "".
func held(projectDir, name string, except Except) (string, error) {
	// First: a half-done promote may have made the epic, and the copy is the news.
	if why, err := promotecopy.Held(projectDir, name, except.Copy); err != nil || why != "" {
		return why, err
	}
	if name != except.Folder {
		if _, err := os.Stat(filepath.Join(projectDir, name)); err == nil {
			return fmt.Sprintf("epic %q already exists", name), nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
	}
	return "", nil
}

// freeable is Taken narrowed to the causes a person can free: held, plus any of
// the branches.
func freeable(projectDir, name string, branches ...string) (string, error) {
	why, err := held(projectDir, name, Except{})
	if err != nil || why != "" {
		return why, err
	}
	if repo := repoRoot(projectDir); repo != "" {
		for _, branch := range branches {
			if why := branchHeld(repo, name, branch); why != "" {
				return why, nil
			}
		}
	}
	return "", nil
}

// repoRoot is the root of the project's repo, or "" when it has none.
func repoRoot(projectDir string) string {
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

// branchHeld says that branch takes the epic name, or "" when it doesn't exist.
func branchHeld(repo, name, branch string) string {
	if !ticketgit.BranchExists(repo, branch) {
		return ""
	}
	return fmt.Sprintf("epic name %q is taken: branch %q exists in %s", name, branch, repo)
}

// Refuse is Taken as an error, naming the next free name.
func Refuse(projectDir, project, name string) error {
	why, err := Taken(projectDir, project, name)
	if err != nil || why == "" {
		return err
	}
	if next, err := Next(projectDir, project, name); err == nil {
		why += fmt.Sprintf("; pick another name, such as %q", next)
	}
	return errors.New(why)
}

// Next returns base when it is free, else the first free base-N for N from 2 up
// to maxSuffix.
func Next(projectDir, project, base string) (string, error) {
	archived, err := tickets.ArchivedEpicNames(projectDir)
	if err != nil {
		return "", err
	}
	for n := 1; n <= maxSuffix; n++ {
		name := base
		if n > 1 {
			name = base + "-" + strconv.Itoa(n)
		}
		why, err := takenIn(projectDir, project, name, archived, Except{})
		if err != nil {
			return "", err
		}
		if why == "" {
			return name, nil
		}
	}
	return "", fmt.Errorf("no free epic name from %s to %s-%d", base, base, maxSuffix)
}
