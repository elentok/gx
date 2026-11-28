package ticketsreview

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// reviewDigestMaxTickets is the most tickets one Spec reviewer covers.
const reviewDigestMaxTickets = 12

// CodeChangingTickets lists, in ticket order, the epic's tickets that change
// code: implement tickets, fix children included, that were not cancelled.
func CodeChangingTickets(e tickets.Epic) []tickets.Ticket {
	var out []tickets.Ticket
	for _, tk := range e.Tickets {
		if tk.Type == string(schema.TypeImplement) && !tk.IsCancelled() {
			out = append(out, tk)
		}
	}
	slices.SortStableFunc(out, func(a, b tickets.Ticket) int {
		return cmp.Or(cmp.Compare(a.Number, b.Number), cmp.Compare(a.Identifier, b.Identifier))
	})
	return out
}

// ticketDigest is one digest file: a range of tickets in ticket order.
type ticketDigest struct {
	body        strings.Builder
	first, last string // ticket addresses
	n           int
}

// reviewDigests packs the code-changing tickets into non-overlapping ranges that
// are each safe to read in one Read.
func reviewDigests(address string, e tickets.Epic) []*ticketDigest {
	var out []*ticketDigest
	for _, tk := range CodeChangingTickets(e) {
		addr := fmt.Sprintf("%s/%s", address, tk.Identifier)
		entry := digestEntry(addr, tk)
		if len(out) == 0 || out[len(out)-1].n == reviewDigestMaxTickets || !fitsChunk(out[len(out)-1].body.String(), entry) {
			out = append(out, &ticketDigest{first: addr})
		}
		d := out[len(out)-1]
		d.body.WriteString(entry)
		d.last = addr
		d.n++
	}
	return out
}

// digestEntry is one ticket's part of a digest. An entry too big for one file is
// shortened, the description before the deviations.
func digestEntry(addr string, tk tickets.Ticket) string {
	head := fmt.Sprintf("## %s — %s\nstatus: %s\n\n", addr, tk.Title, tk.Status)
	section := func(heading string) string {
		if text := schema.Section(tk.Body, heading); text != "" {
			return fmt.Sprintf("### %s\n\n%s\n\n", heading, text)
		}
		return ""
	}
	what := cmp.Or(section("What to build"), section("Problem"))
	deviations := section("Spec deviations")
	if fitsChunk(head, what, deviations) {
		return head + what + deviations
	}
	note := fmt.Sprintf("(shortened: `gx tickets show %s` has the full text)\n\n", addr)
	// The newlines close the two cut texts.
	deviations = cutText(deviations, head, note, "\n\n")
	what = cutText(what, head, note, deviations, "\n\n")
	return head + note + what + "\n" + deviations + "\n"
}

// cutText is the longest start of text that fits one chunk next to used. The
// result ends in a newline unless it is empty.
func cutText(text string, used ...string) string {
	size, lines := reviewBundleMaxBytes, reviewBundleMaxLines
	for _, u := range used {
		size -= len(u)
		lines -= strings.Count(u, "\n")
	}
	var out strings.Builder
	for line := range strings.Lines(text) {
		if lines <= 0 || size <= utf8.UTFMax {
			break
		}
		if len(line) > size {
			out.WriteString(line[:runeCut(line, size-len("\n"))])
			out.WriteString("\n")
			break
		}
		out.WriteString(line)
		size -= len(line)
		lines--
	}
	return out.String()
}
