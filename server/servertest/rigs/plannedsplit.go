package rigs

import (
	"fmt"
	"os"
	"testing"

	"github.com/elentok/gx/tickets/slices"
)

// WritePlannedSplit writes a draft manifest into designDir that plans the
// Slices <design>-impl-1 and <design>-impl-2.
func WritePlannedSplit(t *testing.T, designDir, design string) {
	t.Helper()
	path := slices.ManifestPath(designDir)
	body := fmt.Sprintf("slices:\n  - epic: %s\n  - epic: %s\ntickets: []\n", slices.NumberedEpic(design, 1), slices.NumberedEpic(design, 2))
	if err := os.MkdirAll(designDir+"/"+slices.DraftsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}
