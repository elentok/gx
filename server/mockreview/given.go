package mockreview

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"

	"github.com/elentok/gx/mockapprovals"
	"github.com/elentok/gx/tickets"
	reviewdata "github.com/elentok/gx/tickets/mockreview"
)

// GivenGroup is a group an Agent writes. It names its differences by their IDs.
type GivenGroup struct {
	Title          string        `json:"title"`
	Reason         string        `json:"reason"`
	Recommendation string        `json:"recommendation"`
	Screens        []GivenScreen `json:"screens"`
}

// GivenScreen is one screen of a GivenGroup.
type GivenScreen struct {
	Screen      reviewdata.Screen `json:"screen"`
	Differences []string          `json:"differences"`
}

// DifferenceID names a difference by what differs, so another check run with the
// same values gives the same ID. Boxes and picture names are not part of it.
func DifferenceID(d reviewdata.Difference) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{d.Part, d.Property, d.MockValue, d.BuiltValue}, "\x00")))
	return fmt.Sprintf("%x", sum[:4])
}

// validate refuses a group an Agent may not give.
func validate(given []GivenGroup) error {
	for _, g := range given {
		if strings.TrimSpace(g.Title) == "" {
			return fmt.Errorf("a group has no title")
		}
		if c := reviewdata.Choice(g.Recommendation); c != reviewdata.FixBuild && c != reviewdata.KeepBuild {
			return fmt.Errorf("group %q: recommendation is %q, want %q or %q", g.Title, c, reviewdata.FixBuild, reviewdata.KeepBuild)
		}
		if len(g.Screens) == 0 {
			return fmt.Errorf("group %q has no screens", g.Title)
		}
		for _, s := range g.Screens {
			if len(s.Differences) == 0 {
				return fmt.Errorf("group %q: %s %s has no differences", g.Title, s.Screen.State, s.Screen.Width)
			}
		}
	}
	return nil
}

// resolve turns each ID into the open differences of its screen that have it.
func resolve(e tickets.Epic, data reviewdata.Data, removals mockapprovals.Removals, given []GivenGroup) ([]reviewdata.Group, error) {
	open := openDifferences(e, data, removals)
	type listed struct {
		screen reviewdata.Screen
		id     string
	}
	used := map[listed]bool{}
	var out []reviewdata.Group
	for _, g := range given {
		group := reviewdata.Group{Title: g.Title, Reason: g.Reason, Recommendation: g.Recommendation}
		for _, s := range g.Screens {
			screen := reviewdata.GroupScreen{Screen: s.Screen}
			for _, id := range s.Differences {
				n := len(screen.Differences)
				for _, o := range open {
					if o.Screen != s.Screen {
						continue
					}
					for _, d := range o.Differences {
						if DifferenceID(d) == id {
							screen.Differences = append(screen.Differences, d)
						}
					}
				}
				if len(screen.Differences) == n || used[listed{s.Screen, id}] {
					return nil, fmt.Errorf("group %q: id %s is not open on %s %s %s, or is listed twice",
						g.Title, id, s.Screen.File, s.Screen.State, s.Screen.Width)
				}
				used[listed{s.Screen, id}] = true
			}
			group.Screens = append(group.Screens, screen)
		}
		out = append(out, group)
	}
	return out, nil
}

// openScreens is openDifferences, one line per ID and screen.
func openScreens(e tickets.Epic, data reviewdata.Data) []reviewdata.GroupScreen {
	open := openDifferences(e, data, removalsOf(e))
	for i := range open {
		seen := map[string]bool{}
		open[i].Differences = slices.DeleteFunc(open[i].Differences, func(d reviewdata.Difference) bool {
			id := DifferenceID(d)
			duplicate := seen[id]
			seen[id] = true
			return duplicate
		})
	}
	return open
}
