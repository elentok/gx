// Package mapresolve closes a map ticket in one locked write: it sets the
// ticket's Resolution, appends its gists to the map's "Decisions so far" (or
// "Out of scope") and
// sets the ticket done. `gx tickets resolve` is its CLI.
package mapresolve

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicwrite"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketmove"
)

const (
	resolutionHeading = "Resolution"
	decisionsHeading  = "Decisions"
	// DecisionsSoFar is the map section a decision's gists are appended to.
	DecisionsSoFar = "Decisions so far"
	// OutOfScope is both the input section and the map section a ticket ruled
	// out of scope (or forked out) writes its one line to.
	OutOfScope = "Out of scope"
)

// Input is the parsed input of `gx tickets resolve`.
type Input struct {
	Resolution string
	// Section is the map section the gists go to: DecisionsSoFar or OutOfScope.
	Section string
	Gists   []string // one per entry, in input order
}

// Parse splits input into its Resolution section and exactly one of Decisions
// or Out of scope. Anything else (text before the first section, another "## "
// heading, a repeated one) is refused, so a typo can't drop text silently.
// "## " lines inside code fences belong to the section around them.
func Parse(input string) (Input, error) {
	sections := map[string]*strings.Builder{}
	var cur *strings.Builder
	inFence := false
	for line := range strings.Lines(input) {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
		}
		if !inFence && strings.HasPrefix(line, "## ") {
			heading := strings.TrimSpace(line[3:])
			if heading != resolutionHeading && heading != decisionsHeading && heading != OutOfScope {
				return Input{}, fmt.Errorf("input section %q: want ## %s plus ## %s or ## %s", heading, resolutionHeading, decisionsHeading, OutOfScope)
			}
			if sections[heading] != nil {
				return Input{}, fmt.Errorf("input has ## %s twice", heading)
			}
			cur = &strings.Builder{}
			sections[heading] = cur
			continue
		}
		if cur == nil {
			if trimmed != "" {
				return Input{}, fmt.Errorf("input has text before its first section: start it with ## %s", resolutionHeading)
			}
			continue
		}
		cur.WriteString(line)
	}
	var in Input
	if b := sections[resolutionHeading]; b != nil {
		in.Resolution = strings.Trim(b.String(), "\n")
	}
	if strings.TrimSpace(in.Resolution) == "" {
		return Input{}, fmt.Errorf("input has no ## %s section or it is empty: write the ticket's answer there", resolutionHeading)
	}
	decisions, outOfScope := sections[decisionsHeading], sections[OutOfScope]
	switch {
	case decisions != nil && outOfScope != nil:
		return Input{}, fmt.Errorf("input has both ## %s and ## %s: a ticket is either a decision or out of scope", decisionsHeading, OutOfScope)
	case decisions != nil:
		in.Section = DecisionsSoFar
	case outOfScope != nil:
		in.Section = OutOfScope
	default:
		return Input{}, fmt.Errorf("input needs ## %s (one \"- <gist>\" line per decision) or ## %s (one line: why it is out of scope)", decisionsHeading, OutOfScope)
	}
	gists, err := splitDecisions(sections[inputHeading(in.Section)].String())
	if err != nil {
		return Input{}, err
	}
	in.Gists = gists
	if len(in.Gists) == 0 {
		return Input{}, fmt.Errorf("input's ## %s section is empty: write one \"- <gist>\" line", inputHeading(in.Section))
	}
	if in.Section == OutOfScope && len(in.Gists) > 1 {
		return Input{}, fmt.Errorf("input's ## %s section has %d lines: write one", OutOfScope, len(in.Gists))
	}
	return in, nil
}

// inputHeading is the input section that feeds the map section.
func inputHeading(mapSection string) string {
	if mapSection == DecisionsSoFar {
		return decisionsHeading
	}
	return mapSection
}

