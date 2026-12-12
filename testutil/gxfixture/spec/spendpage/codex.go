package spendpage

import (
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/gxfixture/limitseed"
	"github.com/elentok/gx/testutil/gxfixture/spec"
)

// CodexQueueEpic is the epic of the held Codex Queue agent.
const CodexQueueEpic = "codex-queue"

// CodexScenario is the fill shape plus two live Codex agents: a held Queue
// agent and a plain chat session. Their rollouts are the evidence the spend
// fill groups by; a flow adds the rollouts that hang off them.
func CodexScenario() spec.Scenario {
	addr := limitseed.Project + ":" + CodexQueueEpic
	sc := Scenario()
	sc.LimitShape = "fill"
	sc.Codex = true
	sc.Hold = true
	sc.Epics = []spec.Epic{{Project: limitseed.Project, Name: CodexQueueEpic,
		Tickets: []spec.Ticket{{ID: "01", Slug: "work", Opts: servertest.TicketOpts{}}}}}
	sc.Queue = []string{addr}
	sc.QueueAgents = map[string]string{addr: "codex"}
	sc.Sessions = []spec.SessionSpec{{Project: limitseed.Project, Harness: "codex", Prompt: "hello", Read: true}}
	return sc
}
