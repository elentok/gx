package presentations_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/elentok/gx/presentations"
)

const sample = `{
  "version": 1,
  "title": "How gx builds an epic",
  "slides": [
    {"id": "s7k2qd", "layout": "opening", "title": "Opening", "subtitle": "From idea to code"},
    {"layout": "content", "title": "Parts", "columns": [
      [
        {"id": "p1c8ze", "type": "text", "lead": "A [link](https://a.example/x_(y))", "text": "Body \\[no](ftp://x) ` + "`[no](ftp://x)`" + `"},
        {"type": "list", "ordered": true, "items": ["The ticket **pauses**"]},
        {"type": "cards", "cards": [{"title": "T", "text": "[h](HTTP://a.example)"}]}
      ],
      [
        {"type": "table", "head": ["", "b"], "rows": [["a", ""]]},
        {"type": "diagram", "source": "flowchart TD\n  A --> B"},
        {"type": "image", "src": "a.png", "alt": "A", "caption": "C"}
      ]
    ]}
  ]
}`

func TestParse_ValidSampleKeepsGivenIDsAndFillsTheMissingOnes(t *testing.T) {
	p, err := presentations.Parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Slides) != 2 {
		t.Fatalf("slides = %d; want 2", len(p.Slides))
	}
	if got := p.Slides[0].ID; got != "s7k2qd" {
		t.Errorf("slide 1 id = %q; want it kept", got)
	}
	if got := p.Slides[1].Columns[0][0].ID; got != "p1c8ze" {
		t.Errorf("component id = %q; want it kept", got)
	}

	filled := regexp.MustCompile(`^[a-z0-9]{6}$`)
	ids := []string{p.Slides[1].ID}
	for _, column := range p.Slides[1].Columns {
		for _, c := range column {
			if c.ID != "p1c8ze" {
				ids = append(ids, c.ID)
			}
		}
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if !filled.MatchString(id) || seen[id] {
			t.Errorf("filled id %q is badly formed or repeated", id)
		}
		seen[id] = true
	}
}

// deck wraps slides in a presentation.
func deck(slides string) string {
	return `{"version": 1, "title": "T", "slides": [` + slides + `]}`
}

// slide is a content slide whose one column holds component.
func slide(component string) string {
	return deck(`{"layout": "content", "title": "S", "columns": [[` + component + `]]}`)
}

