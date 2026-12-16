package mockcapture

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// defaultHeight is the viewport height of a hand-written state that names none.
const defaultHeight = 800

// State is one data-mock-state element of a stored mock.
type State struct {
	Name          string
	Width, Height int
	// Saved is the iframe form: Document is the page held in the srcdoc. A
	// hand-written state is part of the mock file itself.
	Saved    bool
	Document string
	// Index is the state's position among the file's state elements.
	Index int
	// Parts holds one entry per data-mock-part element, so a name may repeat.
	Parts []string
}

// Parse reads the states of a stored mock, in document order.
func Parse(src []byte) ([]State, error) {
	root, err := html.Parse(bytes.NewReader(src))
	if err != nil {
		return nil, err
	}
	var states []State
	for n := range root.Descendants() {
		name, ok := attr(n, "data-mock-state")
		if !ok {
			continue
		}
		s, err := parseState(n, name)
		if err != nil {
			return nil, err
		}
		s.Index = len(states)
		states = append(states, s)
	}
	if len(states) == 0 {
		return nil, errors.New("no data-mock-state element")
	}
	return states, nil
}

func parseState(n *html.Node, name string) (State, error) {
	s := State{Name: name}
	if !safeName(name) {
		return s, fmt.Errorf("bad state name %q", name)
	}
	var err error
	if s.Width, err = size(n, name, "data-mock-width", 0); err != nil {
		return s, err
	}
	partsRoot, height := n, defaultHeight
	if doc, ok := savedDocument(n); ok {
		s.Saved, s.Document, height = true, doc, 0
		if partsRoot, err = html.Parse(strings.NewReader(doc)); err != nil {
			return s, err
		}
	}
	if s.Height, err = size(n, name, "data-mock-height", height); err != nil {
		return s, err
	}
	for d := range partsRoot.Descendants() {
		if part, ok := attr(d, "data-mock-part"); ok {
			if strings.ContainsAny(part, `/\`) {
				return s, fmt.Errorf("state %q: bad part name %q", name, part)
			}
			s.Parts = append(s.Parts, part)
		}
	}
	return s, nil
}

// safeName reports whether a state name can be part of a file name.
func safeName(name string) bool {
	return name != "" && !strings.ContainsAny(name, `/\`)
}

// size reads a pixel attribute. fallback 0 makes the attribute required.
func size(n *html.Node, state, key string, fallback int) (int, error) {
	value, ok := attr(n, key)
	if !ok {
		if fallback > 0 {
			return fallback, nil
		}
		return 0, fmt.Errorf("state %q has no %s", state, key)
	}
	px, err := strconv.Atoi(value)
	if err != nil || px <= 0 {
		return 0, fmt.Errorf("state %q: %s is not a pixel count: %q", state, key, value)
	}
	return px, nil
}

// SplitSaved returns src with the content of each saved state cut out (the
// state's own start and end tags stay), and each saved document, decoded as
// State.Document. It uses the tokenizer because nodes carry no offsets, and
// savedDocument decides what is saved.
func SplitSaved(src []byte) (rest string, docs []string, err error) {
	z := html.NewTokenizer(bytes.NewReader(src))
	var b strings.Builder
	pos, copied := 0, 0
	var tag string
	depth, innerStart := 0, 0
	for {
		tt := z.Next()
		raw := len(z.Raw())
		if tt == html.ErrorToken {
			if z.Err() != io.EOF {
				return "", nil, z.Err()
			}
			if depth > 0 {
				return "", nil, fmt.Errorf("unclosed <%s data-mock-state>", tag)
			}
			b.Write(src[copied:])
			return b.String(), docs, nil
		}
		nameBytes, hasAttr := z.TagName()
		name := string(nameBytes)
		switch {
		case depth == 0 && tt == html.StartTagToken && hasAttr && hasStateAttr(z):
			tag, depth, innerStart = name, 1, pos+raw
		case depth > 0 && name == tag && tt == html.StartTagToken:
			depth++
		case depth > 0 && name == tag && tt == html.EndTagToken:
			if depth--; depth == 0 {
				if doc, ok := savedInner(tag, src[innerStart:pos]); ok {
					b.Write(src[copied:innerStart])
					copied = pos
					docs = append(docs, doc)
				}
			}
		}
		pos += raw
	}
}

// hasStateAttr reports whether the tokenizer's current start tag has data-mock-state.
func hasStateAttr(z *html.Tokenizer) bool {
	for {
		key, _, more := z.TagAttr()
		if string(key) == "data-mock-state" {
			return true
		}
		if !more {
			return false
		}
	}
}

// savedInner applies savedDocument to the content of a state element.
func savedInner(tag string, inner []byte) (string, bool) {
	ctx := &html.Node{Type: html.ElementNode, Data: tag, DataAtom: atom.Lookup([]byte(tag))}
	kids, err := html.ParseFragment(bytes.NewReader(inner), ctx)
	if err != nil {
		return "", false
	}
	for _, k := range kids {
		ctx.AppendChild(k)
	}
	return savedDocument(ctx)
}

// savedDocument returns the srcdoc of a state that holds only an iframe.
// mocklint reads saved states through SplitSaved, so both use this rule.
func savedDocument(n *html.Node) (string, bool) {
	var frame *html.Node
	for c := range n.ChildNodes() {
		switch {
		case c.Type == html.CommentNode || (c.Type == html.TextNode && strings.TrimSpace(c.Data) == ""):
		case c.DataAtom == atom.Iframe && frame == nil:
			frame = c
		default:
			return "", false
		}
	}
	if frame == nil {
		return "", false
	}
	return attr(frame, "srcdoc")
}

func attr(n *html.Node, key string) (string, bool) {
	if n.Type != html.ElementNode {
		return "", false
	}
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val, true
		}
	}
	return "", false
}
