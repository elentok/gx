package mockresults

import (
	"path/filepath"

	"github.com/elentok/gx/tickets/mockreview"
)

// RecordedDifferences are the differences the fail r names, with the values the
// screen check last measured for them in the epic of the ticket at ticketPath. A
// difference with no measurement (a terminal or hand-recorded fail) has none.
func RecordedDifferences(ticketPath string, r Result) ([]mockreview.Difference, error) {
	// ticketPath is <epic>/issues/<file>.
	data, err := mockreview.Load(filepath.Dir(filepath.Dir(ticketPath)))
	if err != nil {
		return nil, err
	}
	screen := mockreview.Screen{File: r.File, State: r.State, Width: r.Width}
	var out []mockreview.Difference
	for _, d := range Differences(r.Note) {
		found := false
		for _, m := range data.Measurements {
			if m.Screen != screen {
				continue
			}
			for _, got := range m.Differences {
				if got.Part == d.Part && got.Property == d.Property {
					out, found = append(out, got), true
				}
			}
		}
		if !found {
			out = append(out, mockreview.Difference{Part: d.Part, Property: d.Property})
		}
	}
	return out, nil
}
