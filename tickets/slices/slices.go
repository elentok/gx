// Package slices answers every question about a Design's ordered Slice list
// (the `slices:` key of a `kind: map` entry file). It works on plain records
// and must not import package tickets, which imports it.
package slices

import (
	"cmp"
	"fmt"
	stdslices "slices"
	"strconv"
	"strings"
)

// implSuffix is spelled here and nowhere else for a Design's first Slice.
const implSuffix = "-impl"

// Entry is one Slice of a Design: its epic name, its git branch and the part of
// the spec it covers.
type Entry struct {
	Epic     string `yaml:"epic"`
	Branch   string `yaml:"branch"`
	Coverage `yaml:",inline"`
	// Needs are the epics of the earlier Slices this one depends on.
	Needs []string `yaml:"needs,omitempty"`
}

// Coverage is the part of the spec a Slice covers. The field order is the
// stored key order.
type Coverage struct {
	Title    string   `yaml:"title,omitempty"`
	Stories  []string `yaml:"stories,omitempty"`
	Refactor bool     `yaml:"refactor,omitempty"`
	Delivers string   `yaml:"delivers,omitempty"`
}

// Empty reports that the coverage records no title, stories, refactor mark or
// delivers.
func (c Coverage) Empty() bool {
	return c.Title == "" && len(c.Stories) == 0 && !c.Refactor && c.Delivers == ""
}

// Problems lists what is wrong with the coverage, as phrases with no Slice name
// in front. An empty Coverage lists what it lacks.
func (c Coverage) Problems() []string {
	var out, missing []string
	if strings.TrimSpace(c.Title) == "" {
		missing = append(missing, "title")
	}
	if strings.TrimSpace(c.Delivers) == "" {
		missing = append(missing, "delivers")
	}
	if len(c.Stories) == 0 && !c.Refactor {
		missing = append(missing, "stories or refactor: true")
	}
	if len(missing) > 0 {
		out = append(out, "lacks "+strings.Join(missing, " and "))
	}
	if c.Refactor && len(c.Stories) > 0 {
		out = append(out, "is refactor: true and also lists stories")
	}
	for _, story := range c.Stories {
		if !IsStoryNumber(story) {
			out = append(out, fmt.Sprintf("has a bad story number %q", story))
		}
	}
	if strings.Contains(strings.TrimSpace(c.Delivers), "\n") {
		out = append(out, "delivers must be one line")
	}
	return out
}

// WholeSpec reports that the entry records no part of the spec, so its Slice
// covers all of it.
func (e Entry) WholeSpec() bool { return e.Coverage.Empty() }

// Clone is a copy of list that shares no memory with it.
func Clone(list []Entry) []Entry {
	out := stdslices.Clone(list)
	for i := range out {
		out[i].Stories = stdslices.Clone(out[i].Stories)
		out[i].Needs = stdslices.Clone(out[i].Needs)
	}
	return out
}

// Design is the plain record of one Design the index is built from.
type Design struct {
	Name     string
	Archived bool
	IsMap    bool // only a `kind: map` Design's list counts
	Slices   []Entry
	Planned  []Entry // the Slice records of the draft manifest, read by the loader
	// PlannedErr is the text of a manifest read or parse error; Validate reports it.
	PlannedErr string
}

// FirstEpic is the epic name of a Design's first Slice.
func FirstEpic(design string) string { return design + implSuffix }

// FirstOf is the inverse of FirstEpic: the Design name a first-Slice epic name
// is built from. It checks the name only, not that the Design exists.
func FirstOf(epic string) (string, bool) {
	design, ok := strings.CutSuffix(epic, implSuffix)
	return design, ok && design != ""
}

// FirstBranch is the branch of a Design's first Slice: the Design's own branch
// plus the suffix.
func FirstBranch(designBranch string) string { return designBranch + implSuffix }

// NumberedEpic is the epic name of the Design's Slice number n.
func NumberedEpic(design string, n int) string {
	return FirstEpic(design) + "-" + strconv.Itoa(n)
}

// Number is the inverse of NumberedEpic, or 0 for a name that is not one.
func Number(design, epic string) int {
	rest, ok := strings.CutPrefix(epic, FirstEpic(design)+"-")
	if !ok {
		return 0
	}
	n, _ := strconv.Atoi(rest)
	return n
}

// BranchFor is the branch of the Slice named epic: the Design's branch plus the
// suffix the epic name adds to the Design's name.
func BranchFor(design, designBranch, epic string) string {
	return designBranch + strings.TrimPrefix(epic, design)
}

// EpicsOf is the epic name of each Slice of the Design, as Of answers them.
func EpicsOf(design string, list, planned []Entry) []string {
	of := Of(design, "", list, planned)
	out := make([]string, len(of))
	for i, e := range of {
		out[i] = e.Epic
	}
	return out
}

// BranchesOf is the branch of each Slice of the Design, as Of answers them. A
// first Slice with no stored branch gets the first-Slice branch of designBranch.
func BranchesOf(design, designBranch string, list, planned []Entry) []string {
	of := Of(design, designBranch, list, planned)
	out := make([]string, len(of))
	for i, e := range of {
		out[i] = e.Branch
	}
	if out[0] == "" {
		out[0] = FirstBranch(designBranch)
	}
	return out
}

// UnlistedDesign is the name-only rule: the Design of an epic named
// <design>-impl, and only when that Design is a `kind: map` epic (isMap). It
// ignores the list and the plan; Index.Unlisted does not.
func UnlistedDesign(epic string, isMap bool) (string, bool) {
	design, ok := FirstOf(epic)
	if !ok || !isMap {
		return "", false
	}
	return design, true
}

