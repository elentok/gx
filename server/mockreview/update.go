package mockreview

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/elentok/gx/mockapprovals"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/mocklater"
	"github.com/elentok/gx/tickets/mockmisses"
	reviewdata "github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/mockrun"
)

// updateKept takes again from the built page every state the Person kept a
// difference of, once each open difference of it is kept or proven. A state with
// anything left to fix waits for a later check, so a build error never enters
// the mock. ran are the screens that were measured.
func updateKept(
	ctx context.Context, e tickets.Epic, data reviewdata.Data, ran map[reviewdata.Screen]bool,
	o mockrun.Options, deps mockrun.Deps,
) error {
	var states []mocklater.StateKey
	measured := map[mocklater.StateKey][]reviewdata.Measurement{}
	for _, m := range data.Measurements {
		key := mocklater.StateKey{File: m.Screen.File, State: m.Screen.State}
		if len(measured[key]) == 0 {
			states = append(states, key)
		}
		measured[key] = append(measured[key], m)
	}
	for _, key := range states {
		differences, ok := keptDifferences(e, data, ran, measured[key])
		if !ok {
			continue
		}
		options := mockrun.RepairOptions{Options: o, Mock: key.File, State: key.State}
		done, err := mockrun.Update(ctx, options, differences, deps)
		if err != nil {
			return fmt.Errorf("update the mock state %q of %s: %w", key.State, filepath.Base(key.File), err)
		}
		if !done {
			continue
		}
		if err := dropMeasurements(e.Path, measured[key]); err != nil {
			return err
		}
	}
	return nil
}

// approveKeptAbsences stores an approval for each measured screen whose missing
// part another screen's Keep covers: only an approval of the screen itself lets
// the update drop the part. It reads data again, as it may add to it.
func approveKeptAbsences(epicDir string, data *reviewdata.Data, ran map[reviewdata.Screen]bool) error {
	return reviewdata.Update(epicDir, func(d *reviewdata.Data) error {
		for _, m := range d.Measurements {
			for _, diff := range m.Differences {
				if ran[m.Screen] && partAbsent(diff) && mockapprovals.Kept(*d, m.Screen, diff) {
					d.Approve(reviewdata.Approval{
						Screen: m.Screen, Part: diff.Part, Property: diff.Property,
						MockValue: diff.MockValue, BuiltValue: diff.BuiltValue,
					})
				}
			}
		}
		*data = *d
		return nil
	})
}

// keptDifferences are the differences of one state, ok only when all of them are
// approved and the Person kept at least one of them.
func keptDifferences(
	e tickets.Epic, data reviewdata.Data, ran map[reviewdata.Screen]bool, measured []reviewdata.Measurement,
) (found []mockapprovals.Approval, ok bool) {
	kept := false
	for _, m := range measured {
		if !ran[m.Screen] {
			return nil, false
		}
		for _, d := range m.Differences {
			if !approved(e, data, m.Screen, d) {
				return nil, false
			}
			kept = kept || mockapprovals.Kept(data, m.Screen, d)
			found = append(found, mockapprovals.Approval{Mock: m.Screen.File, State: m.Screen.State, Part: d.Part, Property: d.Property})
		}
	}
	return found, kept
}

// dropMeasurements forgets the differences that an updated mock no longer has.
func dropMeasurements(epicDir string, measured []reviewdata.Measurement) error {
	return reviewdata.Update(epicDir, func(d *reviewdata.Data) error {
		for _, m := range measured {
			d.SetMeasurement(reviewdata.Measurement{GroupScreen: reviewdata.GroupScreen{Screen: m.Screen}})
		}
		return nil
	})
}

// measuredScreens are the screens of units that were measured in full.
func measuredScreens(units []mockmisses.Unit, unmeasured ...[]mockmisses.Unit) map[reviewdata.Screen]bool {
	ran := map[reviewdata.Screen]bool{}
	for _, u := range units {
		ran[screenOf(u)] = true
	}
	for _, list := range unmeasured {
		for _, u := range list {
			delete(ran, screenOf(u))
		}
	}
	return ran
}
