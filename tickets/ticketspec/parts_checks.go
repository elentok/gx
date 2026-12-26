package ticketspec

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/tickets/mockmisses"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/slicelookup"
)

// Part is one implement ticket of a set that is checked before it exists.
type Part struct {
	Body string
	// BlockedBy holds the positions, counted from 1, of earlier parts.
	BlockedBy []int
}

// PartsCheck is the input of CheckParts.
type PartsCheck struct {
	Parts []Part
	// Root is the checkout the claim lint reads.
	Root string
	// EpicPath is the epic the parts would join. Its tickets are not read: gx
	// orders a part against them itself.
	EpicPath string
	// Command checks a quoted gx command against gx's command tree.
	Command func(words, flags []string) []CommandProblem
	Removed mockmisses.Removed
}

// CheckParts returns every publish and claim check the parts fail, one line
// each. A body names another part as {{part-N}}. The checks of a manifest's
// groups and `from:` addresses do not apply, nor does the split limit.
func CheckParts(c PartsCheck) []string {
	projectDir, epic := filepath.Split(filepath.Clean(c.EpicPath))
	mapName, ok, _ := slicelookup.DesignOf(projectDir, epic) // an unreadable project reads as no Design
	if !ok {
		mapName = epic
	}
	var misses []string
	var added []NewTicket
	var manifest Manifest
	var entries []LintEntry
	for i, p := range c.Parts {
		n := i + 1
		name := fmt.Sprintf("part %d", n)
		add := func(text string) { misses = append(misses, name+": "+text) }

		for _, miss := range PublishShapeMisses(string(schema.TypeImplement), p.Body, 0) {
			add(miss)
		}
		// PublishShapeMisses already reports an absent Where to look.
		for _, section := range []string{"What to build", "Where to look", "Acceptance criteria"} {
			absentReported := section == "Where to look" && !schema.HasSection(p.Body, section)
			if !absentReported && schema.Section(p.Body, section) == "" {
				add("## " + section + " is missing or empty")
			}
		}
		for _, miss := range mockmisses.Misses(filepath.Clean(projectDir), mapName, p.Body, c.Removed) {
			add(miss)
		}

		id := fmt.Sprintf("%02d", n)
		ticket := NewTicket{Name: name, ID: id, Type: string(schema.TypeImplement), Body: p.Body}
		slug := fmt.Sprintf("part-%d", n)
		entry := ManifestEntry{Slug: slug, Type: ticket.Type, Body: p.Body}
		lint := LintEntry{Name: name, Type: ticket.Type, Body: p.Body}
		for _, b := range p.BlockedBy {
			lint.BlockedBy = append(lint.BlockedBy, fmt.Sprintf("part %d", b))
			ticket.BlockedBy = append(ticket.BlockedBy, schema.TicketID(fmt.Sprintf("%02d", b)))
			entry.BlockedBy = append(entry.BlockedBy, fmt.Sprintf("part-%d", b))
		}
		added = append(added, ticket)
		manifest.Entries = append(manifest.Entries, entry)
		entries = append(entries, lint)

		path := filepath.Join(c.EpicPath, "issues", id+"-"+slug+".md")
		raw, err := schema.MarshalTicket(schema.Ticket{
			ID: schema.TicketID(id), Status: schema.StatusOpen, Type: schema.TypeImplement, BlockedBy: ticket.BlockedBy,
		}, "\n"+p.Body)
		if err == nil {
			_, err = schema.ParseTicketFromRaw(string(raw), path)
		}
		if err != nil {
			add(err.Error())
		}
	}
	for _, r := range manifest.UnorderedRefs() {
		misses = append(misses, fmt.Sprintf("%s: body refers to {{%s}}, which does not block it; add it to blockedBy",
			strings.Replace(r.From, "-", " ", 1), r.To))
	}
	for _, err := range NewTicketOverlaps(c.EpicPath, nil, added...) {
		misses = append(misses, err.Error())
	}
	env := NewLintEnv(c.Root, c.Command)
	for _, m := range LintClaims(entries, nil, env).Misses {
		misses = append(misses, m.Entry+": "+m.Text)
	}
	return misses
}
