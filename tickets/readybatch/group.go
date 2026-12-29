// Package readybatch decides which ticket of the open Ready epic a ready
// follow-up joins, so one implementer builds related follow-ups together.
package readybatch

import (
	"path"
	"slices"
	"sort"
	"time"
)

// Follow is the ready follow-up to place.
type Follow struct {
	// Cause is the address of the older ready ticket the Judge named as having
	// the same cause; empty for none.
	Cause   string
	Files   []string
	Work    int
	Harness string
}

// Limits are the effective Fix batch settings.
type Limits struct {
	MaxFollowUps int
	MaxWork      int
}

// Candidate is an unbuilt ticket of the open Ready epic.
type Candidate struct {
	// Addresses are the ticket's own address and those of its follow-ups.
	Addresses []string
	Created   time.Time
	FollowUps int
	Work      int
	Harness   string
	Files     []string
	// NoJoin marks a ticket that takes no other follow-up: a part of a chained
	// split, or one that is no longer open.
	NoJoin bool
}

// Choose returns the index in cands of the ticket f joins, or false for a new
// ticket. The ticket with the same cause is tried first, then tickets that
// share a file, then tickets that share a folder, then tickets with a file in a
// neighbouring folder, oldest first in each step.
func Choose(f Follow, lim Limits, cands []Candidate) (int, bool) {
	order := make([]int, len(cands))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return cands[order[a]].Created.Before(cands[order[b]].Created) })

	sameCause := func(c Candidate) bool { return f.Cause != "" && slices.Contains(c.Addresses, f.Cause) }
	file := func(s string) string { return s }
	sameFile := func(c Candidate) bool { return shares(f.Files, c.Files, file, file) }
	sameFolder := func(c Candidate) bool { return shares(f.Files, c.Files, folder, folder) }
	// Siblings share a parent; otherwise one folder is the other's parent.
	neighbour := func(c Candidate) bool {
		return shares(f.Files, c.Files, parent, parent) ||
			shares(f.Files, c.Files, parent, folder) ||
			shares(f.Files, c.Files, folder, parent)
	}

	for _, related := range []func(Candidate) bool{sameCause, sameFile, sameFolder, neighbour} {
		for _, i := range order {
			c := cands[i]
			if !related(c) || !fits(f, lim, c) {
				continue
			}
			// A shared or neighbouring folder alone does not make a newer ticket
			// block this one.
			blocked := false
			for _, j := range order {
				o := cands[j]
				if j != i && o.Created.After(c.Created) && (sameCause(o) || sameFile(o)) {
					blocked = true
					break
				}
			}
			if !blocked {
				return i, true
			}
		}
	}
	return 0, false
}

func fits(f Follow, lim Limits, c Candidate) bool {
	return !c.NoJoin && c.Harness == f.Harness &&
		c.FollowUps+1 <= lim.MaxFollowUps && c.Work+f.Work <= lim.MaxWork
}

// folder is a file's folder; a file in the repo root has none to share.
func folder(file string) string {
	if d := path.Dir(file); d != "." {
		return d
	}
	return ""
}

// parent is the direct parent of a file's folder, never the repo root.
func parent(file string) string { return folder(folder(file)) }

// shares reports whether some file of a and some file of b have the same key;
// an empty key matches nothing.
func shares(a, b []string, keyA, keyB func(string) string) bool {
	for _, x := range a {
		kx := keyA(x)
		if kx == "" {
			continue
		}
		for _, y := range b {
			if keyB(y) == kx {
				return true
			}
		}
	}
	return false
}
