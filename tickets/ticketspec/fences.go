package ticketspec

import (
	"iter"
	"strings"
)

// fenceLine is one line of text with its code-fence state.
type fenceLine struct {
	Text    string
	InFence bool
	// Info is the opening fence's info string (e.g. "text"); empty outside a fence.
	Info string
	// N is the index of the line in the text split on "\n".
	N int
}

// fenceLines yields every line of text except the ``` delimiter lines
// themselves. A fence left open runs to the end of the text.
func fenceLines(text string) iter.Seq[fenceLine] {
	return func(yield func(fenceLine) bool) {
		inFence, info := false, ""
		n := -1
		for line := range strings.SplitSeq(text, "\n") {
			n++
			if trimmed := strings.TrimSpace(line); strings.HasPrefix(trimmed, "```") {
				inFence = !inFence
				info = ""
				if inFence {
					info = strings.TrimSpace(strings.TrimPrefix(trimmed, "```"))
				}
				continue
			}
			if !yield(fenceLine{Text: line, InFence: inFence, Info: info, N: n}) {
				return
			}
		}
	}
}
