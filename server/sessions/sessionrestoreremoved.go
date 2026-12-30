package sessions

import (
	"fmt"
	"os"
	"time"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/server/sessions/closedchats"
	"github.com/elentok/gx/server/wire"
)

// restorePlainChat is the Person's Restore of the plain chat chatID. session is
// its session that was asked for, "" when the request named the chat itself.
// unknown is returned for an id that names no chat. The caller holds restoreMu.
func (rs *Resumer) restorePlainChat(req wire.SessionResumeRequest, chatID, session string, unknown wire.SessionResult) (wire.SessionResult, error) {
	found, ok, err := rs.findRestorable(chatID, session)
	if err != nil {
		return wire.SessionResult{}, err
	}
	if !ok {
		if session == "" {
			return unknown, nil
		}
		return rs.resumeSession(req, session, conversations.Record{})
	}
	lost := Refusal(wire.ReasonSessionNoResume, "no conversation file (Codex rollout or Claude transcript) is left")
	if s := found.Session; s != nil {
		switch {
		case s.Status.State != wire.SessionExited:
			info := s.Info()
			return wire.SessionResult{Session: &info}, nil
		case !s.IsPlainChat():
			return rs.resumeSession(req, s.ID, conversations.Record{})
		case found.Lost:
			return lost, nil
		}
		return rs.resumeSession(req, s.ID, found.Conversation)
	}
	if found.Lost {
		return lost, nil
	}
	return rs.restoreRemovedChat(req, chatID, found)
}

func (rs *Resumer) findRestorable(chatID, session string) (closedchats.Restorable, bool, error) {
	metas, err := rs.mg.ListSessionMetas()
	if err != nil {
		return closedchats.Restorable{}, false, err
	}
	folders, err := rs.mg.projects.Folders()
	if err != nil {
		return closedchats.Restorable{}, false, err
	}
	return closedchats.FindRestorable(metas, rs.mg.Conv, folders, chatID, session, rs.mg.cfg.Env, rs.mg.log)
}

// projectRefusal refuses a Restore into a project that is not registered.
func (rs *Resumer) projectRefusal(project string) wire.SessionResult {
	if _, err := rs.mg.projects.Dir(project); err != nil {
		return Refusal(wire.ReasonSessionNoProject, fmt.Sprintf("project %q is not registered", project))
	}
	return wire.SessionResult{}
}

// movesChat reports a plain chat whose folder is gone and that req gives a new one.
func movesChat(req wire.SessionResumeRequest, meta Meta) bool {
	return !isDir(meta.Dir) && meta.IsPlainChat() && (req.Dir != "" || req.Worktree != "")
}

// restoreRefusal is why meta cannot be restored, if it cannot. It changes nothing.
func (rs *Resumer) restoreRefusal(req wire.SessionResumeRequest, meta Meta, hasFile bool) (wire.SessionResult, error) {
	moving := movesChat(req, meta)
	if !isDir(meta.Dir) && !moving {
		// A gone project wins: there is no folder to pick in it.
		if meta.IsPlainChat() {
			if res := rs.projectRefusal(meta.Project); res.Refused {
				return res, nil
			}
		}
		return dirGoneRefusal(meta), nil
	}
	if res := rs.relaunchRefusal(meta, hasFile); res.Refused {
		return res, nil
	}
	if meta.IsPlainChat() {
		if res := rs.projectRefusal(meta.Project); res.Refused {
			return res, nil
		}
	}
	if moving && req.Worktree == "" {
		refusal, err := rs.mg.CheckProjectDir(meta.Project, req.Dir)
		if err != nil {
			return wire.SessionResult{}, err
		}
		if refusal != nil {
			return *refusal, nil
		}
		// git still lists a worktree whose folder was deleted by hand.
		if !isDir(req.Dir) {
			return Refusal(wire.ReasonSessionBadRequest, fmt.Sprintf("dir %s does not exist", req.Dir)), nil
		}
	}
	return wire.SessionResult{}, nil
}