// appendOutOfScope appends line to body's Out of scope section. A missing
// section goes where the map layout puts it: after Not yet specified, else
// before Forked out, else at the end.
func appendOutOfScope(body, line string) string {
	if schema.HasSection(body, OutOfScope) {
		return schema.AppendSection(body, OutOfScope, line)
	}
	section := "## " + OutOfScope + "\n\n" + line + "\n\n"
	lines := strings.SplitAfter(body, "\n")
	inFence, afterNYS := false, false
	for i, l := range lines {
		if strings.HasPrefix(l, "```") || strings.HasPrefix(l, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence || !strings.HasPrefix(l, "## ") {
			continue
		}
		heading := strings.TrimSpace(l[3:])
		if afterNYS || heading == "Forked out" {
			return strings.Join(lines[:i], "") + section + strings.Join(lines[i:], "")
		}
		afterNYS = heading == "Not yet specified"
	}
	return schema.SetSection(body, OutOfScope, line)
}

// splitDecisions turns the Decisions section into entries: each "- " item is
// one, and text before the first item is one more. Wrapped lines are joined
// with a space. The "Amends:" line the Close operation asks for is not an
// entry. Other text after an item is refused, not dropped.
func splitDecisions(section string) ([]string, error) {
	var entries, cur []string
	flush := func() {
		if len(cur) > 0 {
			entries = append(entries, strings.Join(cur, " "))
			cur = nil
		}
	}
	listed, open := false, false // an item was seen; it still takes wrapped lines
	for line := range strings.Lines(section) {
		text := strings.TrimSpace(line)
		switch {
		case text == "":
			open = false
		case strings.HasPrefix(text, "Amends:"):
			flush()
			open = false
		case strings.HasPrefix(text, "- "):
			flush()
			listed, open = true, true
			if item := strings.TrimSpace(text[2:]); item != "" {
				cur = append(cur, item)
			}
		case !listed || open && (line[0] == ' ' || line[0] == '\t'):
			cur = append(cur, text)
		default:
			return nil, fmt.Errorf("input line %q belongs to no list item: write it as a \"- \" item or indent it under one", text)
		}
	}
	flush()
	return entries, nil
}

// mapLine is one map entry: a link to the ticket and the
// gist. A gist that already starts with a markdown link is kept as written.
func mapLine(title, label, gist string) string {
	if strings.HasPrefix(gist, "[") && strings.Contains(gist, "](") {
		return "- " + gist
	}
	return fmt.Sprintf("- [%s](%s): %s", title, label, gist)
}

// Ticket names the map ticket to resolve.
type Ticket struct {
	Path  string
	Label string // its address, used in the map line's link
	// Totals are the tokens and cost to stamp; nil stamps nothing.
	Totals *conversations.Totals
}

// Result is what Resolve wrote.
type Result struct {
	MapPath string
	Section string // the map section the lines went to
	Lines   int    // lines appended
	Left    int    // the map's other open or claimed tickets
}

// MapTicket reports whether path is a ticket under <epic>/issues/ of a map epic.
func MapTicket(path string) bool {
	issuesDir := filepath.Dir(path)
	return filepath.Base(issuesDir) == "issues" && tickets.IsMapEpic(filepath.Dir(issuesDir))
}

// Resolve closes the map ticket under its epic's lock. Only an open or
// claimed ticket is resolved; a done one is refused, so a second run appends
// nothing. The ticket is written first, since its write is the one that
// validates; when the map write then fails, the ticket file is put back.
func Resolve(tk Ticket, in Input) (Result, error) {
	if !MapTicket(tk.Path) {
		return Result{}, fmt.Errorf("%s: resolve closes tickets of a kind: map epic only", tk.Label)
	}
	epicDir := filepath.Dir(filepath.Dir(tk.Path))
	epic, unlock, err := ticketmove.LoadLockedEpic(epicDir)
	if err != nil {
		return Result{}, err
	}
	defer unlock()

	before, err := os.ReadFile(tk.Path)
	if err != nil {
		return Result{}, err
	}
	current, err := schema.ParseTicketFromRaw(string(before), tk.Path)
	if err != nil {
		return Result{}, err
	}
	switch current.Status {
	case schema.StatusOpen, schema.StatusClaimed:
	case schema.StatusDone:
		return Result{}, fmt.Errorf("%s: already done; to change its decision, follow the Amend operation (gx-tracker-maps.md)", tk.Label)
	default:
		return Result{}, fmt.Errorf("%s: status %s; resolve closes an open or claimed ticket only", tk.Label, current.Status)
	}

	err = schema.UpdateTicketWithBody(tk.Path, func(t *schema.Ticket, body *string) {
		*body = schema.RemoveSection(*body, "Waiting for the Person")
		*body = schema.SetSection(*body, resolutionHeading, in.Resolution)
		if t.ClaimedAt.IsZero() {
			t.ClaimedAt = time.Now().UTC()
		}
		t.Status = schema.StatusDone
		t.Commitless = true
		t.Base = "" // validation rejects a base on a commitless ticket
		if tk.Totals != nil {
			tokens := int64(tk.Totals.TotalTokens)
			t.TotalTokens = &tokens
			t.ActualCost = tk.Totals.Cost
		}
	})
	if err != nil {
		return Result{}, fmt.Errorf("%s: %w (nothing written)", tk.Label, err)
	}

	title := tickets.TicketTitle(tk.Path)
	lines := make([]string, len(in.Gists))
	for i, gist := range in.Gists {
		lines[i] = mapLine(title, tk.Label, gist)
	}
	res := Result{MapPath: filepath.Join(epicDir, "ticket.md"), Section: in.Section, Lines: len(lines)}
	err = epicwrite.EditEpicBody(res.MapPath, func(body string) (string, error) {
		if in.Section == OutOfScope {
			return appendOutOfScope(body, lines[0]), nil
		}
		return schema.AppendSection(body, DecisionsSoFar, strings.Join(lines, "\n\n")), nil
	})
	if err != nil {
		if restoreErr := restore(tk.Path, before); restoreErr != nil {
			return Result{}, fmt.Errorf("%s: appending to %s: %w; putting the ticket back also failed: %v", tk.Label, in.Section, err, restoreErr)
		}
		return Result{}, fmt.Errorf("%s: appending to %s: %w (the ticket was put back as it was)", tk.Label, in.Section, err)
	}

	abs, _ := filepath.Abs(tk.Path)
	for _, other := range epic.Tickets {
		if p, _ := filepath.Abs(other.Path); p == abs {
			continue
		}
		if s := schema.Status(other.Status); s == schema.StatusOpen || s == schema.StatusClaimed {
			res.Left++
		}
	}
	return res, nil
}

// restore writes raw back to path under the ticket lock.
func restore(path string, raw []byte) error {
	unlock, err := schema.LockTicket(path)
	if err != nil {
		return err
	}
	defer unlock()
	return fsutil.WriteFileAtomic(path, raw)
}
