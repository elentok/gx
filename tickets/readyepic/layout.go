package readyepic

import (
	"fmt"
	"slices"
	"strings"

	"github.com/elentok/gx/tickets/schema"
)

// PartSections are the sections of a ready ticket that carry the Judge's part,
// in the order they are written. Each holds one "### From <address>" per follow-up.
var PartSections = []string{"What to build", "Test seams", "Where to look", "Acceptance criteria"}

const (
	followUpsHeading = "Follow-ups"
	fromPrefix       = "### From "
	// titlePrefix starts the line that saves a follow-up's own title, which
	// the ticket's title falls back to when the first follow-up leaves.
	titlePrefix      = "- Title: "
	decisionsHeading = "#### Decisions"
	evidenceHeading  = "#### Evidence"
	decidedByAgent   = " (decided by agent)"
)

// FollowUp is what a ready ticket records about one follow-up it came from.
type FollowUp struct {
	Address string
	// Commit is the commit the Judge read; empty without git.
	Commit string
	// Files are the files the Judge cited.
	Files []string
	// Decisions are the choices the Judge made alone.
	Decisions []string
	Evidence  string
	// Estimate and Window are the plain estimate and the converted window this
	// follow-up added to its ticket, saved so a removal subtracts them as they were.
	Estimate, Window int
}

// Render is the body of the ticket made from one part of follow-up from's result.
// partBody is the Judge's text with the sections of PartSections.
func Render(title, partBody string, from FollowUp) string {
	var b strings.Builder
	b.WriteString("# " + oneLine(title) + "\n")
	for _, name := range PartSections {
		text := schema.Section(partBody, name)
		if text == "" {
			continue
		}
		b.WriteString("\n## " + name + "\n\n" + fromPrefix + from.Address + "\n\n" + demote(text, 2) + "\n")
	}

	b.WriteString("\n## " + followUpsHeading + "\n\n" + fromPrefix + from.Address + "\n\n" + titlePrefix + oneLine(title) + "\n")
	if from.Commit != "" {
		b.WriteString("\n- Judged commit: " + from.Commit + "\n")
	}
	if from.Window > 0 {
		fmt.Fprintf(&b, "\n- Size: %d plain, %d work\n", from.Estimate, from.Window)
	}
	if len(from.Files) > 0 {
		b.WriteString("\n- Files: " + strings.Join(from.Files, ", ") + "\n")
	}
	if len(from.Decisions) > 0 {
		b.WriteString("\n" + decisionsHeading + "\n\n")
		for _, d := range from.Decisions {
			d = oneLine(d)
			if !strings.HasSuffix(d, strings.TrimSpace(decidedByAgent)) {
				d += decidedByAgent
			}
			b.WriteString("- " + d + "\n")
		}
	}
	b.WriteString("\n" + evidenceHeading + "\n\n" + demote(strings.TrimSpace(from.Evidence), 3) + "\n")
	return b.String()
}

// Decisions reads back, for each follow-up address in body's Follow-ups section,
// the choices Render wrote under its Decisions part. A follow-up without any is absent.
func Decisions(body string) map[string][]string {
	out := map[string][]string{}
	var address string
	var inDecisions bool
	for _, line := range sectionLines(schema.Section(body, followUpsHeading)) {
		switch {
		case strings.HasPrefix(line, fromPrefix):
			address, inDecisions = strings.TrimSpace(strings.TrimPrefix(line, fromPrefix)), false
		case strings.HasPrefix(line, "#### "):
			inDecisions = strings.TrimSpace(line) == decisionsHeading
		case inDecisions && strings.HasPrefix(line, "- "):
			d := strings.TrimSuffix(strings.TrimPrefix(line, "- "), decidedByAgent)
			out[address] = append(out[address], d)
		}
	}
	return out
}

// Member is one follow-up of body's Follow-ups section, as Render wrote it.
type Member struct {
	Address   string
	Title     string
	Decisions []string
}

// Members lists the follow-ups of body's Follow-ups section in order.
func Members(body string) []Member {
	var out []Member
	inDecisions := false
	for _, line := range sectionLines(schema.Section(body, followUpsHeading)) {
		switch {
		case strings.HasPrefix(line, fromPrefix):
			out = append(out, Member{Address: strings.TrimSpace(strings.TrimPrefix(line, fromPrefix))})
			inDecisions = false
		case len(out) == 0:
		case strings.HasPrefix(line, titlePrefix):
			out[len(out)-1].Title = strings.TrimSpace(strings.TrimPrefix(line, titlePrefix))
		case strings.HasPrefix(line, "#### "):
			inDecisions = strings.TrimSpace(line) == decisionsHeading
		case inDecisions && strings.HasPrefix(line, "- "):
			m := &out[len(out)-1]
			m.Decisions = append(m.Decisions, strings.TrimSuffix(strings.TrimPrefix(line, "- "), decidedByAgent))
		}
	}
	return out
}

// UpdateEvidence rewrites the Evidence part of the follow-up at address in body's
// Follow-ups section: rewrite gets the part's text and returns its new text. It
// reports false, with body unchanged, when that follow-up has no such part.
func UpdateEvidence(body, address string, rewrite func(evidence string) string) (string, bool) {
	found := false
	out := schema.UpdateSection(body, followUpsHeading, func(content string) string {
		lines := strings.Split(content, "\n")
		start, end := -1, len(lines)
		fenced, inFrom := false, false
		for i, line := range lines {
			if strings.HasPrefix(strings.TrimSpace(line), "```") {
				fenced = !fenced
				continue
			}
			if fenced {
				continue
			}
			switch {
			case strings.HasPrefix(line, fromPrefix):
				if start >= 0 {
					end = i
				}
				inFrom = strings.TrimSpace(strings.TrimPrefix(line, fromPrefix)) == address
			case inFrom && start < 0 && strings.TrimSpace(line) == evidenceHeading:
				start = i + 1
			}
			if end < len(lines) {
				break
			}
		}
		if start < 0 {
			return content
		}
		found = true
		text := rewrite(strings.TrimSpace(strings.Join(lines[start:end], "\n")))
		out := append(slices.Clone(lines[:start]), "")
		out = append(out, strings.Split(strings.TrimSpace(text), "\n")...)
		out = append(out, "")
		return strings.Join(append(out, lines[end:]...), "\n")
	})
	return out, found
}

// sectionLines are the lines outside code fences, where a heading can start.
func sectionLines(text string) []string {
	var lines []string
	fenced := false
	for line := range strings.SplitSeq(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fenced = !fenced
		}
		if !fenced {
			lines = append(lines, line)
		}
	}
	return lines
}

// demote moves each "##" and "###" heading of the Judge's text down by by levels,
// so it cannot open a section of the ticket or a follow-up of its own.
func demote(text string, by int) string {
	lines := strings.Split(text, "\n")
	fenced := false
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fenced = !fenced
		}
		if !fenced && (strings.HasPrefix(line, "## ") || strings.HasPrefix(line, "### ")) {
			lines[i] = strings.Repeat("#", by) + line
		}
	}
	return strings.Join(lines, "\n")
}

func oneLine(text string) string { return strings.Join(strings.Fields(text), " ") }
