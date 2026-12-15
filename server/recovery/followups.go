package recovery

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/server/ticketwrite"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/candidates"
	"github.com/elentok/gx/tickets/epicstamp"
	"github.com/elentok/gx/tickets/readyepic"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketmove"
)

// Proposal classes an investigate ticket's ## Result names. Only the first two
// are filed: human-only is already a person's job.
const (
	proposalCatalogEntry    = "catalog-entry"
	proposalOrchestratorFix = "orchestrator-fix"
	proposalHumanOnly       = "human-only"
)

var proposalClasses = []string{proposalCatalogEntry, proposalOrchestratorFix, proposalHumanOnly}

// proposalClass returns the one proposal class a ## Result names after its
// Proposal label. Zero or several distinct classes return "": a malformed
// report files nothing.
func proposalClass(result string) string {
	lower := strings.ToLower(result)
	at := strings.Index(lower, "proposal")
	if at < 0 {
		return ""
	}
	found := ""
	for _, c := range proposalClasses {
		if strings.Contains(lower[at:], c) {
			if found != "" {
				return ""
			}
			found = c
		}
	}
	return found
}

// FileFollowUp files a draft research ticket in the follow-ups epic for a merged
// investigate ticket whose report proposes a catalog entry or an orchestrator fix.
func (rec *Recovery) FileFollowUp(addr tickets.Address, ticketPath string) {
	tk, err := schema.ParseTicket(ticketPath)
	if err != nil || tk.Type != schema.TypeInvestigate {
		return
	}
	raw, err := os.ReadFile(ticketPath)
	if err != nil {
		rec.d.Log.Warn("read investigate report", "ticket", addr.String(), "err", err)
		return
	}
	result := strings.TrimSpace(schema.Section(schema.ParseBody(string(raw)), "Result"))
	class := proposalClass(result)
	if class != proposalCatalogEntry && class != proposalOrchestratorFix {
		return
	}
	key := dedupeKey(string(raw), class)
	path, err := rec.WriteFollowUp(addr, investigateFollowUp(addr, class, key, result))
	if errors.Is(err, errNoFollowUpProject) {
		// The proposal must not be lost with its filing place: the escalation
		// message carries it instead (it already does when the submit asked for
		// the result to be sent).
		rec.d.Log.Warn("follow-ups project missing, proposal goes to the escalation only", "ticket", addr.String(), "err", err)
		if !tk.Notify {
			dir := filepath.Dir(filepath.Dir(filepath.Dir(ticketPath)))
			rec.d.Chat.Result(addr.Project, rec.d.Projects.ChatOverride(addr.Project), dir, addr.Epic, ticketPath, addr.ID, result)
		}
		return
	}
	if err != nil {
		rec.d.Log.Warn("file follow-up", "ticket", addr.String(), "err", err)
		return
	}
	rec.d.Log.Info("filed follow-up", "ticket", addr.String(), "path", path)
}

var errNoFollowUpProject = errors.New("no follow-ups project")

// failurePhrases is how an investigate ticket words what happened, per failure
// type.
var failurePhrases = map[events.Type]string{
	events.Paused:                 "paused",
	events.Deadlocked:             "deadlocked",
	events.BackgroundTaskGateHeld: "held at the background-task gate",
	events.TicketGraphDefect:      "has a ticket-graph defect",
}

// failureLine matches the first line of an investigate ticket: its subject, what
// happened and the kind. Older tickets say "paused with <type>", or "is <type>"
// for an epic.
var failureLine = regexp.MustCompile(`^(?:Ticket|Epic) \S+ (?:(?:paused with|is) )?([^():]+) \(([^)]*)\):`)

// dedupeKey is the (type, kind, proposal class) that makes two follow-ups the
// same proposal. A report with no failure line still dedupes on its class.
func dedupeKey(investigateRaw, class string) string {
	what := schema.Section(schema.ParseBody(investigateRaw), whatToBuildHeading)
	line, _, _ := strings.Cut(what, "\n")
	m := failureLine.FindStringSubmatch(line)
	if m == nil {
		return class
	}
	typ := m[1]
	for t, phrase := range failurePhrases {
		if phrase == typ {
			typ = string(t)
		}
	}
	return typ + "/" + m[2] + "/" + class
}

