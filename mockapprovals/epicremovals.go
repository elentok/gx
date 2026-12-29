package mockapprovals

import (
	"errors"
	"path/filepath"
	"slices"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/mockmisses"
	"github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/ticketlog"
)

// Removals are what the Person removed from the mocks of one epic: the approved
// unit answers on any ticket, and in the mock review the absent parts they kept
// that way and the parts the mock cannot show that they answered for.
type Removals struct {
	logs   [][]ticketlog.LogEvent
	review mockreview.Data
}

// LoadRemovals reads the logs of epic's tickets and the review data of epicDir.
// On an error it still returns what it could read, which only removes less.
func LoadRemovals(epicDir string, epic []tickets.Ticket) (Removals, error) {
	review, err := mockreview.Load(epicDir)
	r := Removals{review: review}
	for _, t := range epic {
		events, logErr := ticketlog.ReadLog(t.Path)
		err = errors.Join(err, logErr)
		r.logs = append(r.logs, events)
	}
	return r, err
}

// LoadEpicRemovals is LoadRemovals for a caller that has not loaded the epic's
// tickets.
func LoadEpicRemovals(epicDir string) (Removals, error) {
	return LoadRemovals(epicDir, tickets.LoadEpicAt(epicDir).Tickets)
}

// RemovalsFor are the Removals of the epic of the ticket at path, which is
// <epic>/issues/<file>.
func RemovalsFor(path string) (Removals, error) {
	return LoadEpicRemovals(filepath.Dir(filepath.Dir(path)))
}

// RemovedIn is Removals.Part of the epic at epicDir, for the mock miss checks of
// a body that is about to join it.
func RemovedIn(epicDir string) mockmisses.Removed {
	r, _ := LoadEpicRemovals(epicDir) // an error only removes less
	return func(file, state, width, part string) bool {
		return r.Part(mockreview.Screen{File: file, State: state, Width: width}, part)
	}
}

// Standing drops the removed parts of units. removed are the units of a removed
// state, or with no listed part left. held keeps a removed part of a state that
// stands.
func (r Removals) Standing(
	units []mockmisses.Unit, held func(mockreview.Screen, string) bool,
) (standing, removed []mockmisses.Unit) {
	for _, u := range units {
		if r.State(u.State) {
			removed = append(removed, u)
			continue
		}
		screen := mockreview.Screen{File: u.File, State: u.State, Width: u.Width}
		parts := slices.DeleteFunc(slices.Clone(u.Parts), func(part string) bool {
			return r.Part(screen, part) && (held == nil || !held(screen, part))
		})
		if len(u.Parts) > 0 && len(parts) == 0 {
			removed = append(removed, u)
			continue
		}
		u.Parts = parts
		standing = append(standing, u)
	}
	return standing, removed
}

// State reports whether the whole state is removed.
func (r Removals) State(state string) bool {
	return slices.ContainsFunc(r.logs, func(events []ticketlog.LogEvent) bool {
		return unitRemovalAnswered(events, state)
	})
}

// Part reports whether part is removed from screen. A screen with no Width
// stands for the state at any width.
func (r Removals) Part(screen mockreview.Screen, part string) bool {
	kept := slices.ContainsFunc(r.review.Approvals, func(a mockreview.Approval) bool {
		return a.Screen.File == screen.File && a.Screen.State == screen.State &&
			(screen.Width == "" || a.Screen.Width == screen.Width) &&
			a.Part == part && a.Property == "part" && a.BuiltValue == "absent"
	})
	here := func(s mockreview.Screen) bool {
		return s.File == screen.File && s.State == screen.State && (screen.Width == "" || s.Width == screen.Width)
	}
	return kept || r.answeredUnshown(part, here) || r.State(screen.State) || slices.ContainsFunc(r.logs, func(events []ticketlog.LogEvent) bool {
		return RemovalAnswered(events, screen.State, part)
	})
}

// NotYetInMock reports a part the Person kept as missing while the stored mock
// still has it: a run must measure it once more, or the update of the mock has no
// difference to take it from.
func (r Removals) NotYetInMock(screen mockreview.Screen, part string) bool {
	return slices.ContainsFunc(r.review.Measurements, func(m mockreview.Measurement) bool {
		return m.Screen == screen && slices.ContainsFunc(m.Differences, func(d mockreview.Difference) bool {
			return d.Part == part && PartAbsent(d) && Kept(r.review, screen, d)
		})
	})
}

// PartAbsent reports a difference that says the build lacks a part of the mock.
func PartAbsent(d mockreview.Difference) bool {
	return d.Property == "part" && d.BuiltValue == "absent"
}

// AnsweredUnshowable reports whether the Person answered for part on any screen
// whose mock could not show it. It does not make part removed elsewhere: a screen
// whose mock shows it is still checked.
func (r Removals) AnsweredUnshowable(part string) bool {
	return r.answeredUnshown(part, func(mockreview.Screen) bool { return true })
}

// answeredUnshown reports whether the Person answered for part on a screen of on
// in a finished review, where the mock could not show it: the build is kept, or
// their note goes to a fix ticket. That answer has no difference to approve, so
// the round itself is the record.
func (r Removals) answeredUnshown(part string, on func(mockreview.Screen) bool) bool {
	for _, round := range r.review.Rounds {
		if !round.Finished {
			continue
		}
		for _, g := range round.Groups {
			for _, s := range g.Screens {
				if !on(s.Screen) ||
					!slices.ContainsFunc(s.Unshown, func(p mockreview.UnshownPart) bool { return p.Part == part }) {
					continue
				}
				if s.Settles(round.AnswerFor(g.ID, s.Screen)) {
					return true
				}
			}
		}
	}
	return false
}
