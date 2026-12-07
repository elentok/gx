package epicname

import (
	"errors"
	"fmt"

	"github.com/elentok/gx/tickets"
	sliceslist "github.com/elentok/gx/tickets/slices"
	"github.com/elentok/gx/tickets/ticketgit"
)

// Design is what SliceNames needs to know about a Design.
type Design struct {
	Name   string
	Branch string
	// Listed is the Design's `slices:` list: the Slices its own publish created.
	Listed []sliceslist.Entry
}

// SliceNames is the epic name of each of the n Slices of a draft of d. A listed
// Slice keeps its name unchecked. It never suggests a name for a refused one.
func SliceNames(projectDir, project string, d Design, n int) ([]string, error) {
	archived, err := tickets.ArchivedEpicNames(projectDir)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, n)
	last := 0
	for _, e := range d.Listed[:min(n, len(d.Listed))] {
		names = append(names, e.Epic)
		last = max(last, sliceslist.Number(d.Name, e.Epic))
	}
	if n == 1 && len(names) == 0 {
		name := sliceslist.FirstEpic(d.Name)
		// A cause a person can free refuses, even when another cause holds the
		// name too. takenIn alone would report only the first.
		why, err := freeable(projectDir, name)
		if err != nil {
			return nil, err
		}
		if why != "" {
			return nil, errors.New(why)
		}
		if why, err = takenIn(projectDir, project, name, archived, Except{}); err != nil {
			return nil, err
		}
		if why == "" {
			return []string{name}, nil
		}
	}
	for len(names) < n {
		last++
		if last > maxSuffix {
			return nil, fmt.Errorf("no free Slice name up to %s", sliceslist.NumberedEpic(d.Name, maxSuffix))
		}
		name := sliceslist.NumberedEpic(d.Name, last)
		why, err := sliceTakenIn(projectDir, project, d, name, archived)
		if err != nil {
			return nil, err
		}
		if why == "" {
			names = append(names, name)
		}
	}
	return names, nil
}

// SliceTaken is Taken for a Slice of d, whose name is also taken when its
// branch exists.
func SliceTaken(projectDir, project string, d Design, name string) (string, error) {
	archived, err := tickets.ArchivedEpicNames(projectDir)
	if err != nil {
		return "", err
	}
	return sliceTakenIn(projectDir, project, d, name, archived)
}

func sliceTakenIn(projectDir, project string, d Design, name string, archived map[string]bool) (string, error) {
	why, err := takenIn(projectDir, project, name, archived, Except{})
	if err != nil || why != "" {
		return why, err
	}
	branch := sliceslist.BranchFor(d.Name, d.Branch, name)
	if repo := repoRoot(projectDir); repo != "" && ticketgit.BranchExists(repo, branch) {
		return fmt.Sprintf("epic name %q is taken: branch %q exists in %s", name, branch, repo), nil
	}
	return "", nil
}
