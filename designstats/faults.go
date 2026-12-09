package designstats

import (
	"cmp"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketspec"
)

// claimCheckDir holds the claim check's pass files in the map's folder.
const claimCheckDir = "claim-check"

var (
	wrongClaimRe    = regexp.MustCompile(`(?m)^## C\d+: wrong\s*$`)
	checklistItemRe = regexp.MustCompile(`^- \[[ xX]\] `)
)

// writerFaults counts the failed and restarted writer attempts. One attempt is
// one try of a writer number, however many tickets it holds.
func writerFaults(f *schema.DesignFaults, progress ticketspec.Progress) {
	f.RefusedHandIns = progress.Refusals
	if len(progress.Tickets) == 0 {
		return
	}
	type attempt struct{ writer, try int }
	failed, restarted := map[attempt]bool{}, map[attempt]bool{}
	for _, row := range progress.Tickets {
		all := tries(row)
		for i, number := range all {
			at := attempt{number, i}
			if i > 0 {
				restarted[at] = true
			}
			// The last try failed too when the ticket is not its writer's hand-in.
			if i < len(all)-1 || row.Writer == 0 || row.State != ticketspec.ProgressWritten {
				failed[at] = true
			}
		}
	}
	f.FailedWriters, f.RestartedWriters = new(len(failed)), new(len(restarted))
}

// specRedrafts counts the spec subagents and the messages that continue one
// before the review, less the first draft.
func specRedrafts(agents []agent, m marks) *int {
	before := cmp.Or(m.review, m.writing, m.end)
	specs := map[string]bool{}
	drafts := 0
	for _, a := range agents {
		if a.kind == specAgent && m.covers(a) {
			drafts++
			specs[a.id] = true
		}
	}
	if drafts == 0 {
		return nil
	}
	seen := map[string]bool{}
	for _, a := range agents {
		if a.kind != mainAgent {
			continue
		}
		for _, s := range a.sent {
			// Codex names its target by the agent's path.
			if specs[path.Base(s.to)] && !s.at.Before(m.spec) && s.at.Before(before) && firstSight(seen, s.id) {
				drafts++
			}
		}
	}
	return new(drafts - 1)
}

// mapFaults counts the findings and wrong claims the map's own files record.
func mapFaults(f *schema.DesignFaults, mapDir string) error {
	body := tickets.LoadEpicTicketMD(mapDir).Body
	for _, heading := range []string{"Review findings", "Re-review findings"} {
		if !schema.HasSection(body, heading) {
			continue
		}
		findings, scope := countFindings(schema.Section(body, heading))
		f.ReviewFindings = add(f.ReviewFindings, findings)
		f.ScopeFindings = add(f.ScopeFindings, scope)
	}
	for _, pass := range []string{"pass-1.md", "pass-2.md"} {
		raw, err := os.ReadFile(filepath.Join(mapDir, claimCheckDir, pass))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		f.WrongClaims = add(f.WrongClaims, len(wrongClaimRe.FindAll(raw, -1)))
	}
	return nil
}

// countFindings counts the checklist items of a findings section, and those
// among them that changed scope. An item runs to the next one or a blank line.
func countFindings(section string) (findings, scope int) {
	var items []string
	open := false
	for line := range strings.SplitSeq(section, "\n") {
		switch {
		case checklistItemRe.MatchString(line):
			items = append(items, checklistItemRe.ReplaceAllString(line, ""))
			open = true
		case strings.TrimSpace(line) == "":
			open = false
		case open:
			items[len(items)-1] += "\n" + line
		}
	}
	for _, item := range items {
		if strings.HasPrefix(strings.ToLower(item), "no findings") {
			continue
		}
		findings++
		if strings.Contains(item, "(stories/scope changed)") {
			scope++
		}
	}
	return findings, scope
}

// add adds n to a count that may not have had a source yet.
func add(to *int, n int) *int {
	if to != nil {
		n += *to
	}
	return &n
}

// ticketWindows are the windows of the map's research, prototype and grilling
// tickets that have both a claim and a done time, in claim order. The rounds
// of grilling the spec and claim steps hold are left out: the step grilling
// windows cover them.
func ticketWindows(mapDir string) []typedWindow {
	var out []typedWindow
	for _, t := range tickets.LoadEpicAt(mapDir).Tickets {
		name := filepath.Base(t.Path)
		if t.ClaimedAt.IsZero() || t.DoneAt.IsZero() || strings.Contains(name, "spec-round-") || strings.Contains(name, "claim-round-") {
			continue
		}
		switch schema.TicketType(t.Type) {
		case schema.TypeResearch, schema.TypePrototype, schema.TypeGrilling:
			out = append(out, typedWindow{t.Type, span{t.ClaimedAt, t.DoneAt}})
		}
	}
	slices.SortFunc(out, func(a, b typedWindow) int { return a.from.Compare(b.from) })
	return out
}
