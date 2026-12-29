package mockcapture

import (
	"regexp"
	"strings"
)

// A relative age grows between saving a mock and checking the build, so it
// compares as one placeholder. Text with no "ago", such as a countdown, stays.
var relativeAge = regexp.MustCompile(`(?i)(<\s?)?\b\d+\s?` + ageUnit + `(\s\d+\s?` + ageUnit + `)?\s+ago\b`)

const ageUnit = `(s|m|h|d|w|mo|y|secs?|seconds?|mins?|minutes?|hrs?|hours?|days?|weeks?|months?|years?)`

func maskAges(value string) string {
	return relativeAge.ReplaceAllString(value, "<age>")
}

func sameButAge(a, b string) bool { return maskAges(a) == maskAges(b) }

// onlyAgeDiffers marks an element whose width follows the length of an age.
func onlyAgeDiffers(a, b string) bool {
	a, b = lookSpace(a), lookSpace(b)
	return a != b && sameButAge(a, b)
}

// partWords is a part's own text and that of its inner elements.
func partWords(reading lookReading) string {
	words := []string{reading.Values["text"]}
	for _, node := range reading.Tree {
		words = append(words, node.Words)
	}
	return strings.Join(words, " ")
}
