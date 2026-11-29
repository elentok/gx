package ticketlog

import (
	"regexp"
	"slices"
	"strings"

	"github.com/elentok/gx/tickets"
)

var (
	codeSpanPattern = regexp.MustCompile("`+([^`]+)`+")
	// A marker pair counts only when no word character touches its outer sides,
	// so identifiers and globs keep their characters. A double underscore is
	// left alone: it is far more often a dunder name than bold text.
	emphasisPatterns = []*regexp.Regexp{
		emphasisPattern(`\*\*\*`, `*`),
		emphasisPattern(`\*\*`, `*`),
		emphasisPattern(`\*`, `*`),
		emphasisPattern(`_`, `_`),
	}
)

func emphasisPattern(marker, char string) *regexp.Regexp {
	outer := `[^\pL\pN_*]`
	edge := `[^\s` + char + `]`
	return regexp.MustCompile(`(^|` + outer + `)` + marker +
		`(` + edge + `(?:.*?` + edge + `)??)` + marker + `($|` + outer + `)`)
}

// stripMarkers removes paired emphasis and code markers from one line.
func stripMarkers(line string) string {
	// Code is set aside first, so its content stays literal.
	var code []string
	line = codeSpanPattern.ReplaceAllStringFunc(line, func(span string) string {
		code = append(code, codeSpanPattern.FindStringSubmatch(span)[1])
		return "\x00"
	})
	for _, p := range emphasisPatterns {
		// A match consumes its neighbours, so an adjacent pair needs another pass.
		for next := p.ReplaceAllString(line, "$1$2$3"); next != line; next = p.ReplaceAllString(line, "$1$2$3") {
			line = next
		}
	}
	for _, c := range code {
		line = strings.Replace(line, "\x00", c, 1)
	}
	return strings.TrimSpace(line)
}

// PauseDetail is the pause text of t as the epic renders it. A ticket paused
// for an answer shows its open question's summary from the log; an old ticket
// that still carries a Needs Answer section falls back to that section. A
// ticket paused for a repair shows the first non-empty line after its Needs
// Repair heading, else of its latest repair event's reason, unclipped. An error
// ticket's text is what broke it. It is "" for any other status, and for a
// paused ticket with no such text.
func PauseDetail(e tickets.Epic, t tickets.Ticket) string {
	switch status := e.RenderedStatus(t); status {
	case tickets.StatusPausedAnswer:
		if evs, err := ReadLog(t.Path); err == nil {
			if q := OpenQuestion(evs); q != nil && q.Summary != "" {
				return stripMarkers(q.Summary)
			}
		}
		return headingLine(t.Body, tickets.LegacyAnswerHeading)
	case tickets.StatusPausedRepair:
		if line := headingLine(t.Body, tickets.LegacyRepairHeading); line != "" {
			return line
		}
		return repairReason(t.Path)
	case tickets.StatusError:
		for _, msg := range []string{t.ReadErr, t.GraphErr, t.BlockedByErr} {
			if msg != "" {
				return msg
			}
		}
		return "unrecognized status " + t.Status
	}
	return ""
}

// repairReason is the first line of the latest repair event's reason, or "".
func repairReason(ticketPath string) string {
	evs, err := ReadLog(ticketPath)
	if err != nil {
		return ""
	}
	for _, ev := range slices.Backward(evs) {
		if ev.Type == EventPauseRepair {
			return firstLine(strings.Split(ev.Reason, "\n"))
		}
	}
	return ""
}

// headingLine finds heading as an exact line in body and returns the first
// non-empty line after it, markers stripped, or "" if either isn't found.
func headingLine(body, heading string) string {
	lines := strings.Split(body, "\n")
	if i := slices.Index(lines, heading); i >= 0 {
		return firstLine(lines[i+1:])
	}
	return ""
}

// firstLine is the first non-empty line, markers stripped, or "".
func firstLine(lines []string) string {
	for _, line := range lines {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			return stripMarkers(trimmed)
		}
	}
	return ""
}
