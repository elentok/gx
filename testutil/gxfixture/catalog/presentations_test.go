package catalog

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/presentations"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/transcript"
	"github.com/elentok/gx/transcript/slidecontext"
)

var (
	seededAt       = time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)
	fivePresented  = []string{"dotfiles:onboarding", "gx:epic", "gx:queue", "pele:release", "scratch:garden"}
	brokenOnDamage = []string{"pele:release", "gx:q3-roadmap", "gx:missing-image", "gx:unknown-part"}
)

type seededPresentation struct {
	presentations.Entry
	path string
	age  time.Duration
	file presentations.Presentation
}

// seedPresentations runs the scenario's seeder on a temp data dir and reads
// back what the server would list, by address.
func seedPresentations(t *testing.T, scenarioName string) map[string]seededPresentation {
	t.Helper()
	sc, ok := Scenarios[scenarioName]
	if !ok || sc.Presentations == nil {
		t.Fatalf("scenario %s is not registered with presentations", scenarioName)
	}
	if len(sc.Epics) != 1 || sc.Epics[0].Project != project || sc.Epics[0].Name != "ready-epic" {
		t.Errorf("epics = %+v, want %s:ready-epic", sc.Epics, project)
	}
	store, data := t.TempDir(), t.TempDir()
	for _, p := range sc.ProjectNames() {
		dir := filepath.Join(store, p)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "project.json"), []byte(`{"name":"`+p+`"}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := sc.Presentations(data, seededAt); err != nil {
		t.Fatal(err)
	}
	entries, err := presentations.List(store, data)
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(presentations.File(data, "*", "*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != len(entries) {
		t.Errorf("%d files but %d listed: a presentation's project is not in the scenario", len(files), len(entries))
	}
	out := map[string]seededPresentation{}
	for _, e := range entries {
		s := seededPresentation{Entry: e, path: presentations.File(data, e.Project, e.Name)}
		info, err := os.Stat(s.path)
		if err != nil {
			t.Fatal(err)
		}
		s.age = seededAt.Sub(info.ModTime())
		raw, err := os.ReadFile(s.path)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &s.file); err != nil {
			t.Fatalf("%s: %v", e.Address(), err)
		}
		out[e.Address()] = s
	}
	// Save runs every check of a write; it comes last because it moves the file time.
	for address, s := range out {
		if slices.Contains(brokenOnDamage, address) {
			continue
		}
		raw, err := os.ReadFile(s.path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := presentations.Save(s.path, raw, presentations.Revision(raw)); err != nil {
			t.Errorf("%s fails the format check: %v", address, err)
		}
	}
	return out
}

func addresses(seeded map[string]seededPresentation) []string {
	var out []string
	for address := range seeded {
		out = append(out, address)
	}
	slices.Sort(out)
	return out
}

// slideAt is the slide with the given 1-based number.
func slideAt(t *testing.T, s seededPresentation, number int) presentations.Slide {
	t.Helper()
	if len(s.file.Slides) < number {
		t.Fatalf("%s has %d slides, want slide %d", s.Address(), len(s.file.Slides), number)
	}
	return s.file.Slides[number-1]
}

func componentsOfType(s presentations.Slide, kind string) []presentations.Component {
	var out []presentations.Component
	for _, column := range s.Columns {
		for _, c := range column {
			if c.Type == kind {
				out = append(out, c)
			}
		}
	}
	return out
}

func TestPresentationsScenario_HasThePrototypesFive(t *testing.T) {
	t.Parallel()
	seeded := seedPresentations(t, "presentations")
	if got := addresses(seeded); !slices.Equal(got, fivePresented) {
		t.Fatalf("addresses = %v, want %v", got, fivePresented)
	}
	epic := seeded["gx:epic"]
	if epic.Title != "How gx builds an epic" || len(epic.file.Slides) != 11 {
		t.Errorf("gx:epic = %q with %d slides, want 11", epic.Title, len(epic.file.Slides))
	}
	diagrams := componentsOfType(slideAt(t, seeded["pele:release"], 4), "diagram")
	if len(diagrams) != 1 || diagrams[0].Source != "flowchart TD\n  A[Tag -->" {
		t.Errorf("slide 4 of pele:release = %+v, want the broken diagram", diagrams)
	}
	day := 24 * time.Hour
	for address, want := range map[string]time.Duration{
		"gx:epic": 2 * time.Hour, "gx:queue": day, "pele:release": 3 * day,
		"scratch:garden": 5 * day, "dotfiles:onboarding": 14 * day,
	} {
		if got := seeded[address].age; got != want {
			t.Errorf("age of %s = %v, want %v", address, got, want)
		}
	}
}

func TestPresentationsDamagedScenario_AddsASlideWithoutATitle(t *testing.T) {
	t.Parallel()
	seeded := seedPresentations(t, "presentations-damaged")
	want := append([]string{"gx:q3-roadmap"}, fivePresented...)
	slices.Sort(want)
	if got := addresses(seeded); !slices.Equal(got, want) {
		t.Fatalf("addresses = %v, want %v", got, want)
	}
	roadmap := seeded["gx:q3-roadmap"]
	if roadmap.age != 4*24*time.Hour {
		t.Errorf("age of gx:q3-roadmap = %v, want 4 days", roadmap.age)
	}
	if s := slideAt(t, roadmap, 3); s.Title != "" || !roadmap.Unreadable {
		t.Errorf("slide 3 title = %q, unreadable = %v; want no title", s.Title, roadmap.Unreadable)
	}
}

func TestPresentationsTourScenario_HasPartsThatCannotBeShown(t *testing.T) {
	t.Parallel()
	seeded := seedPresentations(t, "presentations-tour")
	if got := addresses(seeded); !slices.Equal(got, []string{"gx:missing-image", "gx:unknown-part"}) {
		t.Fatalf("addresses = %v", got)
	}
	missing := seeded["gx:missing-image"]
	images := componentsOfType(slideAt(t, missing, 2), "image")
	if len(images) != 1 || images[0].Src == "" {
		t.Fatalf("slide 2 of gx:missing-image = %+v, want one image", images)
	}
	file := filepath.Join(filepath.Dir(missing.path), "images", images[0].Src)
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Errorf("stat %s = %v, want no file", file, err)
	}
	if got := componentsOfType(slideAt(t, seeded["gx:unknown-part"], 2), "unknown"); len(got) != 1 {
		t.Errorf("slide 2 of gx:unknown-part has %d unknown components, want 1", len(got))
	}
}

func TestPresentationsManyScenario_Has58OlderOnes(t *testing.T) {
	t.Parallel()
	seeded := seedPresentations(t, "presentations-many")
	if len(seeded) != 63 {
		t.Fatalf("%d presentations, want 63", len(seeded))
	}
	var oldestOfTheFive time.Duration
	for _, address := range fivePresented {
		s, ok := seeded[address]
		if !ok {
			t.Fatalf("%s is missing", address)
		}
		oldestOfTheFive = max(oldestOfTheFive, s.age)
	}
	for address, s := range seeded {
		if !slices.Contains(fivePresented, address) && s.age <= oldestOfTheFive {
			t.Errorf("age of %s = %v, want older than %v", address, s.age, oldestOfTheFive)
		}
	}
}

type seededChat struct {
	meta       sessions.Meta
	transcript string
}

// seedPresentationsChat runs the seeder and the post-start writes over a
// hand-written session, without a server.
func seedPresentationsChat(t *testing.T) seededChat {
	t.Helper()
	sc := Scenarios["presentations-chat"]
	if len(sc.Sessions) != 1 || !sc.Chat || sc.PostStart == nil || sc.Presentations == nil {
		t.Fatalf("presentations-chat: chat = %v, %d sessions; want one chat with a post-start step", sc.Chat, len(sc.Sessions))
	}
	root := t.TempDir()
	if err := sc.Presentations(filepath.Join(root, "data", "gx"), seededAt); err != nil {
		t.Fatal(err)
	}
	meta := sessions.Meta{ID: "chat-1", Dir: root, ConversationID: "conversation-1"}
	dir := filepath.Join(root, "data", "gx", "sessions", meta.ID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := sessions.WriteMeta(dir, meta); err != nil {
		t.Fatal(err)
	}
	_, err := writePresentationsChat(output.PostStartEnv{
		Root:     root,
		Sessions: func() ([]wire.SessionInfo, error) { return []wire.SessionInfo{{ID: meta.ID}}, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	stored, err := sessions.ReadMeta(dir)
	if err != nil {
		t.Fatal(err)
	}
	return seededChat{meta: stored, transcript: transcript.PathIn(filepath.Join(root, "home"), meta.Dir, meta.ConversationID)}
}

func TestPresentationsChatScenario_RecordsTheEpicDeckOnly(t *testing.T) {
	t.Parallel()
	seeded := seedPresentations(t, "presentations-chat")
	if got := addresses(seeded); !slices.Equal(got, fivePresented) {
		t.Fatalf("addresses = %v, want %v", got, fivePresented)
	}
	recorded := seedPresentationsChat(t).meta.Presentations
	if at, ok := recorded["gx:epic"]; len(recorded) != 1 || !ok || at.IsZero() {
		t.Errorf("recorded = %v, want gx:epic with a change time", recorded)
	}
	if title := seeded["gx:epic"].Title; title != "How gx builds an epic" {
		t.Errorf("title of gx:epic = %q", title)
	}
	unchanged := slices.DeleteFunc(addresses(seeded), func(a string) bool { _, ok := recorded[a]; return ok })
	if len(recorded) == 0 || len(unchanged) == 0 {
		t.Errorf("recorded = %v, without a chat = %v; want some of each", recorded, unchanged)
	}
}

func TestPresentationsChatScenario_SendsTwoMessagesFromSlides(t *testing.T) {
	t.Parallel()
	epic := seedPresentations(t, "presentations-chat")["gx:epic"]
	file, err := os.Open(seedPresentationsChat(t).transcript)
	if err != nil {
		t.Fatalf("no transcript: %v", err)
	}
	defer file.Close()

	var roles, words []string
	var slides []slidecontext.Slide
	lines := bufio.NewScanner(file)
	for lines.Scan() {
		var line struct {
			Type    string `json:"type"`
			Message struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		}
		if err := json.Unmarshal(lines.Bytes(), &line); err != nil {
			t.Fatal(err)
		}
		roles = append(roles, line.Type)
		if line.Type != "user" {
			continue
		}
		var sent string
		if err := json.Unmarshal(line.Message.Content, &sent); err != nil {
			t.Fatal(err)
		}
		text, found := slidecontext.Strip(sent)
		if len(found) != 1 || strings.Contains(text, "gx-presentation-context") {
			t.Errorf("message %q: slides = %+v, want one and no block left", text, found)
		}
		words, slides = append(words, text), append(slides, found...)
	}
	if err := lines.Err(); err != nil {
		t.Fatal(err)
	}

	if want := []string{"user", "assistant", "user", "assistant"}; !slices.Equal(roles, want) {
		t.Fatalf("roles = %v, want %v", roles, want)
	}
	if want := []string{"Make this title shorter.", "Add a point about code review to this list."}; !slices.Equal(words, want) {
		t.Errorf("words = %q, want %q", words, want)
	}
	var want []slidecontext.Slide
	for _, number := range []int{2, 3} {
		s := slideAt(t, epic, number)
		want = append(want, slidecontext.Slide{Presentation: "gx:epic", Number: number, ID: s.ID, Title: s.Title})
	}
	if !slices.Equal(slides, want) {
		t.Errorf("slides = %+v, want %+v", slides, want)
	}
}
