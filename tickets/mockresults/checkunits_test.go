package mockresults

import (
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/mockmisses"
	"github.com/elentok/gx/tickets/schema"
)

func TestCheckUnits_CoversTheStatesOfTheTicketKind(t *testing.T) {
	f := verifyFixture(t)
	other := filepath.Join(f.project, "demo", "mocks", "02.html")
	testutil.WriteFile(t, f.project, "demo/issues/05-t.md",
		"---\nid: \"05\"\nstatus: claimed\ntype: implement\n---\n\n# T\n\n## Mock check\n\n- "+other+", down, 1280px, parts: pill\n")
	down := mockmisses.Unit{File: f.mock, State: "down", Width: "390", Parts: []string{"pill", "strip", "strip2"}}
	up := mockmisses.Unit{File: f.mock, State: "up", Width: "390", Parts: []string{"pill"}}
	wide := mockmisses.Unit{File: other, State: "down", Width: "1280", Parts: []string{"pill"}}

	stories := func(keys ...string) string {
		return "## Stories\n\n" + schema.StoriesSection(keys) + "\n"
	}
	for name, tc := range map[string]struct {
		kind, body string
		want       []mockmisses.Unit
		unbuilt    []string
		wantErr    string
	}{
		"verify with stories": {
			kind: "verify", body: stories("Story 1", "Mock states: down"),
			want: []mockmisses.Unit{down, wide},
		},
		"a listed state nobody builds": {
			kind: "verify", body: stories("Mock states: up", "Mock states: gone"),
			want: []mockmisses.Unit{up}, unbuilt: []string{"gone"},
		},
		"stories without mock states": {kind: "verify", body: stories("Story 1"), wantErr: "lists no Mock states"},
		"verify without stories":      {kind: "verify", want: []mockmisses.Unit{down, up, wide}},
		"mock review":                 {kind: "mock-review", body: stories("Mock states: down"), want: []mockmisses.Unit{down, up, wide}},
		"implement": {
			kind: "implement", body: "## Mock check\n\n- " + f.mock + ", up, 390px, parts: pill\n",
			want: []mockmisses.Unit{up},
		},
	} {
		t.Run(name, func(t *testing.T) {
			// Not beside the epic's other tickets' names, so the case replaces one ticket.
			testutil.WriteFile(t, f.project, "demo/issues/03-v.md",
				"---\nid: \"03\"\nstatus: claimed\ntype: "+tc.kind+"\n---\n\n# V\n\n"+tc.body)

			got, unbuilt, err := CheckUnits(f.ticket, f.project)

			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Errorf("err = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			slices.SortFunc(tc.want, compareUnits)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("units = %+v, want %+v", got, tc.want)
			}
			if !slices.Equal(unbuilt, tc.unbuilt) {
				t.Errorf("unbuilt = %q, want %q", unbuilt, tc.unbuilt)
			}
		})
	}
}
