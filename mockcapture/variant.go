package mockcapture

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"unicode"

	"github.com/elentok/gx/tickets/mockmisses"
	"golang.org/x/net/html"
)

// A variant is a state saved without the parts that a later ticket builds. It is
// stored next to the full state, marked with leftOutAttr, and hidden so that a
// person who opens the file sees only full states.
const leftOutAttr = mockmisses.LeftOutAttr

// reachScript is a function that says whether selector matches, and only inside
// the left-out parts. It drops the hiding rule first, because some selectors
// pass over hidden elements; the page is not captured afterwards.
const reachScript = `async (page, selector, names) => {
  await page.evaluate(() => document.querySelector('style[data-mock-hide]')?.remove());
  return page.locator(selector).evaluateAll((found, names) => found.length > 0 &&
    found.every(el => names.some(n => el.closest('[data-mock-part="' + CSS.escape(n) + '"]'))), names);
}`

// leftOutSet is the form that identifies a variant: order and repeats of the
// names do not matter.
func leftOutSet(names []string) []string {
	set := slices.Clone(names)
	slices.Sort(set)
	return slices.Compact(set)
}

func checkLeftOut(names []string) error {
	for _, name := range names {
		// The stored attribute separates names by spaces.
		if name == "" || strings.ContainsFunc(name, unicode.IsSpace) {
			return fmt.Errorf("--leave-out: bad part name %q", name)
		}
	}
	return nil
}

// hideFunction is a function of the document that hides the parts, or "" for
// none. capture.js knows the rule's mark and keeps it out of the mock.
func hideFunction(names []string) string {
	if len(names) == 0 {
		return ""
	}
	data, _ := json.Marshal(names) // strings always marshal
	return `() => {
  if (document.querySelector('style[data-mock-hide]')) return;
  const style = document.createElement('style');
  style.setAttribute('data-mock-hide', '');
  style.textContent = ` + string(data) + `.map(n => '[data-mock-part="' + CSS.escape(n) + '"]').join(',') + ' { display: none !important }';
  (document.head ?? document.documentElement).append(style);
}`
}

// withLeftOut says which parts a failed click ran without: a state that only
// one of them can reach cannot be saved without it.
func withLeftOut(err error, leftOut []string) error {
	if len(leftOut) == 0 {
		return err
	}
	return fmt.Errorf("%w (left out: %s)", err, strings.Join(leftOut, ", "))
}

// checkMatched refuses a left-out name that no state of the run holds.
func checkMatched(leftOut []string, matched map[string]bool) error {
	var bad []string
	for _, name := range leftOut {
		if !matched[name] {
			bad = append(bad, fmt.Sprintf("--leave-out: no element is named %q in any state", name))
		}
	}
	if len(bad) > 0 {
		return errors.New(strings.Join(bad, "\n"))
	}
	return nil
}

// checkFullStates refuses a --leave-out run whose out file lacks a full state.
func checkFullStates(out string, names []string) error {
	src, err := os.ReadFile(out)
	if err != nil {
		return fmt.Errorf("--leave-out needs the full states %q in %s: %w", names, out, err)
	}
	states, err := Parse(src)
	if err != nil {
		return fmt.Errorf("%s: %w", out, err)
	}
	for _, name := range names {
		if !slices.ContainsFunc(states, func(s State) bool { return s.Name == name }) {
			return fmt.Errorf("state %q: --leave-out needs %s to hold its full state", name, out)
		}
	}
	return nil
}

// stateSpan is where one state element lies in the file.
type stateSpan struct {
	name       string
	variant    bool
	leftOut    string
	start, end int
	// tagEnd is where the start tag ends.
	tagEnd int
}

func stateSpans(src []byte) ([]stateSpan, error) {
	z := html.NewTokenizer(bytes.NewReader(src))
	var spans []stateSpan
	var tag string
	pos, depth := 0, 0
	for {
		tt := z.Next()
		raw := len(z.Raw())
		if tt == html.ErrorToken {
			if z.Err() != io.EOF {
				return nil, z.Err()
			}
			if depth > 0 {
				return nil, fmt.Errorf("unclosed <%s data-mock-state>", tag)
			}
			return spans, nil
		}
		token := z.Token()
		switch {
		case depth == 0 && tt == html.StartTagToken:
			span := stateSpan{start: pos, tagEnd: pos + raw}
			isState := false
			for _, a := range token.Attr {
				switch a.Key {
				case "data-mock-state":
					span.name, isState = a.Val, true
				case leftOutAttr:
					span.leftOut, span.variant = a.Val, true
				}
			}
			if isState {
				spans = append(spans, span)
				tag, depth = token.Data, 1
			}
		case depth > 0 && token.Data == tag && tt == html.StartTagToken:
			depth++
		case depth > 0 && token.Data == tag && tt == html.EndTagToken:
			if depth--; depth == 0 {
				spans[len(spans)-1].end = pos + raw
			}
		}
		pos += raw
	}
}

// mergeVariants returns src with each section as the variant of its state for
// leftOut: in place of the old one, or else right after the full state.
func mergeVariants(src []byte, sections []section, leftOut []string) (string, error) {
	spans, err := stateSpans(src)
	if err != nil {
		return "", err
	}
	key := strings.Join(leftOut, " ")
	texts := map[string]string{}
	for _, s := range sections {
		texts[s.name] = strings.TrimSuffix(s.text, "\n")
	}
	has := map[string]bool{}
	for _, span := range spans {
		if span.variant && strings.Join(leftOutSet(strings.Fields(span.leftOut)), " ") == key {
			has[span.name] = true
		}
	}
	var b strings.Builder
	copied := 0
	for _, span := range spans {
		text, listed := texts[span.name]
		if !listed {
			continue
		}
		switch {
		case span.variant && strings.Join(leftOutSet(strings.Fields(span.leftOut)), " ") == key:
			b.Write(src[copied:span.start])
			b.WriteString(text)
			copied = span.end
		case !span.variant && !has[span.name]:
			b.Write(src[copied:span.end])
			b.WriteByte('\n')
			b.WriteString(text)
			copied = span.end
		}
	}
	b.Write(src[copied:])
	return b.String(), nil
}
