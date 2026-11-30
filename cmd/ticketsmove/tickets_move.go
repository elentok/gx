// Package ticketsmove builds `gx tickets move` and `gx tickets close`.
package ticketsmove

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketmove"
)

// NewMoveCmd builds `gx tickets move`.
func NewMoveCmd(env cmdbase.Env) *cobra.Command {
	var moveSlug string
	var moveDryRun, moveJSON bool
	cmd := &cobra.Command{
		Use:   "move <addr> <epic>",
		Short: "move one flat, never-run draft/open ticket to another epic of the same project",
		Args:  cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			return runTicketsMove(env, args[0], args[1], moveSlug, moveDryRun, moveJSON, c.OutOrStdout())
		},
	}
	cmd.Flags().StringVar(&moveSlug, "slug", "", "filename slug in the target epic (default: the ticket's current slug)")
	cmd.Flags().BoolVar(&moveDryRun, "dry-run", false, "print the plan, write nothing")
	cmd.Flags().BoolVar(&moveJSON, "json", false, "emit {from, to, path, rewritten} JSON")
	return cmd
}

// runTicketsMove moves one flat, never-run ticket of the cwd-resolved source
// to another epic of the same project, written directly like `add`. Both epic
// locks are held, in path order, from the checks through the write; the new
// file is written before the old one is deleted so a crash never loses the ticket.
func runTicketsMove(env cmdbase.Env, addr, target, slug string, dryRun, jsonOut bool, w io.Writer) error {
	cwd, err := env.Getwd()
	if err != nil {
		return err
	}
	a, src, err := ticketref.FindWriteTicket(env.Dirs(), cwd, addr)
	if err != nil {
		return err
	}
	if tickets.IsAgedOutPath(src.Path) {
		return tickets.AgedOutRefusal(addr)
	}
	srcEpicPath := filepath.Dir(filepath.Dir(src.Path))
	root := filepath.Dir(srcEpicPath)

	dstProject, dstEpic := a.Project, target
	if project, epic, ok := ticketref.SplitProjectEpic(target); ok {
		dstProject, dstEpic = project, epic
	}
	if dstProject != a.Project {
		if _, err := ticketref.ProjectRoot(env.Dirs(), cwd, dstProject); err != nil {
			return err
		}
		return ticketmove.MoveRefusal(tickets.CodeMoveCrossProject, "target epic %q is in project %q, not %q", dstEpic, dstProject, a.Project)
	}
	if dstEpic == a.Epic {
		return ticketmove.MoveRefusal(tickets.CodeMoveSameEpic, "ticket %s is already in epic %q", a.ID, a.Epic)
	}
	dstEpicPath := filepath.Join(root, dstEpic)
	if info, err := os.Stat(dstEpicPath); err != nil || !info.IsDir() {
		return ticketmove.MoveRefusal(tickets.CodeUnknownEpic, "no epic %q in project %q", dstEpic, a.Project)
	}
	unlock, err := ticketmove.LockEpics(srcEpicPath, dstEpicPath)
	if err != nil {
		return err
	}
	defer unlock()

	if err := RefuseIfActive(env.Dirs(), env.Dial(), a); err != nil {
		return err
	}

	plan, err := ticketmove.PlanMove(root, a, src, dstEpic, slug, ticketmove.MoveOpts{})
	if err != nil {
		return err
	}
	if dryRun {
		return printMove(w, plan, jsonOut, "dry-run")
	}

	if err := ticketmove.ApplyMove(plan); err != nil {
		return err
	}
	// The old file is gone, so both sides are pinged by address, not by path.
	ticketref.PingLabels(env.Dial(), plan.From.String(), plan.To.String())
	return printMove(w, plan, jsonOut, "")
}

// RefuseIfActive refuses a ticket that is queued or has a live iteration. A
// reachable server answers; otherwise the persisted queue and run files do, and
// if those can't be read either the move is refused rather than guessed.
func RefuseIfActive(dirs config.Dirs, dial func() (*apiclient.Client, error), a tickets.Address) error {
	active, err := activeAddresses(dirs, dial)
	if err != nil {
		return ticketmove.MoveRefusal(tickets.CodeMoveActive, "cannot tell whether %s is queued or live: %v", a, err)
	}
	if slices.Contains(active, a.String()) {
		return ticketmove.MoveRefusal(tickets.CodeMoveActive, "ticket %s is queued or live on the server", a)
	}
	return nil
}

func activeAddresses(dirs config.Dirs, dial func() (*apiclient.Client, error)) ([]string, error) {
	if cl, err := dial(); err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), ticketref.PingTimeout)
		defer cancel()
		items, qerr := cl.Queue.Items(ctx)
		its, ierr := cl.Reads.Iterations(ctx)
		if qerr == nil && ierr == nil {
			var out []string
			for _, i := range items {
				out = append(out, i.Address)
			}
			for _, i := range its {
				out = append(out, i.Address)
			}
			return out, nil
		}
	}
	stateDir, err := dirs.StateDir()
	if err != nil {
		return nil, err
	}
	return projects.PersistedActive(stateDir)
}

func printMove(w io.Writer, p ticketmove.MovePlan, jsonOut bool, mode string) error {
	if jsonOut {
		rewritten := p.Rewritten
		if rewritten == nil {
			rewritten = []string{}
		}
		warnings := p.Warnings
		if warnings == nil {
			warnings = []string{}
		}
		return cmdbase.WriteStamped(w, struct {
			From      string   `json:"from"`
			To        string   `json:"to"`
			Path      string   `json:"path"`
			Rewritten []string `json:"rewritten"`
			Warnings  []string `json:"warnings"`
			DryRun    bool     `json:"dry_run,omitempty"`
		}{p.From.String(), p.To.String(), p.NewPath, rewritten, warnings, mode == "dry-run"}, cmdbase.ViaDirect, cmdbase.CallerActor(os.Getwd))
	}
	if mode != "dry-run" {
		if _, err := fmt.Fprintln(w, p.To.String()); err != nil {
			return err
		}
	} else {
		if _, err := fmt.Fprintf(w, "%s -> %s (%s)\n", p.From, p.To, p.NewPath); err != nil {
			return err
		}
		for _, r := range p.Rewritten {
			if _, err := fmt.Fprintln(w, "  "+r); err != nil {
				return err
			}
		}
	}
	for _, path := range p.Warnings {
		if _, err := fmt.Fprintf(w, "warning: %s still mentions %s\n", path, p.From); err != nil {
			return err
		}
	}
	return nil
}
