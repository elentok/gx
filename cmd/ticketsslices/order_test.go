package ticketsslices

import (
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
)

// orderFixture is a published Design "ord" of four Slices over a repo, with a
// server running on its store.
type orderFixture struct {
	repo, dir, store string
	client           func() (*apiclient.Client, error)
}

const designMD = "---\nkind: map\nslices:\n" +
	"  - epic: ord-a\n    branch: br-a\n    custom: kept\n" +
	"  - epic: ord-b\n    branch: br-b\n    title: Second\n    stories: [\"2\"]\n" +
	"  - epic: ord-c\n    branch: br-c\n    refactor: true\n" +
	"  - epic: ord-d\n    branch: br-d\n    delivers: Done.\n---\n"

// writeEpic writes the epic's ticket.md. A fixture seed has no *testing.T, so
// a failure panics, which fails the test that called it.
func writeEpic(dir, epic, frontmatter string) {
	if err := os.MkdirAll(filepath.Join(dir, epic), 0o755); err != nil {
		panic(err)
	}
	if err := os.WriteFile(filepath.Join(dir, epic, "ticket.md"), []byte("---\n"+frontmatter+"---\n"), 0o644); err != nil {
		panic(err)
	}
}

// newOrderFixture seeds the store, lets seed change it, then starts the server.
func newOrderFixture(t *testing.T, seed func(f *orderFixture)) *orderFixture {
	t.Helper()
	f := &orderFixture{repo: testutil.TempRepo(t)}
	store := cmdtest.IsolateTicketStore(t)
	f.store = store
	f.dir = cmdtest.AddProject(t, store, "demo", f.repo)
	if err := os.MkdirAll(filepath.Join(f.dir, "ord"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.dir, "ord", "ticket.md"), []byte(designMD), 0o644); err != nil {
		t.Fatal(err)
	}
	writeEpic(f.dir, "outside", "status: open\n")
	writeEpic(f.dir, "ord-a", "status: open\n")
	writeEpic(f.dir, "ord-b", "status: open\nblocked_by: [ord-a, outside]\n")
	writeEpic(f.dir, "ord-c", "status: open\nblocked_by: [ord-a, ord-b]\n")
	writeEpic(f.dir, "ord-d", "status: open\nblocked_by: [ord-c]\n")
	if seed != nil {
		seed(f)
	}
	servertest.SetProjectRepoNoAutoMerge(t, store, "demo", f.repo)
	h := servertest.StartWithStore(t, store)
	f.client = func() (*apiclient.Client, error) { return h.Client, nil }
	return f
}

func (f *orderFixture) order(t *testing.T, args ...string) (string, error) {
	t.Helper()
	return runWith(t, f.repo, f.client, append([]string{"tickets", "slices", "order", "demo:ord"}, args...)...)
}

