package mock

import (
	"github.com/spf13/cobra"

	"github.com/elentok/gx/mockcapture"
)

func newSave(d Deps) *cobra.Command {
	var req mockcapture.SaveRequest
	var session string
	cmd := &cobra.Command{
		Use:   "save <states.json> --out <mock.html> [--shots <dir>] [-s <session>]",
		Short: "save states of a running web app into one stored mock",
		Long: `Save the states listed in <states.json> from a running web app into one stored
mock. It drives an already open playwright-cli session, so open it (and sign in, if
needed) from this directory first.

Inside a worktree with webui/src it refuses to save while webui/dist is older than
the source, and writes a stamp comment (commit, webui/src tree id, time) into the
mock. "gx mock look" prints that stamp first. A server that serves an older build
than webui/dist is not detected.

As a render check it then screenshots every state and part of the mock, like
"gx mock shot", into --shots (default: a new temp directory). It prints each image
and then the mock's path. Look at the images.

The list is a JSON array. name, width and url are required, height defaults to 800,
and clicks is a list of Playwright selectors clicked in order:

  [{"name": "epics", "width": 1280, "url": "https://app.example/#/epics"},
   {"name": "gear-menu", "width": 1280, "url": "https://app.example/#/epics",
    "clicks": ["[aria-label=\"Menu\"]"]}]

Any failure exits non-zero and leaves <mock.html> as it was.`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			dir, err := d.Cwd()
			if err != nil {
				return err
			}
			if req.List, err = d.AbsPath(args[0]); err != nil {
				return err
			}
			if req.Out, err = d.AbsPath(req.Out); err != nil {
				return err
			}
			if req.Shots != "" {
				if req.Shots, err = d.AbsPath(req.Shots); err != nil {
					return err
				}
			}
			browser := mockcapture.Browser{Run: d.Run, Env: d.Env.Env, Dir: dir, Session: session}
			return mockcapture.Save(browser, req, c.OutOrStdout())
		},
	}
	cmd.Flags().StringVar(&req.Out, "out", "", "the stored mock to write (required)")
	cmd.Flags().StringVar(&req.Shots, "shots", "", "directory for the render check images (default: a new temp one)")
	cmd.Flags().StringVarP(&session, "session", "s", "", "open playwright-cli session (default: the default one)")
	_ = cmd.MarkFlagRequired("out") // the flag is defined above
	return cmd
}
