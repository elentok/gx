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

// countRepeat notes one repeat seen in source on date: it adds that pair's line
// to Evidence, or raises the count on the line already there.
func countRepeat(body, source, date string) string {
	seen := fmt.Sprintf("Seen again in %s on %s", oneLine(source), date)
	pattern := regexp.MustCompile(`^` + regexp.QuoteMeta(seen) + `(?: \((\d+) times\))?\.$`)
	counted := false
	updated := schema.UpdateSection(body, "Evidence", func(content string) string {
		lines := strings.Split(content, "\n")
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
			counted = true
			break
		}
		return strings.Join(lines, "\n")
	})
	if counted {
		return updated
	}
	return schema.AppendToSection(body, "Evidence", seen+".")
}
