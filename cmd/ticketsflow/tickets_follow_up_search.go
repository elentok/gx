package ticketsflow

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/bm25"
	"github.com/elentok/gx/tickets/schema"
)

// runTicketsFollowUpSearch prints the open, test-health and archived follow-ups
// of project that match, group by group and query by query, ranked by
// relevance, so a dedupe reads a few hits instead of whole listings. A
// test-health or archived hit also shows its close reason. all lifts the caps.
// No hit prints "no matches". An empty project means the cwd project.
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
	s, err := loadFollowUpSearch(d, project)
	if err != nil {
		return err
	}

	hit := make([]bool, len(qs))
	groups := []struct {
		name   string
		rank   func(query string) []searchTicket
		picked []searchTicket
		left   int
	}{
		{name: "open", rank: func(q string) []searchTicket { return rankOpen(s.open, s.index.Scores(q)) }},
		{name: "test-health", rank: func(q string) []searchTicket { return rankHealth(s.health, s.index.Scores(q), q) }},
		{name: "archived", rank: func(q string) []searchTicket { return rankOpen(s.archived, s.index.Scores(q)) }},
	}
	total := 0
	for g := range groups {
		group := &groups[g]
		ranked := make([][]searchTicket, len(qs))
		for i, q := range qs {
			ranked[i] = group.rank(q)
			hit[i] = hit[i] || len(ranked[i]) > 0
		}
		group.picked, group.left = capPerQuery(ranked, all)
		total += len(group.picked)
	}

	if bare && total == 0 {
		fmt.Fprintln(w, "no matches")
		return nil
	}
	for _, group := range groups {
		for _, t := range group.picked {
			line, err := s.line(t)
			if err != nil {
				return err
			}
			fmt.Fprintln(w, line)
		}
		if group.left > 0 {
			fmt.Fprintf(w, "%d more %s hits not shown; --all prints them\n", group.left, group.name)
		}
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

// runTicketsFollowUpCandidates writes to outFile the best hits of each query in
// queriesFile, across all groups, for a caller that judges from that file alone.
func runTicketsFollowUpCandidates(d Deps, project, queriesFile, outFile string, w io.Writer) error {
	data, err := os.ReadFile(queriesFile)
	if err != nil {
		return err
	}
	queries, err := parseQueriesFile(string(data))
	if err != nil {
		return fmt.Errorf("%s: %w", queriesFile, err)
	}
	s, err := loadFollowUpSearch(d, project)
	if err != nil {
		return err
	}
	everything := slices.Concat(s.open, s.health, s.archived)
	slices.SortStableFunc(everything, newestFirst)

	var out strings.Builder
	for _, q := range queries {
		fmt.Fprintf(&out, "### %s\n", q.id)
		hits := rankHealth(everything, s.index.Scores(q.text), q.text)
		if len(hits) == 0 {
			out.WriteString("no matches\n")
		}
		for _, t := range hits[:min(len(hits), maxHits)] {
			line, err := s.line(t)
			if err != nil {
				return err
			}
			problem, _, _ := strings.Cut(strings.TrimSpace(schema.Section(t.Body, "Problem")), "\n")
			fmt.Fprintf(&out, "%s\nProblem: %s\n", line, problem)
		}
	}
	if err := os.WriteFile(outFile, []byte(out.String()), 0o644); err != nil {
		return err
	}
	fmt.Fprintf(w, "wrote %s\n", outFile)
	return nil
}

type searchQuery struct{ id, text string }

// parseQueriesFile reads "=== <id>" lines, each followed by that query's text.
// The id is one word: any other line, such as Go's "=== RUN   TestX", is text.
func parseQueriesFile(data string) ([]searchQuery, error) {
	var queries []searchQuery
	for line := range strings.Lines(data) {
		if id, ok := strings.CutPrefix(line, "=== "); ok {
			if id = strings.TrimSpace(id); id != "" && !strings.ContainsAny(id, " \t") {
				queries = append(queries, searchQuery{id: id})
				continue
			}
		}
		if len(queries) > 0 {
			queries[len(queries)-1].text += line
		} else if strings.TrimSpace(line) != "" {
			return nil, errors.New("text before the first \"=== <id>\" line")
		}
	}
	if len(queries) == 0 {
		return nil, errors.New("no query: start each one with a \"=== <id>\" line")
	}
	for _, q := range queries {
		if strings.TrimSpace(q.text) == "" {
			return nil, fmt.Errorf("query %q has no text", q.id)
		}
	}
	return queries, nil
}

const maxHits = 10 // per query, and per group in the default form

// testHealthEpic holds a project's tracked flaky and failing tests.
const testHealthEpic = "test-health"

type searchTicket struct {
	tickets.Ticket
	epic string
	doc  int // position in the index
}

// followUpSearch is the searched tickets of one project, each group newest
// first, and the index over all of them.
type followUpSearch struct {
	project, root          string
	open, health, archived []searchTicket
	index                  *bm25.Index

	// Promoted targets are resolved only for the lines printed.
	targets *targetResolver
}

func loadFollowUpSearch(d Deps, project string) (*followUpSearch, error) {
	root, project, err := ticketref.ResolveProject(d.Env, project)
	if err != nil {
		return nil, err
	}
	epics, err := tickets.Load(root)
	if err != nil {
		return nil, err
	}
	s := &followUpSearch{project: project, root: root, targets: &targetResolver{project: project, root: root}}
	var docs []string
	for _, e := range epics {
		var group *[]searchTicket
		switch e.Name {
		case tickets.FollowUpsEpic:
			group = &s.open
		case tickets.ArchivedFollowUpsEpic:
			group = &s.archived
		case testHealthEpic:
			group = &s.health
		default:
			continue
		}
		for _, t := range e.Tickets {
			*group = append(*group, searchTicket{Ticket: t, epic: e.Name, doc: len(docs)})
			docs = append(docs, searchText(t))
		}
	}
	for _, group := range [][]searchTicket{s.open, s.health, s.archived} {
		slices.SortStableFunc(group, newestFirst)
	}
	s.index = bm25.New(docs)
	return s, nil
}

// searchText is the title and the body of t, without the body's heading line,
// which repeats the title.
func searchText(t tickets.Ticket) string {
	body := strings.TrimLeft(t.Body, "\n")
	if strings.HasPrefix(body, "# ") {
		_, body, _ = strings.Cut(body, "\n")
	}
	return t.Title + "\n" + body
}

func newestFirst(a, b searchTicket) int { return tickets.CompareIDs(b.Ticket, a.Ticket) }

// rankOpen returns the tickets of group that match, best score first, then in
// input order (newest first). scores is indexed by searchTicket.doc.
func rankOpen(group []searchTicket, scores []float64) []searchTicket {
	hits := slices.DeleteFunc(slices.Clone(group), func(t searchTicket) bool { return scores[t.doc] <= 0 })
	slices.SortStableFunc(hits, func(a, b searchTicket) int { return cmp.Compare(scores[b.doc], scores[a.doc]) })
	return hits
}

// rankHealth is rankOpen for test-health, and for a list that mixes groups: a
// test-health ticket that holds a test name of query, even inside a longer
// word, comes first and matches on that alone; equal scores put unfinished
// test-health tickets before finished ones.
func rankHealth(group []searchTicket, scores []float64, query string) []searchTicket {
	byName := map[int]bool{}
	var hits []searchTicket
	for _, t := range group {
		byName[t.doc] = t.epic == testHealthEpic && mentionsTestName(t.Ticket, query)
		if scores[t.doc] > 0 || byName[t.doc] {
			hits = append(hits, t)
		}
	}
	slices.SortStableFunc(hits, func(a, b searchTicket) int {
		if byName[a.doc] != byName[b.doc] {
			if byName[a.doc] {
				return -1
			}
			return 1
		}
		if c := cmp.Compare(scores[b.doc], scores[a.doc]); c != 0 {
			return c
		}
		if a.epic == testHealthEpic && b.epic == testHealthEpic {
			return finishedRank(a.Status) - finishedRank(b.Status)
		}
		return 0
	})
	return hits
}

// capPerQuery picks the tickets to print from each query's ranked hits: at most
// maxHits new ones per query, or all with all. A ticket prints once, and one
// already printed uses no slot of a later query. left counts the hits no query
// printed.
func capPerQuery(ranked [][]searchTicket, all bool) (picked []searchTicket, left int) {
	printed, leftOut := map[int]bool{}, map[int]bool{}
	for _, hits := range ranked {
		added := 0
		for _, t := range hits {
			switch {
			case printed[t.doc]:
			case all || added < maxHits:
				printed[t.doc] = true
				picked = append(picked, t)
				added++
			default:
				leftOut[t.doc] = true
			}
		}
	}
	// A hit one query left out can still be printed by a later one.
	maps.DeleteFunc(leftOut, func(doc int, _ bool) bool { return printed[doc] })
	return picked, len(leftOut)
}

// line is the hit line of t: address, status, title and, outside the open
// follow-ups, the close reason.
func (s *followUpSearch) line(t searchTicket) (string, error) {
	a := tickets.Address{Project: s.project, Epic: t.epic, ID: t.Identifier}
	line := fmt.Sprintf("%s  %s  %s", a, t.Status, t.Title)
	if t.epic == tickets.FollowUpsEpic {
		return line, nil
	}
	reason := closeReason(t.Body)
	if reason == "promoted" {
		var err error
		if reason, err = promotedSuffix(t.Body, s.targets.locate); err != nil {
			return "", err
		}
	}
	if reason != "" {
		line += "  (" + reason + ")"
	}
	return line, nil
}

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

// mentionsTestName reports whether a test name in query appears anywhere in
// t's title or body, ignoring case.
func mentionsTestName(t tickets.Ticket, query string) bool {
	whole := strings.ToLower(t.Title + "\n" + t.Body)
	return slices.ContainsFunc(strings.Fields(query), func(w string) bool {
		return isTestName(w) && strings.Contains(whole, strings.ToLower(w))
	})
}

// finishedRank sorts unfinished tickets before done or cancelled ones.
func finishedRank(status string) int {
	if status == "done" || status == "cancelled" {
		return 1
	}
	return 0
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
