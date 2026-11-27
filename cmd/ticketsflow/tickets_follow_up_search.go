package ticketsflow

import (
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// runTicketsFollowUpSearch prints one line per open or archived follow-up of
// project whose title or ## Problem contains any of words (case-insensitive),
// so a dedupe reads a few hits instead of two whole listings. An archived hit
// also shows its close reason. Open hits come query by query, ranked by matched
// words then newest first; archived hits come newest first. all lifts both
// caps. No hit prints "no matches". An empty project means the cwd project.
func runTicketsFollowUpSearch(d Deps, project string, words, queries []string, all bool, w io.Writer) error {
	// Positional words form one query and each --query is another. Only a
	// lone positional query keeps the bare "no matches" line.
	var qs []string
	if len(words) > 0 {
		qs = append(qs, strings.Join(words, " "))
	}
	qs = append(qs, queries...)
	if strings.TrimSpace(strings.Join(qs, "")) == "" {
		return fmt.Errorf("follow-up search needs at least one word")
	}
	bare := len(queries) == 0
	root, project, err := ticketref.ResolveProject(d.Env, project)
	if err != nil {
		return err
	}
	epics, err := tickets.Load(root)
	if err != nil {
		return err
	}
	hitLine := func(epic string, t tickets.Ticket) string {
		a := tickets.Address{Project: project, Epic: epic, ID: t.Identifier}
		return fmt.Sprintf("%s  %s  %s", a, t.Status, t.Title)
	}
	var openTickets, archivedTickets []tickets.Ticket
	for _, e := range epics {
		switch e.Name {
		case tickets.FollowUpsEpic:
			openTickets = append(openTickets, e.Tickets...)
		case tickets.ArchivedFollowUpsEpic:
			archivedTickets = append(archivedTickets, e.Tickets...)
		}
	}
	sortNewestFirst(openTickets)
	sortNewestFirst(archivedTickets)

	hit := make([]bool, len(qs))
	var open []string
	printed, leftOut := map[string]bool{}, map[string]bool{}
	for i, q := range qs {
		score := map[string]int{}
		var ranked []tickets.Ticket
		for _, t := range openTickets {
			if n := t.MatchedWords(q); n > 0 {
				hit[i] = true
				score[t.Identifier] = n
				ranked = append(ranked, t)
			}
		}
		slices.SortStableFunc(ranked, func(a, b tickets.Ticket) int { return score[b.Identifier] - score[a.Identifier] })
		added := 0
		for _, t := range ranked {
			switch {
			case printed[t.Identifier]:
			case all || added < maxOpenHits:
				printed[t.Identifier] = true
				open = append(open, hitLine(tickets.FollowUpsEpic, t))
				added++
			default:
				leftOut[t.Identifier] = true
			}
		}
	}
	// A hit one query left out can still be printed by a later one.
	maps.DeleteFunc(leftOut, func(id string, _ bool) bool { return printed[id] })

	var archived []string
	for _, t := range archivedTickets {
		matched := false
		for i, q := range qs {
			if t.MentionsAny(strings.Fields(q)...) {
				hit[i], matched = true, true
			}
		}
		if !matched {
			continue
		}
		line := hitLine(tickets.ArchivedFollowUpsEpic, t)
		if reason := closeReason(t.Body); reason != "" {
			line += "  (" + reason + ")"
		}
		archived = append(archived, line)
	}
	if bare && len(open)+len(archived) == 0 {
		fmt.Fprintln(w, "no matches")
		return nil
	}
	for _, line := range open {
		fmt.Fprintln(w, line)
	}
	if left := len(leftOut); left > 0 {
		fmt.Fprintf(w, "%d more open hits not shown; --all prints them\n", left)
	}
	shown := archived
	if !all && len(shown) > maxArchivedHits {
		shown = shown[:maxArchivedHits]
	}
	for _, line := range shown {
		fmt.Fprintln(w, line)
	}
	if left := len(archived) - len(shown); left > 0 {
		fmt.Fprintf(w, "%d more archived hits not shown; --all prints them\n", left)
	}
	if !bare {
		for i, q := range qs {
			if !hit[i] {
				fmt.Fprintf(w, "no matches: %s\n", q)
			}
		}
	}
	return nil
}

const (
	maxOpenHits     = 10 // per query
	maxArchivedHits = 10
)

func sortNewestFirst(ts []tickets.Ticket) {
	slices.SortStableFunc(ts, func(a, b tickets.Ticket) int { return tickets.CompareIDs(b, a) })
}

var closeReasonRe = regexp.MustCompile(`(?m)^- reason: (\S+)`)

// closeReason reads the reason runTicketsClose recorded in ## Resolution.
func closeReason(body string) string {
	if m := closeReasonRe.FindStringSubmatch(schema.Section(body, "Resolution")); m != nil {
		return m[1]
	}
	return ""
}
