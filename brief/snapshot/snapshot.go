// Package snapshot picks the lines of a Playwright error-context.md worth
// printing.
package snapshot

import (
	"regexp"
	"slices"
	"strings"
)

var locatorQuoted = regexp.MustCompile(`'([^']{2,})'|"([^"]{2,})"`)

// Excerpt returns the lines of an error-context.md worth printing, up to
// limit: those that contain a string quoted in the failure's Locator
// line, then the cause lines (see snapshotCause). Without a match (a regex
// locator has no quoted string) it starts with the page head (see pageHead).
func Excerpt(failure, context string, limit int) []string {
	if context == "" {
		return nil
	}
	var terms []string
	for l := range strings.SplitSeq(failure, "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(l), "Locator:"); ok {
			for _, m := range locatorQuoted.FindAllStringSubmatch(rest, -1) {
				terms = append(terms, strings.ToLower(m[1]+m[2]))
			}
		}
	}
	var out []string
	add := func(lines []string, limit int, match func(low string) bool) {
		for _, l := range lines {
			if len(out) >= limit {
				return
			}
			if match(strings.ToLower(l)) && !slices.Contains(out, l) {
				out = append(out, l)
			}
		}
	}
	named := func(low string) bool {
		return slices.ContainsFunc(terms, func(t string) bool { return strings.Contains(low, t) })
	}
	var all []string
	for l := range strings.SplitSeq(context, "\n") {
		all = append(all, strings.TrimRight(l, " \r"))
	}
	// The error details repeat the locator, so only the page can say whether it
	// matched.
	page := pageSnapshot(all)
	if slices.ContainsFunc(page, func(l string) bool { return named(strings.ToLower(l)) }) {
		add(all, limit, named)
		add(all, limit, snapshotCause.MatchString)
		return out
	}
	out = slices.Clone(pageHead(page, limit))
	add(page, len(out)+limit, snapshotCause.MatchString)
	return out
}

// pageSnapshot is the yaml block of an error-context.md, or all of lines.
func pageSnapshot(lines []string) []string {
	start := slices.Index(lines, "```yaml")
	if start < 0 {
		return lines
	}
	lines = lines[start+1:]
	if end := slices.Index(lines, "```"); end >= 0 {
		lines = lines[:end]
	}
	return lines
}

var mainBlock = regexp.MustCompile(`^\s*- '?main\b`)

// pageHead returns up to limit lines of the page's main block or page.
func pageHead(page []string, limit int) []string {
	if start := slices.IndexFunc(page, mainBlock.MatchString); start >= 0 {
		page = page[start:]
		indent := indentOf(page[0])
		if end := slices.IndexFunc(page[1:], func(l string) bool { return indentOf(l) <= indent }); end >= 0 {
			page = page[:end+1]
		}
	}
	return page[:min(len(page), limit)]
}

func indentOf(l string) int { return len(l) - len(strings.TrimLeft(l, " ")) }

// snapshotCause matches a snapshot line that says why a flow failed even when
// the locator does not name it: an alert or status text such as "Saving
// stopped: ...". Lowercase, as it is matched against lowered lines.
var snapshotCause = regexp.MustCompile(`\b(alert|stopped|failed|error|cannot|unable)\b`)
