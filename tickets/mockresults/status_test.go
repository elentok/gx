package mockresults

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/testutil"
)

func TestStatuses(t *testing.T) {
	cases := []struct {
		name     string
		terminal bool
		change   func(f fixture)
		want     string
	}{
		{"nothing changed", false, func(fixture) {}, Fresh},
		{"uncommitted edit in webui/src", false, func(f fixture) { testutil.WriteFile(t, f.repo, "webui/src/a.ts", "changed") }, Stale},
		{"new untracked file in webui/src", false, func(f fixture) { testutil.WriteFile(t, f.repo, "webui/src/new.ts", "x") }, Stale},
		{"edit outside webui/src", false, func(f fixture) { testutil.WriteFile(t, f.repo, "notes.txt", "changed") }, Fresh},
		{"edit in the ignored build dir", false, func(f fixture) { testutil.WriteFile(t, f.repo, "webui/dist/x.js", "x") }, Fresh},
		{"edit of the unit's state", false, func(f fixture) {
			testutil.WriteFile(t, f.project, "demo/mocks/01.html", strings.Replace(testMockHTML, "<b ", "<b class=\"x\" ", 1))
		}, Stale},
		{"edit of the mock file outside its states", false, func(f fixture) { testutil.WriteFile(t, f.project, "demo/mocks/01.html", testMockHTML+"<!-- edit -->") }, Fresh},
		{"terminal result and any mock edit", true, func(f fixture) { testutil.WriteFile(t, f.project, "demo/mocks/01.html", testMockHTML+"<!-- edit -->") }, Stale},
		{"terminal result and an edit outside webui/src", true, func(f fixture) { testutil.WriteFile(t, f.repo, "notes.txt", "changed") }, Stale},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, perStateCheck)
			o := f.options("pass", writeTestPNG(t, 32), writeTestPNG(t, 32))
			o.Terminal = tc.terminal
			if !tc.terminal {
				writeResult(t, f, o)
			} else if err := Add(o); err != nil {
				t.Fatal(err)
			}
			tc.change(f)
			ids, err := CurrentIDs(f.repo)
			if err != nil {
				t.Fatal(err)
			}
			var got UnitStatus
			for _, s := range Statuses(f.project, "gx:demo/02", f.body(t), ids) {
				if s.State == "down" && s.Part == "pill" {
					got = s
				}
			}
			if got.Freshness != tc.want {
				t.Fatalf("freshness = %q, want %q", got.Freshness, tc.want)
			}
			want := "gx tickets mock check gx:demo/02"
			if tc.terminal {
				want = "gx tickets mock add gx:demo/02 --mock " + f.mock + " --state down --width 390 --part pill"
			}
			if tc.want == Stale && !strings.HasPrefix(got.Command, want) {
				t.Fatalf("command = %q", got.Command)
			}
			if tc.want == Stale && tc.terminal != strings.HasSuffix(got.Command, "--terminal") {
				t.Fatalf("command = %q, terminal = %v", got.Command, tc.terminal)
			}
		})
	}
}

func TestCurrentIDs_WebTestFilesDoNotBindWeb(t *testing.T) {
	read := func(t *testing.T, repo string) IDs {
		t.Helper()
		ids, err := CurrentIDs(repo)
		if err != nil {
			t.Fatal(err)
		}
		return ids
	}
	for _, name := range []string{"a.test.ts", "b.testutil.ts", "cTestKit.tsx", "test-setup.ts"} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, perStateCheck)
			start := read(t, f.repo)
			previous := start
			check := func(step string) {
				t.Helper()
				got := read(t, f.repo)
				if got.Web != start.Web {
					t.Fatalf("%s: web id changed", step)
				}
				if got.Whole == previous.Whole {
					t.Fatalf("%s: whole id did not change", step)
				}
				previous = got
			}
			path := "webui/src/deep/" + name
			testutil.WriteFile(t, f.repo, path, "one")
			check("add untracked")
			testutil.CommitAll(t, f.repo, "add")
			if got := read(t, f.repo); got.Web != start.Web {
				t.Fatal("committed add: web id changed")
			}
			testutil.WriteFile(t, f.repo, path, "two")
			check("edit uncommitted")
			testutil.CommitAll(t, f.repo, "edit")
			if got := read(t, f.repo); got.Web != start.Web {
				t.Fatal("committed edit: web id changed")
			}
			if err := os.Remove(filepath.Join(f.repo, path)); err != nil {
				t.Fatal(err)
			}
			check("delete uncommitted")
			testutil.CommitAll(t, f.repo, "delete")
			if got := read(t, f.repo); got.Web != start.Web {
				t.Fatal("committed delete: web id changed")
			}
		})
	}
	t.Run("other source file", func(t *testing.T) {
		f := newFixture(t, perStateCheck)
		start := read(t, f.repo)
		testutil.WriteFile(t, f.repo, "webui/src/testutil.ts", "x")
		if read(t, f.repo).Web == start.Web {
			t.Fatal("web id did not change")
		}
	})
	t.Run("no web source folder", func(t *testing.T) {
		if ids := read(t, testutil.TempRepo(t)); ids.Web != "" || ids.Whole == "" {
			t.Fatalf("ids = %+v, want an empty web id and a whole id", ids)
		}
	})
}

func TestStatuses_UnitWithoutALineIsNone(t *testing.T) {
	f := newFixture(t, perStateCheck)
	ids, _ := CurrentIDs(f.repo)
	got := Statuses(f.project, "gx:demo/02", f.body(t), ids)
	if len(got) != 3 {
		t.Fatalf("units = %d, want 3 (down pill, down strip, up pill)", len(got))
	}
	for _, s := range got {
		if s.Freshness != None || s.Command == "" {
			t.Fatalf("unit %+v: want none with a command", s)
		}
	}
}
