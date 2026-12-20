package tickets

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/mockapprovals"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/forkprogress"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// NoMockCheckFlag is add's flag that keeps a child from taking the original's
// unsettled mock states; the next child added takes them.
const NoMockCheckFlag = "no-mock-check"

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
	return &forkParent{filepath.Dir(abs), cwd, addr, matches[0], logReader(d, cwd)}, nil
}

// logReader reads the log of the ticket at an address, as seen from cwd.
func logReader(d Deps, cwd string) mockapprovals.ReadSource {
	dirs := config.DirsFrom(d.Env.Env)
	return func(addr string) ([]ticketlog.LogEvent, error) {
		_, t, err := ticketref.FindTicket(dirs, cwd, addr)
		if err != nil {
			return nil, err
		}
		return ticketlog.ReadLog(t.Path)
	}
}

// forkLink is what a fork add found out before it made the child.
type forkLink struct {
	parent    *forkParent
	marker    forkprogress.Marker
	inherited []string
}

// checkForkProgress refuses a fork add whose parent settled none of the states
// it inherited (see forkprogress.Check). It runs before the child exists, so a
// refusal creates nothing.
func checkForkProgress(d Deps, epicPath, parent, body string) (*forkLink, error) {
	fp, err := findForkParent(d, epicPath, parent)
	if err != nil || fp == nil {
		return nil, err
	}
	raw, err := os.ReadFile(fp.path)
	if err != nil {
		return nil, err
	}
	unsettled, err := mockapprovals.UnsettledKeys(fp.projectDir, fp.cwd, fp.addr.String(), fp.path, fp.read)
	if err != nil {
		return nil, err
	}
	events, err := ticketlog.ReadLog(fp.path)
	if err != nil {
		return nil, err
	}
	marker, err := forkprogress.Check(forkprogress.Input{
		Parent: forkprogress.Parse(string(raw)), Unsettled: unsettled, Body: body, Events: events,
	})
	if err != nil {
		return nil, err
	}
	return &forkLink{parent: fp, marker: marker, inherited: unsettled}, nil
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
	if err := mockapprovals.Fork(fp.projectDir, fp.cwd, fp.addr.String(), fp.path, childAddr.String(), childPath, fp.read); err != nil {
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
