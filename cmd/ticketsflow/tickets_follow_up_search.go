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
	var openTickets, archivedTickets, healthTickets []tickets.Ticket
	for _, e := range epics {
		switch e.Name {
		case tickets.FollowUpsEpic:
			openTickets = append(openTickets, e.Tickets...)
		case tickets.ArchivedFollowUpsEpic:
			archivedTickets = append(archivedTickets, e.Tickets...)
		case testHealthEpic:
			healthTickets = append(healthTickets, e.Tickets...)
		}
	}
	sortNewestFirst(openTickets)
	sortNewestFirst(archivedTickets)
	sortNewestFirst(healthTickets)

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
	// Test-health hits rank per query: test name, matched words, unfinished,
	// then newest (healthTickets is already newest first).
	var health []tickets.Ticket
	healthLeft := map[string]bool{}
	healthPrinted := map[string]bool{}
	for i, q := range qs {
		type scored struct {
			t      tickets.Ticket
			n      int
			byName bool
		}
		var ranked []scored
		for _, t := range healthTickets {
			if n, byName := matchedHealthWords(t, q); n > 0 {
				hit[i] = true
				ranked = append(ranked, scored{t, n, byName})
			}
		}
		slices.SortStableFunc(ranked, func(a, b scored) int {
			if a.byName != b.byName {
				if a.byName {
					return -1
				}
				return 1
			}
			if a.n != b.n {
				return b.n - a.n
			}
			return finishedRank(a.t.Status) - finishedRank(b.t.Status)
		})
		added := 0
		for _, s := range ranked {
			switch {
			case healthPrinted[s.t.Identifier]:
			case all || added < maxHealthHits:
				healthPrinted[s.t.Identifier] = true
				health = append(health, s.t)
				added++
			default:
				healthLeft[s.t.Identifier] = true
			}
		}
	}
	maps.DeleteFunc(healthLeft, func(id string, _ bool) bool { return healthPrinted[id] })

	if bare && len(open)+len(health)+len(archived) == 0 {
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
	printHit := func(epic string, t tickets.Ticket) error {
		line := hitLine(epic, t)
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
		return nil
	}
	for _, t := range health {
		if err := printHit(testHealthEpic, t); err != nil {
			return err
		}
	}
	if left := len(healthLeft); left > 0 {
		fmt.Fprintf(w, "%d more test-health hits not shown; --all prints them\n", left)
	}
	for _, t := range shown {
		if err := printHit(tickets.ArchivedFollowUpsEpic, t); err != nil {
			return err
		}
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
	maxHealthHits   = 10 // per query
)

// testHealthEpic holds a project's tracked flaky and failing tests.
const testHealthEpic = "test-health"

// isTestName reports whether w names a test: a Go test name (Test followed by
// an uppercase letter, a digit or _) or a web test file name (second-to-last
// dot part test or e2e, extension ts or tsx).
func isTestName(w string) bool {
	if rest, ok := strings.CutPrefix(w, "Test"); ok && rest != "" {
		if c := rest[0]; c == '_' || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
			return true
		}
	}
	parts := strings.Split(w, ".")
	if len(parts) < 3 {
		return false
	}
	ext, kind := parts[len(parts)-1], parts[len(parts)-2]
	return (ext == "ts" || ext == "tsx") && (kind == "test" || kind == "e2e")
}

// matchedHealthWords counts the distinct words of query that match t as a
// test-health ticket: by title or ## Problem, or, for a word that names a
// test, anywhere in the title or body. byName is true when a test name matched.
func matchedHealthWords(t tickets.Ticket, query string) (n int, byName bool) {
	seen := map[string]bool{}
	whole := strings.ToLower(t.Title + "\n" + t.Body)
	for w := range strings.FieldsSeq(query) {
		lw := strings.ToLower(w)
		if seen[lw] {
			continue
		}
		seen[lw] = true
		switch {
		case isTestName(w) && strings.Contains(whole, lw):
			n++
			byName = true
		case t.MentionsAny(w):
			n++
		}
	}
	return n, byName
}

// finishedRank sorts unfinished tickets before done or cancelled ones.
func finishedRank(status string) int {
	if status == "done" || status == "cancelled" {
		return 1
	}
	return 0
}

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
