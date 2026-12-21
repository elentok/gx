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
func reviewDigests(address string, e tickets.Epic, trailers map[string][]string) []*ticketDigest {
	var out []*ticketDigest
	parents := commitlessSplitParents(e, trailers)
	for _, tk := range typedticket.CodeChangingTickets(e) {
		if parents[tk.Identifier] {
			continue
		}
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
	if len(out) > 0 {
		out[len(out)-1].body.WriteString(nonDigestDeviations(address, e, parents, out[len(out)-1].body.String()))
	}
	return out
}

// nonDigestDeviations is the trailing section of the last digest. rangeFiles
// sends the files of verify, merge and other tickets without a digest entry to
// the last range, so their deviation lines go there too, as do the lines of
// the split parents in parents. used is the digest so far; the section is cut to
// fit next to it.
func nonDigestDeviations(address string, e tickets.Epic, parents map[string]bool, used string) string {
	var lines strings.Builder
	for _, tk := range e.Tickets {
		if tk.Type == string(schema.TypeCodeReview) || (tk.Type == string(schema.TypeImplement) && !tk.IsCancelled() && !parents[tk.Identifier]) {
			continue
		}
		for line := range strings.SplitSeq(schema.Section(tk.Body, "Spec deviations"), "\n") {
			if strings.TrimSpace(line) != "" {
				fmt.Fprintf(&lines, "%s/%s: %s\n", address, tk.Identifier, strings.TrimSpace(line))
			}
		}
	}
	if lines.Len() == 0 {
		return ""
	}
	head := "\n## Deviation lines of tickets with no digest entry (verify, merge and other tickets)\n\n"
	if fitsWithin(reviewDigestMaxBytes, used, head, lines.String()) {
		return head + lines.String()
	}
	note := "(cut: `deviations.md` has the rest)\n"
	return head + cutText(lines.String(), used, head, note) + note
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