// FollowUpsEpicPath is the follow-ups epic dir that receives follow-ups from
// fromProject's tickets.
func (rec *Recovery) FollowUpsEpicPath(fromProject string) (string, error) {
	project, epic := rec.d.Settings.Load().FollowUpsTarget(fromProject)
	dir, err := rec.d.Projects.Dir(project)
	if err != nil {
		return "", fmt.Errorf("%w %s: %v", errNoFollowUpProject, project, err)
	}
	return filepath.Join(dir, epic), nil
}

// investigateFollowUp is the follow-up for an investigate ticket's proposal.
func investigateFollowUp(from tickets.Address, class, key, result string) ticketwrite.FollowUp {
	return ticketwrite.FollowUp{
		Slug:         class,
		Title:        fmt.Sprintf("Follow up on %s (%s)", from, class),
		Source:       fmt.Sprintf("Investigate ticket %s, which proposed a %s.", from, class),
		Problem:      result,
		SuggestedFix: fmt.Sprintf("Assess the %s proposal in the Problem section; build it or drop it.", class),
		Key:          key,
	}
}

// WriteFollowUp files the follow-up, or counts a repeat on the open draft that
// already has the same key. from is the ticket the repeat is seen in.
func (rec *Recovery) WriteFollowUp(from tickets.Address, f ticketwrite.FollowUp) (string, error) {
	epicPath, err := rec.FollowUpsEpicPath(from.Project)
	if err != nil {
		return "", err
	}
	return WriteFollowUpIn(epicPath, from.String(), f, SourceEpics(rec.d.Projects.Dir, from)...)
}

// SourceEpics is the source epics a follow-up filed from the ticket at from
// records: its epic as project:epic, or none when that epic is not recordable.
// projectDir resolves a project's directory.
func SourceEpics(projectDir func(project string) (string, error), from tickets.Address) []string {
	dir, err := projectDir(from.Project)
	if err != nil {
		dir = ""
	}
	if !candidates.RecordableSource(dir, from.Epic) {
		return nil
	}
	return []string{from.Project + ":" + from.Epic}
}

// WriteFollowUpIn is WriteFollowUp into the epic at epicPath, for a repeat seen
// in source, a description of the place. A new follow-up records sourceEpics
// (project:epic, which may be of another project) and a repeat records none.
func WriteFollowUpIn(epicPath, source string, f ticketwrite.FollowUp, sourceEpics ...string) (string, error) {
	return fileDeduped(epicPath, f, func(evidence string) string {
		return countRepeat(evidence, source, time.Now().Format("2006-01-02"))
	}, sourceEpics)
}

// FileKeyed files f as a draft research ticket into the epic at epicPath, made
// when missing. A repeat of f.Key adds note as one new paragraph to the Evidence
// of the open draft or unbuilt ticket carrying the key, and files nothing. It
// returns the path of the ticket filed or noted. The ticket is a draft research
// bug, as a follow-up is.
func FileKeyed(epicPath string, f ticketwrite.FollowUp, note string, sourceEpics ...string) (string, error) {
	return fileDeduped(epicPath, f, func(evidence string) string {
		return appendEntry(evidence, note)
	}, sourceEpics)
}

// fileDeduped notes a repeat of f.Key with note, or files f as a new draft.
func fileDeduped(epicPath string, f ticketwrite.FollowUp, note func(evidence string) string, sourceEpics []string) (string, error) {
	epic, unlock, err := lockDraftEpic(epicPath)
	if err != nil {
		return "", err
	}
	defer unlock()
	path, found, err := noteOccurrence(epicPath, f.Key, note)
	if found || err != nil {
		return path, err
	}
	path, _, err = ticketwrite.WriteNewTicketLocked(*epic, "", f.Slug, func(id string) (schema.Ticket, string) {
		body := fmt.Sprintf(
			// The dedupe line sits in Evidence, the section a repeat appends to.
			"\n# %s — %s\n\n## Source\n\n%s\n\n## Problem\n\n%s\n\n## Evidence\n\n%s\n\n## Suggested fix\n\n%s\n",
			id, oneLine(f.Title), f.Source, f.Problem, dedupeLine(f.Key), f.SuggestedFix,
		)
		return schema.Ticket{ID: schema.TicketID(id), Status: schema.StatusDraft, Type: schema.TypeResearch, Category: schema.CategoryBug, SourceEpics: distinctEpics(sourceEpics)}, body
	})
	return path, err
}

