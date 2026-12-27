package presentations_test

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/presentations"
	"github.com/elentok/gx/projectlock"
	"github.com/elentok/gx/server/imagestore"
)

func deckTitled(title string) []byte {
	return fmt.Appendf(nil, `{"version": 1, "title": %q, "slides": [{"layout": "opening", "title": "Hi"}]}`, title)
}

// newPresentation creates one in an isolated lock dir and returns its path.
func newPresentation(t *testing.T) string {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	path := presentations.File(t.TempDir(), "proj", "demo")
	if _, err := presentations.Create(path, deckTitled("Demo")); err != nil {
		t.Fatal(err)
	}
	return path
}

func read(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSave_WithTheCurrentRevisionReplacesTheFile(t *testing.T) {
	path := newPresentation(t)
	base := presentations.Revision(read(t, path))

	if _, err := presentations.Save(path, deckTitled("Changed"), base); err != nil {
		t.Fatal(err)
	}

	got := read(t, path)
	if !strings.Contains(string(got), `"title": "Changed"`) || !strings.Contains(string(got), `"id": "`) {
		t.Errorf("file = %s; want the new deck with ids", got)
	}
	if presentations.Revision(got) == base {
		t.Error("revision did not change")
	}
}

func TestSave_RefusesAStaleRevisionAndLeavesTheFile(t *testing.T) {
	path := newPresentation(t)
	base := presentations.Revision(read(t, path))
	edited := strings.Replace(string(read(t, path)), "Demo", "Edited by hand", 1)
	write(t, path, edited)

	_, err := presentations.Save(path, deckTitled("Changed"), base)

	if !errors.Is(err, presentations.ErrStale) {
		t.Errorf("err = %v; want ErrStale", err)
	}
	if got := string(read(t, path)); got != edited {
		t.Errorf("file = %s; want it unchanged", got)
	}
}

func TestSave_RefusesAMissingPresentationAndWritesNothing(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	docs := filepath.Join(t.TempDir(), "docs")

	_, err := presentations.Save(filepath.Join(docs, "proj", "demo", "slides.json"), deckTitled("Demo"), "abc")

	if !errors.Is(err, presentations.ErrNoPresentation) {
		t.Errorf("err = %v; want ErrNoPresentation", err)
	}
	if _, err := os.Stat(docs); !os.IsNotExist(err) {
		t.Errorf("docs folder: %v; want nothing written", err)
	}
}

func TestSave_WaitsForThePresentationLock(t *testing.T) {
	path := newPresentation(t)
	base := presentations.Revision(read(t, path))
	unlock, err := projectlock.Exclusive(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := presentations.Save(path, deckTitled("Changed"), base)
		done <- err
	}()

	select {
	case err := <-done:
		unlock()
		t.Fatalf("save returned %v while the lock was held; want it to wait", err)
	case <-time.After(100 * time.Millisecond):
	}
	unlock()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// words returns n words.
func words(n int) string { return strings.TrimSpace(strings.Repeat("w ", n)) }

func TestCreateAndSave_Warnings(t *testing.T) {
	content := func(columns string) string {
		return `{"layout": "content", "title": "T", "columns": ` + columns + `}`
	}
	text := func(n int) string { return fmt.Sprintf(`{"type": "text", "text": %q}`, words(n)) }
	// Every counted field holds one word, so the slide has 10 words plus n.
	everyField := func(n int) string {
		return content(`[[{"type": "text", "lead": "a", "text": "b"},
			{"type": "list", "items": ["c"]},
			{"type": "cards", "cards": [{"title": "d", "text": "e"}]},
			{"type": "table", "head": ["f", "g"], "rows": [["h", ""]]},
			{"type": "image", "src": "x.png", "alt": "not counted", "caption": "i"},
			{"type": "diagram", "source": "flowchart TD\n  not --> counted"},` + text(n) + `]]`)
	}
	two := func(component string) string { return content(`[[` + text(1) + `], [` + component + `]]`) }

	tests := []struct {
		name, slide string
		want        []string
	}{
		{"100 words", content(`[[` + text(99) + `]]`), nil},
		{"101 words", content(`[[` + text(100) + `]]`), []string{"slide 2: 101 words, more than 100"}},
		{"100 words in every field", everyField(90), nil},
		{"101 words in every field", everyField(91), []string{"slide 2: 101 words, more than 100"}},
		{
			"words of an opening slide",
			fmt.Sprintf(`{"layout": "opening", "title": "T", "subtitle": %q}`, words(100)),
			[]string{"slide 2: 101 words, more than 100"},
		},
		{"cards in one column", content(`[[{"type": "cards", "cards": [{"title": "a", "text": "b"}]}]]`), nil},
		{
			"cards in two columns",
			two(`{"type": "cards", "cards": [{"title": "a", "text": "b"}]}`),
			[]string{"slide 2: cards on a slide with two columns"},
		},
		{
			"table in two columns",
			two(`{"type": "table", "head": ["a", "b"], "rows": [["c", "d"]]}`),
			[]string{"slide 2: a table on a slide with two columns"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := newPresentation(t)
			slide := strings.ReplaceAll(tt.slide, "x.png", addImage(t, path))
			deck := []byte(`{"version": 1, "title": "Demo", "slides": [{"layout": "opening", "title": "Hi"}, ` + slide + `]}`)

			saved, err := presentations.Save(path, deck, presentations.Revision(read(t, path)))
			if err != nil {
				t.Fatal(err)
			}

			if !slices.Equal(saved, tt.want) {
				t.Errorf("save warnings = %q; want %q", saved, tt.want)
			}
			// A new presentation has no images, so create takes no such slide.
			if strings.Contains(tt.slide, `"image"`) {
				return
			}
			created, err := presentations.Create(presentations.File(t.TempDir(), "proj", "demo"), deck)
			if err != nil || !slices.Equal(created, tt.want) {
				t.Errorf("create warnings = %q, %v; want %q", created, err, tt.want)
			}
		})
	}
}

// png is bytes that pass as a PNG.
const png = "\x89PNG\r\n\x1a\n"

// addImage adds a PNG to the presentation at path and returns its name.
func addImage(t *testing.T, path string) string {
	t.Helper()
	source := filepath.Join(t.TempDir(), "source")
	write(t, source, png)
	name, err := presentations.AddImage(path, source)
	if err != nil {
		t.Fatal(err)
	}
	return name
}

func imageDeck(src string) []byte {
	return fmt.Appendf(nil, `{"version": 1, "title": "Demo", "slides": [{"layout": "opening", "title": "Hi"},
		{"layout": "content", "title": "T", "columns": [[{"type": "image", "src": %q, "alt": "a"}]]}]}`, src)
}

func TestSave_AcceptsTheNameThatAddImageGave(t *testing.T) {
	path := newPresentation(t)
	name := addImage(t, path)

	_, err := presentations.Save(path, imageDeck(name), presentations.Revision(read(t, path)))

	if err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(filepath.Dir(path), "images", name)); string(got) != png {
		t.Errorf("image = %q; want the source bytes", got)
	}
}

func TestSave_RefusesAnImageThatCannotBeShown(t *testing.T) {
	const name = "img-1-0123abcd.png"
	tests := []struct {
		name, src string
		// file is written as images/<name>; "" writes none.
		file string
	}{
		{"path", "../" + name, png},
		{"data value", "data:image/png;base64,iVBORw0KGgo=", ""},
		{"web address", "https://example.com/a.png", ""},
		{"no file", name, ""},
		{"overwritten by text", name, "not an image"},
		{"over 20 MB", name, png + strings.Repeat("x", imagestore.MaxBytes)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := newPresentation(t)
			if tt.file != "" {
				write(t, filepath.Join(filepath.Dir(path), "images", name), tt.file)
			}
			before := read(t, path)

			_, err := presentations.Save(path, imageDeck(tt.src), presentations.Revision(before))

			if err == nil || !strings.Contains(err.Error(), "slide 2, column 1, component 1: src") {
				t.Errorf("err = %v; want a refusal that names the component", err)
			}
			if got := read(t, path); !bytes.Equal(got, before) {
				t.Errorf("file = %s; want it unchanged", got)
			}
		})
	}
}

