package mock

import (
	"github.com/spf13/cobra"

	"github.com/elentok/gx/mockcapture"
)

func newLook(d Deps) *cobra.Command {
	var req mockcapture.LookRequest
	var session string
	cmd := &cobra.Command{
		Use:   "look <mock.html> --out <dir> [-s <session>] [--state <name>]... [--part <name>]...",
		Short: "compare a stored mock's parts with the open page",
		Long: `Compare the open page in a playwright-cli session with a stored mock. Write
look.tsv into <dir> and print the rows outside tolerance. The mock opens in a
second tab. With no --state, compare every state. With --part alone, compare
the states that hold the selected parts.

Differences on the open page still produce a report and exit zero. A missing,
hidden or duplicated part in the mock exits non-zero after writing the other rows.`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			dir, err := d.Cwd()
			if err != nil {
				return err
			}
			if req.File, err = d.AbsPath(args[0]); err != nil {
				return err
			}
			if req.Out, err = d.AbsPath(req.Out); err != nil {
				return err
			}
			browser := mockcapture.Browser{Run: d.Run, Env: d.Env.Env, Dir: dir, Session: session}
			return mockcapture.Look(browser, req, c.OutOrStdout())
		},
	}
	cmd.Flags().StringVar(&req.Out, "out", "", "directory for look.tsv (required)")
	cmd.Flags().StringVarP(&session, "session", "s", "", "open playwright-cli session (default: the default one)")
	cmd.Flags().StringArrayVar(&req.States, "state", nil, "compare only this state (repeatable)")
	cmd.Flags().StringArrayVar(&req.Parts, "part", nil, "compare only this part (repeatable)")
	_ = cmd.MarkFlagRequired("out") // the flag is defined above
	return cmd
}
