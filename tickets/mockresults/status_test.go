package mockresults

import (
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
