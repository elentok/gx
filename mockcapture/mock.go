package mockcapture

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/elentok/gx/tickets/mockmisses"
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
	// The rest says how to open a state again. A save from a project with no
	// fixture, and a hand-written state, leave it empty.
	Scenario    string
	Page        string
	Clicks      []string
	BuildClicks []string
	SizeReason  string
	Highlight   bool
	Branch      string
	Commit      string
	Time        string
	// LeftOut is the sorted part names a variant was saved without; nil for a
	// full state.
	LeftOut []string
	// Unreachable marks a variant that only a left-out part can reach. It holds
	// no document.
	Unreachable bool
}

// Parse reads the full states of a stored mock, in document order.
func Parse(src []byte) ([]State, error) {
	states, err := parseAll(src)
	if err != nil {
		return nil, err
	}
	states = slices.DeleteFunc(states, func(s State) bool { return s.LeftOut != nil })
	if len(states) == 0 {
		return nil, errors.New("no data-mock-state element")
	}
	return states, nil
}

// ParseVariant reads the states of a stored mock as saved without the named
// parts. It fails when a state has no such variant.
func ParseVariant(src []byte, leftOut []string) ([]State, error) {
	if len(leftOut) == 0 {
		return Parse(src)
	}
	all, err := parseAll(src)
	if err != nil {
		return nil, err
	}
	variants := withSet(all, leftOut)
	for _, s := range all {
		if !slices.ContainsFunc(variants, func(v State) bool { return v.Name == s.Name }) {
			return nil, fmt.Errorf("state %q has no variant without %s", s.Name, strings.Join(leftOutSet(leftOut), ", "))
		}
	}
	return variants, nil
}

// StateVariant is the named state as saved without the named parts; ok is false
// when the mock has no such variant.
func StateVariant(src []byte, name string, leftOut []string) (State, bool, error) {
	all, err := parseAll(src)
	if err != nil {
		return State{}, false, err
	}
	variants := withSet(all, leftOut)
	i := slices.IndexFunc(variants, func(s State) bool { return s.Name == name })
	if i < 0 {
		return State{}, false, nil
	}
	return variants[i], true, nil
}

// withSet keeps the variants for this set of left-out parts.
func withSet(states []State, leftOut []string) []State {
	want := leftOutSet(leftOut)
	var out []State
	for _, s := range states {
		if s.LeftOut != nil && slices.Equal(s.LeftOut, want) {
			out = append(out, s)
		}
	}
	return out
}

// parseAll reads every state element, variants too.
func parseAll(src []byte) ([]State, error) {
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
	if names, ok := attr(n, leftOutAttr); ok {
		s.LeftOut = leftOutSet(append([]string{}, strings.Fields(names)...))
	}
	_, s.Unreachable = attr(n, mockmisses.UnreachableAttr)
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
	if err := s.parseOpenFields(n); err != nil {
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

// parseOpenFields reads what writeOpenFields wrote.
func (s *State) parseOpenFields(n *html.Node) error {
	for key, into := range map[string]*string{
		"data-mock-scenario": &s.Scenario, "data-mock-page": &s.Page, "data-mock-size-reason": &s.SizeReason,
		"data-mock-branch": &s.Branch, "data-mock-commit": &s.Commit, "data-mock-time": &s.Time,
	} {
		*into, _ = attr(n, key)
	}
	highlight, _ := attr(n, "data-mock-highlight")
	s.Highlight = highlight == "true"
	for key, into := range map[string]*[]string{
		"data-mock-clicks": &s.Clicks, "data-mock-build-clicks": &s.BuildClicks,
	} {
		if value, ok := attr(n, key); ok {
			if err := json.Unmarshal([]byte(value), into); err != nil {
				return fmt.Errorf("state %q: %s is not a list of selectors: %w", s.Name, key, err)
			}
		}
	}
	return nil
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
