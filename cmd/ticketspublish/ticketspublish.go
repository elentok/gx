// Package ticketspublish holds `gx tickets publish`. Root hands it to
// tickets.New as an extra command.
package ticketspublish

import (
	"io"
	"os"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/selfbuild"
	"github.com/elentok/gx/tickets/ticketspec"

	"github.com/spf13/cobra"
)

// Deps is the hooks of publish on top of the shared env.
type Deps struct {
	cmdbase.Env
	// WriteFile writes ticket files; nil means an atomic write, so a kill leaves
	// no partial file (tests inject a faulty one).
	WriteFile func(path string, data []byte, perm os.FileMode) error
	// CloseFollowUp archives a promoted follow-up; nil means `gx tickets close`
	// (tests inject a failing one).
	CloseFollowUp func(addr, reason, note string, w io.Writer) error
	// CommandTree builds the gx command tree the claim lint checks command
	// claims against. Root supplies it lazily: building the tree at
	// construction would recurse.
	CommandTree func() *cobra.Command
	// Delegation lets that check ask a gx checkout's own build; nil never does.
	Delegation *selfbuild.Delegation
}

// fileWriter is Deps.WriteFile, or the atomic write.
func (d Deps) fileWriter() func(string, []byte, os.FileMode) error {
	if d.WriteFile != nil {
		return d.WriteFile
	}
	return func(path string, data []byte, _ os.FileMode) error { return fsutil.WriteFileAtomic(path, data) }
}

// New returns the `publish` command of `gx tickets`.
func New(d Deps) *cobra.Command {
	var manifest string
	var opts publishOptions
	cmd := &cobra.Command{
		Use:   "publish <project:epic>",
		Short: "write a manifest's tickets into an epic as draft, then open them all at once",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return runTicketsPublish(d, args[0], manifest, opts, c.OutOrStdout())
		},
	}
	cmd.Flags().StringVar(&manifest, "manifest", "", "manifest file (YAML list of slug, type, blocked_by, expected_context_window, body); a Design's <map>-impl defaults to the one in <map>/drafts")
	cmd.Flags().BoolVar(&opts.DryRun, "dry-run", false, "print the IDs that would be assigned and write nothing")
	cmd.Flags().BoolVar(&opts.AllowClaimMisses, "allow-claim-misses", false, "publish even when the claim lint finds a miss in an implement or research ticket")
	cmd.Flags().BoolVar(&opts.AllowCheckMisses, "allow-check-misses", false, "publish even when an implement ticket lacks ## Test seams or ## Where to look, or its window is over the split limit")
	cmd.Flags().BoolVar(&opts.AllowFileOverlap, ticketspec.AllowFileOverlapFlag, false, "publish even when unchained implement tickets name the same file in ## Where to look or ## Test seams")
	cmd.Flags().BoolVar(&opts.AllowUnorderedRefs, "allow-unordered-refs", false, "publish even when a body refers to a {{slug}} that is not in the ticket's blocked_by chain")
	cmd.Flags().BoolVar(&opts.JSON, "json", false, "emit [{slug, address, window}] JSON instead of a table")
	return cmd
}
