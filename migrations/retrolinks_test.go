package migrations

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
)

type retroEpic struct {
	dir    string // under the project root
	link   string // evolve_ticket
	branch string // branch_name
	broken bool
}

func TestRetroLinkRepair(t *testing.T) {
	store := t.TempDir()
	root := filepath.Join(store, "proj")
	testutil.WriteFile(t, root, "project.json", `{}`)
	testutil.WriteFile(t, store, "other/project.json", `{}`)
	ticket := func(dir, path, unique, extra string) {
		testutil.WriteFile(t, dir, path, "---\nid: \""+filepath.Base(path)[:2]+"\"\nstatus: done\ntype: implement\nunique: \""+unique+"\"\n"+extra+"---\nBody.\n")
	}
	key := func(epic string) string { return "evolve:proj/" + epic }

	ticket(root, "one-offs/issues/01-live.md", key("good-live"), "")
	ticket(root, "one-offs/issues/02-other-key.md", key("someone-else"), "")
	ticket(root, "one-offs-archived/issues/01-moved.md", key("good-moved"), "original_address: proj:one-offs/10\n")
	ticket(root, "one-offs-archived/issues/02-twin.md", key("ambiguous"), "original_address: proj:one-offs/11\n")
	ticket(root, ".aged-out/2026-01/one-offs/issues/12-twin.md", key("ambiguous"), "original_address: proj:one-offs/11\n")
	ticket(root, ".aged-out/2026-01/one-offs/issues/03-aged.md", key("good-aged"), "")
	ticket(root, ".aged-out/2026-02/one-offs-archived/issues/04-aged-moved.md", key("good-aged-moved"), "original_address: proj:one-offs/13\n")
	ticket(root, ".archive/old/issues/01-gone.md", key("in-archive"), "")
	ticket(root, "one-offs/issues/05-renamed.md", key("clash"), "")
	ticket(root, "one-offs/issues/06-renamed-impl.md", key("clash-impl"), "")
	ticket(root, "one-offs/issues/07-archived.md", key("good-archived"), "")
	ticket(store, "other/one-offs/issues/01-far.md", key("good-far"), "")
	// The web resolves no old address held in an ordinary live epic.
	ticket(root, "elsewhere/issues/01-old.md", key("moved-to-live"), "original_address: proj:one-offs/14\n")
	ticket(root, "elsewhere/issues/02-copy.md", key("good-moved"), "original_address: proj:one-offs/10\n")

	epics := []retroEpic{
		{dir: "good-live", link: "proj:one-offs/01"},
		{dir: "good-moved", link: "proj:one-offs/10"},
		{dir: "good-aged", link: "proj:one-offs/03"},
		{dir: "good-aged-moved", link: "proj:one-offs/13"},
		{dir: "good-far", link: "other:one-offs/01"},
		{dir: ".archive/good-archived", link: "proj:one-offs/07"},
		{dir: ".archive/clash-2", link: "proj:one-offs/05", branch: "clash"},
		{dir: ".archive/clash-2-impl", link: "proj:one-offs/06"},
		{dir: "wrong-key", link: "proj:one-offs/02", broken: true},
		{dir: ".archive/wrong-key-archived", link: "proj:one-offs/02", broken: true},
		{dir: "in-archive", link: "proj:old/01", broken: true},
		{dir: "missing", link: "proj:one-offs/99", broken: true},
		{dir: "unknown-project", link: "nowhere:one-offs/01", broken: true},
		{dir: "malformed", link: "not an address", broken: true},
		{dir: "ambiguous", link: "proj:one-offs/11", broken: true},
		{dir: "moved-to-live", link: "proj:one-offs/14", broken: true},
	}
	content := func(e retroEpic, linked bool) string {
		out := "---\nstatus: done\nevolved_at: 2026-01-01T11:00:00Z\n"
		if linked {
			out += "evolve_ticket: \"" + e.link + "\"\nevolve_skipped: false\n"
		}
		if e.branch != "" {
			out += "kind: map\nbranch_name: " + e.branch + "\n"
		}
		return out + "---\n# E\n"
	}
	for _, e := range epics {
		testutil.WriteFile(t, root, e.dir+"/ticket.md", content(e, true))
	}
	var broken []string
	for _, e := range epics {
		if e.broken {
			broken = append(broken, filepath.Join(root, e.dir, "ticket.md"))
		}
	}
	slices.Sort(broken)

	registry := &Registry{}
	for _, s := range Default.steps {
		if s.Name == "retro-link-repair" {
			registry.Register(s)
		}
	}
	env := Env{Dirs: config.DirsFrom([]string{"HOME=" + t.TempDir()}), Root: root, LookupRoot: root}
	run := func() []string {
		t.Helper()
		changes, _, err := registry.Run(env)
		if err != nil {
			t.Fatal(err)
		}
		return changedPaths(changes)
	}

	// A dry run works on a copy of the project, with no sibling projects next to it.
	work := filepath.Join(t.TempDir(), "proj")
	if err := os.CopyFS(work, os.DirFS(root)); err != nil {
		t.Fatal(err)
	}
	env.Root, env.DryRun = work, true
	dry := run()
	for i := range dry {
		dry[i] = root + strings.TrimPrefix(dry[i], work)
	}
	if !slices.Equal(dry, broken) {
		t.Errorf("dry run would change %v, want %v", dry, broken)
	}
	for _, e := range epics {
		if got, _ := os.ReadFile(filepath.Join(root, e.dir, "ticket.md")); string(got) != content(e, true) {
			t.Errorf("%s: dry run wrote the real file:\n%s", e.dir, got)
		}
	}

	env.Root, env.DryRun = root, false
	if got := run(); !slices.Equal(got, broken) {
		t.Errorf("changed = %v, want %v", got, broken)
	}
	for _, e := range epics {
		raw, err := os.ReadFile(filepath.Join(root, e.dir, "ticket.md"))
		if err != nil {
			t.Fatal(err)
		}
		got := string(raw)
		if !e.broken {
			if got != content(e, true) {
				t.Errorf("%s: good link rewritten:\n%s", e.dir, got)
			}
			continue
		}
		if strings.Contains(got, "evolve_ticket") || strings.Contains(got, "evolve_skipped") {
			t.Errorf("%s: link kept:\n%s", e.dir, got)
		}
		for _, kept := range []string{"status: done", "evolved_at: 2026-01-01T11:00:00Z", "# E"} {
			if !strings.Contains(got, kept) {
				t.Errorf("%s: lost %q:\n%s", e.dir, kept, got)
			}
		}
	}
	if got := run(); len(got) != 0 {
		t.Errorf("second run changed %v", got)
	}
	env.DryRun = true
	if got := run(); len(got) != 0 {
		t.Errorf("dry run after the run changed %v", got)
	}
}

func changedPaths(changes []tickets.MigrationChange) []string {
	var out []string
	for _, c := range changes {
		out = append(out, c.Path)
	}
	slices.Sort(out)
	return out
}
