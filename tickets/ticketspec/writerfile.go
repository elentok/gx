package ticketspec

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/tickets/schema"
)

// PartsFileName is the file next to the manifest in which a writer hands in the
// WriterParts of slug, under the headings of the body.
func PartsFileName(slug string) string { return "draft-parts-" + slug + ".md" }

// RenderData is what `draft` rendered each body from, kept so that a hand-in
// renders the body again with the same facts.
type RenderData struct {
	Scenario string
	Tickets  []DraftTicket
}

// Ticket is the saved ticket of slug.
func (r RenderData) Ticket(slug string) (DraftTicket, bool) {
	for _, t := range r.Tickets {
		if t.Slug == slug {
			return t, true
		}
	}
	return DraftTicket{}, false
}

func renderDataPath(manifestPath string) string {
	return strings.TrimSuffix(manifestPath, filepath.Ext(manifestPath)) + ".render.json"
}

// WriteRenderData saves data beside the manifest.
func WriteRenderData(manifestPath string, data RenderData) error {
	out, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return os.WriteFile(renderDataPath(manifestPath), out, 0o644)
}

// ReadRenderData reads what WriteRenderData saved.
func ReadRenderData(manifestPath string) (RenderData, error) {
	var data RenderData
	in, err := os.ReadFile(renderDataPath(manifestPath))
	if err != nil {
		return data, err
	}
	return data, json.Unmarshal(in, &data)
}

// DroppedWriterText names each piece of a writer file that does not reach the
// body: ParseWriterParts reads over it, or RenderDraftBody leaves it out.
func DroppedWriterText(file string, mockStates bool) []string {
	// The heading under which a section's text is read; "" reads the whole section.
	readFrom := map[string]string{
		"What to build":       "",
		"Test seams":          detailsHeading,
		"Where to look":       detailsHeading,
		"Mock check":          stylingFactsHeading,
		"Acceptance criteria": "",
	}
	var out []string
	drop := func(format string, a ...any) {
		out = append(out, "writer file: "+fmt.Sprintf(format, a...))
	}
	// firstUnread is the first line of text ahead of the line heading.
	firstUnread := func(text, heading string) string {
		for line := range strings.SplitSeq(text, "\n") {
			switch line = strings.TrimSpace(line); line {
			case "":
			case heading:
				return ""
			default:
				return line
			}
		}
		return ""
	}
	preamble, sections := schema.SplitSections(file)
	if line := firstUnread(preamble, ""); line != "" {
		drop("`%s` stands before the first writer part", line)
	}
	seen := map[string]bool{}
	for _, s := range sections {
		heading, known := readFrom[s.Name]
		switch {
		case !known:
			drop("`## %s` is not a writer part", s.Name)
		case seen[s.Name]:
			drop("the second `## %s` is not read", s.Name)
		case s.Name == "Mock check" && !mockStates && strings.TrimSpace(s.Content) != "":
			drop("`## Mock check`: the ticket has no mock states")
		case heading != "":
			if line := firstUnread(s.Content, heading); line != "" {
				drop("`%s` in `## %s` is not under `%s`", line, s.Name, heading)
			}
		}
		seen[s.Name] = true
	}
	return out
}
