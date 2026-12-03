// Package ticketsflow holds the workflow verbs of `gx tickets`: epic, publish,
// follow-up, the ensure verbs, verify-plan, calibration, lint-claims and
// filter-run-log. Root hands them to tickets.New as extra commands.
package ticketsflow

import (
	"io"
	"os"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/selfbuild"
	"github.com/elentok/gx/server/wire"

	"github.com/spf13/cobra"
)

// Deps is the hooks of the flow verbs on top of the shared env.
type Deps struct {
	cmdbase.Env
	// WriteFile writes ticket files in `tickets publish`; nil means
	// os.WriteFile (tests inject a faulty one).
	WriteFile func(path string, data []byte, perm os.FileMode) error
	// CloseFollowUp archives a promoted follow-up in `tickets publish`; nil
	// means `gx tickets close` (tests inject a failing one).
	CloseFollowUp func(addr, reason, note string, w io.Writer) error
	// ReadSession reads a gx session from the server, to find the epic a
	// follow-up is filed from; nil means the real server.
	ReadSession func(sessionID string) (wire.SessionInfo, error)
	// CommandTree builds the gx command tree `lint-claims` checks command
	// claims against. Root supplies it lazily: building the tree at
	// construction would recurse.
	CommandTree func() *cobra.Command
	// Delegation lets that check ask a gx checkout's own build; nil never does.
	Delegation *selfbuild.Delegation
}

func (d Deps) dirs() config.Dirs { return d.Env.Dirs() }
