package mockmisses

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
)

var (
	// mockAttr captures the kind and value of a data-mock-state or
	// data-mock-part attribute, in double or single quotes.
	mockAttr   = regexp.MustCompile(`data-mock-(state|part)=(?:"([^"]*)"|'([^']*)')`)
	stateName  = regexp.MustCompile("`([^`]+)`\\s+at\\b")
	backticked = regexp.MustCompile("`([^`]+)`")
	plainName  = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
)

// nameMisses reports each state and part name that section's "- States:" and
// "- Parts this ticket builds:" lines give and that none of files carries.
func nameMisses(section string, files []string) []string {
	if len(files) == 0 {
		return nil
	}
	var states, parts []string
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		for _, m := range mockAttr.FindAllStringSubmatch(string(data), -1) {
			if m[1] == "state" {
				states = append(states, m[2]+m[3])
			} else {
				parts = append(parts, m[2]+m[3])
			}
		}
	}
	slices.Sort(states)
	states = slices.Compact(states)
	slices.Sort(parts)
	parts = slices.Compact(parts)

	var wantStates, wantParts []string
	for line := range strings.Lines(section) {
		line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "-"))
		if rest, ok := strings.CutPrefix(line, "States:"); ok {
			for _, m := range stateName.FindAllStringSubmatch(rest, -1) {
				wantStates = append(wantStates, m[1])
			}
		} else if rest, ok := strings.CutPrefix(line, "Parts this ticket builds:"); ok {
			wantParts = append(wantParts, partNames(rest)...)
		}
	}

	var misses []string
	report := func(kind, name string, have []string) {
		if skipName(name) || slices.Contains(have, name) {
			return
		}
		miss := fmt.Sprintf("## %s names a %s %s that mock %s does not have (parts: %s; states: %s)",
			mockCheckSection, kind, name, strings.Join(files, ", "), strings.Join(parts, ", "), strings.Join(states, ", "))
		if !slices.Contains(misses, miss) {
			misses = append(misses, miss)
		}
	}
	for _, name := range wantParts {
		report("part", name, parts)
	}
	for _, name := range wantStates {
		report("state", name, states)
	}
	return misses
}

// partNames is the part names on a "Parts this ticket builds:" line: its
// backticked spans, else its comma-separated plain words (prose is skipped).
func partNames(rest string) []string {
	var names []string
	for _, m := range backticked.FindAllStringSubmatch(rest, -1) {
		names = append(names, m[1])
	}
	if names != nil {
		return names
	}
	for part := range strings.SplitSeq(rest, ",") {
		part = strings.TrimRight(strings.TrimSpace(part), ".")
		if plainName.MatchString(part) {
			names = append(names, part)
		}
	}
	return names
}

func skipName(name string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	return name == "" || name == "none" || name == "n/a" || strings.HasPrefix(name, "<")
}
