package tickets

import (
	"fmt"
	"strings"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// carryVerifyTable gives a new verify collect ticket its verify parent's story
// table, so no agent retypes it and loses a row. A body with its own table
// wins, as long as it keeps every parent row.
func carryVerifyTable(epic tickets.Epic, t schema.Ticket, body string) (string, error) {
	if t.Type != schema.TypeVerify || t.Parent == nil || !isCollectBody(body) {
		return body, nil
	}
	for _, parent := range epic.Tickets {
		if parent.Identifier != string(*t.Parent) || parent.Type != string(schema.TypeVerify) {
			continue
		}
		table := schema.TableWithoutSummary(schema.Section(parent.Body, schema.TableHeading))
		if table == "" {
			return body, nil
		}
		if !schema.HasSection(body, schema.TableHeading) {
			return schema.SetSection(body, schema.TableHeading, table), nil
		}
		return body, checkTableRows(table, schema.Section(body, schema.TableHeading))
	}
	return body, nil
}

func isCollectBody(body string) bool {
	for line := range strings.SplitSeq(body, "\n") {
		if strings.TrimSpace(line) == "Role: collect" {
			return true
		}
	}
	return false
}

// checkTableRows refuses a story table that lacks a row of the one it replaces.
func checkTableRows(old, updated string) error {
	if missing := schema.MissingTableRows(old, updated); len(missing) > 0 {
		return fmt.Errorf("## %s drops rows: %s; keep every row (verdicts may change); nothing written", schema.TableHeading, strings.Join(missing, ", "))
	}
	return nil
}
