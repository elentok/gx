package mockmisses

import (
	"bytes"
	"os"
	"slices"
	"strings"

	"golang.org/x/net/html"
)

// The attributes of a state element that is a variant: the space-separated parts
// it was saved without, and the mark of a state that only one of them can reach,
// which therefore holds no document.
const (
	LeftOutAttr     = "data-mock-left-out"
	UnreachableAttr = "data-mock-unreachable"
)

// Unreachable says whether file marks the variant of state without leftOut,
// which is sorted, as unreachable.
func Unreachable(file, state string, leftOut []string) bool {
	if len(leftOut) == 0 {
		return false
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return false
	}
	root, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return false
	}
	for n := range root.Descendants() {
		attrs := map[string]string{}
		for _, a := range n.Attr {
			attrs[a.Key] = a.Val
		}
		names := strings.Fields(attrs[LeftOutAttr])
		slices.Sort(names)
		if attrs["data-mock-state"] == state && attrs[UnreachableAttr] == "true" && slices.Equal(slices.Compact(names), leftOut) {
			return true
		}
	}
	return false
}
