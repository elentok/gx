package tickets

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/mockapprovals"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/forkprogress"
	"github.com/elentok/gx/tickets/mockmisses"
	"github.com/elentok/gx/tickets/mockresults"
	"github.com/elentok/gx/tickets/schema"
)

// NoMockCheckFlag is add's flag that keeps a child from taking the original's
// unsettled mock states; the next child added takes them.
const NoMockCheckFlag = "no-mock-check"

// OpenDifferencesFlag is add's flag that makes the chain's one follow-on for
// the parent's open mock differences.
const OpenDifferencesFlag = "open-differences"

// forkParent is the ticket a fork add hands its mock states from.
type forkParent struct {
	projectDir, cwd string
	addr            tickets.Address
	path            string
	read            mockapprovals.ReadSource
}

// findForkParent resolves the parent of a fork add; nil, nil when it is not one
// ticket with an address.
func findForkParent(d Deps, epicPath, parent string) (*forkParent, error) {
	matches, err := filepath.Glob(filepath.Join(epicPath, "issues", parent+"-*.md"))
	if err != nil || len(matches) != 1 {
		return nil, err
	}
	abs, err := filepath.Abs(epicPath)
	if err != nil {
		return nil, err
	}
	addr, ok := tickets.AddressOfPath(matches[0], parent)
	if !ok {
		return nil, nil
	}
	getwd := d.Getwd
	if getwd == nil {
		getwd = os.Getwd
	}
	cwd, err := getwd()
	if err != nil {
		return nil, err
	}
	return &forkParent{filepath.Dir(abs), cwd, addr, matches[0], ticketref.LogReader(config.DirsFrom(d.Env.Env), cwd)}, nil
}

// refuseHandedStates fails when the fork body lists a mock state its parent
// handed to the mock review, which would start the chain again. It runs also
// with --no-mock-check.
func refuseHandedStates(d Deps, epicPath, parent, body string) error {
	fp, err := findForkParent(d, epicPath, parent)
	if err != nil || fp == nil {
		return err
	}
	raw, err := os.ReadFile(fp.path)
	if err != nil {
		return err
	}
	handed := mockresults.HandedToReview(string(raw))
	for _, u := range mockmisses.Units(fp.projectDir, body) {
		if handed[u.File+"|"+u.State] {
			return fmt.Errorf("the `## Mock check` section lists %s, %s, which ticket %s handed to the mock review: remove that line",
				u.File, u.State, parent)
		}
	}
	return nil
}

// forkLink is what a fork add found out before it made the child.
type forkLink struct {
	parent    *forkParent
	marker    forkprogress.Marker
	inherited []string
}

// refuseSecondFollowOn fails when the chain of parent (the ticket, its
// ancestors and its descendants) already holds a live open-differences
// follow-on.
func refuseSecondFollowOn(epicPath, parent string) error {
	files, err := filepath.Glob(filepath.Join(epicPath, "issues", "*.md"))
	if err != nil {
		return err
	}
	parents := map[string]string{}
	var followOns []string
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		t, err := schema.ParseTicketFromRaw(string(raw), f)
		if err != nil {
			continue
		}
		if t.Parent != nil {
			parents[string(t.ID)] = string(*t.Parent)
		}
		if t.Status != schema.StatusCancelled && forkprogress.Parse(string(raw)).OpenDifferences {
			followOns = append(followOns, string(t.ID))
		}
	}
	// below reports whether id is top or one of its descendants.
	below := func(id, top string) bool {
		for range len(parents) + 1 {
			if id == top {
				return true
			}
			id = parents[id]
		}
		return false
	}
	for _, id := range followOns {
		if below(id, parent) || below(parent, id) {
			return fmt.Errorf("this chain already has an open-differences follow-on (%s): finish and leave the differences for the mock review", id)
		}
	}
	return nil
}

// checkForkProgress refuses a fork add whose parent checked none of the states
// it inherited (see forkprogress.Check). With openDifferences the child takes
// the states with open differences, and a chain gets one such child. It runs
// before the child exists, so a refusal creates nothing.
func checkForkProgress(d Deps, epicPath, parent, body string, openDifferences bool) (*forkLink, error) {
	if openDifferences {
		if err := refuseSecondFollowOn(epicPath, parent); err != nil {
			return nil, err
		}
	}
	noOpen := fmt.Errorf("--%s: ticket %s has no mock state with an open difference", OpenDifferencesFlag, parent)
	fp, err := findForkParent(d, epicPath, parent)
	if err != nil {
		return nil, err
	}
	if fp == nil {
		if openDifferences {
			return nil, noOpen
		}
		return nil, nil
	}
	raw, err := os.ReadFile(fp.path)
	if err != nil {
		return nil, err
	}
	unsettled, err := mockapprovals.UnsettledKeys(fp.projectDir, fp.cwd, fp.addr.String(), fp.path, fp.read)
	if err != nil {
		return nil, err
	}
	marker, err := forkprogress.Check(forkprogress.Input{
		Addr: fp.addr.String(), Parent: forkprogress.Parse(string(raw)), Unsettled: unsettled, Body: body,
	})
	if err != nil {
		return nil, err
	}
	link := &forkLink{parent: fp, marker: marker, inherited: unsettled}
	if openDifferences {
		link.marker.OpenDifferences = true
		if link.inherited, err = mockapprovals.OpenDifferenceKeys(fp.projectDir, fp.cwd, fp.addr.String(), fp.path, fp.read); err != nil {
			return nil, err
		}
		if len(link.inherited) == 0 {
			return nil, noOpen
		}
	}
	return link, nil
}

// copyMockStates hands the unsettled mock states of the parent to the child just
// added at childPath, and records the fork progress marker on a child that got
// some. A parent with no mock states gives nothing.
func copyMockStates(link *forkLink, childPath string) error {
	if link == nil {
		return nil
	}
	fp := link.parent
	childID, _, _ := strings.Cut(filepath.Base(childPath), "-")
	childAddr, ok := tickets.AddressOfPath(childPath, childID)
	if !ok {
		return nil
	}
	move := mockapprovals.Fork
	if link.marker.OpenDifferences {
		move = mockapprovals.ForkOpenDifferences
	}
	if err := move(fp.projectDir, fp.cwd, fp.addr.String(), fp.path, childAddr.String(), childPath, fp.read); err != nil {
		return err
	}
	if len(link.inherited) == 0 {
		return nil
	}
	m := link.marker
	m.Inherited, m.Linked = link.inherited, time.Now()
	return schema.UpdateTicketWithBody(childPath, func(_ *schema.Ticket, b *string) {
		*b = schema.SetSection(*b, forkprogress.Heading, forkprogress.Section(m))
	})
}