// snapshot is every file under the project dir, by path.
func (f *orderFixture) snapshot(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(f.dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		out[p] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func (f *orderFixture) slicesOf(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, e := range tickets.LoadEpicTicketMD(filepath.Join(f.dir, "ord")).Slices {
		out = append(out, e.Epic)
	}
	return out
}

func (f *orderFixture) blockedBy(t *testing.T, epic string) []string {
	t.Helper()
	for _, e := range mustLoad(t, f.dir) {
		if e.Name == epic {
			return e.BlockedBy
		}
	}
	t.Fatalf("no epic %s", epic)
	return nil
}

func mustLoad(t *testing.T, dir string) []tickets.Epic {
	t.Helper()
	all, err := tickets.LoadResolved("demo", dir)
	if err != nil {
		t.Fatal(err)
	}
	return all
}

var slugs = []string{"ord-a", "ord-b", "ord-c", "ord-d"}

func TestSlicesOrder_MovesTwoUnstartedSlicesAndRechainsBlockers(t *testing.T) {
	f := newOrderFixture(t, nil)
	before := f.snapshot(t)
	if _, err := f.order(t, "ord-a", "ord-c", "ord-b", "ord-d"); err != nil {
		t.Fatal(err)
	}
	if got := f.slicesOf(t); !reflect.DeepEqual(got, []string{"ord-a", "ord-c", "ord-b", "ord-d"}) {
		t.Errorf("slices = %v", got)
	}
	raw, err := os.ReadFile(filepath.Join(f.dir, "ord", "ticket.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, kept := range []string{"custom: kept", "title: Second", "refactor: true", "delivers: Done.", "branch: br-c"} {
		if !strings.Contains(string(raw), kept) {
			t.Errorf("design lost %q:\n%s", kept, raw)
		}
	}
	for epic, want := range map[string][]string{
		"ord-a": nil,
		"ord-c": {"ord-a"},
		"ord-b": {"outside", "ord-c"},
		"ord-d": {"ord-b"},
	} {
		if got := f.blockedBy(t, epic); !reflect.DeepEqual(got, want) {
			t.Errorf("%s blocked_by = %v, want %v", epic, got, want)
		}
	}
	for path, body := range f.snapshot(t) {
		if strings.Contains(body, "gx_blocked_by") {
			t.Errorf("%s gained a gx_blocked_by key", path)
		}
		if before[path] == "" {
			t.Errorf("%s is new", path)
		}
	}
}

func TestSlicesOrder_CurrentOrderChangesNothing(t *testing.T) {
	f := newOrderFixture(t, nil)
	before := f.snapshot(t)
	if _, err := f.order(t, slugs...); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, f.snapshot(t)) {
		t.Error("the current order changed a file")
	}
}

func TestSlicesOrder_RefusalsChangeNoFile(t *testing.T) {
	// A loose ref at HEAD's commit is a branch, with no git process spawned.
	gitBranch := func(name string) func(f *orderFixture) {
		return func(f *orderFixture) {
			head, err := os.ReadFile(filepath.Join(f.repo, ".git", "HEAD"))
			if err != nil {
				panic(err)
			}
			sha, err := os.ReadFile(filepath.Join(f.repo, ".git", strings.TrimSpace(strings.TrimPrefix(string(head), "ref:"))))
			if err != nil {
				panic(err)
			}
			if err := os.WriteFile(filepath.Join(f.repo, ".git", "refs", "heads", name), sha, 0o644); err != nil {
				panic(err)
			}
		}
	}
	for _, tc := range []struct {
		name  string
		seed  func(f *orderFixture)
		order []string
		want  string
	}{
		{"fewer than 2 Slices", func(f *orderFixture) {
			writeEpic(f.dir, "solo", "kind: map\nslices:\n  - epic: ord-a\n")
		}, []string{"ord-a", "ord-b"}, "fewer than 2 Slices"},
		{"missing epic", nil, []string{"ord-a", "ord-b", "ord-c"}, "exactly once"},
		{"repeated epic", nil, []string{"ord-a", "ord-b", "ord-b", "ord-d"}, "exactly once"},
		{"foreign epic", nil, []string{"ord-a", "ord-b", "ord-c", "outside"}, "exactly once"},
		{"draft Slice", func(f *orderFixture) {
			writeEpic(f.dir, "ord-c", "status: draft\n")
		}, []string{"ord-a", "ord-c", "ord-b", "ord-d"}, "ord-c is a draft"},
		{"missing Slice", func(f *orderFixture) {
			_ = os.RemoveAll(filepath.Join(f.dir, "ord-c"))
		}, []string{"ord-a", "ord-c", "ord-b", "ord-d"}, "ord-c is missing"},
		{"archived Design", func(f *orderFixture) {
			_ = os.MkdirAll(filepath.Join(f.dir, ".archive"), 0o755)
			_ = os.Rename(filepath.Join(f.dir, "ord"), filepath.Join(f.dir, ".archive", "ord"))
		}, []string{"ord-a", "ord-c", "ord-b", "ord-d"}, "archived"},
		{"first Slice moves", nil, []string{"ord-b", "ord-a", "ord-c", "ord-d"}, "ord-a is the first Slice"},
		{"branch exists", gitBranch("br-b"), []string{"ord-a", "ord-c", "ord-b", "ord-d"}, "ord-b has started"},
		{"later branch exists", gitBranch("br-c"), []string{"ord-a", "ord-c", "ord-b", "ord-d"}, "ord-c has started"},
		{"ticket claimed", func(f *orderFixture) {
			writeTicket(f, "ord-b", "claimed")
		}, []string{"ord-a", "ord-c", "ord-b", "ord-d"}, "ord-b has started"},
		{"ticket done", func(f *orderFixture) {
			writeTicket(f, "ord-c", "done")
		}, []string{"ord-a", "ord-c", "ord-b", "ord-d"}, "ord-c has started"},
		{"epic merged", func(f *orderFixture) {
			writeEpic(f.dir, "ord-c", "status: open\nmerged_at: 2026-01-02T03:04:05Z\n")
		}, []string{"ord-a", "ord-c", "ord-b", "ord-d"}, "ord-c has started"},
		{"epic archived", func(f *orderFixture) {
			_ = os.MkdirAll(filepath.Join(f.dir, ".archive"), 0o755)
			_ = os.Rename(filepath.Join(f.dir, "ord-c"), filepath.Join(f.dir, ".archive", "ord-c"))
		}, []string{"ord-a", "ord-c", "ord-b", "ord-d"}, "ord-c has started"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newOrderFixture(t, tc.seed)
			before := f.snapshot(t)
			design := "demo:ord"
			if tc.name == "fewer than 2 Slices" {
				design = "demo:solo"
			}
			_, err := runWith(t, f.repo, f.client, append([]string{"tickets", "slices", "order", design}, tc.order...)...)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want a refusal containing %q", err, tc.want)
			}
			if !reflect.DeepEqual(before, f.snapshot(t)) {
				t.Error("a refused order changed a file")
			}
		})
	}
}

func writeTicket(f *orderFixture, epic, status string) {
	dir := filepath.Join(f.dir, epic, "issues")
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, "01-x.md"), []byte("---\nid: \"01\"\nstatus: "+status+"\ntype: implement\n---\n# X\n"), 0o644)
}

func TestSlicesOrder_NoServerIsRefused(t *testing.T) {
	repo := testutil.TempRepo(t)
	short, err := os.MkdirTemp("/tmp", "gxn")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(short) })
	_, err = runWith(t, repo, func() (*apiclient.Client, error) {
		return apiclient.New(filepath.Join(short, "n.sock")), nil
	}, "tickets", "slices", "order", "demo:ord", "ord-a", "ord-b")
	if err == nil || !strings.Contains(err.Error(), "no server is running") {
		t.Errorf("err = %v, want the server-not-running refusal", err)
	}
}
