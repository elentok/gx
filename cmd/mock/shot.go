package mock

import (
	"github.com/spf13/cobra"

	"github.com/elentok/gx/mockcapture"
)

func newShot(d Deps) *cobra.Command {
	var req mockcapture.ShootRequest
	var session string
	cmd := &cobra.Command{
		Use:   "shot <mock.html> --out <dir> [-s <session>] [--state <name>]... [--part <name>]...",
		Short: "screenshot a stored mock's states and parts",
		Long: `Screenshot the states and parts of a stored mock into <dir>, one image pixel per
CSS pixel, and print each image written: <state>-mock.png and <state>-<part>-mock.png.

It drives an already open playwright-cli session and needs no HTTP server. It shoots
in a new tab and leaves the open page as it was. With no --state it shoots every
state, and with --part alone every state that holds the part.
A missing, hidden or duplicated part exits non-zero after the other images.`,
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
			browser, err := d.browser(dir, session)
			if err != nil {
				return err
			}
			return mockcapture.Shoot(browser, req, c.OutOrStdout())
		},
	}
	cmd.Flags().StringVar(&req.Out, "out", "", "directory the images are written to (required)")
	cmd.Flags().StringVarP(&session, "session", "s", "", "open playwright-cli session (default: the default one)")
	cmd.Flags().StringArrayVar(&req.States, "state", nil, "shoot only this state (repeatable)")
	cmd.Flags().StringArrayVar(&req.Parts, "part", nil, "shoot only this part (repeatable)")
	_ = cmd.MarkFlagRequired("out") // the flag is defined above
	return cmd
}
