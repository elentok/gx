package mockreview

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/mockapprovals"
	"github.com/elentok/gx/mockcapture"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/mockresults"
	reviewdata "github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/schema"
)

// Regroup stores the groups of the epic's current review round: the given ones,
// then, for the open differences they leave out, one per difference that screens
// share and one per screen for the rest, then one per screen that did not open
// and one per part the mock cannot show. A group that did not
// change keeps its ID, and so its answers.
func Regroup(e tickets.Epic, given []GivenGroup) error {
	return regroup(e, func(data reviewdata.Data, removals mockapprovals.Removals) ([]reviewdata.Group, error) {
		if err := validate(given); err != nil {
			return nil, err
		}
		return resolve(e, data, removals, given)
	})
}

// regroupAfterCheck gives the groups that still stand as the given ones: the
// check runs before the Agent, so a Retry would else lose the Agent's groups and
// the answers on them.
func regroupAfterCheck(e tickets.Epic) error {
	return regroup(e, func(data reviewdata.Data, removals mockapprovals.Removals) ([]reviewdata.Group, error) {
		return standingGroups(e, data, removals), nil
	})
}

// regroup is the only writer of groups.
func regroup(e tickets.Epic, given func(reviewdata.Data, mockapprovals.Removals) ([]reviewdata.Group, error)) error {
	return reviewdata.Update(e.Path, func(data *reviewdata.Data) error {
		// Loaded under the lock, so it holds the same review as data.
		removals := removalsOf(e)
		fixOnly, err := fixOnlyScreens(e, removals)
		if err != nil {
			return err
		}
		kept, err := given(*data, removals)
		if err != nil {
			return err
		}
		groups, err := groupsOf(e, *data, removals, kept, fixOnly)
		if err != nil {
			return err
		}
		var unseen []string
		for _, r := range data.Repairs {
			if !data.Settled(r.ID) {
				unseen = append(unseen, r.ID)
			}
		}
		n := len(data.Rounds)
		if n == 0 || data.Rounds[n-1].Finished {
			if len(groups) == 0 && len(unseen) == 0 {
				return nil
			}
			data.Rounds = append(data.Rounds, reviewdata.Round{Number: n + 1})
		}
		round := &data.Rounds[len(data.Rounds)-1]
		replaceGroups(round, groups)
		round.ShownRepairs = unseen
		return nil
	})
}

// fixOnlyScreen is a screen that needs an answer whatever its differences are.
type fixOnlyScreen struct {
	// screen holds its unshown parts, or is marked as not opened.
	screen reviewdata.GroupScreen
	// reason is why it did not open.
	reason string
}

// fixOnlyScreens are the screens the review ticket's results show to have a part
// the mock cannot show, or no compared part, whose build cannot be kept.
func fixOnlyScreens(e tickets.Epic, removals mockapprovals.Removals) ([]fixOnlyScreen, error) {
	i := slices.IndexFunc(e.Tickets, tickets.Ticket.IsMockReview)
	if i < 0 {
		return nil, errors.New("the epic has no mock review ticket")
	}
	raw, err := os.ReadFile(e.Tickets[i].FilePath())
	if err != nil {
		return nil, err
	}
	type part struct {
		screen reviewdata.Screen
		name   string
	}
	results := map[part]mockresults.Result{}
	for line := range strings.Lines(schema.Section(schema.ParseBody(string(raw)), mockresults.Heading)) {
		if r, ok := mockresults.ParseLine(line); ok {
			results[part{reviewdata.Screen{File: r.File, State: r.State, Width: r.Width}, r.Part}] = r
		}
	}
	var out []fixOnlyScreen
	for _, u := range union(e, removals) {
		screen := reviewdata.GroupScreen{Screen: screenOf(u)}
		var reason string
		compared, unchecked := false, false
		// A part no ticket lists any more may still have a result.
		for _, name := range u.Parts {
			r, ok := results[part{screen.Screen, name}]
			if !ok {
				continue
			}
			if r.Verdict != "unchecked" {
				compared = true
			} else if why, invalid := strings.CutPrefix(r.Note, mockresults.InvalidMockReason); invalid {
				// Asked once for the epic.
				if !removals.AnsweredUnshowable(name) {
					screen.Unshown = append(screen.Unshown, reviewdata.UnshownPart{Part: name, Why: why})
				}
			} else {
				unchecked, reason = true, r.Note
			}
		}
		switch {
		case len(screen.Unshown) > 0:
			out = append(out, fixOnlyScreen{screen: screen})
		case unchecked && !compared:
			screen.NotOpened, screen.Note = true, buildNote(e, screen.Screen)
			out = append(out, fixOnlyScreen{screen: screen, reason: reason})
		}
	}
	return out, nil
}

