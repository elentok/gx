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

// squashedHeading opens the list of subjects a squash commit replaced.
const squashedHeading = "Squashed commits:"

// SquashEpicBranch replaces branch's own commits (those not on trunk, and after
// its StartingPoint when it is stacked) with one commit of the same files, so no
// worktree changes. It leaves alone a branch that is not local, has a single
// commit of its own or has no TicketTrailerKey line, and does nothing without a
// local trunk. epic is nil for a branch of no epic. The caller refuses a pull
// request epic.
func SquashEpicBranch(repo git.Repo, trunk, branch string, epic *tickets.Epic) error {
	branchRef, trunkRef := "refs/heads/"+branch, "refs/heads/"+trunk
	if !git.RefExists(repo.Root, branchRef) || !git.RefExists(repo.Root, trunkRef) {
		return nil
	}
	tip, err := git.RevParse(repo.Root, branchRef)
	if err != nil {
		return err
	}
	var names []string
	if epic != nil {
		names = EpicNames(*epic)
	}
	base, err := StartingPoint(repo.Root, trunk, branch, names)
	if err != nil {
		return err
	}
	revs := []string{tip, "^" + trunkRef}
	if base != "" {
		revs = append(revs, "^"+base)
	}
	own, err := history.RevList(repo.Root, revs...)
	if err != nil || len(own) < 2 {
		return err
	}
	commits, err := history.TrailerCommitsIn(repo.Root, trunkRef+".."+tip, TicketTrailerKey)
	if err != nil {
		return err
	}
	commits = slices.DeleteFunc(commits, func(c history.TrailerCommit) bool { return !slices.Contains(own, c.SHA) })
	if len(commits) == 0 {
		return nil
	}
	slices.Reverse(commits)

	if base == "" {
		if base, err = git.MergeBase(repo.Root, trunkRef, tip); err != nil {
			return err
		}
	}
	squashed, err := history.CommitTreeOnto(repo.Root, tip, base, squashMessage(branch, epic, commits))
	if err != nil {
		return err
	}

	if !slices.Contains(names, branch) {
		names = append(names, branch)
	}
	saved, err := saveTipUpdates(repo.Root, names, tip)
	if err != nil {
		return err
	}
	updates := append([]history.RefUpdate{{Ref: branchRef, New: squashed, Old: tip}}, saved...)
	if err := history.UpdateRefs(repo.Root, updates); err != nil {
		return fmt.Errorf("squash %s: %w", branch, err)
	}
	return nil
}

// saveTipUpdates points the saved ref of each name at tip. A tip that a saved
// ref moves away from is kept under "-earlier/": no branch or epic name can
// start with "-".
func saveTipUpdates(dir string, names []string, tip string) ([]history.RefUpdate, error) {
	var updates []history.RefUpdate
	kept := map[string]bool{tip: true}
	for _, name := range names {
		ref := squashedRefPrefix + name
		var prev string
		if git.RefExists(dir, ref) {
			var err error
			if prev, err = git.RevParse(dir, ref); err != nil {
				return nil, err
			}
			// One transaction rejects two updates of the same ref.
			if !kept[prev] {
				kept[prev] = true
				updates = append(updates, history.RefUpdate{Ref: squashedRefPrefix + "-earlier/" + prev, New: prev})
			}
		}
		updates = append(updates, history.RefUpdate{Ref: ref, New: tip, Old: prev})
	}
	return updates, nil
}

// squashedSubjects is the subjects c stands for: an earlier squash commit (or a
// rebased copy of it) lists them in its body.
func squashedSubjects(c history.TrailerCommit) []string {
	for paragraph := range strings.SplitSeq(c.Body, "\n\n") {
		list, ok := strings.CutPrefix(strings.TrimSpace(paragraph), squashedHeading+"\n")
		if !ok {
			continue
		}
		var subjects []string
		for line := range strings.SplitSeq(list, "\n") {
			subjects = append(subjects, strings.TrimPrefix(line, "- "))
		}
		return subjects
	}
	return []string{c.Subject}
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
		for _, s := range squashedSubjects(c) {
			fmt.Fprintf(&list, "- %s\n", s)
		}
		for _, v := range c.Values {
			fmt.Fprintf(&trailers, "%s: %s\n", TicketTrailerKey, v)
		}
	}
	return subject + "\n\n" + squashedHeading + "\n" + list.String() + "\n" + trailers.String()
}
