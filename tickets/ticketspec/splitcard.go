package ticketspec

import "slices"

// ConfirmedSlice is what the split card shows of one Slice. Epic names and
// ticket slugs are left out: they may change without a new card.
type ConfirmedSlice struct {
	Title     string   `json:"title,omitempty"`
	Stories   []string `json:"stories,omitempty"`
	Refactor  bool     `json:"refactor,omitempty"`
	OverLimit bool     `json:"over_limit,omitempty"`
	// Needs are the 1-based positions of the needed Slices, in order.
	Needs []int `json:"needs,omitempty"`
}

// SplitOf is the split of a Design's drafted manifest, in Slice order. A
// manifest with fewer than two Slice records is one Slice of every entry.
func SplitOf(m Manifest) []ConfirmedSlice {
	records := m.Slices
	if len(records) == 0 {
		records = []SliceRecord{{}}
	}
	out := make([]ConfirmedSlice, len(records))
	for i, r := range records {
		var own []DraftTicket
		for _, e := range m.Entries {
			if len(records) == 1 || e.Slice == i+1 {
				own = append(own, DraftTicket{Type: e.Type})
			}
		}
		out[i] = ConfirmedSlice{
			Title: r.Title, Stories: r.Stories, Refactor: r.Refactor,
			OverLimit: EstimatePlanSize(own).Files > SplitLimitFiles,
		}
		if r.Needs != nil {
			for j, earlier := range records[:i] {
				if slices.Contains(*r.Needs, earlier.Epic) {
					out[i].Needs = append(out[i].Needs, j+1)
				}
			}
		}
	}
	return out
}

// SplitCardNeeded reports whether the Person must see the split card for
// current. confirmed is empty when no split was confirmed.
func SplitCardNeeded(confirmed, current []ConfirmedSlice) bool {
	if len(confirmed) == 0 {
		return len(current) > 1 || current[0].OverLimit
	}
	if len(confirmed) != len(current) {
		return true
	}
	storyAt := map[string]int{}
	refactorAt := map[string]int{}
	for i, s := range confirmed {
		for _, story := range s.Stories {
			storyAt[story] = i
		}
		if s.Refactor {
			refactorAt[s.Title] = i
		}
	}
	for i, s := range current {
		old := confirmed[i]
		if s.Refactor != old.Refactor || s.OverLimit && !old.OverLimit || !slices.Equal(s.Needs, old.Needs) {
			return true
		}
		if slices.ContainsFunc(s.Stories, func(story string) bool {
			at, known := storyAt[story]
			return known && at != i
		}) {
			return true
		}
		// A pure refactor Slice has no story, so only its title shows a swap.
		if at, known := refactorAt[s.Title]; s.Refactor && s.Title != old.Title && known && at != i {
			return true
		}
	}
	return false
}
