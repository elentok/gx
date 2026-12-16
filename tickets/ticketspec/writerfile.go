package ticketspec

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/tickets/schema"
)

// PartsFileName is the file next to the manifest in which a writer hands in the
// WriterParts of slug, under the headings of the body.
func PartsFileName(slug string) string { return "draft-parts-" + slug + ".md" }

// WriterFile is the writer file of one ticket, read once.
type WriterFile struct {
	Path, Content string
	Exists        bool
}

// LoadWriterFile reads the writer file of slug; a missing file is Exists=false.
func LoadWriterFile(manifest, slug string) (WriterFile, error) {
	path := filepath.Join(filepath.Dir(manifest), PartsFileName(slug))
	content, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return WriterFile{}, err
	}
	return WriterFile{path, string(content), err == nil}, nil
}

// Dropped names each piece of the writer file that does not reach the body:
// ParseWriterParts reads over it, or RenderDraftBody leaves it out.
func (f WriterFile) Dropped(mockStates bool) []string {
	var out []string
	drop := func(format string, a ...any) {
		out = append(out, "writer file: "+fmt.Sprintf(format, a...))
	}
	// firstUnread is the first line of text ahead of the line heading.
	firstUnread := func(text, heading string) string {
		for line := range strings.SplitSeq(text, "\n") {
			if line = strings.TrimSpace(line); line != "" {
				if line == heading {
					return ""
				}
				return line
			}
		}
		return ""
	}
	preamble, sections := schema.SplitSections(f.Content)
	if line := firstUnread(preamble, ""); line != "" {
		drop("`%s` stands before the first writer part", line)
	}
	seen := map[string]bool{}
	for _, s := range sections {
		part, known := writerPartTable[s.Name]
		switch {
		case !known:
			drop("`## %s` is not a writer part", s.Name)
		case seen[s.Name]:
			drop("the second `## %s` is not read", s.Name)
		case s.Name == "Mock check" && !mockStates && strings.TrimSpace(s.Content) != "":
			drop("`## Mock check`: the ticket has no mock states")
		case part.heading != "":
			if line := firstUnread(s.Content, part.heading); line != "" {
				drop("`%s` in `## %s` is not under `%s`", line, s.Name, part.heading)
			}
		}
		seen[s.Name] = true
	}
	return out
}
