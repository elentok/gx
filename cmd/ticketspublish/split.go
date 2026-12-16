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
	// Ranks maps a manifest `slice` number to its Slice in publish order.
	Ranks map[int]int
}

// plannedSlice is what a Design's publish records about one of its Slices.
type plannedSlice struct {
	DesignPath string
	Design     epicname.Design
	// Entry is the Design's `slices:` entry, at position Pos.
	Entry designslices.Entry
	Pos   int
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
	for i, s := range m.Slices {
		if s.Epic == "" {
			return "", nil, fmt.Errorf("manifest %s: Slice %d has no epic name", manifestPath, i+1)
		}
	}
	// The Slices the Design lists fill their manifest positions in list order, so
	// a reorder holds; the others keep their position. ranks maps a manifest
	// `slice` number to its place in that order.
	order := listOrder(m.Slices, md.Slices)
	ranks := map[int]int{}
	var targets []publishTarget
	for j, i := range order {
		s := m.Slices[i]
		ranks[i+1] = j + 1
		p := &plannedSlice{DesignPath: designPath, Design: of, Pos: j,
			Entry: designslices.Entry{Epic: s.Epic, Branch: designslices.BranchFor(design, of.Branch, s.Epic)}}
		t := publishTarget{Name: s.Epic, Planned: p, Ranks: ranks}
		if split {
			t.Slice = j + 1
			p.Entry.Title, p.Entry.Stories, p.Entry.Refactor, p.Entry.Delivers = s.Title, s.Stories, s.Refactor, s.Delivers
			p.Entry.Needs = needsOf(m.Slices, i)
			if !slices.ContainsFunc(m.Entries, func(e ticketspec.ManifestEntry) bool { return e.Slice == i+1 }) {
				return "", nil, fmt.Errorf("manifest %s: Slice %d has no ticket", manifestPath, i+1)
			}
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

// listOrder is the manifest indexes in publish order: the records the list
// holds, in list order, take the positions those records have in the manifest.
func listOrder(records []ticketspec.SliceRecord, list []designslices.Entry) []int {
	order := make([]int, len(records))
	var held []int
	for i, s := range records {
		order[i] = i
		if listsEpic(list, s.Epic) {
			held = append(held, i)
		}
	}
	listed := func(i int) int {
		return slices.IndexFunc(list, func(e designslices.Entry) bool { return e.Epic == records[i].Epic })
	}
	sorted := slices.Clone(held)
	slices.SortFunc(sorted, func(a, b int) int { return listed(a) - listed(b) })
	for k, pos := range held {
		order[pos] = sorted[k]
	}
	return order
}

// needsOf is what the record at i needs. A record without the key comes from a
// manifest drafted before needs, so it needs all earlier Slices.
func needsOf(records []ticketspec.SliceRecord, i int) []string {
	if records[i].Needs != nil {
		return *records[i].Needs
	}
	var earlier []string
	for _, s := range records[:i] {
		earlier = append(earlier, s.Epic)
	}
	return earlier
}

func sameFile(a, b string) bool {
	x, errA := os.Stat(a)
	y, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(x, y)
}

// checkSliceNames refuses each planned name that was taken since the draft. A
// Slice that is listed or already created keeps its name unchecked.
func checkSliceNames(projectDir, project string, record ticketspec.Published, targets []publishTarget) error {
	var errs []error
	for _, t := range targets {
		if t.Planned == nil {
			continue
		}
		if listsEpic(t.Planned.Design.Listed, t.Name) || record.SliceCreated(project+":"+t.Name, filepath.Join(projectDir, t.Name)) {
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

// listAndBlock makes sure the Design lists the Slice with what it covers and
// that its epic is blocked by the Slice before it. An entry that says what it
// covers stays as it is, and so do other blockers. undo puts both back; on error
// it has already run.
func (p *plannedSlice) listAndBlock(epicPath string) (undo func(), err error) {
	var steps []func()
	undo = func() {
		for _, step := range slices.Backward(steps) {
			step()
		}
	}

	list := tickets.LoadEpicTicketMD(p.DesignPath).Slices
	i := slices.IndexFunc(list, func(e designslices.Entry) bool { return e.Epic == p.Entry.Epic })
	if i < 0 || list[i].WholeSpec() {
		if err := designslices.Put(p.DesignPath, p.Pos, p.Entry); err != nil {
			return nil, err
		}
		steps = append(steps, func() {
			if i < 0 {
				_ = designslices.Remove(p.DesignPath, p.Entry.Epic)
			} else {
				_ = designslices.Put(p.DesignPath, i, list[i])
			}
		})
	}

	// The Slice before this one in the list as it is now, which a reorder may
	// have changed since the manifest was written.
	now := tickets.LoadEpicTicketMD(p.DesignPath).Slices
	at := slices.IndexFunc(now, func(e designslices.Entry) bool { return e.Epic == p.Entry.Epic })
	if at < 1 {
		return undo, nil
	}
	after := now[at-1].Epic
	before := tickets.LoadEpicTicketMD(epicPath).BlockedBy
	if slices.Contains(before, after) {
		return undo, nil
	}
	ticketMD := filepath.Join(epicPath, "ticket.md")
	refs := append(slices.Clone(before), after)
	err = tickets.CheckEpicBlockerAdd(ticketMD, refs, after)
	if err == nil {
		err = epicwrite.UpdateEpicFields(ticketMD, epicwrite.EpicUpdate{BlockedBy: &refs})
	}
	if err != nil {
		undo()
		return nil, err
	}
	steps = append(steps, func() {
		_ = epicwrite.UpdateEpicFields(ticketMD, epicwrite.EpicUpdate{BlockedBy: &before})
	})
	return undo, nil
}
