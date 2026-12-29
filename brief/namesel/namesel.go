// Package namesel picks the failures a test name given to `gx brief failures`
// selects.
package namesel

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// Item is one failure: its package or file, its test name and its qualified name.
type Item struct{ Location, Name, Qualified string }

// headingSuffixRE is the ` (xN)` and ` file:line` a check log heading may carry.
var headingSuffixRE = regexp.MustCompile(`^(.*?)(?: \(x\d+\))?(?: \S+\.\w+:\d+)?$`)

// Names reports whether failure is the test a `gx check` line calls name. A
// failure is `location.name`, then ` file:line` when the log has it; the line
// names a vitest or playwright test without its directory, so a suffix match
// covers them too.
func Names(failure, name string) bool {
	return failure == name || strings.HasPrefix(failure, name+" ") || strings.HasSuffix(failure, name)
}

// Select returns the indexes of the items a name selects. The name may carry the
// heading's suffix. The qualified name wins; else the short name, in every
// package that has it; else a parent name, whose failures are the ones under
// it; else the name qualified by the package's last path element; else a
// prefix. Ambiguous is true when a prefix selects more than one qualified name.
func Select(items []Item, test string) (idx []int, ambiguous bool) {
	names := []string{test}
	if bare := headingSuffixRE.FindStringSubmatch(test)[1]; bare != test {
		names = append(names, bare)
	}
	forms := []func(Item, string) bool{
		func(it Item, n string) bool { return it.Qualified == n },
		func(it Item, n string) bool { return it.Name == n },
		func(it Item, n string) bool {
			return strings.HasPrefix(it.Name, n+"/") || strings.HasPrefix(it.Qualified, n+"/")
		},
		func(it Item, n string) bool { return path.Base(it.Location)+"."+it.Name == n },
		func(it Item, n string) bool {
			return strings.HasPrefix(it.Name, n) || strings.HasPrefix(it.Qualified, n)
		},
	}
	for i, form := range forms {
		for _, n := range names {
			for j, it := range items {
				if form(it, n) {
					idx = append(idx, j)
				}
			}
			if len(idx) > 0 {
				return idx, i == len(forms)-1 && distinct(items, idx) > 1
			}
		}
	}
	return nil, false
}

func distinct(items []Item, idx []int) int {
	var seen []string
	for _, j := range idx {
		if !slices.Contains(seen, items[j].Qualified) {
			seen = append(seen, items[j].Qualified)
		}
	}
	return len(seen)
}