func TestParse_Refusals(t *testing.T) {
	const opening = `{"layout": "opening", "title": "O"}`
	const at = "slide 1, column 1, component 1"
	longID := strings.Repeat("a", 41)
	tests := []struct {
		name, in string
		want     []string
	}{
		{"not JSON", `{`, []string{"not valid JSON"}},
		{"trailing data", deck(opening) + ` {}`, []string{"not valid JSON"}},
		{"not an object", `[]`, []string{"must be an object"}},
		{"no version", `{"title": "T", "slides": [` + opening + `]}`, []string{"version"}},
		{"other version", `{"version": 2, "title": "T", "slides": [` + opening + `]}`, []string{"version"}},
		{"unknown field", `{"version": 1, "title": "T", "project": "p", "slides": [` + opening + `]}`, []string{`unknown field "project"`}},
		{"field in another case", `{"version": 1, "Title": "T", "slides": [` + opening + `]}`, []string{`unknown field "Title"`}},
		{"no title", `{"version": 1, "slides": [` + opening + `]}`, []string{"title"}},
		{"no slides field", `{"version": 1, "title": "T"}`, []string{"slides"}},
		{"no slides", deck(``), []string{"slides"}},
		{"unknown layout", deck(`{"layout": "split", "title": "S"}`), []string{"slide 1", `unknown layout "split"`}},
		{"no layout", deck(`{"title": "S"}`), []string{"slide 1", "layout"}},
		{"columns on opening", deck(`{"layout": "opening", "title": "O", "columns": []}`), []string{"slide 1", `unknown field "columns"`}},
		{"subtitle on content", deck(`{"layout": "content", "title": "S", "subtitle": "x", "columns": [[{"type": "text", "text": "x"}]]}`), []string{"slide 1", `unknown field "subtitle"`}},
		{"empty slide title", deck(opening + `, {"layout": "opening", "title": "  "}`), []string{"slide 2", "title"}},
		{"title of another JSON type", deck(`{"layout": "opening", "title": 5}`), []string{"slide 1", "title"}},
		{"no columns", deck(`{"layout": "content", "title": "S"}`), []string{"slide 1", "columns"}},
		{"three columns", deck(`{"layout": "content", "title": "S", "columns": [[], [], []]}`), []string{"slide 1", "1 or 2 columns"}},
		{"empty column", deck(`{"layout": "content", "title": "S", "columns": [[{"type": "text", "text": "x"}], []]}`), []string{"slide 1, column 2", "empty"}},
		{"unknown type", slide(`{"type": "video"}`), []string{at, `unknown type "video"`}},
		{"no type", slide(`{"text": "x"}`), []string{at, "type"}},
		{"field of another type", slide(`{"type": "text", "text": "x", "items": ["a"]}`), []string{at, `unknown field "items"`}},
		{"no text", slide(`{"type": "text"}`), []string{at, "text"}},
		{"two paragraphs of text", slide(`{"type": "text", "text": "a\n \nb"}`), []string{at, "text", "one paragraph"}},
		{"two paragraphs of lead", slide(`{"type": "text", "text": "a", "lead": "a\n\nb"}`), []string{at, "lead", "one paragraph"}},
		{"no items", slide(`{"type": "list", "items": []}`), []string{at, "items"}},
		{"empty item", slide(`{"type": "list", "items": [""]}`), []string{at, "item 1"}},
		{"nested list", slide(`{"type": "list", "items": [["a"]]}`), []string{at, "items"}},
		{"ordered not a boolean", slide(`{"type": "list", "items": ["a"], "ordered": "yes"}`), []string{at, "ordered"}},
		{"no cards", slide(`{"type": "cards", "cards": []}`), []string{at, "1 to 3 cards"}},
		{"four cards", slide(`{"type": "cards", "cards": [{}, {}, {}, {}]}`), []string{at, "1 to 3 cards"}},
		{"card without text", slide(`{"type": "cards", "cards": [{"title": "t"}]}`), []string{at, "card 1", "text"}},
		{"card with an id", slide(`{"type": "cards", "cards": [{"title": "t", "text": "x", "id": "a"}]}`), []string{at, "card 1", `unknown field "id"`}},
		{"no head", slide(`{"type": "table", "rows": [["a", "b"]]}`), []string{at, "head"}},
		{"one table column", slide(`{"type": "table", "head": ["a"], "rows": [["a"]]}`), []string{at, "2 to 5 columns"}},
		{"six table columns", slide(`{"type": "table", "head": ["", "", "", "", "", ""], "rows": [["a"]]}`), []string{at, "2 to 5 columns"}},
		{"no rows", slide(`{"type": "table", "head": ["a", "b"], "rows": []}`), []string{at, "rows"}},
		{"short row", slide(`{"type": "table", "head": ["a", "b"], "rows": [["a", "b"], ["a"]]}`), []string{at, "row 2"}},
		{"no source", slide(`{"type": "diagram"}`), []string{at, "source"}},
		{"no src", slide(`{"type": "image", "alt": "a"}`), []string{at, "src"}},
		{"no alt", slide(`{"type": "image", "src": "a.png"}`), []string{at, "alt"}},
		{"id with a capital", slide(`{"id": "Ab", "type": "text", "text": "x"}`), []string{at, "id"}},
		{"empty id", slide(`{"id": "", "type": "text", "text": "x"}`), []string{at, "id"}},
		{"too long id", deck(`{"id": "` + longID + `", "layout": "opening", "title": "O"}`), []string{"slide 1", "id"}},
		{"duplicate id", deck(`{"id": "a", "layout": "opening", "title": "O"}, {"id": "a", "layout": "opening", "title": "O"}`), []string{"slide 2", `duplicate id "a"`}},
		{"link in text", slide(`{"type": "text", "text": "[x](ftp://a)"}`), []string{at, "ftp://a"}},
		{"link in lead", slide(`{"type": "text", "text": "x", "lead": "[x](mailto:a@b.c)"}`), []string{at, "mailto:a@b.c"}},
		{"link in an item", slide(`{"type": "list", "items": ["[x](/path)"]}`), []string{at, "/path"}},
		{"link in card text", slide(`{"type": "cards", "cards": [{"title": "t", "text": "[x](javascript:alert(1))"}]}`), []string{at, "javascript:alert(1)"}},
		{"link in a table cell", slide(`{"type": "table", "head": ["a", "b"], "rows": [["a", "[x](data:text/plain,a)"]]}`), []string{at, "data:text/plain,a"}},
		{"link in a table head", slide(`{"type": "table", "head": ["a", "[**x**](file:///a)"], "rows": [["a", "b"]]}`), []string{at, "file:///a"}},
		{"link after an unclosed code mark", slide("{\"type\": \"text\", \"text\": \"a ` b [x](ftp://a)\"}"), []string{at, "ftp://a"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := presentations.Parse([]byte(tt.in))
			if err == nil {
				t.Fatal("accepted; want a refusal")
			}
			for _, want := range tt.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("err = %q; want it to say %q", err, want)
				}
			}
		})
	}
}
