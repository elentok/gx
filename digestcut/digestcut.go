// Package digestcut shortens tool results in session digests, whatever
// transcript format they came from.
package digestcut

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

const (
	lineLimit = 30
	charLimit = 4000

	markerQuoteLimit = 80
)

// Digest shows the tool results of one digest file. It owns the order: redact,
// then cut, then repeat detection. A cut before redaction can leave half a
// secret, which no replacer matches.
type Digest struct {
	redact *strings.Replacer
	// results maps a key to the line that finds its result in the digest. The
	// line is empty when no line of the result could be quoted.
	results map[string]string
	// texts holds the shown text of every remembered result.
	texts []string
	reads map[fileRead]bool
}

type fileRead struct{ path, full string }

// New returns a Digest that redacts every result with redact.
func New(redact *strings.Replacer) *Digest {
	return &Digest{redact: redact}
}

var cutLineRE = regexp.MustCompile(`^\.\.\. \(\d+ (lines|characters) omitted\)$`)

// Show returns body redacted and then cut. repeatMarker is set when key was
// shown before; key is compared raw, before redaction and cuts. A blank body is
// remembered as nothing, whatever its key.
func (d *Digest) Show(key, body string) (shown, repeatMarker string) {
	shown = chars(HeadAndTail(d.redact.Replace(body), lineLimit), charLimit)
	if strings.TrimSpace(body) == "" {
		return shown, ""
	}
	if quote, ok := d.results[key]; ok {
		if quote == "" {
			return shown, ""
		}
		return shown, "(same output as an earlier result that starts: " + quote + ")"
	}
	if d.results == nil {
		d.results = map[string]string{}
	}
	d.results[key] = d.quote(shown)
	d.texts = append(d.texts, shown)
	return shown, ""
}

// quote picks the first line of shown that finds it among the earlier results.
func (d *Digest) quote(shown string) string {
	for line := range strings.SplitSeq(shown, "\n") {
		line = strings.TrimSpace(line)
		if runes := []rune(line); len(runes) > markerQuoteLimit {
			line = string(runes[:markerQuoteLimit])
		}
		if !strings.ContainsFunc(line, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) ||
			cutLineRE.MatchString(line) {
			continue
		}
		if !slices.ContainsFunc(d.texts, func(t string) bool { return strings.Contains(t, line) }) {
			return line
		}
	}
	return ""
}

// RepeatRead returns a marker when this file was read with this body before.
func (d *Digest) RepeatRead(path, full string) (string, bool) {
	key := fileRead{path, full}
	if d.reads[key] {
		return "(same body as the earlier read of " + path + ")", true
	}
	if d.reads == nil {
		d.reads = map[fileRead]bool{}
	}
	d.reads[key] = true
	return "", false
}

// HeadAndTail keeps the first and last limit/2 lines of text and replaces the
// middle with an omitted-lines marker. The end of a result (an error, a test
// summary) is usually what matters, so a head-only cut is not enough.
func HeadAndTail(text string, limit int) string {
	lines := strings.Split(text, "\n")
	if len(lines) <= limit {
		return text
	}
	keep := limit / 2
	omitted := len(lines) - 2*keep
	out := append([]string{}, lines[:keep]...)
	out = append(out, fmt.Sprintf("... (%d lines omitted)", omitted))
	out = append(out, lines[len(lines)-keep:]...)
	return strings.Join(out, "\n")
}

// chars is HeadAndTail by characters, for the few very wide lines.
func chars(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	keep := limit / 2
	return fmt.Sprintf("%s\n... (%d characters omitted)\n%s",
		string(runes[:keep]), len(runes)-2*keep, string(runes[len(runes)-keep:]))
}
