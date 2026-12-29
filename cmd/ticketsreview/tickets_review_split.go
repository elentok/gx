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

// rangeCommit is one commit of the review range.
type rangeCommit struct {
	sha     string
	tickets []string // ids of the epic's tickets its ticket lines name
	files   []string // a move lists both paths; a merge only its conflict resolutions
}

// rangeCommits lists the commits of the review range, oldest first, and the
// epic's tickets that a Ralph-Loop-Ticket trailer of one of them names.
func rangeCommits(root string, env []string, base string, epic tickets.Epic) ([]rangeCommit, map[string]bool, error) {
	trailers, err := history.TrailerCommitsIn(root, base+"..HEAD", merge.TicketTrailerKey)
	if err != nil {
		return nil, nil, err
	}
	names := merge.EpicNames(epic)
	ids := map[string][]string{}
	committed := map[string]bool{}
	for _, c := range trailers {
		for _, v := range c.Values {
			if id, ok := merge.TicketIDIn(v, names); ok {
				ids[c.SHA] = append(ids[c.SHA], id)
				committed[id] = true
			}
		}
	}
	// One log for every commit's files; \x01 starts each commit's record.
	log, _, err := git.RunRaw(root, env, "log", "--reverse", "--topo-order", "--name-only", "-z", "--no-renames",
		"--diff-merges=remerge", "--format=%x01%H", base+"..HEAD", "--")
	if err != nil {
		return nil, nil, err
	}
	var commits []rangeCommit
	for record := range strings.SplitSeq(string(log), "\x01") {
		sha, files, _ := strings.Cut(record, "\x00")
		if sha == "" {
			continue
		}
		commits = append(commits, rangeCommit{
			sha:     sha,
			tickets: ids[sha],
			files:   strings.FieldsFunc(strings.TrimPrefix(files, "\n"), func(r rune) bool { return r == 0 }),
		})
	}
	return commits, committed, nil
}

// leftOutTickets is the identifiers of the code-changing tickets with no commit
// to review: commitless, and named by no trailer commit in the range. They get
// no digest entry and do not count toward M.
func leftOutTickets(e tickets.Epic, committed map[string]bool) map[string]bool {
	out := map[string]bool{}
	for _, tk := range typedticket.CodeChangingTickets(e) {
		if tk.Commitless && !committed[tk.Identifier] {
			out[tk.Identifier] = true
		}
	}
	return out
}

// leftOutLines lists leftOutTickets in ticket order.
func leftOutLines(address string, e tickets.Epic, committed map[string]bool) []string {
	leftOut := leftOutTickets(e, committed)
	var lines []string
	for _, tk := range typedticket.CodeChangingTickets(e) {
		if leftOut[tk.Identifier] {
			lines = append(lines, fmt.Sprintf("- %s/%s", address, tk.Identifier))
		}
	}
	return lines
}
