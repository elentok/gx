// Package codexv1 refuses a Codex Design on a v1 multi-agent model, whose
// writer state gx would silently show wrong.
package codexv1

import (
	"fmt"

	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/server/wire"
)

// Refusal is why a Design with these models must not run on the Codex of
// codexHome; the zero result allows it. It reports one problem at a time, the
// writer model first.
func Refusal(codexHome, writerModel, designModel string) wire.SessionResult {
	for _, m := range []struct{ role, name, model string }{
		{wire.CodexRoleWorker, "writer model of the worker tier", writerModel},
		{wire.CodexRoleDesign, "Design model", designModel},
	} {
		if codexsession.MultiAgentV1(codexHome, m.model) {
			return wire.SessionResult{
				Refused: true,
				Reason:  wire.ReasonSessionCodexV1,
				Message: fmt.Sprintf("the %s, %s, is a Codex v1 multi-agent model, which a Design cannot run on", m.name, m.model),
				Role:    m.role,
				Model:   m.model,
			}
		}
	}
	return wire.SessionResult{}
}
