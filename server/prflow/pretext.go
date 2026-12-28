package prflow

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/elentok/gx/git/pr"
	"github.com/elentok/gx/server/ticketwrite"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicstamp"
	"github.com/elentok/gx/tickets/schema"
)

// MaxTextTries is how many pr-text tickets one run gets: the first try and two
// retries. A reset in the activity log starts the count again.
const MaxTextTries = 3

const (
	textSlug       = "pr-text"
	epicLabel      = "Epic:"
	worktreeLabel  = "Worktree:"
	blockKindKey   = "land_block_kind"
	blockReasonKey = "land_block_reason"
	notesHeading   = "## Notes from the Person"
	// notesIndent keeps a notes line from starting a body section or being read
	// as a label of the job or of the Resolution.
	notesIndent = "    "
)

// TextJob is what a pr-text agent is told: the epic and the feature worktree it
// reads.
type TextJob struct {
	Epic     string
	Worktree string
	// Notes is the person's PR text notes, "" for none.
	Notes string
}

func (j TextJob) body(id string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "\n# %s — Write the PR text for %s\n\n## What to build\n\n", id, j.Epic)
	b.WriteString("Write the pull request title and body. Read the feature worktree; do not change it.\n\n")
	fmt.Fprintf(&b, "%s %s\n%s %s\n", epicLabel, j.Epic, worktreeLabel, j.Worktree)
	if lines := trimBlankLines(strings.Split(j.Notes, "\n")); len(lines) > 0 {
		fmt.Fprintf(&b, "\n%s\n\n", notesHeading)
		for _, line := range lines {
			if line != "" {
				b.WriteString(notesIndent)
				b.WriteString(line)
			}
			b.WriteString("\n")
		}
	}
	return b.String()
}

