package mockcheck

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type lookPart struct {
	childCount bool
	text       bool
	absent     bool
}

var unescapeLook = strings.NewReplacer("\\t", "\t", "\\n", "\n", "\\\\", "\\")

func lookScope(state, part string) string {
	if part == "" {
		return fmt.Sprintf("state %q", state)
	}
	return fmt.Sprintf("state %q part %q", state, part)
}

func checkLook(path, state, part string) (viewed, problems []string) {
	scope := lookScope(state, part)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, []string{fmt.Sprintf("%s: cannot read helper report: %v", scope, err)}
	}
	header, body, _ := strings.Cut(string(data), "\n")
	const currentHeader = "# gx-mock-look 2"
	if header != currentHeader && header != "# gx-mock-look 1" {
		return nil, []string{fmt.Sprintf("%s: %s row 1: want header %q", scope, path, currentHeader)}
	}

	parts := make(map[string]*lookPart)
	invalidParts := make(map[string]bool)
	var partOrder []string
	var coverage string
	var stateFound bool
	var rowCount int
	for i, line := range strings.Split(body, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		fields := strings.Split(line, "\t")
		if header == currentHeader && len(fields) >= 3 && fields[0] == "" && fields[1] == "state" {
			if unescapeLook.Replace(fields[2]) == state {
				switch {
				case len(fields) != 4 || (fields[3] != "complete" && fields[3] != "filtered"):
					problems = append(problems, fmt.Sprintf("%s: %s row %d: invalid state coverage", scope, path, i+2))
				case coverage != "":
					problems = append(problems, fmt.Sprintf("%s: %s row %d: duplicate state coverage", scope, path, i+2))
				default:
					coverage = fields[3]
				}
			}
			continue
		}
		rowState := unescapeLook.Replace(fields[0])
		var rowPart string
		rowScope := scope
		if len(fields) >= 2 {
			rowPart = unescapeLook.Replace(fields[1])
			rowScope = lookScope(state, rowPart)
		}
		var malformed string
		if len(fields) != 6 {
			malformed = fmt.Sprintf("want 6 fields, got %d", len(fields))
		} else if verdict := fields[5]; verdict != "ok" && verdict != "diff" && verdict != "missing" &&
			!(header == currentHeader && verdict == "invalid-mock" && fields[2] == "mock-part") {
			malformed = fmt.Sprintf("unknown verdict %q", verdict)
		}
		if malformed != "" {
			problems = append(problems, fmt.Sprintf("%s: %s row %d: %s", rowScope, path, i+2, malformed))
			if rowState == state && len(fields) >= 2 {
				invalidParts[rowPart] = true
			}
			continue
		}
		if rowState != state {
			continue
		}
		stateFound = true
		if part != "" && rowPart != part {
			continue
		}
		rowCount++
		entry := parts[rowPart]
		if entry == nil {
			entry = &lookPart{}
			parts[rowPart] = entry
			partOrder = append(partOrder, rowPart)
		}
		property, verdict := unescapeLook.Replace(fields[2]), fields[5]
		switch property {
		case "child-count":
			entry.childCount = true
		case "text":
			entry.text = true
		case "part":
			entry.absent = entry.absent || verdict == "missing"
		case "mock-part":
			entry.absent = entry.absent || verdict == "invalid-mock"
		}
		if verdict != "ok" {
			expected, actual := unescapeLook.Replace(fields[3]), unescapeLook.Replace(fields[4])
			problems = append(problems, fmt.Sprintf("%s: %s row %d: %q %s: expected %q, actual %q", rowScope, path, i+2, property, verdict, expected, actual))
		}
	}
	if rowCount == 0 && len(problems) != 0 {
		return nil, problems
	}
	if !stateFound {
		return nil, []string{fmt.Sprintf("%s: %s has no rows for state", scope, path)}
	}
	if rowCount == 0 {
		return nil, []string{fmt.Sprintf("%s: %s has no rows for part", scope, path)}
	}
	if part == "" {
		switch coverage {
		case "":
			problems = append(problems, fmt.Sprintf("%s: %s has no state coverage", scope, path))
		case "filtered":
			problems = append(problems, fmt.Sprintf("%s: %s is part-filtered", scope, path))
		}
	}
	for _, name := range partOrder {
		entry := parts[name]
		// A missing or invalid part has only a status row. Malformed rows
		// already have diagnostics and can make coverage ambiguous.
		if entry.absent || invalidParts[name] {
			continue
		}
		partScope := lookScope(state, name)
		if !entry.childCount {
			problems = append(problems, fmt.Sprintf("%s: %s missing child-count row", partScope, path))
		}
		if !entry.text {
			problems = append(problems, fmt.Sprintf("%s: %s missing text row", partScope, path))
		}
	}
	if len(problems) != 0 {
		return nil, problems
	}
	return []string{fmt.Sprintf("%s: %s ok (%d rows, %d parts)", state, path, rowCount, len(parts))}, nil
}

// lookFile is the name of the helper report an agent may leave next to its PNGs.
const lookFile = "look.tsv"

// checkLookBeside refuses a PNG pass when a look.tsv sits in the directory of
// a cited PNG and holds a non-ok row for state. It returns "" when no
// look.tsv exists there or the state's rows are all ok. Rows of other states
// never block.
func checkLookBeside(pngs []string, state string) string {
	var seen []string
	for _, png := range pngs {
		dir := filepath.Dir(png)
		if slices.Contains(seen, dir) {
			continue
		}
		seen = append(seen, dir)
		path := filepath.Join(dir, lookFile)
		data, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Sprintf("state %q: cannot read %s next to the PNGs: %v", state, path, err)
		}
		for i, line := range strings.Split(string(data), "\n") {
			fields := strings.Split(line, "\t")
			if len(fields) != 6 || unescapeLook.Replace(fields[0]) != state || fields[5] == "ok" {
				continue
			}
			return fmt.Sprintf("pass refused for state %q: %s row %d is %q (%s); fix it or record fail: %s",
				state, path, i+1, fields[5], fields[2], line)
		}
	}
	return ""
}
