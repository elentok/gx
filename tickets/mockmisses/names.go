package mockmisses

import (
	"cmp"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
)

var (
	// mockAttr captures the kind and value of a data-mock-state or
	// data-mock-part attribute, in double or single quotes.
	mockAttr = regexp.MustCompile(`data-mock-(state|part)=(?:"([^"]*)"|'([^']*)')`)
	// stateName captures a state name before "at <width>": a backticked span, or
	// a plain kebab-case word with a hyphen (a plain word without one is prose).
	stateName  = regexp.MustCompile("`([^`]+)`\\s+at\\b|(?:^|[\\s(])([a-z0-9]+(?:-[a-z0-9]+)+)\\s+at\\s+`?\\d")
	backticked = regexp.MustCompile("`([^`]+)`")
	plainName  = regexp.MustCompile(`^[A-Za-z0-9_-]+(\.[A-Za-z0-9_-]+)*$`)
)

// mockDoc is what one mock file holds: its states in document order, the parts
// of each state element, and every part named anywhere in the file.
type mockDoc struct {
	states  []string
	byState map[string][]string
	all     []string
}

// loadMock reads a mock file. A state element spans from its data-mock-state
// attribute to the next one, which fits both the inline form and the saved
// iframe form (parts inside the iframe's srcdoc). A part before the first state
// element belongs to no state.
func loadMock(path string) (mockDoc, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return mockDoc{}, err
	}
	doc := mockDoc{byState: map[string][]string{}}
	current := ""
	for _, m := range mockAttr.FindAllStringSubmatch(string(data), -1) {
		name := m[2] + m[3]
		if m[1] == "state" {
			current = name
			if !slices.Contains(doc.states, name) {
				doc.states = append(doc.states, name)
			}
			if _, ok := doc.byState[name]; !ok {
				doc.byState[name] = []string{}
			}
			continue
		}
		doc.all = append(doc.all, name)
		if current != "" && !slices.Contains(doc.byState[current], name) {
			doc.byState[current] = append(doc.byState[current], name)
		}
	}
	slices.Sort(doc.all)
	doc.all = slices.Compact(doc.all)
	return doc, nil
}

// StateParts is the part names that the element of state in mock file holds. It
// errors for a file it cannot read and for a state the file does not have.
func StateParts(file, state string) ([]string, error) {
	doc, err := loadMock(file)
	if err != nil {
		return nil, err
	}
	parts, ok := doc.byState[state]
	if !ok {
		return nil, fmt.Errorf("mock %s has no state %q (states: %s)", file, state, strings.Join(doc.states, ", "))
	}
	return slices.Clone(parts), nil
}

// nameMisses reports each state and part name that section gives and that the
// mock file and state it is written for does not carry. files are the existing
// mock files the section names, the first being the ticket's own.
func nameMisses(projectDir, section string, files []string, removed Removed) []string {
	if len(files) == 0 {
		return nil
	}
	docs := map[string]mockDoc{}
	for _, file := range files {
		if doc, err := loadMock(file); err == nil {
			docs[file] = doc
		}
	}
	var misses []string
	add := func(kind, name, file, where string) {
		if skipName(name) {
			return
		}
		var states, parts []string
		for f := range strings.SplitSeq(file, ", ") {
			states = append(states, docs[f].states...)
			parts = append(parts, docs[f].all...)
		}
		slices.Sort(parts)
		miss := fmt.Sprintf("## %s names a %s %s that mock %s does not have%s (parts: %s; states: %s)",
			mockCheckSection, kind, name, file, where, strings.Join(slices.Compact(parts), ", "), strings.Join(states, ", "))
		if !slices.Contains(misses, miss) {
			misses = append(misses, miss)
		}
	}
	all := strings.Join(files, ", ")

	// The old-form states some file has, each with that file.
	var listed []Unit
	units, wantParts := parseSection(projectDir, section)
	for _, u := range units {
		if u.oldForm {
			// The path of the state's own segment, else any file that has it.
			candidates, path := files, ""
			if u.ownPath {
				candidates, path = []string{u.File}, u.File
			}
			i := slices.IndexFunc(candidates, func(f string) bool { return slices.Contains(docs[f].states, u.State) })
			if i < 0 {
				add("state", u.State, cmp.Or(path, all), "")
				continue
			}
			u.File = candidates[i]
			listed = append(listed, u.Unit)
			continue
		}
		doc, ok := docs[u.File]
		if !ok {
			continue // a missing file is reported by Misses
		}
		if !slices.Contains(doc.states, u.State) {
			add("state", u.State, u.File, "")
			continue
		}
		for _, part := range u.Parts {
			if !slices.Contains(doc.byState[u.State], part) && !removed(u.File, u.State, u.Width, part) {
				add("part", part, u.File, " in state "+u.State)
			}
		}
	}

	// The old form: a part must be in a listed state of the ticket's own file,
	// else of any listed state.
	scope := slices.DeleteFunc(slices.Clone(listed), func(s Unit) bool { return s.File != files[0] })
	if len(scope) == 0 {
		scope = listed
	}
	for _, part := range wantParts {
		if slices.ContainsFunc(scope, func(s Unit) bool { return slices.Contains(docs[s.File].byState[s.State], part) }) {
			continue
		}
		if slices.ContainsFunc(scope, func(s Unit) bool { return removed(s.File, s.State, "", part) }) ||
			len(scope) == 0 && removed("", "", "", part) {
			continue
		}
		file, where := all, " in any listed state"
		if len(scope) > 0 {
			var fs, ss []string
			for _, s := range scope {
				if !slices.Contains(fs, s.File) {
					fs = append(fs, s.File)
				}
				ss = append(ss, s.State)
			}
			file, where = strings.Join(fs, ", "), " in state "+strings.Join(ss, ", ")
		}
		add("part", part, file, where)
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