// Claim names a Design that lists an epic.
type Claim struct {
	Design   string
	Archived bool
}

// Conflict is an epic listed by more than one Design.
type Conflict struct {
	Epic    string
	Designs []Claim // live before archived, then by name
}

type key struct {
	name     string
	archived bool
}

// Index answers lookups over all Designs of one project, live and archived.
type Index struct {
	lists   map[key][]Entry
	planned map[key][]Entry
	maps    map[string]bool // names of kind: map Designs
	claims  map[string][]Claim
}

// NewIndex builds the index. A Design that is not `kind: map` has its list
// ignored; an entry with an empty epic is skipped by the reverse lookup.
func NewIndex(designs []Design) *Index {
	ix := &Index{lists: map[key][]Entry{}, planned: map[key][]Entry{}, maps: map[string]bool{}, claims: map[string][]Claim{}}
	for _, d := range designs {
		if !d.IsMap {
			continue
		}
		ix.maps[d.Name] = true
		ix.lists[key{d.Name, d.Archived}] = d.Slices
		ix.planned[key{d.Name, d.Archived}] = d.Planned
		for _, e := range d.Slices {
			if e.Epic == "" {
				continue
			}
			c := Claim{d.Name, d.Archived}
			if !stdslices.Contains(ix.claims[e.Epic], c) {
				ix.claims[e.Epic] = append(ix.claims[e.Epic], c)
			}
		}
	}
	for _, cs := range ix.claims {
		stdslices.SortFunc(cs, func(a, b Claim) int {
			if a.Archived != b.Archived {
				if a.Archived {
					return 1
				}
				return -1
			}
			return cmp.Compare(a.Design, b.Design)
		})
	}
	return ix
}

// All is the Design's ordered list. A live Design wins over an archived one of
// the same name. A copy: callers may change it.
func (ix *Index) All(design string) []Entry {
	list, ok := ix.lists[key{design, false}]
	if !ok {
		list = ix.lists[key{design, true}]
	}
	return Clone(list)
}

// First is the Design's first Slice.
func (ix *Index) First(design string) (Entry, bool) {
	list := ix.All(design)
	if len(list) == 0 {
		return Entry{}, false
	}
	return list[0], true
}

// Last is the Design's last Slice.
func (ix *Index) Last(design string) (Entry, bool) {
	list := ix.All(design)
	if len(list) == 0 {
		return Entry{}, false
	}
	return list[len(list)-1], true
}

// Slice is the Design's Slice with the given epic name.
func (ix *Index) Slice(design, epic string) (Entry, bool) {
	i := stdslices.IndexFunc(ix.All(design), func(e Entry) bool { return e.Epic == epic })
	if i < 0 {
		return Entry{}, false
	}
	return ix.All(design)[i], true
}

// ListedBranch is the branch the Design that lists epic stores for it, or "".
func (ix *Index) ListedBranch(epic string) string {
	c, ok := ix.DesignOf(epic)
	if !ok {
		return ""
	}
	e, _ := ix.Slice(c.Design, epic)
	return e.Branch
}

// DesignOf is the Design that lists epic. When several do, it answers one
// deterministically: live before archived, then by name. Conflicts reports them.
func (ix *Index) DesignOf(epic string) (Claim, bool) {
	cs := ix.claims[epic]
	if len(cs) == 0 {
		return Claim{}, false
	}
	return cs[0], true
}

// InSplit reports whether epic is a listed Slice of a Design that lists two or
// more.
func (ix *Index) InSplit(epic string) bool {
	c, ok := ix.DesignOf(epic)
	return ok && len(ix.lists[key{c.Design, c.Archived}]) > 1
}

// Unlisted answers the Design of an epic that no list holds yet: a Slice a
// `kind: map` Design with an empty list stands for. An Initiative epic or a loop
// epic is never answered.
func (ix *Index) Unlisted(epic string) (string, bool) {
	design, ok := designNamed(epic)
	if !ok || !ix.maps[design] || len(ix.All(design)) > 0 {
		return "", false
	}
	if !stdslices.Contains(ix.EpicNames(design), epic) {
		return "", false
	}
	return design, true
}

// EpicNames is the epic name of each Slice of the Design, as Of answers them.
func (ix *Index) EpicNames(design string) []string {
	k := key{design, false}
	if _, ok := ix.lists[k]; !ok {
		k.archived = true
	}
	return EpicsOf(design, ix.lists[k], ix.planned[k])
}

// IsMap reports whether design is a `kind: map` Design of the index.
func (ix *Index) IsMap(design string) bool { return ix.maps[design] }

// DesignFor is the Design that lists epic, else the Design a not-yet-listed
// Slice belongs to.
func (ix *Index) DesignFor(epic string) (string, bool) {
	if c, ok := ix.DesignOf(epic); ok {
		return c.Design, true
	}
	return ix.Unlisted(epic)
}

// Conflicts lists each epic claimed by more than one Design, sorted by epic.
func (ix *Index) Conflicts() []Conflict {
	var out []Conflict
	for epic, cs := range ix.claims {
		if len(cs) > 1 {
			out = append(out, Conflict{Epic: epic, Designs: stdslices.Clone(cs)})
		}
	}
	stdslices.SortFunc(out, func(a, b Conflict) int { return cmp.Compare(a.Epic, b.Epic) })
	return out
}
