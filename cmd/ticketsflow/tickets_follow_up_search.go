package ticketsflow

import (
	"errors"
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

	var archived []tickets.Ticket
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
		archived = append(archived, t)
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
	// Targets are resolved only for the lines printed, and the archive loads once.
	var live, archive []tickets.Epic
	var archiveErr error
	loaded := false
	locate := func(a tickets.Address) (tickets.Location, error) {
		if !loaded {
			loaded = true
			live, archiveErr = tickets.LoadResolved(project, root)
		}
		if archiveErr != nil {
			return tickets.Location{}, archiveErr
		}
		return tickets.LocateWith(project, root, live, a, func() ([]tickets.Epic, error) {
			if archive == nil {
				archive, archiveErr = tickets.LoadArchivedResolved(project, root, live)
			}
			return archive, archiveErr
		})
	}
	for _, t := range shown {
		line := hitLine(tickets.ArchivedFollowUpsEpic, t)
		reason := closeReason(t.Body)
		if reason == "promoted" {
			var err error
			if reason, err = promotedSuffix(t.Body, locate); err != nil {
				return err
			}
		}
		if reason != "" {
			line += "  (" + reason + ")"
		}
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

// promotedSuffix is "promoted to <address> (<status>), ..." for a note in the
// "promoted to <addresses>" form, else plain "promoted". A target that does not
// resolve to one ticket reads "(not found)"; any other lookup error is returned.
func promotedSuffix(body string, locate func(tickets.Address) (tickets.Location, error)) (string, error) {
	list, ok := strings.CutPrefix(schema.ParseResolution(body).Note, "promoted to ")
	if !ok {
		return "promoted", nil
	}
	var addrs []tickets.Address
	for s := range strings.SplitSeq(list, ",") {
		s = strings.TrimSpace(s)
		a, err := tickets.ParseAddress(s, tickets.AddressContext{})
		if err != nil || !strings.Contains(s, ":") {
			return "promoted", nil
		}
		addrs = append(addrs, a)
	}
	parts := make([]string, len(addrs))
	for i, a := range addrs {
		at, err := locate(a)
		var ae *tickets.AddressError
		switch {
		case errors.As(err, &ae) && (ae.Code == tickets.CodeUnknownTicket || ae.Code == tickets.CodeAmbiguousOriginal):
			parts[i] = a.String() + " (not found)"
		case err != nil:
			return "", err
		default:
			parts[i] = fmt.Sprintf("%s (%s)", at.Addr, at.Ticket.Status)
		}
	}
	return "promoted to " + strings.Join(parts, ", "), nil
}

var closeReasonRe = regexp.MustCompile(`(?m)^- reason: (\S+)`)

// closeReason reads the reason runTicketsClose recorded in ## Resolution.
func closeReason(body string) string {
	if m := closeReasonRe.FindStringSubmatch(schema.Section(body, "Resolution")); m != nil {
		return m[1]
	}
	return ""
}
