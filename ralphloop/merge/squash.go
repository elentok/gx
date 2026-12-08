package merge

import (
	"fmt"
	"slices"
	"strings"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
	"github.com/elentok/gx/tickets"
)

// squashedRefPrefix holds the tips saved before a squash. gx never deletes or
// pushes them: a stacked epic is rebased from them (ADR 0055).
const squashedRefPrefix = "refs/gx/squashed/"

// SquashEpicBranch replaces branch's own commits (those not on trunk) with one
// commit of the same files, so no worktree changes. It leaves alone a branch
// that is not local, has a single commit of its own or has no TicketTrailerKey
// line, and does nothing without a local trunk. epic is nil for a branch of no
// epic. The caller refuses a pull request epic.
func SquashEpicBranch(repo git.Repo, trunk, branch string, epic *tickets.Epic) error {
	branchRef, trunkRef := "refs/heads/"+branch, "refs/heads/"+trunk
	if !git.RefExists(repo.Root, branchRef) || !git.RefExists(repo.Root, trunkRef) {
		return nil
	}
	tip, err := git.RevParse(repo.Root, branchRef)
	if err != nil {
		return err
	}
	subjects, err := git.CommitSubjects(repo.Root, trunkRef, tip)
	if err != nil || len(subjects) < 2 {
		return err
	}
	commits, err := history.TrailerCommitsIn(repo.Root, trunkRef+".."+tip, TicketTrailerKey)
	if err != nil || len(commits) == 0 {
		return err
	}
	slices.Reverse(commits)

	base, err := git.MergeBase(repo.Root, trunkRef, tip)
	if err != nil {
		return err
	}
	squashed, err := history.CommitTreeOnto(repo.Root, tip, base, squashMessage(branch, epic, commits))
	if err != nil {
		return err
	}

	names := []string{branch}
	if epic != nil {
		names = EpicNames(*epic)
		if !slices.Contains(names, branch) {
			names = append(names, branch)
		}
	}
	updates := []history.RefUpdate{{Ref: branchRef, New: squashed, Old: tip}}
	for _, name := range names {
		updates = append(updates, history.RefUpdate{Ref: squashedRefPrefix + name, New: tip})
	}
	if err := history.UpdateRefs(repo.Root, updates); err != nil {
		return fmt.Errorf("squash %s: %w", branch, err)
	}
	return nil
}

// squashMessage keeps the ticket lines as the last paragraph with nothing else
// in it, because git reads trailers only from that block.
func squashMessage(branch string, epic *tickets.Epic, commits []history.TrailerCommit) string {
	subject := branch + ": squashed commits"
	if epic != nil {
		title := tickets.BodyTitle(epic.Body, "")
		if title == "" {
			title = epic.Name
		}
		subject = epic.Name + ": " + title
	}
	var list, trailers strings.Builder
	for _, c := range commits {
		fmt.Fprintf(&list, "- %s\n", c.Subject)
		for _, v := range c.Values {
			fmt.Fprintf(&trailers, "%s: %s\n", TicketTrailerKey, v)
		}
	}
	return subject + "\n\nSquashed commits:\n" + list.String() + "\n" + trailers.String()
}
