package merge

import (
	"slices"
	"strings"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
	"github.com/elentok/gx/tickets"
)

// StartingPoint returns the newest commit of branch (a branch name or HEAD),
// above trunk, that is left over from another epic that gx squashed, or "" when
// the branch is not stacked (ADR 0055). names are all the names of the branch's
// epic.
func StartingPoint(dir, trunk, branch string, names []string) (string, error) {
	own := map[string]bool{branch: true}
	for _, n := range names {
		own[n] = true
	}
	rev := branch
	if branch != "HEAD" {
		rev = "refs/heads/" + branch
	}
	trunkRef := "refs/heads/" + trunk

	commits, err := history.RevList(dir, rev, "^"+trunkRef)
	if err != nil || len(commits) == 0 {
		return "", err
	}
	lines, err := ticketLineEpics(dir, trunkRef+".."+rev)
	if err != nil {
		return "", err
	}
	isOwn := func(epic string) bool { return own[epic] }
	// The oldest commit with an own ticket line starts the branch's own work.
	for i, sha := range slices.Backward(commits) {
		if slices.ContainsFunc(lines[sha], isOwn) {
			commits = commits[i+1:]
			break
		}
	}
	if len(commits) == 0 {
		return "", nil
	}

	tips, err := history.RefsContaining(dir, squashedRefPrefix, commits)
	if err != nil {
		return "", err
	}
	held := map[string]bool{}
	for _, tip := range tips {
		if own[strings.TrimPrefix(tip.Ref, squashedRefPrefix)] {
			continue
		}
		// An earlier tip is stored by commit id, so only its ticket lines can
		// tell that it is this branch's.
		above, err := ticketLineEpics(dir, trunkRef+".."+tip.New)
		if err != nil {
			return "", err
		}
		if anyValue(above, isOwn) {
			continue
		}
		shas, err := history.RevList(dir, tip.New, "^"+trunkRef)
		if err != nil {
			return "", err
		}
		for _, sha := range shas {
			held[sha] = true
		}
	}

	squashed := func(epic string) bool { return git.RefExists(dir, squashedRefPrefix+epic) }
	for _, sha := range commits {
		if held[sha] || slices.ContainsFunc(lines[sha], squashed) {
			return sha, nil
		}
	}
	return "", nil
}

// ticketLineEpics maps each commit of rev that has a TicketTrailerKey line to
// the epic names of its lines.
func ticketLineEpics(dir, rev string) (map[string][]string, error) {
	commits, err := history.TrailerCommitsIn(dir, rev, TicketTrailerKey)
	if err != nil {
		return nil, err
	}
	epics := map[string][]string{}
	for _, c := range commits {
		for _, v := range c.Values {
			if epic, _, ok := tickets.SplitTrailerValue(v); ok {
				epics[c.SHA] = append(epics[c.SHA], epic)
			}
		}
	}
	return epics, nil
}

func anyValue(m map[string][]string, match func(string) bool) bool {
	for _, values := range m {
		if slices.ContainsFunc(values, match) {
			return true
		}
	}
	return false
}
