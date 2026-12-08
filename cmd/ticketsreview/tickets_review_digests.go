package ticketsreview

import (
	"cmp"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/typedticket"
)

// reviewDigestMaxTickets is the most tickets one Spec reviewer covers.
const reviewDigestMaxTickets = 12

// ticketDigest is one digest file: a range of tickets in ticket order.
type ticketDigest struct {
	body        strings.Builder
	first, last string   // ticket addresses
	ids         []string // ticket identifiers
}

// reviewDigests packs the code-changing tickets into non-overlapping ranges that
// are each safe to read in one Read.
func reviewDigests(address string, e tickets.Epic) []*ticketDigest {
	var out []*ticketDigest
	for _, tk := range typedticket.CodeChangingTickets(e) {
		addr := fmt.Sprintf("%s/%s", address, tk.Identifier)
		entry := digestEntry(addr, tk)
		if len(out) == 0 || len(out[len(out)-1].ids) == reviewDigestMaxTickets || !fitsWithin(reviewDigestMaxBytes, out[len(out)-1].body.String(), entry) {
			out = append(out, &ticketDigest{first: addr})
		}
		d := out[len(out)-1]
		d.body.WriteString(entry)
		d.last = addr
		d.ids = append(d.ids, tk.Identifier)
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
	if fitsWithin(reviewDigestMaxBytes, head, what, deviations) {
		return head + what + deviations
	}
	note := fmt.Sprintf("(shortened: `gx tickets show %s` has the full text)\n\n", addr)
	// The newlines close the two cut texts.
	deviations = cutText(deviations, head, note, "\n\n")
	what = cutText(what, head, note, deviations, "\n\n")
	return head + note + what + "\n" + deviations + "\n"
}

// cutText is the longest start of text that fits one digest next to used. The
// result ends in a newline unless it is empty.
func cutText(text string, used ...string) string {
	size, lines := reviewDigestMaxBytes, reviewBundleMaxLines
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
