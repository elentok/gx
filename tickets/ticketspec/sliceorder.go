package ticketspec

import "slices"

// SliceOrder is entries with each one also waiting on every entry of an earlier
// Slice, as the epic blockers make it. It is for checks only: these edges are
// never written into a ticket.
func SliceOrder(entries []ManifestEntry) []ManifestEntry {
	out := slices.Clone(entries)
	for i, e := range out {
		out[i].BlockedBy = slices.Clone(e.BlockedBy)
		for _, o := range entries {
			if o.Slice > 0 && o.Slice < e.Slice {
				out[i].BlockedBy = append(out[i].BlockedBy, o.Slug)
			}
		}
	}
	return out
}
