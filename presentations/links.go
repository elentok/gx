package presentations

import (
	"net/url"
	"strings"
)

// badLink returns the target of the first [label](target) in s that is not an
// http or https address, or "". A backslash escapes a marker, and nothing
// inside a `code` span is a link.
func badLink(s string) string {
	for i := 0; i < len(s); i = next(s, i) {
		if s[i] != '[' {
			continue
		}
		target, ok := linkAt(s, i)
		if !ok {
			continue
		}
		if u, err := url.Parse(target); err != nil || (u.Scheme != "http" && u.Scheme != "https") {
			if target == "" {
				return "()"
			}
			return target
		}
	}
	return ""
}

// next is the position after the token at i: an escaped character and a code
// span are one token each.
func next(s string, i int) int {
	switch s[i] {
	case '\\':
		return i + 2
	case '`':
		if end := strings.IndexByte(s[i+1:], '`'); end >= 0 {
			return i + end + 2
		}
	}
	return i + 1
}

// linkAt reads the link whose "[" is at i.
func linkAt(s string, i int) (string, bool) {
	end := closing(s, i, '[', ']', next)
	if end < 0 || end+1 >= len(s) || s[end+1] != '(' {
		return "", false
	}
	// A target is not Markdown: only its brackets have to pair up.
	stop := closing(s, end+1, '(', ')', func(_ string, i int) int { return i + 1 })
	if stop < 0 {
		return "", false
	}
	return strings.TrimSpace(s[end+2 : stop]), true
}

// closing is the position of the bracket that closes the one at i, or -1.
func closing(s string, i int, open, shut byte, step func(string, int) int) int {
	depth := 0
	for ; i < len(s); i = step(s, i) {
		switch s[i] {
		case open:
			depth++
		case shut:
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return -1
}
