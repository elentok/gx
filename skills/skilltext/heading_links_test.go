package skilltext

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

// headingLinkRoots are the shipped skills, the project's own skills and its
// agent docs, relative to the bundle directory.
var headingLinkRoots = []string{".", "../.claude/skills", "../.ai"}

// headingLinkFailures returns one report per `#anchor` link, in the markdown
// under roots, that names no heading or explicit anchor of its target.
func headingLinkFailures(t *testing.T, roots ...string) []string {
	t.Helper()
	md := goldmark.New(goldmark.WithParserOptions(parser.WithAutoHeadingID()))
	parsed := make(map[string]markdownAnchors)
	parse := func(path string) markdownAnchors {
		if doc, ok := parsed[path]; ok {
			return doc
		}
		doc := parseMarkdownAnchors(t, md, path)
		parsed[path] = doc
		return doc
	}
	var failures []string
	for _, source := range MarkdownFiles(t, roots...) {
		for _, destination := range parse(source).links {
			file, anchor, hasAnchor := strings.Cut(destination, "#")
			if !hasAnchor || strings.Contains(file, "://") {
				continue
			}
			target := source
			if file != "" {
				if !strings.HasSuffix(file, ".md") {
					continue
				}
				target = filepath.Join(filepath.Dir(source), file)
			}
			if _, err := os.Stat(target); err != nil {
				failures = append(failures, fmt.Sprintf("%s links to #%s in %s, which cannot be read: %v", source, anchor, target, err))
			} else if !parse(target).anchors[anchor] {
				failures = append(failures, fmt.Sprintf("%s links to #%s, but %s has no such anchor", source, anchor, target))
			}
		}
	}
	return failures
}

type markdownAnchors struct {
	links   []string
	anchors map[string]bool
}

func parseMarkdownAnchors(t *testing.T, md goldmark.Markdown, path string) markdownAnchors {
	t.Helper()
	source := []byte(ReadFile(t, path))
	found := markdownAnchors{anchors: make(map[string]bool)}
	ids := parser.NewContext(parser.WithIDs(githubIDs{}))
	doc := md.Parser().Parse(text.NewReader(source), parser.WithContext(ids))
	err := ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		var html []text.Segment
		switch node := node.(type) {
		case *ast.RawHTML:
			html = node.Segments.Sliced(0, node.Segments.Len())
		case *ast.HTMLBlock:
			html = node.Lines().Sliced(0, node.Lines().Len())
		case *ast.Link:
			found.links = append(found.links, string(node.Destination))
		case *ast.Heading:
			if id, ok := node.AttributeString("id"); ok {
				found.anchors[string(id.([]byte))] = true
			}
		}
		for _, segment := range html {
			for _, match := range explicitAnchor.FindAllSubmatch(segment.Value(source), -1) {
				found.anchors[string(match[1])] = true
			}
		}
		return ast.WalkContinue, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

var explicitAnchor = regexp.MustCompile(`<a\s+(?:id|name)="([^"]+)"`)

// githubIDs makes heading ids the way GitHub does. Goldmark's own ids turn `_`
// into `-` and drop non-ASCII letters, so they reject links that resolve.
type githubIDs map[string]int

func (ids githubIDs) Generate(value []byte, _ ast.NodeKind) []byte {
	slug := strings.Map(func(r rune) rune {
		switch {
		case r == ' ':
			return '-'
		case r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r):
			return unicode.ToLower(r)
		}
		return -1
	}, strings.TrimSpace(string(value)))
	seen := ids[slug]
	ids[slug]++
	if seen > 0 {
		slug = fmt.Sprintf("%s-%d", slug, seen)
	}
	return []byte(slug)
}

// Put is for ids set by a heading attribute, which GitHub does not support.
func (githubIDs) Put([]byte) {}

func TestHeadingLinkFailures(t *testing.T) {
	tests := []struct {
		name   string
		guide  string
		anchor string
		want   int
	}{
		{name: "heading exists", guide: "# Tracker\n\n## Frontier\n", anchor: "#frontier"},
		{name: "heading is missing", guide: "# Tracker\n", anchor: "#frontier", want: 1},
		{name: "heading id keeps underscores", guide: "## Epic-level `blocked_by`\n", anchor: "#epic-level-blocked_by"},
		{name: "explicit anchor in a paragraph", guide: "<a id=\"frontier\"></a>\nText.\n", anchor: "#frontier"},
		{name: "explicit anchor in an HTML block", guide: "<a id=\"frontier\">\n</a>\n", anchor: "#frontier"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			maps := "[link](gx-local-tracker.md" + tt.anchor + ")\n"
			for name, body := range map[string]string{"gx-local-tracker.md": tt.guide, "maps.md": maps} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
					t.Fatal(err)
				}
			}

			got := headingLinkFailures(t, dir)

			if len(got) != tt.want {
				t.Fatalf("got %d reports, want %d: %q", len(got), tt.want, got)
			}
			for _, report := range got {
				for _, part := range []string{"maps.md", "gx-local-tracker.md", "#frontier"} {
					if !strings.Contains(report, part) {
						t.Errorf("report %q does not name %q", report, part)
					}
				}
			}
		})
	}
}

func TestHeadingLinksResolve(t *testing.T) {
	for _, report := range headingLinkFailures(t, headingLinkRoots...) {
		t.Error(report)
	}
}
