// Package linkparse finds the web addresses in a chat's messages.
package linkparse

import (
	"cmp"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/elentok/gx/server/wire/chatlink"
	"github.com/elentok/gx/transcript"
)

var (
	// linkSchemeRE is where an address may start; the guard group keeps
	// "git+https://" and the like out.
	linkSchemeRE = regexp.MustCompile(`(?i)(^|[^a-z0-9+.-])(https?://)`)
	linkEndRE    = regexp.MustCompile("[\\s<>\"`]|\\]\\(")
)

// Links lists the addresses of the Person's and the Agent's messages, each
// once with its newest markdown label, the newest mention first.
func Links(msgs []transcript.ChatMessage) []chatlink.Link {
	type mention struct {
		label string
		seq   int
	}
	seen := map[string]mention{}
	seq := 0
	for _, m := range msgs {
		switch m.Kind {
		case transcript.ChatKindPrompt, transcript.ChatKindCommand, transcript.ChatKindText:
		default:
			continue
		}
		for _, at := range linkSchemeRE.FindAllStringSubmatchIndex(m.Text, -1) {
			url, label := linkAt(m.Text, at[4])
			if len(url) <= at[5]-at[4] { // a scheme with nothing after it
				continue
			}
			seq++
			seen[url] = mention{label: cmp.Or(label, seen[url].label), seq: seq}
		}
	}
	urls := slices.SortedFunc(maps.Keys(seen), func(a, b string) int { return seen[b].seq - seen[a].seq })
	out := make([]chatlink.Link, 0, len(urls))
	for _, u := range urls {
		out = append(out, chatlink.Link{URL: u, Label: seen[u].label})
	}
	return out
}

// linkAt reads the address that starts at text[start:]. A markdown destination
// is exact; a bare address loses the punctuation of the sentence around it.
func linkAt(text string, start int) (url, label string) {
	url = text[start:]
	if end := linkEndRE.FindStringIndex(url); end != nil {
		url = url[:end[0]]
	}
	before := strings.TrimSuffix(text[:start], "<")
	if head, ok := strings.CutSuffix(before, "]("); ok {
		if end := unopenedBracket(url); end >= 0 {
			return url[:end], linkLabel(head)
		}
		// `](url "title")` ends at the space, and `](<url>)` at the angle.
		if rest := text[start+len(url):]; strings.HasPrefix(rest, ` "`) || strings.HasPrefix(rest, ">)") {
			return url, linkLabel(head)
		}
	}
	for {
		trimmed := strings.TrimRight(url, ".,:;!?'*_~…”’")
		if n := len(trimmed); n > 0 && strings.IndexByte(")]}", trimmed[n-1]) >= 0 && unopenedBracket(trimmed) >= 0 {
			trimmed = trimmed[:n-1]
		}
		if trimmed == url {
			return url, ""
		}
		url = trimmed
	}
}

// unopenedBracket is the index of the first closing bracket of s that nothing
// in s opens, or -1.
func unopenedBracket(s string) int {
	var round, square, curly int
	for i, r := range s {
		switch r {
		case '(':
			round++
		case ')':
			round--
		case '[':
			square++
		case ']':
			square--
		case '{':
			curly++
		case '}':
			curly--
		}
		if round < 0 || square < 0 || curly < 0 {
			return i
		}
	}
	return -1
}

// linkLabel is the text of the markdown link whose "](" follows head.
func linkLabel(head string) string {
	depth := 0
	for i := len(head) - 1; i >= 0; i-- {
		switch head[i] {
		case ']':
			depth++
		case '[':
			if depth == 0 {
				return strings.TrimSpace(head[i+1:])
			}
			depth--
		}
	}
	return ""
}
