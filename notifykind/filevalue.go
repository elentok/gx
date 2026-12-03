package notifykind

import (
	"encoding/json"
	"errors"
	"slices"
)

// listEraIDs are the kinds that existed while config files saved only a list of
// the checked ids. A list that lacks one of them has it unchecked. Never add to
// it: a later kind that a list lacks takes its default.
var listEraIDs = []string{
	SessionAlert, DesignQuestion, DesignReady, ChatQuestion, PausedTicket, OneOffResult,
	ConflictResolutionStarted, EpicComplete, EpicPaused, ProgressUpdate, LongTicket,
	BudgetAndUsage, Disk, ProjectAndTrunk, ServerStarted, CLIMessage,
}

var errShape = errors.New("not an object of kind ids to true or false")

// Checked reads one saved kinds value: an object of id to true or false, or the
// older list of checked ids. A kind the value says nothing about takes its
// default. unknown holds ids outside the catalog, which a newer gx may have
// written. A JSON null returns a nil ids: nothing is saved.
func Checked(raw []byte) (ids, unknown []string, err error) {
	saved, order, err := decodeSaved(raw)
	if err != nil || saved == nil {
		return nil, nil, err
	}
	ids = []string{}
	for _, id := range order {
		switch {
		case !Valid(id):
			unknown = append(unknown, id)
		case saved[id]:
			ids = append(ids, id)
		}
	}
	for _, k := range catalog {
		if _, said := saved[k.ID]; !said && k.Default {
			ids = append(ids, k.ID)
		}
	}
	return ids, unknown, nil
}

// decodeSaved returns what the value says about each id, and the ids in a
// stable order: the list's own order, or the catalog's then the unknown ones.
func decodeSaved(raw []byte) (saved map[string]bool, order []string, err error) {
	var list []string
	if json.Unmarshal(raw, &list) == nil {
		if list == nil {
			return nil, nil, nil
		}
		saved = map[string]bool{}
		for _, id := range listEraIDs {
			saved[id] = false
		}
		for _, id := range list {
			if !slices.Contains(order, id) {
				order = append(order, id)
			}
			saved[id] = true
		}
		return saved, order, nil
	}
	if err := json.Unmarshal(raw, &saved); err != nil {
		return nil, nil, errShape
	}
	for id := range saved {
		if !Valid(id) {
			order = append(order, id)
		}
	}
	slices.Sort(order)
	return saved, append(IDs(), order...), nil
}

// Saved is the value to write for the checked ids: every catalog id with true or
// false. It keeps what previous says about ids outside the catalog.
func Saved(checked []string, previous []byte) map[string]bool {
	out := map[string]bool{}
	if old, _, err := decodeSaved(previous); err == nil {
		for id, on := range old {
			if !Valid(id) {
				out[id] = on
			}
		}
	}
	for _, id := range IDs() {
		out[id] = slices.Contains(checked, id)
	}
	return out
}
