package schema

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// HeadingTitle returns body's first `# ` heading, without a leading
// "<identifier> — " prefix. It returns "" when there is no heading or the
// heading is only the identifier, so the caller keeps the slug title — the
// slug is lowercase and loses acronyms ("Os notifier"), the heading doesn't.
// Lines inside code fences are skipped: a shell comment is not a heading.
func HeadingTitle(body, identifier string) string {
	inFence := false
	for line := range strings.Lines(body) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence || !strings.HasPrefix(line, "# ") {
			continue
		}
		heading := strings.TrimSpace(line[2:])
		if rest, ok := cutIDPrefix(heading, identifier); ok {
			heading = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(rest), "—–-:"))
		}
		return heading
	}
	return ""
}

// cutIDPrefix cuts identifier off the start of heading, ignoring leading
// zeros on either side ("1 — X" on ticket 01). It only cuts at a word
// boundary, so "07b split" on ticket 07 is not an id prefix.
func cutIDPrefix(heading, identifier string) (rest string, ok bool) {
	core := strings.TrimLeft(identifier, "0")
	if core == "" {
		return "", false
	}
	rest, ok = strings.CutPrefix(strings.TrimLeft(heading, "0"), core)
	if !ok || rest == "" {
		return rest, ok
	}
	r, _ := utf8.DecodeRuneInString(rest)
	return rest, unicode.IsSpace(r) || strings.ContainsRune("—–-:", r)
}