// prepareRestore does what a Restore that nothing refused needs before the
// launch, and reports whether meta moved to the folder req picks. The step can
// still fail, which refuses the Restore.
func (rs *Resumer) prepareRestore(req wire.SessionResumeRequest, meta *Meta) (moved bool, refused wire.SessionResult) {
	if res := rs.unarchiveRefusal(*meta); res.Refused || !movesChat(req, *meta) {
		return false, res
	}
	// Last, so that a refused Restore leaves no worktree.
	dir := req.Dir
	if req.Worktree != "" {
		var refusal string
		if dir, refusal = rs.mg.AddSessionWorktree(meta.Project, req.Worktree); refusal != "" {
			return false, Refusal(wire.ReasonSessionBadRequest, refusal)
		}
	}
	meta.Dir, meta.MadeWorktree = dir, req.Worktree != ""
	return true, wire.SessionResult{}
}

// restoreRemovedChat makes a new session of the removed chat chatID, resuming
// from.Conversation with no prompt.
func (rs *Resumer) restoreRemovedChat(req wire.SessionResumeRequest, chatID string, from closedchats.Restorable) (wire.SessionResult, error) {
	meta := rs.removedChatMeta(chatID, from)
	applyChosenModel(&meta, req.Model, req.Effort)
	if res, err := rs.restoreRefusal(req, meta, true); res.Refused || err != nil {
		return res, err
	}
	if _, res := rs.prepareRestore(req, &meta); res.Refused {
		return res, nil
	}
	dir, err := rs.mg.saveNewSession(&meta, false)
	if err != nil {
		return wire.SessionResult{}, err
	}
	rs.mg.Conv.Record(meta.ConvSession())
	if err := rs.startRemovedChat(dir, &meta); err != nil {
		return wire.SessionResult{}, err
	}
	if req.Workspace != "" && rs.mg.workspaces != nil {
		// An unknown name is refused by SetMember and the chat stays in Default.
		if err := rs.mg.workspaces.SetMember(meta.ID, req.Workspace); err != nil {
			rs.mg.log.Warn("place restored chat in its workspace", "session", meta.ID, "err", err)
		}
	}
	info := meta.Info()
	return wire.SessionResult{Session: &info}, nil
}

func (rs *Resumer) startRemovedChat(dir string, meta *Meta) error {
	rs.mg.Watches.MetaMu.Lock()
	defer rs.mg.Watches.MetaMu.Unlock()
	err := rs.startResumedHolder(dir, meta, time.Time{})
	if err != nil {
		rs.mg.endFailedStart(dir, meta)
	}
	return err
}

// removedChatMeta is the unsaved session of the removed chat id.
func (rs *Resumer) removedChatMeta(id string, from closedchats.Restorable) Meta {
	closed, now := from.Closed, time.Now()
	meta := Meta{
		Harness: from.Conversation.Harness, Dir: from.Conversation.Dir, ConversationID: from.Conversation.ID,
		ChatID: id, Project: closed.Project,
		Name: closed.Name, AutoName: closed.Name != "" && !closed.HandNamed,
		Model: closed.Model, Effort: closed.Effort, SwitchedByHand: closed.SwitchedByHand,
		Tier: agent.Tier(closed.Tier), MadeWorktree: closed.MadeWorktree,
		Initiative: from.Initiative, InitiativeStep: from.InitiativeStep, InitiativeMilestone: from.InitiativeMilestone,
		RestoredAfterRemove: true, CreatedAt: now, RestoredAt: now,
	}
	if fi, err := os.Stat(closed.LinkedWorktree); err == nil && fi.IsDir() {
		meta.LinkedWorktree = closed.LinkedWorktree
	}
	// Only an old record has no tier; applying one would lose a recorded model.
	if meta.Tier == "" {
		rs.mg.Launcher.applyTier(&meta, agent.TierWorker)
	}
	return meta
}