// buildNote is the note of the newest hand-over of screen to the mock review.
func buildNote(e tickets.Epic, screen reviewdata.Screen) string {
	var note string
	var newest time.Time
	for _, t := range e.Tickets {
		if n, at, ok := mockresults.ReviewNote(t.Body, screen.File, screen.State); ok && !at.Before(newest) {
			note, newest = n, at
		}
	}
	return note
}

// openDifferences are the measured differences nobody approved, one entry per
// screen of the union.
func openDifferences(e tickets.Epic, data reviewdata.Data, removals mockapprovals.Removals) []reviewdata.GroupScreen {
	var out []reviewdata.GroupScreen
	for _, u := range union(e, removals) {
		screen := screenOf(u)
		for _, m := range data.Measurements {
			if m.Screen != screen {
				continue
			}
			open := slices.DeleteFunc(slices.Clone(m.Differences), func(d reviewdata.Difference) bool {
				return removals.Part(screen, d.Part) || approved(e, data, screen, d)
			})
			if len(open) > 0 {
				out = append(out, reviewdata.GroupScreen{Screen: screen, Differences: open})
			}
		}
	}
	return out
}

// standingGroups are the groups of the unfinished round whose differences are
// all still open. A group with no differences is built again by groupFixOnly.
func standingGroups(e tickets.Epic, data reviewdata.Data, removals mockapprovals.Removals) []reviewdata.Group {
	open := openDifferences(e, data, removals)
	left := cloneScreens(open)
	standing := slices.DeleteFunc(slices.Clone(data.Unfinished()), func(g reviewdata.Group) bool {
		for _, s := range g.Screens {
			if len(s.Differences) == 0 {
				return true
			}
			for _, d := range s.Differences {
				if _, ok := take(left, s.Screen, d); !ok {
					return true
				}
			}
		}
		return false
	})
	return withoutSplit(open, standing)
}

// cloneScreens copies screens and their differences, so take on the copy leaves
// screens as they were.
func cloneScreens(screens []reviewdata.GroupScreen) []reviewdata.GroupScreen {
	out := slices.Clone(screens)
	for i := range out {
		out[i].Differences = slices.Clone(out[i].Differences)
	}
	return out
}

// withoutSplit drops the groups gx made itself, those with no recommendation,
// whose difference is now open on a screen they leave out, so that groupsOf
// puts all the screens of that difference in one group.
func withoutSplit(open []reviewdata.GroupScreen, standing []reviewdata.Group) []reviewdata.Group {
	for _, g := range standing {
		if g.Recommendation == "" {
			continue
		}
		for _, s := range g.Screens {
			for _, d := range s.Differences {
				take(open, s.Screen, d)
			}
		}
	}
	return slices.DeleteFunc(standing, func(g reviewdata.Group) bool {
		return g.Recommendation == "" && slices.ContainsFunc(open, func(o reviewdata.GroupScreen) bool {
			return slices.ContainsFunc(o.Differences, func(d reviewdata.Difference) bool {
				holds := func(s reviewdata.GroupScreen) bool { return hasSame(s, d) }
				return slices.ContainsFunc(g.Screens, holds) && !slices.ContainsFunc(g.Screens, func(s reviewdata.GroupScreen) bool {
					return s.Screen == o.Screen && holds(s)
				})
			})
		})
	})
}