func TestList_SortsByAddressMarksUnreadableAndLeavesOutRemovedProjects(t *testing.T) {
	store, data := t.TempDir(), t.TempDir()
	// The folder names sort the other way round from the project names.
	project := func(folder, name string) {
		write(t, filepath.Join(store, folder, config.ProjectFileName), fmt.Sprintf(`{"name": %q}`, name))
	}
	// It has no docs folder, and is read before the others.
	project("0-folder", "empty")
	project("z-folder", "alpha")
	project("a-folder", "beta")
	project("gone-folder", "gone")
	presentation := func(folder, name, content string) {
		write(t, presentations.File(data, folder, name), content)
	}
	presentation("a-folder", "one", string(deckTitled("Beta deck")))
	presentation("z-folder", "two", string(deckTitled("Alpha\ndeck")))
	presentation("gone-folder", "lost", string(deckTitled("Lost")))
	// A part the view can leave out does not make the presentation unreadable.
	presentation("z-folder", "loose", `{"version": 1, "title": "Loose", "extra": 1,
		"slides": [{"layout": "content", "title": "T", "columns": [[{"type": "video"}]]}]}`)
	broken := map[string]string{
		"not-json":  `{`,
		"version":   `{"version": 2, "title": "T", "slides": [{"layout": "opening", "title": "T"}]}`,
		"no-slides": `{"version": 1, "title": "T", "slides": []}`,
		"no-title":  `{"version": 1, "title": "T", "slides": [{"layout": "opening"}]}`,
		"layout":    `{"version": 1, "title": "T", "slides": [{"layout": "x", "title": "T"}]}`,
		"columns":   `{"version": 1, "title": "T", "slides": [{"layout": "content", "title": "T", "columns": []}]}`,
	}
	for name, content := range broken {
		presentation("a-folder", name, content)
	}
	// A folder without a slides.json is not a presentation.
	write(t, filepath.Join(data, "docs", "a-folder", "empty", "notes.txt"), "x")
	if err := os.Remove(filepath.Join(store, "gone-folder", config.ProjectFileName)); err != nil {
		t.Fatal(err)
	}

	entries, err := presentations.List(store, data)
	if err != nil {
		t.Fatal(err)
	}

	var got []string
	for _, e := range entries {
		line := e.Address() + " " + e.Title
		if e.Unreadable {
			line += "unreadable"
		}
		got = append(got, line)
	}
	want := []string{
		"alpha:loose Loose",
		"alpha:two Alpha\ndeck",
		"beta:columns unreadable",
		"beta:layout unreadable",
		"beta:no-slides unreadable",
		"beta:no-title unreadable",
		"beta:not-json unreadable",
		"beta:one Beta deck",
		"beta:version unreadable",
	}
	if !slices.Equal(got, want) {
		t.Errorf("list = %q; want %q", got, want)
	}
}
