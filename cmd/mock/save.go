package mock

import (
	"github.com/spf13/cobra"

	"github.com/elentok/gx/mockcapture"
)

func newSave(d Deps) *cobra.Command {
	var req mockcapture.SaveRequest
	var session string
	cmd := &cobra.Command{
		Use:   "save <states.json> --out <mock.html> [--switcher] [--leave-out <part>,...] [--shots <dir>] [-s <session>]",
		Short: "save states of a running web app into one stored mock",
		Long: `Save the states listed in <states.json> from a running web app into one stored
mock. The render check drives an already open playwright-cli session, so open it
(and sign in, if your list names URLs that need it) from this directory first.

Inside a worktree with webui/src it refuses to save while webui/dist is older than
the source, and writes a stamp comment (commit, webui/src tree id, time) into the
mock. "gx mock look" prints that stamp first. A server that serves an older build
than webui/dist is not detected.

A web test file (a name with .test. or .testutil., ending in TestKit before the
extension, or test-setup.ts) does not make the build stale, is not in the stamp's
tree id, and does not bind a mock result.

As a render check it then screenshots every state and part of the mock, like
"gx mock shot", into --shots (default: a new temp directory). It prints each image
and then the mock's path. Look at the images.

The list is a JSON array. height defaults to 800, and clicks is a list of
Playwright selectors clicked in order. The list has one of two forms.

A project whose trunk holds testutil/gxfixture: save refuses while the trunk has
a webui/src commit that your branch lacks; update the branch, build and save
again. Otherwise save opens each state on a fresh fixture, in its own browser
session, and stores how to open it again. name, width and scenario are required:

  [{"name": "epics", "width": 1280, "scenario": "ready", "page": "#/epics"},
   {"name": "session", "width": 390, "height": 844, "scenario": "agents",
    "page": "session_1", "clicks": ["#gear"]}]

  page          a fixture page name, or a route that starts with # or /;
                empty means the home page. Never a URL with a host
  build_clicks  the clicks in the built app; default: clicks, which run on the
                prototype
  size_reason   required for a size other than 390x844, 744x1133 or 1280x800
  highlight     true for a state made to show a hover or focus highlight

In this form, clicks and build_clicks also take these entries, run in list order
with the selectors: "press:<key>" presses a key or combination, named as
Playwright names keys ("press:Meta+e"), and "type:<text>" types into the focused
element. From the opening of the page on, "hold:<text>" never answers requests
whose URL has that text and "fail:<text>" makes them fail.

Any other project: save opens URLs of an app that is already running. name, width
and url are required:

  [{"name": "epics", "width": 1280, "url": "https://app.example/#/epics"},
   {"name": "gear-menu", "width": 1280, "url": "https://app.example/#/epics",
    "clicks": ["[aria-label=\"Menu\"]"]}]

--switcher keeps a version switcher in the mock, to flip between variants, also on
a phone. In both list forms each state then takes variant (a short key, e.g. "A";
required) and variant_label (optional; default: the key):

  [{"name": "dense", "width": 1280, "url": "https://app.example/?v=a",
    "variant": "A", "variant_label": "Dense list"},
   {"name": "cards", "width": 1280, "url": "https://app.example/?v=b", "variant": "B"}]

State names stay unique across variants. The mock groups the states by variant, in
the order the variants first appear, and needs at least two. The render check
screenshots the states of every variant. It does not go with --leave-out.

--leave-out <part>[,<part>...] saves a variant of the listed states without the
parts (data-mock-part names) that a later ticket builds. The parts are hidden in
the running prototype before the first click and removed from the capture. It
needs an existing <mock.html> that holds the full state of every listed state;
it adds or replaces the variants for this set of names, hidden in the file, and
keeps everything else. A save without it writes the full states only, so save
the variants again afterwards. It fails when a left-out part is still visible,
or when a name matches no element in any listed state.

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
			browser, err := d.browser(dir, session)
			if err != nil {
				return err
			}
			req.StartFixture = d.StartFixture
			return mockcapture.Save(browser, req, c.OutOrStdout())
		},
	}
	cmd.Flags().StringVar(&req.Out, "out", "", "the stored mock to write (required)")
	cmd.Flags().StringVar(&req.Shots, "shots", "", "directory for the render check images (default: a new temp one)")
	cmd.Flags().StringSliceVar(&req.LeaveOut, "leave-out", nil, "save a variant of the states without these parts")
	cmd.Flags().BoolVar(&req.Switcher, "switcher", false, "keep a version switcher in the mock")
	cmd.Flags().StringVarP(&session, "session", "s", "", "open playwright-cli session (default: the default one)")
	_ = cmd.MarkFlagRequired("out") // the flag is defined above
	return cmd
}
