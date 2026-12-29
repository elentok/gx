package claimpath

import (
	"regexp"
	"slices"
	"strings"
)

var (
	otherRepoRe = regexp.MustCompile(`(?i)\bin the ([\w.-]+) repo\b`)
	// "in the <word> repo" with one of these means this checkout.
	thisRepoWords = []string{"same", "current", "whole", "entire", "this"}
)

// DropOtherRepoLines drops the lines that name another repo: their spans are
// not claims about this checkout.
func DropOtherRepoLines(text string) string {
	lines := strings.Split(text, "\n")
	return strings.Join(slices.DeleteFunc(lines, func(line string) bool {
		return slices.ContainsFunc(otherRepoRe.FindAllStringSubmatch(line, -1), func(m []string) bool {
			return !slices.Contains(thisRepoWords, strings.ToLower(m[1]))
		})
	}), "\n")
}
