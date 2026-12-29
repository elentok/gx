package ticketspec

import (
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// AllowFileOverlapFlag is the flag of publish, add and validate that skips
// FileOverlaps.
const AllowFileOverlapFlag = "allow-file-overlap"

// NewTicket is a ticket about to be written, open, into an epic.
type NewTicket struct {
	// Name is what an overlap message calls it.
	Name, ID, Type, Body, Parent string
	BlockedBy                    []schema.TicketID
}

// NewTicketOverlaps is FileOverlaps of the tickets about to join the epic at
// epicPath, against each other and against existing.
func NewTicketOverlaps(epicPath string, existing []tickets.Ticket, added ...NewTicket) []error {
	epic := tickets.Epic{Name: filepath.Base(epicPath), Path: epicPath, Tickets: slices.Clone(existing)}
	names := map[string]string{}
	for _, n := range added {
		number, _, _, _ := tickets.ParseTicketFilename(n.ID + "-new.md")
		t := tickets.Ticket{Number: number, Identifier: n.ID, Type: n.Type, Status: string(schema.StatusOpen), Body: n.Body}
		for _, ref := range n.BlockedBy {
			t.BlockedBy = append(t.BlockedBy, string(ref))
		}
		if n.Parent != "" {
			t.Parent = &n.Parent
		}
		epic.Tickets = append(epic.Tickets, t)
		names[n.ID] = n.Name
	}
	return FileOverlaps(epic, names)
}

// FileOverlaps returns one error per pair of epic's tickets that the scheduler
// could run at once although both edit a file: open implement tickets, neither
// waiting on the other. Only pairs holding a ticket in focus are reported;
// focus maps a ticket identifier to the name the message uses ("" means the
// identifier). The follow-ups epic is never scheduled, so it has no overlaps.
func FileOverlaps(epic tickets.Epic, focus map[string]string) []error {
	if epic.Name == tickets.FollowUpsEpic {
		return nil
	}
	var live []tickets.Ticket
	var files [][]string
	for _, t := range epic.Tickets {
		if t.Type == string(schema.TypeImplement) && !t.IsTerminal() {
			live = append(live, t)
			files = append(files, TouchedFiles(t.Body))
		}
	}
	chained := epic.WaitChains()
	name := func(t tickets.Ticket) string {
		if n := focus[t.Identifier]; n != "" {
			return n
		}
		return t.Identifier
	}
	var errs []error
	for i, a := range live {
		_, aFocused := focus[a.Identifier]
		for j := i + 1; j < len(live); j++ {
			b := live[j]
			if _, bFocused := focus[b.Identifier]; !aFocused && !bFocused {
				continue
			}
			var shared []string
			for _, f := range files[i] {
				if slices.Contains(files[j], f) {
					shared = append(shared, f)
				}
			}
			if len(shared) == 0 || chained(a, b) {
				continue
			}
			errs = append(errs, fmt.Errorf("%s and %s both name %s and neither waits on the other; add a blocked_by edge between them, or pass --%s",
				name(a), name(b), strings.Join(shared, ", "), AllowFileOverlapFlag))
		}
	}
	return errs
}

// noEditLineRe matches a line whose files the ticket does not edit. "fixture-only"
// is left out: it is an adjective on lines that do edit files.
var noEditLineRe = regexp.MustCompile(`(?i)[^\n]*\b(read[ -]only|fixture only)\b[^\n]*`)

// TouchedFiles are the files body's "Where to look" and "Test seams" sections
// name with a directory and a known extension, sorted.
func TouchedFiles(body string) []string {
	var files []string
	// No top directories: they only make claims of directories, which don't count.
	body = noEditLineRe.ReplaceAllString(body, "")
	for _, c := range ExtractClaims(body, nil) {
		if c.InCommand || c.Section != "Where to look" && c.Section != "Test seams" {
			continue
		}
		if strings.Contains(c.File, "/") && hasKnownExt(c.File) {
			files = append(files, path.Clean(c.File))
		}
	}
	slices.Sort(files)
	return slices.Compact(files)
}
