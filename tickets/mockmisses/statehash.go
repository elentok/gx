package mockmisses

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"slices"

	"golang.org/x/net/html"
)

// unhashedAttrs change without changing what a state looks like or how it is
// built: the save stamp, the prototype's clicks, the size's justification and
// who changed the build clicks.
var unhashedAttrs = []string{
	"data-mock-branch", "data-mock-commit", "data-mock-time", "data-mock-clicks", "data-mock-size-reason",
	"data-mock-build-clicks-by", "data-mock-build-clicks-time",
}

// StateHashes is the content hash of each state of a mock file, over the state's
// element and every variant of it. It is nil for a file it cannot read.
func StateHashes(file string) map[string]string {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	return StateHashesOf(data)
}

// StateHashesOf is StateHashes of a file already read.
func StateHashesOf(data []byte) map[string]string {
	root, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	elements := map[string]*bytes.Buffer{}
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		i := slices.IndexFunc(n.Attr, func(a html.Attribute) bool { return a.Key == "data-mock-state" })
		if i < 0 {
			continue
		}
		name := n.Attr[i].Val
		if elements[name] == nil {
			elements[name] = &bytes.Buffer{}
		}
		kept := *n
		kept.Attr = slices.DeleteFunc(slices.Clone(n.Attr), func(a html.Attribute) bool { return slices.Contains(unhashedAttrs, a.Key) })
		if err := html.Render(elements[name], &kept); err != nil {
			return nil
		}
	}
	hashes := make(map[string]string, len(elements))
	for name, b := range elements {
		sum := sha256.Sum256(b.Bytes())
		hashes[name] = hex.EncodeToString(sum[:])
	}
	return hashes
}
