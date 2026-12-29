// Package followupmatch finds the tickets that already cover a failure. It
// lives outside tickets to keep that package under its size limit.
//
// A name is a Go test, a test file, a bare web flow number or a web test title.
// A title is `describe › title`, and a flow title opens with "N. ".
package followupmatch

import (
	"regexp"
	"slices"
	"strings"

	"github.com/elentok/gx/brief/argnames"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

const gap = `(?:[ \t]+|[ \t]*\n[ \t]*)`

var (
	digits        = regexp.MustCompile(`\d+`)
	onlyDigits    = regexp.MustCompile(`^\d+$`)
	leadingNumber = regexp.MustCompile(`^(\d+)\. `)
	trailingGroup = regexp.MustCompile(`\s*\(([^()]*)\)\s*$`)
	plusNumber    = regexp.MustCompile(`\+\s*(\d+)`)

	// The places a ticket's text lists flow numbers. A bare number anywhere else
	// is a count or a line, so it matches nothing. A list may wrap to the next
	// line but not cross a blank one, where another paragraph starts.
	flowLists = []*regexp.Regexp{
		regexp.MustCompile(`(?i)\bflows?` + gap + `((?:\d+(?:\s*,\s*(?:and\s+)?|\s+and\s+))*\d+)`),
		regexp.MustCompile(`\.e2e\.ts(?::\d+){0,2}((?:` + gap + `\d+)+)`),
		regexp.MustCompile("[\"'`“](\\d+)\\. "),
	}

	paragraphBreak = regexp.MustCompile(`\n[ \t]*\n`)
)

type query struct{ phrases, flows []string }

func parse(names []string) query {
	var q query
	for _, name := range names {
		if onlyDigits.MatchString(name) {
			q.flows = append(q.flows, name)
			continue
		}
		for segment := range strings.SplitSeq(name, " › ") {
			if m := leadingNumber.FindStringSubmatch(segment); m != nil {
				q.flows = append(q.flows, m[1])
			}
			for m := trailingGroup.FindStringSubmatch(segment); m != nil; m = trailingGroup.FindStringSubmatch(segment) {
				for _, plus := range plusNumber.FindAllStringSubmatch(m[1], -1) {
					q.flows = append(q.flows, plus[1])
				}
				segment = strings.TrimSuffix(segment, m[0])
			}
			if len(segment) >= argnames.MinTitleName {
				q.phrases = append(q.phrases, strings.ToLower(segment))
			}
		}
	}
	return q
}

func (q query) namedIn(text string) bool {
	text = strings.ToLower(text)
	return slices.ContainsFunc(q.phrases, func(p string) bool { return strings.Contains(text, p) })
}

func (q query) listedIn(text string) bool {
	for _, list := range flowLists {
		for _, m := range list.FindAllStringSubmatch(text, -1) {
			if slices.ContainsFunc(digits.FindAllString(m[1], -1), func(n string) bool { return slices.Contains(q.flows, n) }) {
				return true
			}
		}
	}
	return false
}

func (q query) matches(text string) bool { return q.namedIn(text) || q.listedIn(text) }

func problemText(t tickets.Ticket) string {
	return t.Title + "\n\n" + schema.Section(t.Body, "Problem")
}

var goTestName = regexp.MustCompile(`^(?:Test|Fuzz|Example)[\p{L}\p{N}_]*$`)

// inEvidence reports whether t's ## Evidence holds one of the Go test names, as
// a whole name. Evidence cites many files, so no other name is searched there.
func inEvidence(t tickets.Ticket, names []string) bool {
	evidence := schema.Section(t.Body, "Evidence")
	return slices.ContainsFunc(names, func(name string) bool {
		return goTestName.MatchString(name) &&
			regexp.MustCompile(`(?i)(?:^|[^\p{L}\p{N}_])`+name+`(?:$|[^\p{L}\p{N}_])`).MatchString(evidence)
	})
}

// MentionsAny reports whether t's title or ## Problem names one of names or
// lists its flow number, or its ## Evidence holds one that is a Go test name.
func MentionsAny(t tickets.Ticket, names ...string) bool {
	return parse(names).matches(problemText(t)) || inEvidence(t, names)
}

// NamesAny is MentionsAny without flow numbers, for an archived follow-up: it is
// shared by every ticket made from it, so its flow lists would label them all.
func NamesAny(t tickets.Ticket, names ...string) bool {
	return parse(names).namedIn(problemText(t)) || inEvidence(t, names)
}

// MadeMentionsAny is MentionsAny over the own text of a ticket made from
// follow-ups, without what it declares out of scope.
func MadeMentionsAny(t tickets.Ticket, names ...string) bool {
	text := t.Title + "\n\n" + schema.Section(t.Body, "What to build") + "\n\n" + schema.Section(t.Body, "Test seams")
	paragraphs := slices.DeleteFunc(paragraphBreak.Split(text, -1), func(p string) bool {
		return strings.HasPrefix(strings.TrimSpace(p), "Out of scope")
	})
	return parse(names).matches(strings.Join(paragraphs, "\n\n"))
}
