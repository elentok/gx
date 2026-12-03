// Package judges serves what a Judge's gx tools call (Judges): its assignment,
// in parts, the text of a ticket the assignment lists, the git history behind
// the commit its follow-up stores, its tool list, ready signal and result
// submit. It also starts the Judges and applies the person's actions on their
// follow-ups (FollowUps). It keeps one record per Judge, one JSON file each in
// the gx state dir.
package judges

import (
	"cmp"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/server/wire"
	wirejudges "github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketspec"
)

// Projects is what Judges reads from the project registry.
type Projects interface {
	Dir(project string) (string, error)
	ProjectFile(dir string) (config.ProjectFile, error)
}

// Deps is what Judges reads from the Server.
type Deps struct {
	StateDir string
	Projects Projects
	// The rest is what Scan needs. Loaded is each project's epics by project dir,
	// Submit creates and queues a judge ticket, running before while the ticket
	// is still a draft, and Harness is the agent a project's judges run.
	Loaded  func() map[string][]tickets.Epic
	Submit  func(project, title, agent string, before func(tickets.Address) error) (wire.OneOffResult, error)
	Harness func(project string) string
	Log     *slog.Logger
	// Cancel ends a judge ticket, for Retry.
	Cancel func(wire.QueueRequest) (wire.QueueResult, error)
	// The rest is what a submit that moves its follow-up needs. RefuseActive
	// refuses a ticket that is queued or live, and Rescan reloads the tickets.
	Dirs         config.Dirs
	RefuseActive func(tickets.Address) error
	Rescan       func()
	// CheckCommand checks a gx command a part's body quotes.
	CheckCommand func(words, flags []string) []ticketspec.CommandProblem
	// Ratio is the work-to-plain-estimate ratio of a harness; nil is its start ratio.
	Ratio func(harness string) float64
	// FixBatch is the effective Fix batch limits of a project; nil is the defaults.
	FixBatch func(project string) config.FixBatchConfig
	// EpicBlocker adds or removes a gx epic blocker; nil leaves the blockers alone.
	EpicBlocker func(wire.EpicBlockerRequest) (wire.EpicBlockerResult, error)
}

// harness is the agent a new judge of project runs on, "" when unknown.
func (d Deps) harness(project string) string {
	if d.Harness == nil {
		return ""
	}
	return d.Harness(project)
}

// harnessOf is the agent rec's judge runs on. A record that saved none gets the
// project's current one.
func (d Deps) harnessOf(rec record, project string) string {
	return cmp.Or(rec.Harness, d.harness(project))
}

// ratio is the work-to-plain-estimate ratio of harness.
func (d Deps) ratio(harness string) float64 {
	if d.Ratio == nil {
		return ticketspec.StartRatio(harness)
	}
	return d.Ratio(harness)
}

// Judges serves what a Judge's own tool calls ask for.
type Judges struct {
	// Records holds the saved records. Its lock is taken after any FollowUps lock.
	Records *Records
	// FollowUps starts the Judges and acts on their follow-ups.
	FollowUps *FollowUps

	d   Deps
	pub *publisher
}

// New builds Judges.
func New(d Deps) *Judges {
	records := &Records{stateDir: d.StateDir}
	pub := &publisher{d: d, records: records}
	return &Judges{
		d: d, Records: records, pub: pub,
		FollowUps: &FollowUps{d: d, records: records, pub: pub},
	}
}

// Create saves the record of a new Judge of followUp, replacing any older one.
// note is the person's answer or note, empty when there is none.
func (j *Judges) Create(judge, followUp tickets.Address, note string) error {
	return j.Records.create(j.d.newRecord(judge, followUp, note, j.d.harness(followUp.Project)))
}

// newRecord is the record of a Judge that starts now on harness.
func (d Deps) newRecord(judge, followUp tickets.Address, note, harness string) record {
	return record{
		Judge: judge.String(), FollowUp: followUp.String(), Note: note, Key: rand.Text(),
		Harness: harness, MaxPart: ticketspec.MaxPartPlain(d.ratio(harness)),
	}
}

// SaveCheckout saves the folder judge reads on its record, and on its follow-up
// the commit of that folder, "" for none. The follow-up is left alone when it is
// gone, or its current judge is another one: a closed follow-up's address can go
// to another ticket.
func (j *Judges) SaveCheckout(judge tickets.Address, commit, path string) error {
	saved, err := j.Records.saveCheckout(judge.String(), path)
	if err != nil {
		return err
	}
	followUp, err := tickets.ParseAddress(saved, tickets.AddressContext{})
	if err != nil {
		return err
	}
	loc, err := locate(j.d.Projects, followUp)
	var unresolved *tickets.AddressError
	if errors.As(err, &unresolved) {
		return nil
	}
	if err != nil {
		return err
	}
	return schema.UpdateTicket(loc.Ticket.FilePath(), func(tk *schema.Ticket) {
		if tk.CurrentJudge == judge.String() {
			tk.JudgeCommit = commit
		}
	})
}

