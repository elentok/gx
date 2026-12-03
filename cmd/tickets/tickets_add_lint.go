package tickets

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"

	"github.com/elentok/gx/cmd/claimlint"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketspec"
)

// AllowClaimMissesFlag is add's override of the claim lint, named as on publish.
const AllowClaimMissesFlag = "allow-claim-misses"

// lintAddedClaims runs the claim lint on a body about to be added to the epic
// at epicPath, before anything is written. A miss refuses unless opts allows
// it; the report goes to stderr either way. When the claims cannot be checked
// (no git checkout here, or the current folder belongs to another project than
// the epic) it skips with a one-line note.
func lintAddedClaims(d Deps, epicPath, slug, typ, text string, blockedBy []string, opts AddOptions, stderr io.Writer) error {
	if d.CommandTree == nil || (typ != "" && typ != string(schema.TypeImplement) && typ != string(schema.TypeResearch)) {
		return nil
	}
	if stderr == nil {
		stderr = io.Discard
	}
	cwd, err := d.Getwd()
	if err != nil {
		return err
	}
	if root, err := tickets.RootForDirs(d.Dirs(), cwd); err != nil || filepath.Clean(root) != filepath.Dir(filepath.Clean(epicPath)) {
		fmt.Fprintln(stderr, "claim lint skipped: the current folder is not in this epic's project")
		return nil
	}
	co, err := claimlint.CheckoutAt(cwd)
	if err != nil {
		fmt.Fprintln(stderr, "claim lint skipped: not in a git checkout")
		return nil
	}
	entry := ticketspec.LintEntry{Name: slug, Type: typ, Body: text, BlockedBy: blockedBy}
	if typ == "" {
		entry.Type = string(schema.TypeImplement)
	}
	commands := claimlint.NewCommands(d.CommandTree(), d.Env, d.Delegation, cwd)
	defer commands.Close()
	report, err := claimlint.LintEpic(commands, co, filepath.Clean(epicPath), "", []ticketspec.LintEntry{entry}, stderr)
	if err != nil {
		return err
	}
	if report.Refused() && !opts.AllowClaimMisses {
		return errors.New("the body names something the checkout lacks; fix the claims, or pass --" + AllowClaimMissesFlag + " for a false alarm")
	}
	return nil
}
