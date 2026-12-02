package startdesignplay

import (
	"fmt"
	"os"
	"strings"
)

// resumedBody passes the submit check.
const resumedBody = "## What to build\n\nWritten by the resumed session.\n\n" +
	"## Acceptance criteria\n\n- [ ] It works.\n\n" +
	"## Test seams\n\nnone — fixture data\n\n" +
	"## Where to look\n\nThe drafts folder.\n"

// ResumeTickets plays gx-design in a new session at Create tickets: it follows
// the plan `draft resume` prints for the Design the prompt names, writes and
// submits only the tickets listed there, and publishes. The fake writes the
// writers' tickets itself.
func (p *DesignPlayer) ResumeTickets(prompt string) (string, error) {
	fields := strings.Fields(prompt)
	if len(fields) < 2 {
		return "", fmt.Errorf("the prompt names no Design")
	}
	epic := fields[1] + "-impl"
	plan, err := p.gx("tickets", "draft", "resume", epic)
	if err != nil {
		return "", err
	}
	var handed []string
	for line := range strings.SplitSeq(plan, "\n") {
		who, rest, _ := strings.Cut(line, ": ")
		if who == "record the move first" {
			// The line is the whole command, and it has to run before the writing.
			if _, err := p.gx(strings.Fields(rest)[1:]...); err != nil {
				return "", err
			}
		}
	}
	for line := range strings.SplitSeq(plan, "\n") {
		who, rest, _ := strings.Cut(line, ": ")
		if who != "Main agent" && !strings.HasPrefix(who, "writer ") {
			continue
		}
		slug, body, _ := strings.Cut(rest, " ")
		if err := os.WriteFile(body, []byte(resumedBody), 0o644); err != nil {
			return "", err
		}
		if _, err := p.gx("tickets", "draft", "submit", epic, slug); err != nil {
			return "", err
		}
		handed = append(handed, who+": "+slug)
	}
	if _, err := p.gx("tickets", "publish", epic); err != nil {
		return "", err
	}
	return fmt.Sprintf("Resumed from the drafts and published %s.\n\n%s", epic, strings.Join(handed, "\n")), nil
}