func hasSame(s reviewdata.GroupScreen, d reviewdata.Difference) bool {
	return slices.ContainsFunc(s.Differences, func(o reviewdata.Difference) bool { return mockcapture.SameDifference(o, d) })
}

// ungrouped is the reason of the groups gx makes for what no group covered.
const ungrouped = "gx added these differences, which no group covered. There is no recommendation."

// sharedGroups takes from open each difference that two or more screens have,
// and gives one group for it with all of them.
func sharedGroups(open []reviewdata.GroupScreen) []reviewdata.Group {
	var out []reviewdata.Group
	for i := range open {
		for j := 0; j < len(open[i].Differences); {
			d := open[i].Differences[j]
			if !slices.ContainsFunc(open[i+1:], func(s reviewdata.GroupScreen) bool { return hasSame(s, d) }) {
				j++
				continue
			}
			group := reviewdata.Group{Reason: ungrouped}
			for _, s := range open[i:] {
				taken := reviewdata.GroupScreen{Screen: s.Screen}
				for found, ok := take(open, s.Screen, d); ok; found, ok = take(open, s.Screen, d) {
					taken.Differences = append(taken.Differences, found)
				}
				if len(taken.Differences) > 0 {
					group.Screens = append(group.Screens, taken)
				}
			}
			group.Title = fmt.Sprintf("%s %s on %d screens", d.Part, d.Property, len(group.Screens))
			out = append(out, group)
		}
	}
	return out
}

func groupsOf(e tickets.Epic, data reviewdata.Data, removals mockapprovals.Removals, given []reviewdata.Group, fixOnly []fixOnlyScreen) ([]reviewdata.Group, error) {
	open := openDifferences(e, data, removals)
	// Before the given groups take their differences from open.
	fixGroups := groupFixOnly(data, open, fixOnly, removals)
	var groups []reviewdata.Group
	for _, g := range given {
		var screens []reviewdata.GroupScreen
		for _, s := range g.Screens {
			taken := reviewdata.GroupScreen{Screen: s.Screen}
			for _, d := range s.Differences {
				// The stored difference is taken, which has the boxes and pictures.
				stored, ok := take(open, s.Screen, d)
				if !ok {
					return nil, fmt.Errorf("group %q: %s %s on %s %s is not open, or is listed twice",
						g.Title, d.Part, d.Property, s.Screen.State, s.Screen.Width)
				}
				taken.Differences = append(taken.Differences, stored)
			}
			screens = append(screens, taken)
		}
		g.Screens = screens
		groups = append(groups, g)
	}
	groups = append(groups, sharedGroups(open)...)
	for _, s := range open {
		if len(s.Differences) > 0 {
			groups = append(groups, reviewdata.Group{
				Title:   fmt.Sprintf("%s at %spx", s.Screen.State, s.Screen.Width),
				Reason:  ungrouped,
				Screens: []reviewdata.GroupScreen{s},
			})
		}
	}
	return append(groups, fixGroups...), nil
}

// groupFixOnly gives one group per part the mock cannot show, so the Person is
// asked about a part once, and one per screen that did not open. Such a screen
// keeps the unshown parts the unfinished round has of it. Else it gets its "did
// not open" group, unless its open differences already stay in their groups.
func groupFixOnly(data reviewdata.Data, open []reviewdata.GroupScreen, fixOnly []fixOnlyScreen, removals mockapprovals.Removals) []reviewdata.Group {
	var out []reviewdata.Group
	// The index in out of each unshown part's group.
	partGroups := map[string]int{}
	for _, f := range fixOnly {
		s := f.screen
		if s.NotOpened {
			held := heldUnshown(data, s.Screen, removals)
			if len(held) == 0 {
				if !slices.ContainsFunc(open, func(o reviewdata.GroupScreen) bool { return o.Screen == s.Screen }) {
					out = append(out, reviewdata.Group{
						Title: fmt.Sprintf("%s at %spx did not open", s.Screen.State, s.Screen.Width), Reason: f.reason,
						Screens: []reviewdata.GroupScreen{s},
						// Its build cannot be kept, so fixing is the only answer.
						Recommendation: string(reviewdata.FixBuild),
					})
				}
				continue
			}
			s = reviewdata.GroupScreen{Screen: s.Screen, Unshown: held}
		}
		for _, p := range s.Unshown {
			i, ok := partGroups[p.Part]
			if !ok {
				i = len(out)
				partGroups[p.Part] = i
				out = append(out, reviewdata.Group{
					Title:          "The mock cannot show " + p.Part,
					Recommendation: string(reviewdata.KeepBuild),
				})
			}
			g := &out[i]
			g.Screens = append(g.Screens, reviewdata.GroupScreen{Screen: s.Screen, Unshown: []reviewdata.UnshownPart{p}})
			if sentence := fmt.Sprintf("The mock part %s is %s.", p.Part, p.Why); !strings.Contains(g.Reason, sentence) {
				g.Reason = strings.TrimSpace(g.Reason + " " + sentence)
			}
		}
	}
	return out
}

