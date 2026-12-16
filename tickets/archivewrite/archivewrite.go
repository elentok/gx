// Package archivewrite finds the lines of a ticket body that ask for a write to
// an archived epic, which is read-only.
package archivewrite

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/elentok/gx/tickets"
)

// Archive is a project's name and its archived epics. An epic that also has a
// live folder is not archived.
type Archive struct {
	Project string
	Names   []string
}

// Load reads the archive of the project at projectDir; nil when it has none.
func Load(projectDir string) *Archive {
	names, _ := tickets.ArchivedEpicNames(projectDir)
	a := &Archive{Project: tickets.ProjectName(projectDir)}
	for name := range names {
		if info, err := os.Stat(filepath.Join(projectDir, name)); err == nil && info.IsDir() {
			continue
		}
		a.Names = append(a.Names, name)
	}
	if len(a.Names) == 0 {
		return nil
	}
	slices.Sort(a.Names)
	return a
}

var writeCueRe = regexp.MustCompile(`(?i)\b(?:write|edit|update|correct|append|amend|record)\b|\bgx tickets (?:section|set|add|close|move|block|summary add)\b`)

// Warnings is one warning per archived epic that a line of text both names
// (project:epic, project:epic/ID, epic/ID, or the slug alone in a code span)
// and asks to write. It reads prose, so it only warns. A nil Archive has none.
func (a *Archive) Warnings(text string) []string {
	if a == nil {
		return nil
	}
	var out []string
	for _, name := range a.Names {
		n := regexp.QuoteMeta(name)
		named := regexp.MustCompile(`(?:^|[^\w:/-])(?:` + regexp.QuoteMeta(a.Project) + `:` + n + `(?:/[0-9]\w*)?|` + n + `/[0-9]\w*)(?:[^\w-]|$)|` + "`" + n + "`")
		for line := range strings.Lines(text) {
			if named.MatchString(line) && writeCueRe.MatchString(line) {
				out = append(out, fmt.Sprintf("%s:%s is in an archived epic and read-only: a ticket cannot write to it", a.Project, name))
				break
			}
		}
	}
	return out
}
