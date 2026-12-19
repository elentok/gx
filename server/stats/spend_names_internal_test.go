package stats

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/tickets/ticketmigrate"
)

type namesRig struct {
	store, convs, home, codex string
	r                         *nameResolver
	listed, codexReads        int
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func newNamesRig(t *testing.T) *namesRig {
	t.Helper()
	root := t.TempDir()
	g := &namesRig{store: filepath.Join(root, "store"), convs: filepath.Join(root, "convs"),
		home: filepath.Join(root, "home"), codex: filepath.Join(root, "codex")}
	writeFile(t, filepath.Join(g.store, "proj", "project.json"), `{"name":"proj"}`)
	g.r = newNameResolver(ticketmigrate.NewStoreCache(), Deps{TicketStore: g.store, ConversationsDir: g.convs, Home: g.home, CodexDir: g.codex})
	list, readIndex := g.r.listTranscripts, g.r.readCodexIndex
	g.r.listTranscripts = func() (map[string]string, error) { g.listed++; return list() }
	g.r.readCodexIndex = func() (map[string]string, error) { g.codexReads++; return readIndex() }
	return g
}

func (g *namesRig) epic(t *testing.T, dir, epic, kind string, issues map[string]string) {
	t.Helper()
	md := "---\nstatus: open\n"
	if kind != "" {
		md += "kind: " + kind + "\n"
	}
	writeFile(t, filepath.Join(g.store, "proj", dir, epic, "ticket.md"), md+"---\n")
	for name, body := range issues {
		writeFile(t, filepath.Join(g.store, "proj", dir, epic, "issues", name), body)
	}
}

func issue(id, sessions, title string) string {
	fm := "id: \"" + id + "\"\nstatus: open\ntype: implement\n"
	if sessions != "" {
		fm += "session_ids:\n  - " + sessions + "\n"
	}
	return "---\n" + fm + "---\n\n# " + title + "\n"
}

func (g *namesRig) record(t *testing.T, rec conversations.Record) {
	t.Helper()
	if err := conversations.Save(g.convs, rec); err != nil {
		t.Fatal(err)
	}
}

func (g *namesRig) transcript(t *testing.T, id, title string) {
	t.Helper()
	writeFile(t, filepath.Join(g.home, ".claude", "projects", "p", id+".jsonl"),
		`{"type":"ai-title","aiTitle":"`+title+`","sessionId":"`+id+`"}`+"\n")
}

func ref(id, harness string) sessionRef {
	return sessionRef{ID: id, Harness: harness, Group: "Queue", Day: time.Date(2026, 12, 12, 9, 0, 0, 0, time.Local)}
}

func one(t *testing.T, g *namesRig, id, harness string) sessionLabel {
	t.Helper()
	got := g.r.Names([]sessionRef{ref(id, harness)})
	if len(got) != 1 {
		t.Fatalf("got %d labels", len(got))
	}
	return got[0]
}

func TestNames_GxNameComesFirstForEachKind(t *testing.T) {
	g := newNamesRig(t)
	g.epic(t, "", "loop", "", map[string]string{"01-a.md": issue("01", "sess-ticket", "Build the thing")})
	g.epic(t, "", "mapx", "map", map[string]string{"01-a.md": issue("01", "", "A design step")})
	g.record(t, conversations.Record{ID: "rec-design", Ticket: "proj:mapx/01", Name: "ignored"})
	g.record(t, conversations.Record{ID: "rec-chat", Name: "My chat"})
	g.record(t, conversations.Record{ID: "rec-init", Name: "Plan Q1", Initiative: "proj:q1"})
	g.transcript(t, "sess-ticket", "harness title loses")

	for _, c := range []struct{ id, want string }{
		{"sess-ticket", "Build the thing"},
		{"rec-design", "proj:mapx"},
		{"rec-chat", "My chat"},
		{"rec-init", "Plan Q1"},
	} {
		if got := one(t, g, c.id, "Claude"); got.Name != c.want {
			t.Errorf("%s: name = %q, want %q", c.id, got.Name, c.want)
		}
	}
}

func TestNames_HarnessTitleThenFallbackLabel(t *testing.T) {
	g := newNamesRig(t)
	g.transcript(t, "10415ff8-aaaa", "Claude title")
	writeFile(t, filepath.Join(g.codex, "session_index.jsonl"),
		`{"id":"cdx-1","thread_name":"old"}`+"\n"+`{"id":"cdx-1","thread_name":"Codex thread"}`+"\n")

	if got := one(t, g, "10415ff8-aaaa", "Claude"); got.Name != "Claude title" {
		t.Errorf("claude = %q", got.Name)
	}
	if got := one(t, g, "cdx-1", "Codex"); got.Name != "Codex thread" {
		t.Errorf("codex = %q", got.Name)
	}
	r := ref("10415ff8-zzzz", "Claude")
	r.Group = "Chat"
	want := "Chat Claude 10415ff8 (Dec 12)"
	if got := g.r.Names([]sessionRef{r})[0]; got.Name != want || got.Link != "" {
		t.Errorf("fallback = %+v, want %q without a link", got, want)
	}
}

func TestNames_FallbackNeverUsesTheRecordsProject(t *testing.T) {
	g := newNamesRig(t)
	g.record(t, conversations.Record{ID: "abcdefgh-1", Dir: "/x/secretproj", Ticket: "secretproj:e/01"})
	r := ref("abcdefgh-1", "Codex")
	r.Group = "Other"
	if got := g.r.Names([]sessionRef{r})[0].Name; got != "Other Codex abcdefgh (Dec 12)" {
		t.Errorf("name = %q", got)
	}
}

func TestNames_LinksFollowTheKind(t *testing.T) {
	g := newNamesRig(t)
	g.epic(t, "", "loop", "", map[string]string{"01-a.md": issue("01", "s-ticket", "T")})
	g.epic(t, "", "mapx", "map", map[string]string{"01-a.md": issue("01", "s-design", "D")})
	g.epic(t, ".archive", "oldmap", "map", map[string]string{"01-a.md": issue("01", "s-old", "D")})
	g.epic(t, ".archive", "oldloop", "", map[string]string{"01-a.md": issue("01", "s-oldt", "Archived ticket")})
	g.record(t, conversations.Record{ID: "r-init", Name: "Init", Initiative: "proj:q1"})
	g.record(t, conversations.Record{ID: "r-noslug", Name: "No slug"})
	g.record(t, conversations.Record{ID: "r-chat", Name: "Chat"})

	for _, c := range []struct{ id, link string }{
		{"s-ticket", "#/t/proj:loop/01"},
		{"s-design", "#/map/proj:mapx"},
		{"s-old", "#/archive-map/proj:oldmap"},
		{"r-init", "#/initiatives/proj:q1"},
		{"r-noslug", ""},
		{"r-chat", ""},
		{"s-oldt", ""},
		{"nobody", ""},
	} {
		if got := one(t, g, c.id, "Claude"); got.Link != c.link {
			t.Errorf("%s: link = %q, want %q", c.id, got.Link, c.link)
		}
	}
}

func TestNames_MemoKeepsPositiveHitsOnly(t *testing.T) {
	g := newNamesRig(t)
	g.transcript(t, "hit-1", "Found once")

	one(t, g, "hit-1", "Claude")
	one(t, g, "hit-1", "Claude")
	if g.listed != 1 {
		t.Errorf("listings after a repeated hit = %d, want 1", g.listed)
	}
	one(t, g, "miss-1", "Claude")
	one(t, g, "miss-1", "Claude")
	if g.listed != 3 {
		t.Errorf("listings after a repeated miss = %d, want 3 (the miss is looked up again)", g.listed)
	}
	g.transcript(t, "miss-1", "Now there")
	if got := one(t, g, "miss-1", "Claude"); got.Name != "Now there" {
		t.Errorf("late title = %q", got.Name)
	}
}

func TestNames_TheListingRunsOncePerClickAndOnlyWhenNeeded(t *testing.T) {
	g := newNamesRig(t)
	g.epic(t, "", "loop", "", map[string]string{"01-a.md": issue("01", "s-ticket", "T")})
	g.record(t, conversations.Record{ID: "r-chat", Name: "Chat"})
	g.transcript(t, "t-1", "One")
	g.transcript(t, "t-2", "Two")

	g.r.Names([]sessionRef{ref("s-ticket", "Claude"), ref("r-chat", "Claude")})
	if g.listed != 0 {
		t.Errorf("listings with a record and a ticket match for every root = %d, want 0", g.listed)
	}
	g.r.Names([]sessionRef{ref("t-1", "Claude"), ref("t-2", "Claude"), ref("t-3", "Claude"), ref("t-4", "Claude")})
	if g.listed != 1 {
		t.Errorf("listings for one click = %d, want 1", g.listed)
	}
}
