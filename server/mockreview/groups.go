package mockreview

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/elentok/gx/mockcapture"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/mockresults"
	reviewdata "github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/mockrun"
	"github.com/elentok/gx/tickets/schema"
)

// Regroup stores the groups of the epic's current review round: the given ones,
// then one per screen for the open differences they leave out, and one per
// screen that did not open or has a part the mock cannot show. A group that did
// not change keeps its ID, and so its answers.
func Regroup(e tickets.Epic, given []reviewdata.Group) error {
	return regroup(e, func(reviewdata.Data) ([]reviewdata.Group, error) {
		return given, validate(given)
	})
}

// regroupAfterCheck gives the groups that still stand as the given ones: the
// check runs before the Agent, so a Retry would else lose the Agent's groups and
// the answers on them.
func regroupAfterCheck(e tickets.Epic) error {
	return regroup(e, func(data reviewdata.Data) ([]reviewdata.Group, error) {
		return standingGroups(e, data), nil
	})
}

// regroup is the only writer of groups.
func regroup(e tickets.Epic, given func(reviewdata.Data) ([]reviewdata.Group, error)) error {
	fixOnly, err := fixOnlyGroups(e)
	if err != nil {
		return err
	}
	return reviewdata.Update(e.Path, func(data *reviewdata.Data) error {
		kept, err := given(*data)
		if err != nil {
			return err
		}
		groups, err := groupsOf(e, *data, kept, fixOnly)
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

// fixOnlyGroups are the groups of the screens whose build cannot be kept, from
// the review ticket's results: a part the mock cannot show, or no compared part.
func fixOnlyGroups(e tickets.Epic) ([]reviewdata.Group, error) {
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
	var out []reviewdata.Group
	for _, u := range Union(e) {
		screen := reviewdata.GroupScreen{Screen: screenOf(u)}
		var names, sentences []string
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
			} else if why, invalid := strings.CutPrefix(r.Note, mockrun.InvalidMockReason); invalid {
				screen.Unshown = append(screen.Unshown, reviewdata.UnshownPart{Part: name, Why: why})
				names = append(names, name)
				sentences = append(sentences, fmt.Sprintf("The mock part %s is %s.", name, why))
			} else {
				unchecked, reason = true, r.Note
			}
		}
		at := fmt.Sprintf("%s at %spx", u.State, u.Width)
		var title string
		switch {
		case len(screen.Unshown) > 0:
			title = fmt.Sprintf("%s: the mock cannot show %s", at, strings.Join(names, ", "))
			reason = strings.Join(sentences, " ") + " Save the mock state again, or remove the part with a question."
		case unchecked && !compared:
			title, screen.NotOpened = at+" did not open", true
		default:
			continue
		}
		out = append(out, reviewdata.Group{
			Title: title, Reason: reason, Screens: []reviewdata.GroupScreen{screen},
			// Its build cannot be kept, so fixing is the only answer.
			Recommendation: string(reviewdata.FixBuild),
		})
	}
	return out, nil
}

// openDifferences are the measured differences nobody approved, one entry per
// screen of the union.
func openDifferences(e tickets.Epic, data reviewdata.Data) []reviewdata.GroupScreen {
	var out []reviewdata.GroupScreen
	for _, u := range Union(e) {
		screen := screenOf(u)
		for _, m := range data.Measurements {
			if m.Screen != screen {
				continue
			}
			open := slices.DeleteFunc(slices.Clone(m.Differences), func(d reviewdata.Difference) bool {
				return approved(e, data, screen, d)
			})
			if len(open) > 0 {
				out = append(out, reviewdata.GroupScreen{Screen: screen, Differences: open})
			}
		}
	}
	return out
}

// validate refuses a group an Agent may not give.
func validate(given []reviewdata.Group) error {
	for _, g := range given {
		if strings.TrimSpace(g.Title) == "" {
			return errors.New("a group has no title")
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

// standingGroups are the groups of the unfinished round whose differences are
// all still open. A group with no differences comes from fixOnlyGroups again.
func standingGroups(e tickets.Epic, data reviewdata.Data) []reviewdata.Group {
	open := openDifferences(e, data)
	return slices.DeleteFunc(slices.Clone(data.Unfinished()), func(g reviewdata.Group) bool {
		for _, s := range g.Screens {
			if len(s.Differences) == 0 {
				return true
			}
			for _, d := range s.Differences {
				if _, ok := take(open, s.Screen, d); !ok {
					return true
				}
			}
		}
		return false
	})
}

func groupsOf(e tickets.Epic, data reviewdata.Data, given, fixOnly []reviewdata.Group) ([]reviewdata.Group, error) {
	open := openDifferences(e, data)
	// Before the given groups take their differences from open.
	fixOnly = keepEarlier(data, open, fixOnly)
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
	for _, s := range open {
		if len(s.Differences) > 0 {
			groups = append(groups, reviewdata.Group{
				Title:   fmt.Sprintf("%s at %spx", s.Screen.State, s.Screen.Width),
				Reason:  "gx added these differences, which no group covered. There is no recommendation.",
				Screens: []reviewdata.GroupScreen{s},
			})
		}
	}
	return append(groups, fixOnly...), nil
}

// keepEarlier leaves out the "did not open" group of a screen the unfinished
// round already has items of: its open differences stay in their groups, and an
// item about a part the mock cannot show takes the group's place.
func keepEarlier(data reviewdata.Data, open []reviewdata.GroupScreen, fixOnly []reviewdata.Group) []reviewdata.Group {
	var out []reviewdata.Group
	for _, g := range fixOnly {
		if s := g.Screens[0]; s.NotOpened {
			earlier := data.Unfinished()
			i := slices.IndexFunc(earlier, func(old reviewdata.Group) bool {
				return old.Screens[0].Screen == s.Screen && len(old.Screens[0].Unshown) > 0
			})
			if i >= 0 {
				g = earlier[i]
			} else if slices.ContainsFunc(open, func(o reviewdata.GroupScreen) bool { return o.Screen == s.Screen }) {
				continue
			}
		}
		out = append(out, g)
	}
	return out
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
