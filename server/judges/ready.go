package judges

import (
	"errors"
	"strings"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/server/wire"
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

// epicBlocker is readyepic's way to add or remove a gx epic blocker; nil without the dep.
// noRescan is for a caller that holds scanMu: the rescan runs Scan, which takes it.
func (j *Judges) epicBlocker(project string, noRescan bool) readyepic.BlockerFunc {
	if j.d.EpicBlocker == nil {
		return nil
	}
	return func(epic, blocker string, remove bool) error {
		res, err := j.d.EpicBlocker(wire.EpicBlockerRequest{
			Address: project + ":" + epic, Blocker: project + ":" + blocker, Remove: remove, ByGx: true, NoRescan: noRescan,
		})
		if err == nil && res.Refused {
			err = errors.New(res.Message)
		}
		if err == nil && noRescan {
			j.blockersChanged.Store(true)
		}
		return err
	}
}

// rescanBlockers rescans when a publish changed an epic blocker without one.
// Call it with no lock held: the rescan runs Scan, which takes scanMu.
func rescanBlockers(j *Judges) {
	if j.blockersChanged.Swap(false) && j.d.Rescan != nil {
		j.d.Rescan()
	}
}

// ReleaseBlockers drops the gx epic blockers of project's Ready epics that no
// ticket needs any more, after a ticket is cancelled.
func (j *Judges) ReleaseBlockers(project string) {
	root, err := j.d.Projects.Dir(project)
	if err != nil || j.d.EpicBlocker == nil {
		return
	}
	pf, _ := config.ReadProjectFile(root)
	if err := readyepic.Recompute(project, root, noGit(pf), false, j.epicBlocker(project, false)); err != nil && j.d.Log != nil {
		j.d.Log.Warn("release ready epic blockers", "project", project, "err", err)
	}
}

// ready publishes the parts of a ready result as tickets in the project's open
// Ready epic, then closes the follow-up at loc as promoted, saving its result in
// the same step. When the close fails the new tickets are removed again. The
// callers hold j.mu or scanMu, so the epic blockers are set without a rescan:
// they rescan once the lock is free.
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
	pf, _ := config.ReadProjectFile(root)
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
		NoGit:   noGit(pf), EpicBlocker: j.epicBlocker(from.Project, true),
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
	return j.Records.save(rec)
}
