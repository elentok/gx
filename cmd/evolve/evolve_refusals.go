package evolve

import (
	"fmt"
	"io"
	"strings"

	"github.com/elentok/gx/tickets/ticketspec"
)

// WriterRefusal is one drafted ticket whose writer was refused at hand-in.
type WriterRefusal struct {
	Slug     string   `json:"slug"`
	Writer   int      `json:"writer"`
	Tries    int      `json:"tries"`
	Problems []string `json:"problems"`
}

// writerRefusals reads the map's draft progress file for the tickets that kept
// the text of a refusal. A map with no progress file has none.
func writerRefusals(mapDir string) []WriterRefusal {
	progress, err := ticketspec.ReadProgress(ticketspec.DraftManifestPath(mapDir))
	if err != nil {
		return nil
	}
	var out []WriterRefusal
	for _, row := range progress.Tickets {
		if len(row.LastProblems) == 0 {
			continue
		}
		out = append(out, WriterRefusal{Slug: row.Slug, Writer: row.Writer, Tries: max(len(row.Tries), 1), Problems: row.LastProblems})
	}
	return out
}

// printWriterRefusals lists each refused ticket with the text of its last refusal.
func printWriterRefusals(w io.Writer, table InputsTable) error {
	for _, r := range table.WriterRefusals {
		if _, err := fmt.Fprintf(w, "writer-refusal %s (writer %d, %d problem(s)):\n", r.Slug, r.Writer, len(r.Problems)); err != nil {
			return err
		}
		for _, p := range r.Problems {
			if _, err := fmt.Fprintf(w, "  - %s\n", strings.Join(strings.Fields(p), " ")); err != nil {
				return err
			}
		}
	}
	return nil
}