// heldUnshown are the parts of screen the unfinished round calls unshowable and
// nobody removed.
func heldUnshown(data reviewdata.Data, screen reviewdata.Screen, removals mockapprovals.Removals) []reviewdata.UnshownPart {
	var held []reviewdata.UnshownPart
	for _, g := range data.Unfinished() {
		for _, s := range g.Screens {
			if s.Screen != screen {
				continue
			}
			for _, p := range s.Unshown {
				if !removals.Part(screen, p.Part) {
					held = append(held, p)
				}
			}
		}
	}
	return held
}

// take removes from open the difference of screen that is the same as d.
func take(open []reviewdata.GroupScreen, screen reviewdata.Screen, d reviewdata.Difference) (reviewdata.Difference, bool) {
	for i := range open {
		if open[i].Screen != screen {
			continue
		}
		j := slices.IndexFunc(open[i].Differences, func(o reviewdata.Difference) bool { return mockcapture.SameDifference(o, d) })
		if j >= 0 {
			found := open[i].Differences[j]
			open[i].Differences = slices.Delete(open[i].Differences, j, j+1)
			return found, true
		}
	}
	return reviewdata.Difference{}, false
}

// sameGroup says whether two groups hold the same screens and differences.
func sameGroup(a, b reviewdata.Group) bool {
	if len(a.Screens) != len(b.Screens) {
		return false
	}
	rest := slices.Clone(b.Screens)
	for _, s := range a.Screens {
		i := slices.IndexFunc(rest, func(o reviewdata.GroupScreen) bool { return o.Screen == s.Screen })
		if i < 0 || len(rest[i].Differences) != len(s.Differences) ||
			rest[i].NotOpened != s.NotOpened || !slices.Equal(rest[i].Unshown, s.Unshown) {
			return false
		}
		other := []reviewdata.GroupScreen{{Screen: s.Screen, Differences: slices.Clone(rest[i].Differences)}}
		for _, d := range s.Differences {
			if _, ok := take(other, s.Screen, d); !ok {
				return false
			}
		}
		rest = slices.Delete(rest, i, i+1)
	}
	return true
}

// replaceGroups numbers the new groups and drops the answers of the ones that
// are gone. An ID is never used again in a round.
func replaceGroups(round *reviewdata.Round, groups []reviewdata.Group) {
	last := 0
	for _, g := range round.Groups {
		var n int
		if _, err := fmt.Sscanf(g.ID, "g%d", &n); err == nil {
			last = max(last, n)
		}
	}
	old := slices.Clone(round.Groups)
	kept := map[string]bool{}
	for i := range groups {
		j := slices.IndexFunc(old, func(o reviewdata.Group) bool { return sameGroup(o, groups[i]) })
		if j >= 0 {
			groups[i].ID = old[j].ID
			kept[old[j].ID] = true
			old = slices.Delete(old, j, j+1)
			continue
		}
		last++
		groups[i].ID = fmt.Sprintf("g%d", last)
	}
	round.Groups = groups
	round.Answers = slices.DeleteFunc(round.Answers, func(a reviewdata.Answer) bool { return !kept[a.Group] })
	round.Each = slices.DeleteFunc(round.Each, func(id string) bool { return !kept[id] })
}
