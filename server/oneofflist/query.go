package oneofflist

import (
	"cmp"
	"slices"
	"strings"

	wirelist "github.com/elentok/gx/server/wire/oneofflist"
)

// found is a one-off's row with the Result text that search reads beside it.
type found struct {
	row    wirelist.OneOffListRow
	result string
}

// page answers q from every one-off. The filter options come from all of them.
func page(all []found, q wirelist.Query) wirelist.OneOffList {
	list := wirelist.OneOffList{OneOffs: []wirelist.OneOffListRow{}, Projects: []string{}, Types: []string{}}
	var matches []wirelist.OneOffListRow
	search := strings.ToLower(q.Search)
	for _, f := range all {
		list.Projects = append(list.Projects, f.row.Project)
		if f.row.Type != "" {
			list.Types = append(list.Types, f.row.Type)
		}
		if matchesFilters(f.row, q) &&
			(strings.Contains(strings.ToLower(f.row.Title), search) || strings.Contains(strings.ToLower(f.result), search)) {
			matches = append(matches, f.row)
		}
	}
	list.Projects, list.Types = distinct(list.Projects), distinct(list.Types)
	list.Total = len(matches)

	limit := cmp.Or(q.Limit, wirelist.DefaultLimit)
	for _, family := range families(matches) {
		if len(list.OneOffs) >= limit {
			break
		}
		list.OneOffs = append(list.OneOffs, family...)
	}
	return list
}

func matchesFilters(r wirelist.OneOffListRow, q wirelist.Query) bool {
	allows := func(values []string, v string) bool { return len(values) == 0 || slices.Contains(values, v) }
	return allows(q.Projects, r.Project) && allows(q.Types, r.Type) && allows(q.Statuses, string(r.Status))
}

func distinct(values []string) []string {
	slices.Sort(values)
	return slices.Compact(values)
}

// inLoop reports whether following parents from address leads back to it.
func inLoop(address string, parents map[string]string) bool {
	seen := map[string]bool{}
	for p, ok := parents[address]; ok && !seen[p]; p, ok = parents[p] {
		if p == address {
			return true
		}
		seen[p] = true
	}
	return false
}

// families groups rows into one slice per root, newest root first. A root is a
// row whose parent is not among rows, or one in a loop of parents, which would
// otherwise never be listed. Its descendants follow it, siblings oldest first.
func families(rows []wirelist.OneOffListRow) [][]wirelist.OneOffListRow {
	slices.SortFunc(rows, func(a, b wirelist.OneOffListRow) int {
		return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), cmp.Compare(a.Address, b.Address))
	})
	parents := map[string]string{}
	for _, r := range rows {
		parents[r.Address] = r.Parent
	}
	var roots []wirelist.OneOffListRow
	children := map[string][]wirelist.OneOffListRow{}
	for _, r := range rows {
		if _, ok := parents[r.Parent]; ok && !inLoop(r.Address, parents) {
			children[r.Parent] = append(children[r.Parent], r)
		} else {
			roots = append(roots, r)
		}
	}
	slices.SortStableFunc(roots, func(a, b wirelist.OneOffListRow) int { return b.CreatedAt.Compare(a.CreatedAt) })

	out := make([][]wirelist.OneOffListRow, 0, len(roots))
	var family []wirelist.OneOffListRow
	var add func(wirelist.OneOffListRow)
	add = func(r wirelist.OneOffListRow) {
		family = append(family, r)
		for _, c := range children[r.Address] {
			add(c)
		}
	}
	for _, r := range roots {
		family = nil
		add(r)
		out = append(out, family)
	}
	return out
}
