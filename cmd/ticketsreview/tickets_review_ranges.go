package ticketsreview

import (
	"maps"
	"slices"
)

// rangeDiffs returns, per digest, the diff text of each reviewed file in that
// range, keyed by the path the file has now.
//
// A commit belongs to the range of every digest holding a ticket it names, and
// to the last range when it names none (no ticket line, or a verify, merge or
// cancelled ticket). A file whose commits all belong to one range keeps its
// whole-epic diff there. A file shared by ranges gets, in each, only that
// range's own commit patches, so no range shows another range's lines. A file
// no commit lists goes to the last range, so every reviewed file is in one.
func rangeDiffs(data reviewData, reviewed []string, digests []*ticketDigest) ([]map[string]string, error) {
	out := make([]map[string]string, len(digests))
	if len(out) == 0 {
		return out, nil
	}
	for i := range out {
		out[i] = map[string]string{}
	}
	last := len(out) - 1

	rangeOf := map[string]int{}
	for i, d := range digests {
		for _, id := range d.ids {
			rangeOf[id] = i
		}
	}
	owners := make([]map[int]bool, len(data.rangeCommits))
	for i, c := range data.rangeCommits {
		owners[i] = map[int]bool{}
		for _, id := range c.tickets {
			if r, ok := rangeOf[id]; ok {
				owners[i][r] = true
			}
		}
		if len(owners[i]) == 0 {
			owners[i][last] = true
		}
	}

	// A commit may list a moved file under either path.
	paths := map[string][]string{}
	current := map[string]string{}
	for _, name := range reviewed {
		paths[name] = []string{name}
		current[name] = name
	}
	for from, to := range data.moves {
		if _, ok := paths[to]; ok {
			paths[to] = append(paths[to], from)
			current[from] = to
		}
	}
	fileRanges := map[string]map[int]bool{}
	for i, c := range data.rangeCommits {
		for _, f := range c.files {
			name, ok := current[f]
			if !ok {
				continue
			}
			if fileRanges[name] == nil {
				fileRanges[name] = map[int]bool{}
			}
			maps.Copy(fileRanges[name], owners[i])
		}
	}

	shared := map[string]bool{}
	for _, name := range reviewed {
		switch ranges := slices.Collect(maps.Keys(fileRanges[name])); len(ranges) {
		case 0:
			out[last][name] = data.diffs[name]
		case 1:
			out[ranges[0]][name] = data.diffs[name]
		default:
			shared[name] = true
		}
	}

	for i, c := range data.rangeCommits {
		var specs []string
		for _, f := range c.files {
			if name, ok := current[f]; ok && shared[name] {
				specs = append(specs, paths[name]...)
			}
		}
		if len(specs) == 0 {
			continue
		}
		slices.Sort(specs)
		patches, err := commitDiffs(data.root, data.env, c.sha, slices.Compact(specs))
		if err != nil {
			return nil, err
		}
		for _, f := range slices.Sorted(maps.Keys(patches)) {
			for r := range owners[i] {
				out[r][current[f]] += patches[f]
			}
		}
	}
	return out, nil
}
