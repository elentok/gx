package slices

import (
	"fmt"
	"regexp"
	"strings"
)

// Problem is one broken-list finding, filed against the Design's entry file.
type Problem struct {
	Design   string
	Archived bool
	Msg      string
}

var storyNumber = regexp.MustCompile(`^[1-9][0-9]*[a-z]?$`)

// IsStoryNumber reports whether s is a spec story number: a positive integer
// with an optional lower-case letter.
func IsStoryNumber(s string) bool { return storyNumber.MatchString(s) }

// coverageProblems checks what one entry records about the spec.
func coverageProblems(e Entry) []string {
	if e.WholeSpec() {
		return nil
	}
	var out, missing []string
	if e.Title == "" {
		missing = append(missing, "title")
	}
	if e.Delivers == "" {
		missing = append(missing, "delivers")
	}
	if len(e.Stories) == 0 && !e.Refactor {
		missing = append(missing, "stories or refactor: true")
	}
	if len(missing) > 0 {
		out = append(out, "lacks "+strings.Join(missing, " and "))
	}
	if e.Refactor && len(e.Stories) > 0 {
		out = append(out, "is refactor: true and also lists stories")
	}
	for _, story := range e.Stories {
		if !IsStoryNumber(story) {
			out = append(out, fmt.Sprintf("has a bad story number %q", story))
		}
	}
	return out
}

// Validate checks every `kind: map` Design's list. live and archived are the
// epic names of the store; an epic listed by a Design counts as present when it
// is in either. An Initiative epic (in initiatives) is never a first Slice.
func Validate(designs []Design, live, archived, initiatives map[string]bool) []Problem {
	var out []Problem
	add := func(d Design, format string, args ...any) {
		out = append(out, Problem{d.Name, d.Archived, fmt.Sprintf(format, args...)})
	}
	byKey := map[key]Design{}
	for _, d := range designs {
		if !d.IsMap {
			continue
		}
		byKey[key{d.Name, d.Archived}] = d
		listed := map[string]bool{}
		storyEntry := map[string]int{} // story number to the first entry that lists it
		for i, e := range d.Slices {
			for _, msg := range coverageProblems(e) {
				add(d, "Design %q: slices entry %d %s", d.Name, i+1, msg)
			}
			for _, story := range e.Stories {
				if first, ok := storyEntry[story]; !ok {
					storyEntry[story] = i + 1
				} else if first != i+1 {
					add(d, "Design %q: story %q is listed by slices entry %d and entry %d", d.Name, story, first, i+1)
				}
			}
			var missing []string
			if e.Epic == "" {
				missing = append(missing, "epic")
			}
			if e.Branch == "" {
				missing = append(missing, "branch")
			}
			if len(missing) > 0 {
				add(d, "Design %q: slices entry %d lacks %s", d.Name, i+1, strings.Join(missing, " and "))
			}
			if e.Epic == "" {
				continue
			}
			listed[e.Epic] = true
			if !live[e.Epic] && !archived[e.Epic] {
				add(d, "Design %q lists epic %q, which is not in the store", d.Name, e.Epic)
			}
		}
		first := FirstEpic(d.Name)
		sameStore := live
		if d.Archived {
			sameStore = archived
		}
		if sameStore[first] && !initiatives[first] && !listed[first] {
			add(d, "Design %q does not list its first Slice epic %q", d.Name, first)
		}
	}
	for _, c := range NewIndex(designs).Conflicts() {
		for _, claim := range c.Designs {
			var others []string
			for _, o := range c.Designs {
				if o != claim {
					others = append(others, fmt.Sprintf("%q", o.Design))
				}
			}
			add(byKey[key{claim.Design, claim.Archived}], "epic %q is listed by Design %q and also by Design %s",
				c.Epic, claim.Design, strings.Join(others, ", "))
		}
	}
	return out
}
