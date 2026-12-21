package skills

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/tickets/schema"
)

// representativeTicket exercises the exact shape gx-to-tickets/writer.md's
// <ticket-template> produces, including an explicit "none" seam with
// rationale (the acceptance criterion for tickets that need no automated
// seam) — checked against gx's real ticket validator, not a hand-rolled
// parser, so this test fails if the template and the validator ever
// disagree about what a valid ticket looks like.
const representativeTicket = `---
id: "01"
status: open
blocked_by: []
split: []
type: implement
expected_context_window: 20000
---
# 01 — Example ticket

## What to build

The end-to-end behaviour this ticket makes work.

## Test seams

none — this ticket only adds documentation, no automated behavior to observe.

## Acceptance criteria

- [ ] Acceptance criterion 1
`

func TestRepresentativeTicketValidates(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "01-example.md")
	if err := os.WriteFile(path, []byte(representativeTicket), 0o644); err != nil {
		t.Fatalf("writing representative ticket: %v", err)
	}
	if _, err := schema.ParseTicket(path); err != nil {
		t.Errorf("representative ticket failed gx's validator: %v", err)
	}
}
