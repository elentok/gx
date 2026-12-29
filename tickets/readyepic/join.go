package readyepic

import (
	"cmp"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/candidates"
	"github.com/elentok/gx/tickets/readybatch"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketspec"
)

var moreSuffixRE = regexp.MustCompile(` and \d+ more$`)

// joinTarget is the ticket behind a candidate, and the epic that holds it.
type joinTarget struct {
	path string
	epic tickets.Epic
}

// joinCandidates are the unbuilt tickets of every Ready epic of all, with the
// files and window their frontmatter holds. targets[i] is cands[i]'s ticket.
// A queued epic's tickets take no follow-up, but are listed so that no join
// picks a ticket older than a related one of theirs.
func joinCandidates(all []tickets.Epic, noGit bool) (cands []readybatch.Candidate, targets []joinTarget) {
	for _, e := range all {
		if !e.ReadyFollowUps {
			continue
		}
		for _, t := range e.Tickets {
			if !isJudged(t) || !candidates.Unbuilt(e, t, noGit) {
				continue
			}
			st, err := schema.ParseTicket(t.FilePath())
			if err != nil {
				continue
			}
			addresses := slices.Clone(t.OriginalAddress)
			if a, ok := tickets.AddressOfPath(t.FilePath(), t.Identifier); ok {
				addresses = append(addresses, a.String())
			}
			cands = append(cands, readybatch.Candidate{
				Addresses: addresses, Created: t.CreatedAt, FollowUps: len(t.OriginalAddress),
				Work: st.ExpectedContextWindow, Harness: st.JudgeHarness, Files: st.Files,
				NoJoin: !waiting(e) || t.Status != string(schema.StatusOpen) ||
					!t.FinishedAt().IsZero() || IsSplitPart(e, t),
			})
			targets = append(targets, joinTarget{path: t.FilePath(), epic: e})
		}
	}
	return cands, targets
}

// join adds the request's only part to the ticket the batch rule picks among
// all's, and returns that ticket's address, its epic and a function that puts it
// back as it was. ok is false when the follow-up gets a ticket of its own. The
// caller holds the lock of every waiting Ready epic.
func join(req Request, all []tickets.Epic) (address string, epic tickets.Epic, restore func(), ok bool, err error) {
	if len(req.Parts) != 1 || req.Limits.MaxFollowUps <= 0 {
		return "", epic, nil, false, nil
	}
	part := req.Parts[0]
	window := ticketspec.RealWork(part.Estimate, cmp.Or(req.Ratio, 1))
	cands, targets := joinCandidates(all, req.NoGit)
	i, found := readybatch.Choose(readybatch.Follow{
		Cause: req.Cause, Files: part.Files, Work: window, Harness: req.Harness,
	}, req.Limits, cands)
	if !found {
		return "", epic, nil, false, nil
	}
	path, epic := targets[i].path, targets[i].epic
	if err := ensureReview(epic); err != nil {
		return "", epic, nil, false, err
	}
	before, err := os.ReadFile(path)
	if err != nil {
		return "", epic, nil, false, err
	}
	restore = func() { _ = os.WriteFile(path, before, 0o644) }

	from := req.From
	from.Estimate, from.Window = part.Estimate, window
	added := Render(part.Title, ticketspec.RenderManifestBody(part.Body, map[string]string{}), from)
	var id schema.TicketID
	err = schema.UpdateTicketWithBody(path, func(t *schema.Ticket, body *string) {
		id = t.ID
		t.OriginalAddress = append(t.OriginalAddress, req.From.Address)
		t.ExpectedContextWindow += window
		t.PlainEstimate += part.Estimate
		for _, f := range part.Files {
			if !slices.Contains(t.Files, f) {
				t.Files = append(t.Files, f)
			}
		}
		for _, name := range append(slices.Clone(PartSections), followUpsHeading) {
			add := schema.Section(added, name)
			if add == "" {
				continue
			}
			*body = schema.SetSection(*body, name, strings.TrimSpace(schema.Section(*body, name)+"\n\n"+add))
		}
		*body = retitle(*body, len(t.OriginalAddress)-1)
	})
	if err == nil {
		err = tickets.ValidateTickets(req.ProjectDir, []string{path})
	}
	if err != nil {
		restore()
		return "", epic, nil, false, fmt.Errorf("joining %s: %w", path, err)
	}
	a, ok := tickets.AddressOfPath(path, string(id))
	if !ok {
		restore()
		return "", epic, nil, false, fmt.Errorf("no address for ticket %s", path)
	}
	return a.String(), epic, restore, true, nil
}

// retitle ends the H1 with "and N more" for N other follow-ups, keeping the
// first follow-up's own title in front.
func retitle(body string, others int) string {
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		if !strings.HasPrefix(line, "# ") {
			continue
		}
		title := moreSuffixRE.ReplaceAllString(line, "")
		if others > 0 {
			title += fmt.Sprintf(" and %d more", others)
		}
		lines[i] = title
		break
	}
	return strings.Join(lines, "\n")
}