// Assignment returns one part of the Judge's assignment and records it as read.
func (j *Judges) Assignment(req wirejudges.AssignmentRequest) (wirejudges.Assignment, error) {
	j.Records.mu.Lock()
	defer j.Records.mu.Unlock()
	var none wirejudges.Assignment
	rec, ok, err := j.built(req.Judge)
	if err != nil {
		return none, err
	}
	if !ok {
		return none.Refuse(wirejudges.ReasonUnknownJudge, unknownJudge(req.Judge)), nil
	}
	if req.Part < 1 || req.Part > len(rec.Parts) {
		return none.Refuse(wirejudges.ReasonPartOutOfRange,
			fmt.Sprintf("no part %d: the assignment has parts 1 to %d", req.Part, len(rec.Parts))), nil
	}
	rec.Read[req.Part-1] = true
	if err := j.Records.save(rec); err != nil {
		return none, err
	}
	return wirejudges.Assignment{Part: req.Part, Parts: len(rec.Parts), Text: rec.Parts[req.Part-1]}, nil
}

// OpenTicket returns the text of a ticket the Judge's assignment lists.
func (j *Judges) OpenTicket(judge, address string) (wirejudges.LinkedTicket, error) {
	j.Records.mu.Lock()
	defer j.Records.mu.Unlock()
	var none wirejudges.LinkedTicket
	rec, ok, err := j.built(judge)
	if err != nil {
		return none, err
	}
	if !ok {
		return none.Refuse(wirejudges.ReasonUnknownJudge, unknownJudge(judge)), nil
	}
	followUp, err := tickets.ParseAddress(rec.FollowUp, tickets.AddressContext{})
	if err != nil {
		return none, err
	}
	// An address that does not parse stays zero, which no assignment lists.
	addr, _ := tickets.ParseAddress(address, tickets.AddressContext{Project: followUp.Project})
	want, ok := rec.Listed[addr.String()]
	if !ok {
		return none.Refuse(wirejudges.ReasonUnlistedTicket, fmt.Sprintf("the assignment does not list %q", address)), nil
	}
	text, err := os.ReadFile(want.Path)
	if errors.Is(err, fs.ErrNotExist) {
		text, err = readMoved(j.d.Projects, addr, want.Title)
	}
	if errors.Is(err, fs.ErrNotExist) {
		return none.Refuse(wirejudges.ReasonTicketGone, fmt.Sprintf("%s is no longer in the ticket store", addr)), nil
	}
	if err != nil {
		return none, err
	}
	return wirejudges.LinkedTicket{Address: addr.String(), Text: string(text)}, nil
}

// readMoved reads the ticket now at addr when it still has title, as a closed
// follow-up's address goes to another ticket. Otherwise it is fs.ErrNotExist.
func readMoved(projects Projects, addr tickets.Address, title string) ([]byte, error) {
	loc, err := locate(projects, addr)
	var unresolved *tickets.AddressError
	switch {
	case errors.As(err, &unresolved):
		return nil, fs.ErrNotExist
	case err != nil:
		return nil, err
	case loc.Ticket.Title != title:
		return nil, fs.ErrNotExist
	}
	return os.ReadFile(loc.Ticket.FilePath())
}

// locate finds the ticket now at addr, with its epic.
func locate(projects Projects, addr tickets.Address) (tickets.Location, error) {
	var none tickets.Location
	dir, err := projects.Dir(addr.Project)
	if err != nil {
		return none, err
	}
	live, err := tickets.LoadResolved(addr.Project, dir)
	if err != nil {
		return none, err
	}
	return tickets.Locate(addr.Project, dir, live, addr)
}

// built loads the Judge's record, building its assignment on the first read. ok
// is false when there is no such Judge. The caller holds the record lock.
func (j *Judges) built(judge string) (record, bool, error) {
	rec, ok, err := j.Records.load(judge)
	if err != nil || !ok || len(rec.Parts) > 0 {
		return rec, ok, err
	}
	if err := j.build(&rec); err != nil {
		return rec, false, err
	}
	return rec, true, j.Records.save(rec)
}
