package rigs

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/testutil"
)

// WriteSlicedDesign writes the Design "map", whose Slices are the given epics,
// each on the branch of its own name.
func WriteSlicedDesign(t *testing.T, store, project string, epics ...string) {
	t.Helper()
	var md strings.Builder
	md.WriteString("---\nkind: map\nslices:\n")
	for _, e := range epics {
		md.WriteString("  - epic: " + e + "\n    branch: " + e + "\n")
	}
	md.WriteString("---\n")
	testutil.WriteFile(t, filepath.Join(store, project, "map"), "ticket.md", md.String())
}
