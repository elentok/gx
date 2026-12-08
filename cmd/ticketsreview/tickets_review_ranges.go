package ticketsreview

import "slices"

// rangeFiles lists, per digest, the changed files its tickets committed. A file
// no digest ticket committed (no ticket line, or a verify, merge or cancelled
// ticket) goes to the last range, so every changed file is in one.
func rangeFiles(changed []string, digests []*ticketDigest, trailers map[string][]string) [][]string {
	out := make([][]string, len(digests))
	covered := map[string]bool{}
	for i, d := range digests {
		own := map[string]bool{}
		for _, id := range d.ids {
			for _, f := range trailers[id] {
				own[f] = true
				covered[f] = true
			}
		}
		// Filtering changed drops a file the epic left as it found it.
		for _, f := range changed {
			if own[f] {
				out[i] = append(out[i], f)
			}
		}
	}
	if last := len(out) - 1; last >= 0 {
		for _, f := range changed {
			if !covered[f] {
				out[last] = append(out[last], f)
			}
		}
		slices.Sort(out[last])
	}
	return out
}
