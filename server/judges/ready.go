package judges

import (
	"strings"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/conversations"
	wirejudges "github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/followupclose"
	"github.com/elentok/gx/tickets/readybatch"
	"github.com/elentok/gx/tickets/readyepic"
)

func (j *Judges) fixBatch(project string) readybatch.Limits {
	fb := config.DefaultFixBatchConfig()
	if j.d.FixBatch != nil {
		fb = j.d.FixBatch(project)
	}
	return readybatch.Limits{MaxFollowUps: fb.MaxFollowUps, MaxWork: fb.MaxWorkTokens}
}

// ready publishes the parts of a ready result as tickets in the project's open
// Ready epic, then closes the follow-up at loc as promoted, saving its result in
// the same step. When the close fails the new tickets are removed again.
func (j *Judges) ready(rec record, loc tickets.Location, commit string, ratio float64, result wirejudges.Result, save func(path string) error) error {
	from := loc.Addr
	root, err := j.d.Projects.Dir(from.Project)
	if err != nil {
		return err
	}
	conversationsDir, err := conversations.DirIn(j.d.Dirs)
	if err != nil {
		return err
	}
	parts := make([]readyepic.Part, len(result.Parts))
	var cited []string
	for i, p := range result.Parts {
		parts[i] = readyepic.Part{Title: p.Title, Body: p.Body, Estimate: p.Estimate, Files: p.Files, BlockedBy: p.BlockedBy}
	}
	_, cited = totals(result.Parts)
	published, remove, err := readyepic.Publish(readyepic.Request{
		ConversationsDir: conversationsDir, ProjectDir: root, Project: from.Project,
		From: readyepic.FollowUp{
			Address: from.String(), Commit: commit, Files: cited,
			Decisions: result.Decisions, Evidence: result.Evidence,
		},
		Harness: j.d.Harness(from.Project),
		Ratio:   ratio,
		Cause:   result.SameCause,
		Limits:  j.fixBatch(from.Project),
		Parts:   parts,
	})
	if err != nil {
		return err
	}
	_, err = followupclose.Close(followupclose.Request{
		Dirs: j.d.Dirs, Address: from, Ticket: loc.Ticket, Refuse: j.d.RefuseActive,
		Reason: "promoted", Note: "promoted to " + strings.Join(published, ", "),
		Edits: []followupclose.Edit{{Path: loc.Ticket.FilePath(), Apply: save}},
	})
	if err != nil {
		remove()
		return err
	}
	// The record remembers the close, as the follow-up's address can be reused.
	rec.Closed = true
	return j.save(rec)
}
