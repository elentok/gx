package mockmisses

import (
	"bytes"
	"os"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// HoldsWebStates reports whether file has a state that `gx mock save` stored
// from a web page: one with a fixture scenario, or one that holds the saved page
// in an iframe. A hand-written state has neither. A file that cannot be read
// holds none.
func HoldsWebStates(file string) bool {
	src, err := os.ReadFile(file)
	if err != nil {
		return false
	}
	root, err := html.Parse(bytes.NewReader(src))
	if err != nil {
		return false
	}
	for n := range root.Descendants() {
		if !hasAttr(n, "data-mock-state") {
			continue
		}
		if hasAttr(n, "data-mock-scenario") {
			return true
		}
		for c := range n.ChildNodes() {
			if c.DataAtom == atom.Iframe && hasAttr(c, "srcdoc") {
				return true
			}
		}
	}
	return false
}

func hasAttr(n *html.Node, key string) bool {
	for _, a := range n.Attr {
		if a.Key == key {
			return true
		}
	}
	return false
}
