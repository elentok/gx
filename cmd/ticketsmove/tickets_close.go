package ticketsmove

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/followupclose"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketmove"
)

// ReasonPromoted is the close reason `gx tickets publish` records: the work
// goes on in the tickets the follow-up was promoted to.
const ReasonPromoted = "promoted"

// CloseFollowUp is `gx tickets close <addr> --reason reason --note note`.
func CloseFollowUp(env cmdbase.Env, addr, reason, note string, w io.Writer) error {
	return runTicketsClose(env, addr, reason, note, w)
}

// runTicketsClose closes one follow-up through followupclose.
func runTicketsClose(env cmdbase.Env, addr, reason, note string, w io.Writer) error {
	// A bad reason is refused before the address is looked up.
	if err := followupclose.CheckReason(reason, note); err != nil {
		return err
	}
	cwd, err := env.Getwd()
	if err != nil {
		return err
	}
	a, src, err := ticketref.FindWriteTicket(env.Dirs(), cwd, addr)
	if err != nil {
		return err
	}
	p, err := followupclose.Close(followupclose.Request{
		Dirs: env.Dirs(), Address: a, Ticket: src, Reason: reason, Note: note,
		Refuse: func(a tickets.Address) error { return RefuseIfActive(env.Dirs(), env.Dial(), a) },
	})
	if err != nil {
		return err
	}
	ticketref.PingServer(env, p.NewPath)
	return printMove(w, p, false, "")
}

// runTicketsCloseSweep moves every done or cancelled follow-up of the project
// into the archive, keeping its status. A cancelled one without a Resolution
// gets one naming its original address. An empty project argument means the
// cwd project.
func runTicketsCloseSweep(env cmdbase.Env, project string, w io.Writer) error {
	root, project, err := ticketref.ResolveProject(env, project)
	if err != nil {
		return err
	}
	epics, err := tickets.Load(root)
	if err != nil {
		return err
	}
	var swept []tickets.Ticket
	for _, e := range epics {
		if e.Name != tickets.FollowUpsEpic {
			continue
		}
		for _, t := range e.Tickets {
			if t.Status == string(schema.StatusDone) || t.Status == string(schema.StatusCancelled) {
				swept = append(swept, t)
			}
		}
	}
	if len(swept) == 0 {
		return nil
	}
	if _, err := followupclose.EnsureArchiveEpic(env.Dirs(), root); err != nil {
		return err
	}
	for _, t := range swept {
		a := tickets.Address{Project: project, Epic: tickets.FollowUpsEpic, ID: t.Identifier}
		opts := ticketmove.MoveOpts{Archive: true, RecordOriginal: t.Status == string(schema.StatusCancelled)}
		p, err := followupclose.Archive(root, a, t, opts)
		if err != nil {
			return err
		}
		ticketref.PingServer(env, p.NewPath)
		if err := printMove(w, p, false, ""); err != nil {
			return err
		}
	}
	return nil
}

// NewCloseCmd builds `gx tickets close`.
func NewCloseCmd(env cmdbase.Env) *cobra.Command {
	var reason, note string
	var sweep, sweepDone bool
	closeCmd := &cobra.Command{
		Use:   "close <addr> --reason fixed|obsolete|duplicate|not-worth-it|promoted [--note ...]",
		Short: "cancel a draft/open follow-up with a reason and archive it; --sweep moves done and cancelled follow-ups into the archive",
		Args:  cobra.RangeArgs(0, 1),
		RunE: func(c *cobra.Command, args []string) error {
			if sweep || sweepDone {
				if reason != "" || note != "" {
					return fmt.Errorf("--sweep takes no --reason or --note")
				}
				project := ""
				if len(args) == 1 {
					project = args[0]
				}
				return runTicketsCloseSweep(env, project, c.OutOrStdout())
			}
			if len(args) != 1 {
				return fmt.Errorf("close needs one ticket address")
			}
			return runTicketsClose(env, args[0], reason, note, c.OutOrStdout())
		},
	}
	closeCmd.Flags().StringVar(&reason, "reason", "", "fixed, obsolete, duplicate, not-worth-it or promoted")
	closeCmd.Flags().StringVar(&note, "note", "", "free text; for duplicate, the kept ticket's address")
	closeCmd.Flags().BoolVar(&sweep, "sweep", false, "move every done or cancelled follow-up of the project (the optional argument, default the cwd's) into the archive")
	// --done is the flag's old name, kept so existing skill text and habits work.
	closeCmd.Flags().BoolVar(&sweepDone, "done", false, "alias of --sweep")
	_ = closeCmd.Flags().MarkHidden("done")
	return closeCmd
}
