package initiativeflows

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
)

func TestMain(m *testing.M) { os.Exit(fixturetest.Run(m, nil)) }

type initiative struct {
	State      string `json:"state"`
	Milestones []struct {
		State  string `json:"state"`
		Slices []struct {
			Address string `json:"address"`
		} `json:"slices"`
	} `json:"milestones"`
}

func read(t *testing.T, r *fixturetest.Running, v any, args ...string) {
	t.Helper()
	if err := json.Unmarshal([]byte(r.Gx(t, args...)), v); err != nil {
		t.Fatalf("%v: %v", args, err)
	}
}

// The Initiative pages show these CLI states, so the flow no longer reads the CLI.
func TestInitiativeList_CLIStatesMatchThePages(t *testing.T) {
	t.Parallel()
	r := fixturetest.Start(t, "initiative-list")
	defer r.Stop(t)
	list := r.Gx(t, "server", "initiatives")
	for _, line := range []string{"demo:ship-sync\tactive\t1 of 3 done", "demo:stopped-sync\tstopped at Milestone 1 gate\t1 of 3 done"} {
		if !strings.Contains(list, line) {
			t.Errorf("server initiatives lacks %q:\n%s", line, list)
		}
	}
	for address, want := range map[string]struct {
		state      string
		milestones []string
	}{
		"demo:ship-sync":    {"active", []string{"gated", "designing", "sketch"}},
		"demo:stopped-sync": {"stopped", []string{"gated", "sketch", "sketch"}},
	} {
		var got initiative
		read(t, r, &got, "server", "initiative", address, "--json")
		var states []string
		for _, m := range got.Milestones {
			states = append(states, m.State)
		}
		if got.State != want.state || !slices.Equal(states, want.milestones) {
			t.Errorf("%s = %s %v, want %s %v", address, got.State, states, want.state, want.milestones)
		}
	}
}

func TestInitiativeTwoSlice_SlicesOnTheWire(t *testing.T) {
	t.Parallel()
	r := fixturetest.Start(t, "initiative-two-slice")
	defer r.Stop(t)
	want := []string{"demo:two-impl", "demo:two-part-2"}

	// Only the Design with Slices sends them, in list order.
	var trip initiative
	read(t, r, &trip, "server", "initiative", "demo:two-trip", "--json")
	var got [][]string
	for _, m := range trip.Milestones {
		addrs := []string{}
		for _, s := range m.Slices {
			addrs = append(addrs, s.Address)
		}
		got = append(got, addrs)
	}
	if w := [][]string{{}, {}, {}, want}; !reflect.DeepEqual(got, w) {
		t.Errorf("Milestone slices = %v, want %v", got, w)
	}

	var detail map[string]json.RawMessage
	read(t, r, &detail, "server", "epics", "detail", "demo:two", "--json")
	var rows []struct {
		Address     string `json:"address"`
		Done, Total int
	}
	if err := json.Unmarshal(detail["slices"], &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Address != want[0] || rows[0].Done != 2 || rows[0].Total != 3 ||
		rows[1].Address != want[1] || rows[1].Total != 2 {
		t.Errorf("detail slices = %+v", rows)
	}
	for k := range detail {
		if strings.HasPrefix(k, "impl_") || k == "slice_of" {
			t.Errorf("Design detail carries %q", k)
		}
	}

	// A Slice points back at its Design; the list shows the Slices only under it.
	for _, s := range want {
		var sd struct {
			SliceOf string `json:"slice_of"`
		}
		read(t, r, &sd, "server", "epics", "detail", s, "--json")
		if sd.SliceOf != "demo:two" {
			t.Errorf("%s slice_of = %q, want demo:two", s, sd.SliceOf)
		}
	}
	var list struct {
		Epics []struct {
			Address string   `json:"address"`
			Slices  []string `json:"slices"`
		} `json:"epics"`
	}
	read(t, r, &list, "server", "epics", "--json")
	for _, e := range list.Epics {
		switch {
		case e.Address == "demo:two" && !slices.Equal(e.Slices, want):
			t.Errorf("demo:two slices = %v, want %v", e.Slices, want)
		case slices.Contains(want, e.Address):
			t.Errorf("epic list has Slice %s as its own row", e.Address)
		}
	}
}
