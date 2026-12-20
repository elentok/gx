package mockresults

import "strings"

// Difference is one "<part> <property>" entry of a recorded fail's note.
type Difference struct{ Part, Property string }

// Differences reads the differences a fail note names, separated by "; ".
// It is the one parse of that note.
func Differences(note string) []Difference {
	var out []Difference
	for d := range strings.SplitSeq(note, "; ") {
		part, prop, _ := strings.Cut(strings.TrimSpace(d), " ")
		out = append(out, Difference{part, strings.TrimSpace(prop)})
	}
	return out
}
