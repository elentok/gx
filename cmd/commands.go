package cmd

import (
	"github.com/elentok/gx/cmd/agentsession"
	"github.com/elentok/gx/cmd/serverapi"
	"github.com/elentok/gx/cmd/tickets"
	"github.com/elentok/gx/cmd/ticketsdraft"
	"github.com/elentok/gx/cmd/ticketsflow"
	"github.com/elentok/gx/cmd/ticketsmigrate"
	"github.com/elentok/gx/cmd/ticketspublish"
	"github.com/elentok/gx/cmd/ticketsreview"
	"github.com/elentok/gx/cmd/ticketsslices"
	"github.com/elentok/gx/cmd/ticketsvalidate"

	"github.com/spf13/cobra"
)

// ticketsDeps is the `gx tickets` hooks joined with the shared env.
func (d Deps) ticketsDeps() tickets.Deps {
	return tickets.Deps{
		Env:     d.Env,
		OpenTab: d.tui.RunTab,
		ReadSessionHarness: func(sessionID string) (string, error) {
			return agentsession.ServerHarness(d.Dirs(), sessionID)
		},
		CommandTree: func() *cobra.Command { return newRootCmd(d) },
		Delegation:  d.delegation,
	}
}

func newTicketsCmd(d Deps) *cobra.Command {
	extra := []*cobra.Command{
		ticketsmigrate.New(ticketsmigrate.Deps{Env: d.Env}),
		ticketsvalidate.New(ticketsvalidate.Deps{Env: d.Env}),
		ticketsreview.New(ticketsreview.Deps{Env: d.Env}),
		ticketsslices.New(ticketsslices.Deps{Env: d.Env}),
		serverapi.NewAskCmd(d.serverapiDeps()),
		serverapi.NewAnswerCmd(d.serverapiDeps(), false),
		serverapi.NewBlockCmd(d.serverapiDeps()),
		serverapi.NewMockApproveCmd(d.serverapiDeps()),
		ticketsdraft.New(ticketsdraft.Deps{
			Env:         d.Env,
			CommandTree: func() *cobra.Command { return newRootCmd(d) },
			Delegation:  d.delegation,
		}),
		ticketspublish.New(ticketspublish.Deps{
			Env:         d.Env,
			CommandTree: func() *cobra.Command { return newRootCmd(d) },
			Delegation:  d.delegation,
		}),
	}
	flow := ticketsflow.Commands(ticketsflow.Deps{
		Env:         d.Env,
		CommandTree: func() *cobra.Command { return newRootCmd(d) },
		Delegation:  d.delegation,
	})
	return tickets.New(d.ticketsDeps(), append(extra, flow...)...)
}

func newVersionCmd(d Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "print the gx version",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			return runVersion(d.Stdout)
		},
	}
}
