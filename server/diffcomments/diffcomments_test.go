package diffcomments_test

import (
	"strings"
	"sync"
	"testing"

	"github.com/elentok/gx/server/diffcomments"
)

const proj = "alpha"

func comment(key, text string, quoted ...string) diffcomments.Comment {
	return diffcomments.Comment{
		Target: key, Path: "a.go", Side: "new", StartLine: 3, EndLine: 4,
		Quoted: quoted, Text: text, Commit: "abc1234", Ticket: "p:e/01",
	}
}

func TestReloadAfterReopen(t *testing.T) {
	dir := t.TempDir()
	key := diffcomments.EpicKey(proj, "alpha:e")
	added, err := diffcomments.Open(dir).Add(proj, "Epic e", comment(key, "why?", "x := 1", "y := 2"))
	if err != nil {
		t.Fatal(err)
	}
	s := diffcomments.Open(dir)
	got, err := s.List(proj, key)
	if err != nil || len(got) != 1 {
		t.Fatalf("list = %v, %v", got, err)
	}
	c := got[0]
	if c.ID == "" || c.ID != added.ID || c.CreatedAt.IsZero() || c.Text != "why?" ||
		c.Path != "a.go" || c.Side != "new" || c.StartLine != 3 || c.EndLine != 4 ||
		len(c.Quoted) != 2 || c.Quoted[1] != "y := 2" || c.Commit != "abc1234" || c.Ticket != "p:e/01" {
		t.Fatalf("comment = %+v", c)
	}
}

func TestLabelIsTheLatestSave(t *testing.T) {
	dir := t.TempDir()
	key := diffcomments.ChatKey(proj, "7")
	s := diffcomments.Open(dir)
	for _, label := range []string{"first", "second"} {
		if _, err := s.Add(proj, label, comment(key, "hi")); err != nil {
			t.Fatal(err)
		}
	}
	got, err := diffcomments.Open(dir).Label(proj, key)
	if err != nil || got != "second" {
		t.Fatalf("label = %q, %v", got, err)
	}
}

func TestTarget(t *testing.T) {
	t.Parallel()
	s := diffcomments.Open(t.TempDir())
	key := diffcomments.ChatKey(proj, "7")
	if _, err := s.Add(proj, "Chat 7", comment(key, "hi")); err != nil {
		t.Fatal(err)
	}
	got, label, err := s.Target(proj, key)
	if err != nil || label != "Chat 7" || len(got) != 1 || got[0].Text != "hi" {
		t.Errorf("target = %v, %q, %v", got, label, err)
	}
	got, label, err = s.Target(proj, diffcomments.ChatKey(proj, "unknown"))
	if err != nil || label != "" || got == nil || len(got) != 0 {
		t.Errorf("unknown target = %#v, %q, %v", got, label, err)
	}
}

func TestBlankRefused(t *testing.T) {
	s := diffcomments.Open(t.TempDir())
	key := diffcomments.DesignKey(proj, "d")
	for _, text := range []string{"", "   ", "\n\t\n"} {
		if _, err := s.Add(proj, "l", comment(key, text)); err != diffcomments.ErrBlank {
			t.Fatalf("text %q: err = %v", text, err)
		}
	}
	if got, _ := s.List(proj, key); len(got) != 0 {
		t.Fatalf("stored %v", got)
	}
}

func TestCaps(t *testing.T) {
	// Each emoji is 4 bytes, 2 UTF-16 units and 1 code point.
	emoji := func(n int) string { return strings.Repeat("😀", n) }
	lines := func(n int) []string { return make([]string, n) }
	tests := []struct {
		name string
		c    diffcomments.Comment
		over diffcomments.Comment
		err  string
	}{
		{"lines", comment("k", "t", lines(200)...), comment("k", "t", lines(201)...),
			"Too many quoted lines (200 at most)."},
		{"quoted", comment("k", "t", emoji(100_000)), comment("k", "t", emoji(100_001)),
			"The quoted lines are too long (100,000 characters at most)."},
		{"text", comment("k", emoji(10_000)), comment("k", emoji(10_001)),
			"The comment text is too long (10,000 characters at most)."},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := diffcomments.Open(t.TempDir())
			_, err := s.Add(proj, "l", tc.over)
			if err == nil || err.Error() != tc.err {
				t.Fatalf("over: err = %v", err)
			}
			if got, _ := s.List(proj, "k"); len(got) != 0 {
				t.Fatalf("refusal stored %d", len(got))
			}
			if _, err := s.Add(proj, "l", tc.c); err != nil {
				t.Fatalf("at limit: %v", err)
			}
			if got, _ := s.List(proj, "k"); len(got) != 1 {
				t.Fatalf("stored %d", len(got))
			}
		})
	}
}

func TestProjectIsolation(t *testing.T) {
	dir := t.TempDir()
	s := diffcomments.Open(dir)
	if _, err := s.Add("alpha", "l", comment(diffcomments.DesignKey("alpha", "d"), "a")); err != nil {
		t.Fatal(err)
	}
	s = diffcomments.Open(dir)
	got, err := s.List("beta", diffcomments.DesignKey("beta", "d"))
	if err != nil || len(got) != 0 {
		t.Fatalf("beta saw %v, %v", got, err)
	}
	if diffcomments.DesignKey("alpha", "d") == diffcomments.DesignKey("beta", "d") {
		t.Fatal("keys collide across projects")
	}
}

func TestConcurrentAdds(t *testing.T) {
	s := diffcomments.Open(t.TempDir())
	key := diffcomments.TicketKey(proj, "p:e/01")
	const n = 40
	var wg sync.WaitGroup
	for range n {
		wg.Go(func() {
			if _, err := s.Add(proj, "l", comment(key, "x")); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if got, _ := s.List(proj, key); len(got) != n {
		t.Fatalf("stored %d, want %d", len(got), n)
	}
}

func TestKeyHelpers(t *testing.T) {
	keys := map[string]string{
		"epic":   diffcomments.EpicKey(proj, "alpha:e"),
		"chat":   diffcomments.ChatKey(proj, "9"),
		"design": diffcomments.DesignKey(proj, "d"),
		"ticket": diffcomments.TicketKey(proj, "alpha:e/01"),
		"refs":   diffcomments.RefsKey(proj, "main", "feature"),
	}
	seen := map[string]bool{}
	for kind, k := range keys {
		if !strings.Contains(k, proj) || !strings.Contains(k, kind+":") {
			t.Errorf("%s key %q lacks project or kind", kind, k)
		}
		if seen[k] {
			t.Errorf("%s key %q repeats", kind, k)
		}
		seen[k] = true
	}
	if !strings.Contains(keys["refs"], "main..feature") {
		t.Errorf("refs key %q", keys["refs"])
	}
}
