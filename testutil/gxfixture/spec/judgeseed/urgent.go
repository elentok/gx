package judgeseed

import (
	"strings"

	"github.com/elentok/gx/tickets/schema"
	"gopkg.in/yaml.v3"
)

// urgentMarks are the marks of the board shape, by follow-up id in Project.
var urgentMarks = map[string]schema.UrgentMark{
	"1053": schema.AgentUrgentMark("Every Waiting epic hides its blocker, so the Person cannot tell what to unblock."),
	"1054": schema.PersonUrgentMark(),
	"1055": schema.AgentUrgentMark("A typed note is lost, and nothing else keeps a copy of it."),
	"1057": schema.AgentUrgentMark("A failed Schedule run cannot be started again in any other way."),
	"1059": schema.PersonUrgentMark(),
	"1060": schema.AgentUrgentMark("Every new search starts with old text that must be deleted first."),
}

// storedMark is the urgent_mark value as a YAML flow mapping under the schema's
// own keys, so it fits the one-line writer of servertest. It is empty for a
// follow-up that was never marked.
func storedMark(mark schema.UrgentMark) string {
	if mark == (schema.UrgentMark{}) {
		return ""
	}
	var node yaml.Node
	if err := node.Encode(mark); err != nil {
		panic(err)
	}
	node.Style = yaml.FlowStyle
	out, err := yaml.Marshal(&node)
	if err != nil {
		panic(err)
	}
	return strings.TrimSpace(string(out))
}
