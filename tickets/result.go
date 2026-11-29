package tickets

import (
	"strings"

	"github.com/elentok/gx/tickets/schema"
)

// ScheduleUniquePrefix starts the Dedupe key of every machine's Schedule runs.
const ScheduleUniquePrefix = "schedule:"

// ResultLine is the first non-empty line of the ticket's Result section.
func (t Ticket) ResultLine() string {
	for line := range strings.SplitSeq(schema.Section(t.Body, "Result"), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
	}
	return ""
}
