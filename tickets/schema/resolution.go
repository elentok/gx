package schema

import "strings"

const (
	reasonPrefix = "- reason:"
	notePrefix   = "- note:"
)

// OriginalPrefix starts the Resolution line recording the address a ticket was
// moved from.
const OriginalPrefix = "- original: "

// Resolution is the "## Resolution" section of a closed or moved ticket. It is
// the one writer and reader of that section.
type Resolution struct {
	Reason string
	// Note is the person's or judge's note, without the kept address.
	Note string
	// Original is the address the ticket was moved from, empty when none.
	Original string
	// Kept is the ticket a duplicate keeps. Render writes it before the note and
	// ParseResolution reads it back for a duplicate.
	Kept string
}

// Render is the section content, with a trailing newline.
func (r Resolution) Render() string {
	var out string
	if r.Reason != "" {
		out = reasonPrefix + " " + r.Reason + "\n"
	}
	if note := strings.TrimSpace(r.Kept + " " + strings.TrimSpace(r.Note)); note != "" {
		out += notePrefix + " " + note + "\n"
	}
	if r.Original != "" {
		out += OriginalPrefix + r.Original + "\n"
	}
	return out
}

// ParseResolution reads the Resolution section of body. Lines it does not know
// are added to Note, so a hand-written note still shows.
func ParseResolution(body string) Resolution {
	var r Resolution
	var note string
	var extra []string
	for line := range strings.SplitSeq(Section(body, "Resolution"), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "":
		case strings.HasPrefix(line, reasonPrefix):
			r.Reason = strings.TrimSpace(strings.TrimPrefix(line, reasonPrefix))
		case strings.HasPrefix(line, notePrefix):
			note = strings.TrimSpace(strings.TrimPrefix(line, notePrefix))
		case strings.HasPrefix(line, OriginalPrefix):
			r.Original = strings.TrimSpace(strings.TrimPrefix(line, OriginalPrefix))
		default:
			extra = append(extra, line)
		}
	}
	if r.Reason == "duplicate" {
		var rest string
		r.Kept, rest, _ = strings.Cut(note, " ")
		note = strings.TrimSpace(rest)
	}
	r.Note = strings.Join(append([]string{note}, extra...), "\n")
	r.Note = strings.TrimSpace(r.Note)
	return r
}
