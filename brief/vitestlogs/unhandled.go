package vitestlogs

import (
	"regexp"
	"strings"
)

var caughtRe = regexp.MustCompile(`caught (\d+) unhandled errors?`)

// Unhandled reads vitest's "Unhandled Errors" block, which follows the JSON
// report: "N unhandled errors", the first message and its first frame.
func Unhandled(out []byte) string {
	s := string(out)
	i := strings.Index(s, "Unhandled Errors")
	if i < 0 {
		return ""
	}
	s = s[i:]
	count := "unhandled errors"
	if m := caughtRe.FindStringSubmatch(s); m != nil {
		count = m[1] + " unhandled errors"
		if m[1] == "1" {
			count = "1 unhandled error"
		}
	}
	lines := strings.Split(s, "\n")
	out2 := []string{count}
	start := -1
	for j, l := range lines {
		if j > 0 && strings.Contains(l, "⎯ Unhandled") {
			start = j + 1
			break
		}
	}
	if start < 0 {
		return count
	}
	for _, l := range lines[start:] {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "⎯") {
			break
		}
		if t == "" {
			continue
		}
		out2 = append(out2, l)
		if strings.HasPrefix(t, "❯") {
			break
		}
	}
	return strings.Join(out2, "\n")
}
