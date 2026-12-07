package ticketspublish

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicname"
	"github.com/elentok/gx/tickets/epicwrite"
	designslices "github.com/elentok/gx/tickets/slices"
	"github.com/elentok/gx/tickets/ticketspec"
)

// publishTarget is one epic this publish writes into.
type publishTarget struct {
	Name string
	// Slice is the manifest `slice` of the epic's entries; 0 takes every entry.
	Slice int
	// Planned is set for a Slice the manifest names.
	Planned *plannedSlice
}

// plannedSlice is what a Design's publish records about one of its Slices.
type plannedSlice struct {
	DesignPath string
	Design     epicname.Design
	// Entry is the Design's `slices:` entry, at position Pos.
	Entry designslices.Entry
	Pos   int
	// After is the Slice epic that blocks this one, or "".
	After string
}

// publishTargets are the epics a publish into name writes, in order: the Slices
// the manifest plans, else name alone. design is the Design of name.
func publishTargets(projectDir, project, name, manifestPath string) (design string, _ []publishTarget, _ error) {
	design, drafts := ticketspec.DesignDrafts(projectDir, name)
	plain := []publishTarget{{Name: name}}
	// A manifest that cannot be read is left to the plan to report.
	m, err := ticketspec.LoadManifest(manifestPath)
	if err != nil || !slices.ContainsFunc(m.Slices, func(s ticketspec.SliceRecord) bool { return s.Epic != "" }) {
		return design, plain, nil
	}
	if drafts == "" || name != designslices.FirstEpic(design) || !sameFile(manifestPath, drafts) {
		return "", nil, fmt.Errorf("%s plans the Slices of a Design: publish it from the Design's drafts folder as %s:<design>-impl", manifestPath, project)
	}

	designPath := filepath.Join(projectDir, design)
	md := tickets.LoadEpicTicketMD(designPath)
	md.Name = design // the loader leaves Name to its caller
	of := epicname.Design{Name: design, Branch: md.Branch(), Listed: md.Slices}
	split := len(m.Slices) > 1
	var targets []publishTarget
	for i, s := range m.Slices {
		if s.Epic == "" {
			return "", nil, fmt.Errorf("manifest %s: Slice %d has no epic name", manifestPath, i+1)
		}
		p := &plannedSlice{DesignPath: designPath, Design: of, Pos: i,
			Entry: designslices.Entry{Epic: s.Epic, Branch: designslices.BranchFor(design, of.Branch, s.Epic)}}
		t := publishTarget{Name: s.Epic, Planned: p}
		if split {
			t.Slice = i + 1
			p.Entry.Title, p.Entry.Stories, p.Entry.Refactor, p.Entry.Delivers = s.Title, s.Stories, s.Refactor, s.Delivers
			if !slices.ContainsFunc(m.Entries, func(e ticketspec.ManifestEntry) bool { return e.Slice == t.Slice }) {
				return "", nil, fmt.Errorf("manifest %s: Slice %d has no ticket", manifestPath, t.Slice)
			}
		}
		if i > 0 {
			p.After = m.Slices[i-1].Epic
		}
		targets = append(targets, t)
	}
	if split {
		for _, e := range m.Entries {
			if e.Slice == 0 {
				return "", nil, fmt.Errorf("manifest %s: %s: a ticket of a split needs a slice", manifestPath, e.Slug)
			}
		}
	}
	return design, targets, nil
}

func sameFile(a, b string) bool {
	x, errA := os.Stat(a)
	y, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(x, y)
}

// checkSliceNames refuses each planned name that was taken since the draft. A
// name the Design's list or the publish record shows as its own is not checked.
func checkSliceNames(projectDir, project string, record ticketspec.Published, targets []publishTarget) error {
	var errs []error
	for _, t := range targets {
		if t.Planned == nil {
			continue
		}
		key := project + ":" + t.Name
		if listsEpic(t.Planned.Design.Listed, t.Name) || record.Epic(key) != nil ||
			slices.ContainsFunc(record.Tickets, func(r ticketspec.PublishedRow) bool { return r.Epic == key }) {
			continue
		}
		if err := t.refuseName(projectDir, project); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// refuseName says why the target's epic cannot be created. Only a publish with
// no planned Slice name suggests another.
func (t publishTarget) refuseName(projectDir, project string) error {
	if t.Planned == nil {
		return epicname.Refuse(projectDir, project, t.Name)
	}
	why, err := epicname.SliceTaken(projectDir, project, t.Planned.Design, t.Name)
	if err != nil || why == "" {
		return err
	}
	return errors.New(why)
}

func listsEpic(list []designslices.Entry, epic string) bool {
	return slices.ContainsFunc(list, func(e designslices.Entry) bool { return e.Epic == epic })
}

// listAndBlock puts the Slice's entry on its Design's list and blocks its epic
// by the Slice before it.
func (p *plannedSlice) listAndBlock(epicPath string) error {
	if err := designslices.Put(p.DesignPath, p.Pos, p.Entry); err != nil {
		return err
	}
	if p.After == "" {
		return nil
	}
	ticketMD := filepath.Join(epicPath, "ticket.md")
	refs := []string{p.After}
	if err := tickets.CheckEpicBlockedByWrite(ticketMD, refs); err != nil {
		return err
	}
	return epicwrite.UpdateEpicFields(ticketMD, epicwrite.EpicUpdate{BlockedBy: &refs})
}
