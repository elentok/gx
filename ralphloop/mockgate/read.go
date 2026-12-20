package mockgate

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elentok/gx/mockapprovals"
	"github.com/elentok/gx/tickets/mockmisses"
	"github.com/elentok/gx/tickets/mockresults"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

type issue struct {
	t    schema.Ticket
	path string
	body string
}

// Check reads the finishing ticket at path, its verify part tickets and the
// implement tickets of its epic, and returns the block message, "" when the
// finish may go on. It gates a collect or lone verify ticket only. worktree is
// where the current tree ids come from.
func Check(projectDir, path, worktree, addr string) (string, error) {
	if exempt, err := mockresults.NoFixture(projectDir); err != nil || exempt {
		return "", err
	}
	issues, self, err := readIssues(path)
	if err != nil || self == nil || self.t.Type != schema.TypeVerify || schema.IsPartBody(self.body) {
		return "", err
	}
	// The tree ids are read on the first result line, so a ticket with no Mock
	// rows never needs a worktree.
	var ids mockresults.IDs
	haveIDs := false

	in := Input{Implement: map[string]bool{}}
	sources := []*issue{self}
	for _, is := range issues {
		switch {
		case is.t.Parent != nil && *is.t.Parent == self.t.ID && is.t.Status != schema.StatusCancelled:
			in.HasChild = true
		case is.t.Type == schema.TypeImplement:
			in.Implement[string(is.t.ID)] = true
		case slices.Contains(self.t.BlockedBy, is.t.ID) && is.t.Type == schema.TypeVerify:
			sources = append(sources, is)
		}
	}
	if in.HasChild {
		return "", nil
	}

	rows := map[string]*Row{}
	order := []string{}
	row := func(file, state, width string) *Row {
		key := file + "|" + state + "|" + width
		if rows[key] == nil {
			rows[key] = &Row{Label: schema.MockRowLabel(file, state, width)}
			order = append(order, key)
		}
		return rows[key]
	}
	for _, is := range issues {
		if is.t.Type != schema.TypeImplement {
			continue
		}
		for _, u := range mockmisses.Units(projectDir, is.body) {
			r := row(u.File, u.State, u.Width)
			r.Allowed = append(r.Allowed, u.Parts...)
		}
	}
	hashes := map[string]string{}
	for _, src := range sources {
		events, _ := ticketlog.ReadLog(src.path)
		for _, a := range mockapprovals.Backed(src.body, events) {
			in.Approvals = append(in.Approvals, Approval{Ticket: string(src.t.ID), Diff: diffKey(a.Mock, a.State, a.Part, a.Property)})
		}
		for line := range strings.Lines(schema.Section(src.body, mockresults.Heading)) {
			r, ok := mockresults.ParseLine(line)
			if !ok {
				continue
			}
			if !haveIDs {
				if ids, err = mockresults.CurrentIDs(worktree); err != nil {
					return "", err
				}
				haveIDs = true
			}
			if _, ok := hashes[r.File]; !ok {
				hashes[r.File] = mockresults.MockHash(r.File)
			}
			rec := Recorded{Ticket: string(src.t.ID), Part: r.Part, Verdict: r.Verdict, Fresh: r.Fresh(ids, hashes[r.File])}
			if r.Verdict == "fail" {
				for _, d := range mockresults.Differences(r.Note) {
					rec.Diffs = append(rec.Diffs, diffKey(r.File, r.State, d.Part, d.Property))
				}
			}
			rw := row(r.File, r.State, r.Width)
			rw.Recorded = append(rw.Recorded, rec)
		}
	}
	for _, key := range order {
		slices.Sort(rows[key].Allowed)
		rows[key].Allowed = slices.Compact(rows[key].Allowed)
		in.Rows = append(in.Rows, *rows[key])
	}

	if v := Unsettled(in); len(v.Open) > 0 {
		return BlockMessage(v, addr), nil
	}
	return "", nil
}

func diffKey(file, state, part, property string) string {
	return file + " " + state + " " + part + " " + property
}

// readIssues reads every ticket next to path; self is the one at path.
func readIssues(path string) (all []*issue, self *issue, err error) {
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		return nil, nil, err
	}
	for _, e := range entries {
		p := filepath.Join(filepath.Dir(path), e.Name())
		if e.IsDir() || filepath.Ext(p) != ".md" {
			continue
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return nil, nil, err
		}
		t, err := schema.ParseTicketFromRaw(string(raw), p)
		if err != nil {
			continue
		}
		is := &issue{t: t, path: p, body: schema.ParseBody(string(raw))}
		if p == path {
			self = is
			continue
		}
		all = append(all, is)
	}
	return all, self, nil
}
