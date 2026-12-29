package mocklater_test

import (
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/mocklater"
	"github.com/elentok/gx/tickets/mockmisses"
)

// ticket is "<id> <status> <parts>" with optional blocked_by and parent.
func ticket(spec string, blockedBy []string, parent string) tickets.Ticket {
	f := strings.Fields(spec)
	n, _ := strconv.Atoi(strings.TrimRight(f[0], "abc"))
	t := tickets.Ticket{Identifier: f[0], Number: n, Status: f[1], BlockedBy: blockedBy}
	if parent != "" {
		t.Parent = &parent
	}
	if len(f) > 2 {
		t.Body = "## Mock check\n\n- /m.html, down, 390px, parts: " + strings.Join(f[2:], ", ") + "\n"
	}
	return t
}

func epic(name string, ts ...tickets.Ticket) tickets.Epic {
	return tickets.Epic{Name: name, Tickets: ts}
}

func TestLaterParts(t *testing.T) {
	chain := epic("d-impl",
		ticket("01 claimed head", nil, ""),
		ticket("02 open pill", []string{"01"}, ""),
		ticket("03 open strip head", []string{"02"}, ""),
	)
	later := func(status string) []mocklater.DesignEpic {
		return []mocklater.DesignEpic{{Epic: chain}, {Epic: epic("d-impl-2", ticket("01 "+status+" foot head", nil, ""))}}
	}
	forked := epic("d-impl",
		ticket("01 done head", nil, ""),
		ticket("01a claimed pill", nil, "01"),
		ticket("01b open side", nil, "01"),
		ticket("02 open strip", []string{"01"}, ""),
		ticket("02a open foot", nil, "02"),
	)

	for _, tc := range []struct {
		name   string
		epic   tickets.Epic
		id     string
		design []mocklater.DesignEpic
		want   []string
	}{
		{"first of a chain", chain, "01", nil, []string{"pill", "strip"}},
		{"middle of a chain", chain, "02", nil, []string{"strip"}},
		{"last of a chain", chain, "03", nil, nil},
		{"a done later ticket", epic("e",
			ticket("01 claimed head", nil, ""),
			ticket("02 done pill", []string{"01"}, ""),
		), "01", nil, nil},
		{"a later unfinished epic", chain, "03", later("open"), []string{"foot"}},
		{"a later finished epic", chain, "03", later("done"), nil},
		{"a later archived epic", chain, "03",
			[]mocklater.DesignEpic{{Epic: chain}, {Epic: later("open")[1].Epic, Archived: true}}, nil},
		{"a fork takes its parent's place", forked, "01a", nil, []string{"foot", "strip"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := mocklater.LaterParts("/p", tc.epic, tc.id, tc.design)
			if want := states(tc.want); !reflect.DeepEqual(got, want) {
				t.Errorf("LaterParts = %v, want %v", got, want)
			}
		})
	}

	t.Run("end check", func(t *testing.T) {
		got := mocklater.EndParts("/p", chain, later("open"))
		if want := states([]string{"foot"}); !reflect.DeepEqual(got, want) {
			t.Errorf("EndParts = %v, want %v", got, want)
		}
	})
}

func states(parts []string) map[mockmisses.StateKey][]string {
	out := map[mockmisses.StateKey][]string{}
	if parts != nil {
		out[mockmisses.StateKey{File: "/m.html", State: "down"}] = parts
	}
	return out
}
