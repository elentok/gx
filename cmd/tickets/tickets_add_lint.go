package tickets

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/cmd/claimlint"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketmove"
	"github.com/elentok/gx/tickets/ticketspec"
)

// withFileOverlaps adds the file overlaps of a ticket the claim lint refused to
// lintErr, so one run reports both. CreateTicket's check under the epic lock
// stays the one that decides.
func withFileOverlaps(lintErr error, epicPath, parent, slug, text string, fm addFrontmatter) error {
	epic := tickets.LoadEpicAt(filepath.Clean(epicPath))
	id, err := ticketmove.NextTicketID(epic, parent)
	if err != nil {
		return lintErr
	}
	added := ticketspec.NewTicket{
		Name: slug, ID: id, Type: cmp.Or(fm.Type, string(schema.TypeImplement)), Body: text,
		Parent: parent, BlockedBy: parseCSVIDs(strings.Join(fm.BlockedBy, ",")),
	}
	overlaps := ticketspec.NewTicketOverlaps(epicPath, epic.Tickets, added)
	return errors.Join(append([]error{lintErr}, overlaps...)...)
}

// AllowClaimMissesFlag is add's override of the claim lint, named as on publish.
const AllowClaimMissesFlag = "allow-claim-misses"

// lintCheckout picks the checkout the claims are read from: the git checkout
// holding cwd when it belongs to the epic's project, else the worktree checked
// out on the epic's branch. ok is false when neither exists; repoPath is then
// the project's repo checkout from project.json ("" when it names none), for
// the refusal message.
func lintCheckout(d Deps, epicPath, cwd string) (co claimlint.Checkout, repoPath string, ok bool) {
	projectDir := filepath.Dir(filepath.Clean(epicPath))
	// The ticket store is never a checkout, even when it sits under the project's root.
	if root, err := tickets.RootForDirs(d.Dirs(), cwd); err == nil && filepath.Clean(root) == projectDir && !pathWithin(cwd, projectDir) {
		if co, err := claimlint.CheckoutAt(cwd); err == nil {
			return co, "", true
		}
	}
	pf, err := config.ReadProjectFile(projectDir)
	if err != nil || pf.Repo == nil {
		return co, "", false
	}
	repoPath = *pf.Repo
	repo, err := git.FindRepo(repoPath)
	if err != nil {
		return co, repoPath, false
	}
	wts, err := git.ListWorktrees(*repo)
	if err != nil {
		return co, repoPath, false
	}
	branch := tickets.LoadEpicAt(epicPath).Branch()
	for _, wt := range wts {
		if wt.Branch == branch {
			if co, err := claimlint.CheckoutAt(wt.Path); err == nil {
				return co, "", true
			}
		}
	}
	return co, repoPath, false
}

// pathWithin reports whether path is dir or inside it.
func pathWithin(path, dir string) bool {
	return strings.HasPrefix(path+"/", dir+"/")
}

// lintAddedClaims runs the claim lint on a body about to be added to the epic
// at epicPath, before anything is written. A miss refuses unless opts allows
// it; the report goes to stderr either way. When the claims cannot be checked
// (no git checkout here, or the current folder belongs to another project than
// the epic) it refuses, naming the project's repo checkout, unless opts allows
// the miss: then it skips with a one-line note.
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
	co, repoPath, ok := lintCheckout(d, epicPath, cwd)
	if !ok {
		if !opts.AllowClaimMisses {
			where := "the project has no repo set in project.json"
			if repoPath != "" {
				where = fmt.Sprintf("run this command from %s or a worktree of it, or check out %s in a worktree", repoPath, tickets.LoadEpicAt(epicPath).Branch())
			}
			return fmt.Errorf("claim lint has no checkout to read: %s, or pass --%s to skip the check", where, AllowClaimMissesFlag)
		}
		fmt.Fprintln(stderr, "claim lint did not run: no checkout of the epic's project to read")
		return nil
	}
	cwd = co.Root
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
