package recovery

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/elentok/gx/tickets/schema"
)

var (
	// OutsideTextLine is how a follow-up holds text from outside gx.
	OutsideTextLine = schema.OutsideTextLine
	oneLine         = schema.OneLine
)

func dedupeLine(key string) string { return "Dedupe key: " + oneLine(key) }

// hasDedupeLine reports whether a whole line of body's Evidence section names key.
func hasDedupeLine(body, key string) bool {
	return slices.Contains(strings.Split(schema.Section(body, "Evidence"), "\n"), dedupeLine(key))
}

// appendEntry adds entry as a new paragraph at the end of an Evidence text.
func appendEntry(evidence, entry string) string {
	existing := strings.TrimRight(evidence, "\n")
	if strings.TrimSpace(existing) == "" {
		return "\n" + entry + "\n"
	}
	return existing + "\n\n" + entry + "\n"
}

// countRepeat notes one repeat seen in source on date in an Evidence text: it
// adds that pair's line, or raises the count on the line already there.
func countRepeat(evidence, source, date string) string {
	seen := fmt.Sprintf("Seen again in %s on %s", oneLine(source), date)
	pattern := regexp.MustCompile(`^` + regexp.QuoteMeta(seen) + `(?: \((\d+) times\))?\.$`)
	lines := strings.Split(evidence, "\n")
	for i, line := range lines {
		m := pattern.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		count := 1
		if m[1] != "" {
			count, _ = strconv.Atoi(m[1])
		}
		lines[i] = fmt.Sprintf("%s (%d times).", seen, count+1)
		return strings.Join(lines, "\n")
	}
	return appendEntry(evidence, seen+".")
}