func trimBlankLines(lines []string) []string {
	blank := func(i int) bool { return strings.TrimSpace(lines[i]) == "" }
	for len(lines) > 0 && blank(0) {
		lines = lines[1:]
	}
	for len(lines) > 0 && blank(len(lines)-1) {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// notesFromBody reads the raw lines of the notes section. schema.Section would
// trim the indent of the first notes line.
func notesFromBody(body string) string {
	lines := strings.Split(body, "\n")
	start := slices.Index(lines, notesHeading)
	if start < 0 {
		return ""
	}
	var notes []string
	for _, line := range lines[start+1:] {
		if strings.HasPrefix(line, "## ") {
			break
		}
		notes = append(notes, strings.TrimPrefix(line, notesIndent))
	}
	return strings.Join(trimBlankLines(notes), "\n")
}

func jobFromBody(body string) TextJob {
	j := TextJob{Notes: notesFromBody(body)}
	for line := range strings.SplitSeq(body, "\n") {
		switch {
		case strings.HasPrefix(line, epicLabel):
			j.Epic = strings.TrimSpace(strings.TrimPrefix(line, epicLabel))
		case strings.HasPrefix(line, worktreeLabel):
			j.Worktree = strings.TrimSpace(strings.TrimPrefix(line, worktreeLabel))
		}
	}
	return j
}

// StartPRText writes one pr-text ticket into the epic at epicPath. It writes
// none, and reports false, while one is open or claimed.
func StartPRText(epicPath string, job TextJob) (id string, started bool, err error) {
	if slices.ContainsFunc(tickets.LoadEpicAt(epicPath).Tickets, func(t tickets.Ticket) bool {
		return t.Type == string(schema.TypePRText) && (t.Status == string(schema.StatusOpen) || t.Status == string(schema.StatusClaimed))
	}) {
		return "", false, nil
	}
	_, id, err = ticketwrite.WriteNewTicket(epicPath, "", textSlug, func(id string) (schema.Ticket, string) {
		return schema.Ticket{ID: schema.TicketID(id), Status: schema.StatusOpen, Type: schema.TypePRText}, job.body(id)
	})
	return id, err == nil, err
}

// ParseText reads a pr-text Resolution: a one-line `Title:` and a non-empty
// `Body:` that runs to the end. The error is the reason it is not usable.
func ParseText(resolution string) (title, body string, err error) {
	lines := strings.Split(resolution, "\n")
	bodyAt := -1
	for i, line := range lines {
		switch {
		case strings.HasPrefix(line, "Title:") && title == "":
			title = strings.TrimSpace(strings.TrimPrefix(line, "Title:"))
		case strings.HasPrefix(line, "Body:") && bodyAt < 0:
			bodyAt = i
		}
	}
	if title == "" {
		return "", "", errors.New("the Resolution has no Title: line")
	}
	if bodyAt < 0 {
		return "", "", errors.New("the Resolution has no Body: section")
	}
	lines[bodyAt] = strings.TrimPrefix(lines[bodyAt], "Body:")
	body = strings.TrimSpace(strings.Join(lines[bodyAt:], "\n"))
	if body == "" {
		return "", "", errors.New("the Body: section is empty")
	}
	return title, pr.TrimBody(body), nil
}

func resolutionOf(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return schema.Section(schema.ParseBody(string(raw)), "Resolution"), nil
}

// CheckText is the reason the finished pr-text ticket's Resolution is unusable,
// "" when it is fine.
func CheckText(ticketPath string) (string, error) {
	res, err := resolutionOf(ticketPath)
	if err != nil {
		return "", err
	}
	if _, _, err := ParseText(res); err != nil {
		return err.Error(), nil
	}
	return "", nil
}

// AfterInvalidText runs once a pr-text attempt is cancelled: it forks the next
// ticket, or after the last try stores pr-text-failed with reason on the epic.
// forked is the new ticket's id, "" when none was forked.
func AfterInvalidText(epicPath, ticketPath, reason string) (forked string, err error) {
	since, err := ResetTime(epicPath)
	if err != nil {
		return "", err
	}
	tries := 0
	for _, t := range tickets.LoadEpicAt(epicPath).Tickets {
		if t.Type == string(schema.TypePRText) && !t.CreatedAt.Before(since) {
			tries++
		}
	}
	if tries >= MaxTextTries {
		return "", epicstamp.OverwriteEpicFields(epicPath, map[string]any{
			blockKindKey: "pr-text-failed", blockReasonKey: reason,
		})
	}
	raw, err := os.ReadFile(ticketPath)
	if err != nil {
		return "", err
	}
	id, _, err := StartPRText(epicPath, jobFromBody(schema.ParseBody(string(raw))))
	return id, err
}

// HasText reports whether e holds a text LatestText accepts, read once per
// loaded epic.
func HasText(e tickets.Epic) bool {
	return e.Once("pr-text", func() bool {
		_, _, ok := LatestText(e.Path)
		return ok
	})
}

// HasLiveText is HasText checked again against the store. HasText can be old: an
// activity entry does not reload the epic. Use it before opening, which starts a
// new text when there is none.
func HasLiveText(e tickets.Epic) bool {
	if !HasText(e) {
		return false
	}
	_, _, ok := LatestText(e.Path)
	return ok
}

// LatestText is the newest done valid pr-text Resolution, unless a "PR closed
// without merging" or "stopped opening" entry is newer than it.
func LatestText(epicPath string) (title, body string, ok bool) {
	var best tickets.Ticket
	for _, t := range tickets.LoadEpicAt(epicPath).Tickets {
		if t.Type == string(schema.TypePRText) && t.Status == string(schema.StatusDone) && t.Number >= best.Number {
			if res, err := resolutionOf(t.Path); err == nil {
				if _, _, err := ParseText(res); err == nil {
					best = t
				}
			}
		}
	}
	if best.Path == "" {
		return "", "", false
	}
	res, _ := resolutionOf(best.Path)
	title, body, _ = ParseText(res)
	done := best.CreatedAt
	if st, err := schema.ParseTicket(best.Path); err == nil && !st.IterationFinishedAt.IsZero() {
		done = st.IterationFinishedAt
	}
	if abandoned, err := LastAbandoned(epicPath); err == nil && abandoned.After(done) {
		return "", "", false
	}
	return title, body, true
}
