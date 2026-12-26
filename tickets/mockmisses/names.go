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
	mockAttr = regexp.MustCompile(`data-mock-(state|part)=(?:"([^"]*)"|'([^']*)')`)
	// stateName captures a state name before "at <width>": a backticked span, or
	// a plain kebab-case word with a hyphen (a plain word without one is prose).
	stateName  = regexp.MustCompile("`([^`]+)`\\s+at\\b|(?:^|[\\s(])([a-z0-9]+(?:-[a-z0-9]+)+)\\s+at\\s+`?\\d")
	backticked = regexp.MustCompile("`([^`]+)`")
	plainName  = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	// perStateLine is "<mock file>, <state>, <width>, parts: <parts>".
	perStateLine = regexp.MustCompile("^`?([^`,\\s]+)`?,\\s*`?([^`,\\s]+)`?,\\s*([^,]*),\\s*parts:\\s*(.*)$")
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

// listedState is a state the old-form "- States:" line lists, with the mock
// file it is looked up in.
type listedState struct{ file, name string }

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

	var listed []listedState
	var wantParts []string
	for _, l := range CheckLines(strings.ReplaceAll(section, ticketsRootExpr, rootToken)) {
		line := l.Text
		if m := perStateLine.FindStringSubmatch(line); m != nil {
			file := mockPath(projectDir, trimRef(m[1]))
			doc, ok := docs[file]
			if !ok {
				continue // a missing file is reported by Misses
			}
			if !slices.Contains(doc.states, m[2]) {
				add("state", m[2], file, "")
				continue
			}
			width := NormalizeWidth(strings.Trim(m[3], "` "))
			for _, part := range partNames(m[4]) {
				if !slices.Contains(doc.byState[m[2]], part) && !removed(file, m[2], width, part) {
					add("part", part, file, " in state "+m[2])
				}
			}
		} else if rest, ok := strings.CutPrefix(line, "States:"); ok && l.OldForm {
			listed = append(listed, statesOf(projectDir, rest, files, docs, add, all)...)
		} else if rest, ok := strings.CutPrefix(line, "Parts this ticket builds:"); ok && l.OldForm {
			wantParts = append(wantParts, partNames(rest)...)
		}
	}

	// The old form: a part must be in a listed state of the ticket's own file,
	// else of any listed state.
	scope := slices.DeleteFunc(slices.Clone(listed), func(s listedState) bool { return s.file != files[0] })
	if len(scope) == 0 {
		scope = listed
	}
	for _, part := range wantParts {
		if slices.ContainsFunc(scope, func(s listedState) bool { return slices.Contains(docs[s.file].byState[s.name], part) }) {
			continue
		}
		if slices.ContainsFunc(scope, func(s listedState) bool { return removed(s.file, s.name, "", part) }) ||
			len(scope) == 0 && removed("", "", "", part) {
			continue
		}
		file, where := all, " in any listed state"
		if len(scope) > 0 {
			var fs, ss []string
			for _, s := range scope {
				if !slices.Contains(fs, s.file) {
					fs = append(fs, s.file)
				}
				ss = append(ss, s.name)
			}
			file, where = strings.Join(fs, ", "), " in state "+strings.Join(ss, ", ")
		}
		add("part", part, file, where)
	}
	return misses
}

// statesOf is the states one old-form "States:" line lists, each with its file:
// the path in its ";" segment, else the first file that has the state. A state
// no file has is reported.
func statesOf(projectDir, rest string, files []string, docs map[string]mockDoc, add func(kind, name, file, where string), all string) []listedState {
	var out []listedState
	for segment := range strings.SplitSeq(rest, ";") {
		path := ""
		for _, word := range mockWord.FindAllString(segment, -1) {
			if strings.Contains(word, "/") && strings.HasSuffix(trimRef(word), ".html") {
				path = mockPath(projectDir, trimRef(word))
			}
		}
		for _, m := range stateName.FindAllStringSubmatch(segment, -1) {
			name := m[1] + m[2]
			candidates := files
			if path != "" {
				candidates = []string{path}
			}
			file := ""
			for _, f := range candidates {
				if slices.Contains(docs[f].states, name) {
					file = f
					break
				}
			}
			if file == "" {
				add("state", name, cmpOr(path, all), "")
				continue
			}
			out = append(out, listedState{file, name})
		}
	}
	return out
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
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
