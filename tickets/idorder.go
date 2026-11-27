package tickets

import (
	"cmp"
	"strings"
)

// CompareIDs orders tickets by id, oldest first: by number, then by the letter
// suffix of a sub-ticket id.
func CompareIDs(a, b Ticket) int {
	return cmp.Or(
		cmp.Compare(a.Number, b.Number),
		cmp.Compare(len(a.Identifier), len(b.Identifier)),
		strings.Compare(a.Identifier, b.Identifier),
	)
}
