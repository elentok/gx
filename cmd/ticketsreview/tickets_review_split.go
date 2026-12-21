package ticketsreview

import (
	"fmt"
	"strings"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
	"github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/typedticket"
)

// rangeTrailerTickets maps each of the epic's tickets that has a
// Ralph-Loop-Ticket trailer commit in the review range to the files of those
// commits.
func rangeTrailerTickets(root string, env []string, base string, epic tickets.Epic) (map[string][]string, error) {
	commits, err := history.TrailerCommitsIn(root, base+"..HEAD", merge.TicketTrailerKey)
	if err != nil {
		return nil, err
	}
	// One log for every commit's files; \x01 starts each commit's record.
	log, _, err := git.RunRaw(root, env, "log", "--name-only", "-z", "--no-renames", "--format=%x01%H", base+"..HEAD", "--")
	if err != nil {
		return nil, err
	}
	files := map[string][]string{}
	for record := range strings.SplitSeq(string(log), "\x01") {
		sha, names, _ := strings.Cut(record, "\x00")
		files[sha] = strings.FieldsFunc(strings.TrimPrefix(names, "\n"), func(r rune) bool { return r == 0 })
	}
	names := merge.EpicNames(epic)
	ids := map[string][]string{}
	for _, c := range commits {
		for _, v := range c.Values {
			if id, ok := merge.TicketIDIn(v, names); ok {
				ids[id] = append(ids[id], files[c.SHA]...)
			}
		}
	}
	return ids, nil
}

// splitParentLines lists each split parent with no commit of its own and its
// direct code-changing children. A split parent is a code-changing ticket with
// a code-changing child. It has no commit of its own when it is commitless and
// no trailer commit in the range names it.
func splitParentLines(address string, e tickets.Epic, trailers map[string][]string) []string {
	code := typedticket.CodeChangingTickets(e)
	var lines []string
	for _, p := range code {
		if children := commitlessSplitChildren(code, p, trailers); len(children) > 0 {
			addrs := make([]string, len(children))
			for i, c := range children {
				addrs[i] = fmt.Sprintf("%s/%s", address, c)
			}
			lines = append(lines, fmt.Sprintf("- %s/%s: %s", address, p.Identifier, strings.Join(addrs, ", ")))
		}
	}
	return lines
}

// commitlessSplitChildren is the identifiers of p's direct code-changing
// children when p is a split parent with no commit of its own, else nil.
// splitParentLines and the digests both use it, so they cannot disagree.
func commitlessSplitChildren(code []tickets.Ticket, p tickets.Ticket, trailers map[string][]string) []string {
	if _, committed := trailers[p.Identifier]; !p.Commitless || committed {
		return nil
	}
	var children []string
	for _, c := range code {
		if c.Parent != nil && *c.Parent == p.Identifier {
			children = append(children, c.Identifier)
		}
	}
	return children
}

// commitlessSplitParents is the identifiers of the split parents with no commit
// of their own; they get no digest entry.
func commitlessSplitParents(e tickets.Epic, trailers map[string][]string) map[string]bool {
	code := typedticket.CodeChangingTickets(e)
	parents := map[string]bool{}
	for _, p := range code {
		if len(commitlessSplitChildren(code, p, trailers)) > 0 {
			parents[p.Identifier] = true
		}
	}
	return parents
}
