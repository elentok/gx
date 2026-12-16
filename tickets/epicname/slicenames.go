package epicname

import (
	"errors"
	"fmt"
	"slices"

	"github.com/elentok/gx/tickets"
	sliceslist "github.com/elentok/gx/tickets/slices"
)

// Design is what SliceNames needs to know about a Design.
type Design struct {
	Name   string
	Branch string
	// Listed is the Design's `slices:` list: the Slices its own publish created.
	Listed []sliceslist.Entry
}

// SliceNames is the epic name of each Slice of a draft of d, given the plan's
// Slice titles. A listed Slice keeps its name unchecked: a titled one goes to
// the plan Slice of that title, an untitled one to the plan Slice at its list
// position. A listed title that no plan Slice has is refused. It never
// suggests a name for a refused one.
func SliceNames(projectDir, project string, d Design, titles []string) ([]string, error) {
	archived, err := tickets.ArchivedEpicNames(projectDir)
	if err != nil {
		return nil, err
	}
	n := len(titles)
	names := make([]string, n)
	last := 0
	for _, e := range d.Listed {
		last = max(last, sliceslist.Number(d.Name, e.Epic))
		if e.Title == "" {
			continue
		}
		i := slices.IndexFunc(titles, func(t string) bool { return t == e.Title })
		for i >= 0 && names[i] != "" {
			j := slices.Index(titles[i+1:], e.Title)
			if j < 0 {
				i = -1
			} else {
				i += 1 + j
			}
		}
		if i < 0 {
			return nil, fmt.Errorf("the plan has no Slice titled %q, which Design %s lists as epic %s: give a plan Slice that title", e.Title, d.Name, e.Epic)
		}
		names[i] = e.Epic
	}
	for i, e := range d.Listed {
		if e.Title == "" && i < n && names[i] == "" {
			names[i] = e.Epic
		}
	}
	if n == 1 && len(d.Listed) == 0 {
		name := sliceslist.FirstEpic(d.Name)
		// A cause a person can free refuses, even when another cause holds the
		// name too. takenIn alone would report only the first.
		why, err := freeable(projectDir, name, name, sliceslist.BranchFor(d.Name, d.Branch, name))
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
	for i := range names {
		if names[i] != "" {
			continue
		}
		for names[i] == "" {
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
				names[i] = name
			}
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
	if repo := repoRoot(projectDir); repo != "" {
		return branchHeld(repo, name, sliceslist.BranchFor(d.Name, d.Branch, name)), nil
	}
	return "", nil
}