// distinctEpics drops the empty and repeated refs, keeping the order; none
// left is nil, so the field stays unset.
func distinctEpics(refs []string) []string {
	var out []string
	for _, r := range refs {
		if r != "" && !slices.Contains(out, r) {
			out = append(out, r)
		}
	}
	return out
}

// lockDraftEpic creates a missing epic and locks it, so that looking for an open
// draft and writing it or a new one are one step.
func lockDraftEpic(epicPath string) (*tickets.Epic, func(), error) {
	if err := EnsureDraftEpic(epicPath); err != nil {
		return nil, nil, err
	}
	return ticketmove.LoadLockedEpic(epicPath)
}

// noteOccurrence rewrites with note the Evidence of the open draft carrying key.
// Only a draft takes one: once a person opens the ticket a repeat is new work.
// With no such draft, the Evidence part of the same follow-up in an unbuilt
// ticket made from it takes the note instead. The caller holds the epic lock.
func noteOccurrence(epicPath, key string, note func(evidence string) string) (path string, found bool, err error) {
	files, err := filepath.Glob(filepath.Join(epicPath, "issues", "*.md"))
	if err != nil {
		return "", false, err
	}
	for _, f := range files {
		tk, err := schema.ParseTicket(f)
		if err != nil || tk.Status != schema.StatusDraft || tk.Type != schema.TypeResearch {
			continue
		}
		raw, err := os.ReadFile(f)
		if err != nil || !hasDedupeLine(schema.ParseBody(string(raw)), key) {
			continue
		}
		err = schema.UpdateTicketWithBody(f, func(_ *schema.Ticket, b *string) {
			*b = schema.UpdateSection(*b, "Evidence", note)
		})
		return f, true, err
	}
	return noteUnbuilt(filepath.Dir(epicPath), key, note)
}

// noteUnbuilt notes a repeat in the Evidence part of the follow-up an unbuilt
// ticket was made from, found by the dedupe key in the closed follow-up's
// Evidence, so the key has one home.
func noteUnbuilt(projectDir, key string, note func(evidence string) string) (path string, found bool, err error) {
	for _, m := range candidates.MadeIn(projectDir) {
		if !hasDedupeLine(m.FollowUp.Body, key) {
			continue
		}
		wrote, err := noteEvidencePart(m.Ticket.FilePath(), m.Origin.String(), note)
		if err != nil || wrote {
			return m.Ticket.FilePath(), err == nil, err
		}
	}
	return "", false, nil
}

// noteEvidencePart notes in origin's part of the ticket at path. It reports
// false when the ticket or that part is gone. A Ready epic is locked, as
// readyepic.Remove deletes and rolls back its tickets under that lock only. No
// other epic is: one sorting before follow-ups, which the caller holds, would
// invert the lock order. An epic with no ticket.md takes no note and returns no
// error: it may be a Ready epic part way through its deletion, which could not
// be told apart. A ticket.md that exists but cannot be read returns that error.
func noteEvidencePart(path, origin string, note func(evidence string) string) (wrote bool, err error) {
	defer func() {
		if errors.Is(err, fs.ErrNotExist) {
			wrote, err = false, nil
		}
	}()
	epicPath := filepath.Dir(filepath.Dir(path))
	epic, err := tickets.ReadEpicTicketMD(epicPath)
	if err != nil {
		return false, err
	}
	if epic.ReadyFollowUps {
		unlock, err := ticketmove.LockEpic(epicPath)
		if err != nil {
			return false, err
		}
		defer unlock()
	}
	err = schema.UpdateTicketWithBody(path, func(_ *schema.Ticket, b *string) {
		*b, wrote = readyepic.UpdateEvidence(*b, origin, note)
	})
	return wrote, err
}

// EnsureDraftEpic creates a missing epic with status draft, so nothing in it is
// scheduled until a person promotes it. An existing epic directory without a
// ticket.md gets one too; one with a ticket.md keeps it.
func EnsureDraftEpic(epicPath string) error {
	if err := os.MkdirAll(filepath.Join(epicPath, "issues"), 0o755); err != nil {
		return err
	}
	return epicstamp.WriteEpicTicketMD(epicPath, schema.StatusDraft)
}
