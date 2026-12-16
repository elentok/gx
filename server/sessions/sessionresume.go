package sessions

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/elentok/gx/server/sessions/chat"
	"github.com/elentok/gx/server/wire"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/nativerunner/holder"
)

// resumeSpacing staggers the resumes of a server start with
// agents.restore-sessions-on-start on.
const resumeSpacing = 100 * time.Millisecond

// resumeCrashWindow is how soon a start-restored child may exit and still
// count as crashed, whatever its exit code.
const resumeCrashWindow = 10 * time.Second

// ResumeSession runs the harness's Resume of an Exited session's newest
// conversation in a new holder, in the same dir. The gx session carries on:
// id, name, Unread, Actionable and Session ticket are kept.
func (rs *Resumer) ResumeSession(req wire.SessionResumeRequest) (wire.SessionResult, error) {
	res, unlock := rs.guardRelaunch(req.ID)
	defer unlock()
	if res.Refused {
		return res, nil
	}
	rs.mg.Watches.MetaMu.Lock()
	defer rs.mg.Watches.MetaMu.Unlock()
	dir, meta, res, err := rs.mg.SessionDir(req.ID)
	if res.Refused || err != nil {
		return res, err
	}
	if meta.Status.State != wire.SessionExited {
		return Refusal(wire.ReasonSessionLive, fmt.Sprintf("session %s is live", req.ID)), nil
	}
	// Before the refusals, so the model they check is the one launched.
	if meta.HandoffTier && meta.Exit == wire.SessionExitCrashed {
		rs.mg.Launcher.applyTier(&meta, meta.Tier)
	}
	if req.Model != "" {
		applyChosenModel(&meta, req.Model, req.Effort)
		// The pick outlives a later crashed resume and any unconfirmed switch.
		meta.HandoffTier, meta.SwitchUnconfirmed, meta.SwitchPrev = false, false, nil
		meta.SwitchedAt = time.Now()
	}
	if res := rs.resumeRefusal(meta); res.Refused {
		return res, nil
	}
	meta.RestoredAt = time.Now()
	chat.HoldNext(meta.NextPrompt)
	if err := rs.startResumedHolder(dir, &meta, time.Time{}); err != nil {
		rs.mg.endFailedStart(dir, &meta)
		return wire.SessionResult{}, err
	}
	info := meta.Info()
	return wire.SessionResult{Session: &info}, nil
}

// sessionResumeWrite serves POST /v1/sessions/resume. The web mux also checks
// the state token and refuses a Queue agent.
func (rs *Resumer) sessionResumeWrite(web bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req wire.SessionResumeRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		res, err := wire.SessionResult{}, error(nil)
		if web {
			res, err = rs.mg.checkInterruptWrite(wire.SessionRequest{ID: req.ID, State: req.State})
		}
		if err == nil && !res.Refused {
			res, err = rs.ResumeSession(req)
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		wire.WriteJSON(w, res)
	}
}

// resumeRefusal is why meta's session cannot be resumed, if it cannot.
func (rs *Resumer) resumeRefusal(meta Meta) wire.SessionResult {
	if fi, err := os.Stat(meta.Dir); err != nil || !fi.IsDir() {
		return Refusal(wire.ReasonSessionDirGone, "dir is gone")
	}
	h, err := harness.Lookup(agentrunner.Kind(meta.Harness))
	if err != nil {
		return Refusal(wire.ReasonSessionUnknownHarness, err.Error())
	}
	if _, ok := h.Resume(meta.ConversationID, harness.LaunchOptions{}); !ok {
		return Refusal(wire.ReasonSessionNoResume, fmt.Sprintf("harness %s cannot resume", meta.Harness))
	}
	if agentrunner.Kind(meta.Harness) == harness.Codex && !rs.mg.rollouts.CodexRolloutExists(meta.Dir, meta.ConversationID) {
		return Refusal(wire.ReasonSessionNoResume, fmt.Sprintf("no Codex rollout for conversation %q in %s", meta.ConversationID, meta.Dir))
	}
	if msg := rs.mg.harness.InteractiveMissingReason(meta.Harness, meta.Project, "the session's harness"); msg != "" {
		return Refusal(wire.ReasonSessionHarnessMissing, msg)
	}
	return rs.mg.Launcher.codexV1Refusal(meta)
}

// startResumedHolder starts the session's next run on its saved
// conversation and watches it; an exit before crashUntil is crashed. The
// caller holds metaMu.
func (rs *Resumer) startResumedHolder(dir string, meta *Meta, crashUntil time.Time) error {
	return rs.startResumedHolderAs(dir, meta, nil, crashUntil)
}

// startResumedHolderAs is startResumedHolder launching with override while
// saving meta; see startSessionHolderAs.
func (rs *Resumer) startResumedHolderAs(dir string, meta *Meta, override *launchOverride, crashUntil time.Time) error {
	if err := clearOldHolder(dir); err != nil {
		return err
	}
	meta.Run++
	meta.Status, meta.StatusChangedAt, meta.Exit, meta.Stopped = wire.SessionStatus{}, time.Now(), "", false
	meta.NoResume, meta.RestoreCrashed, meta.AutoAdvanceWaiting = false, false, false
	if err := rs.mg.Launcher.startSessionHolderAs(dir, meta, override, 0, 0, true); err != nil {
		return err
	}
	id, run := meta.ID, meta.Run
	rs.mg.Watches.Start(func() { rs.mg.watchSession(dir, id, run, crashUntil, false) })
	rs.mg.events.Publish(wire.EventSessionChanged, id)
	return nil
}

// clearOldHolder waits for the old holder to stop serving, since closing its
// listener unlinks holder.sock by path and would take the new holder's. Then
// it drops what the old holder left: its exit code would read as the new
// holder's, and a killed holder leaves its socket file behind.
func clearOldHolder(dir string) error {
	deadline := time.Now().Add(sessionStopTimeout)
	for {
		if _, err := holder.DialHolder(dir); err != nil {
			break
		}
		if time.Now().After(deadline) {
			return errors.New("old holder still serving")
		}
		time.Sleep(20 * time.Millisecond)
	}
	for _, file := range []string{holder.ExitCodeFile, holder.CodexAppLostFile} {
		if err := os.Remove(filepath.Join(dir, file)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return holder.RemoveSocket(dir)
}

// RestoreSessions picks up every live session on server start. A live holder
// is watched again; the watch's first status, diffed against the saved one,
// raises any Unread missed while the server was down. A holder that left an
// exit, or of a session the person stopped, ended its session. Any other dead
// holder ends Exited crashed, or is auto-resumed once when
// agents.restore-sessions-on-start is on.
func (rs *Resumer) RestoreSessions() {
	list, err := rs.mg.ListSessions()
	if err != nil {
		rs.mg.log.Warn("restore sessions", "err", err)
		return
	}
	var dead []string
	for _, info := range list {
		if info.Status.State == wire.SessionExited {
			continue
		}
		dir := filepath.Join(rs.mg.cfg.SessionsDir, info.ID)
		if _, err := holder.DialHolder(dir); err == nil {
			meta, err := ReadMeta(dir)
			if err != nil {
				rs.mg.log.Warn("read session meta", "session", info.ID, "err", err)
				continue
			}
			// The probe's memory of the launch override died with the old server.
			if meta.Harness == string(harness.Claude) {
				harness.NoteEditorOverride(meta.ConversationID, harness.LaunchEnv(os.Environ(), rs.mg.cfg.Env))
			}
			rs.mg.Watches.Start(func() { rs.mg.watchSession(dir, info.ID, meta.Run, time.Time{}, true) })
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, holder.ExitCodeFile)); err == nil || info.Stopped {
			exit := savedSessionExit(dir)
			rs.mg.UpdateSessionMetaOrWarn(dir, info.ID, func(m *Meta) bool { return rs.mg.recordHolderExit(dir, m, exit) })
			continue
		}
		dead = append(dead, info.ID)
	}
	if !rs.mg.settings.Load().AgentsResumeOnStart {
		for _, id := range dead {
			rs.endDeadSession(id)
		}
		return
	}
	rs.mg.Watches.Start(func() {
		for i, id := range dead {
			if i > 0 {
				select {
				case <-rs.mg.Watches.Stop:
					return
				case <-time.After(resumeSpacing):
				}
			}
			rs.autoResumeSession(id)
		}
	})
}

// endDeadSession ends a session whose holder died while it was live as Exited
// crashed, launching nothing: the person restores it by hand.
func (rs *Resumer) endDeadSession(id string) {
	// The resume check opens a session, so it runs after the lock is released.
	if meta, ended := rs.markDeadSessionCrashed(id); ended && meta.IsDesign() {
		rs.mg.designs.DesignEnded(meta)
	}
}

func (rs *Resumer) markDeadSessionCrashed(id string) (meta Meta, ended bool) {
	rs.mg.Watches.MetaMu.Lock()
	defer rs.mg.Watches.MetaMu.Unlock()
	dir, meta, ok := rs.deadSessionMeta(id)
	if !ok {
		return meta, false
	}
	rs.mg.log.Info("session not restored on start", "session", id)
	// Not endFailedStart: the server dying is not news about the session, so
	// its saved Unread stays and no banner fires.
	rs.mg.markExited(&meta, wire.SessionExitCrashed)
	if err := WriteMeta(dir, meta); err != nil {
		rs.mg.log.Warn("save session meta", "session", id, "err", err)
		return meta, false
	}
	rs.mg.events.Publish(wire.EventSessionChanged, id)
	return meta, true
}

// deadSessionMeta reads a dead session's dir and meta, not ok when it is
// unreadable or already ended. The caller holds metaMu.
func (rs *Resumer) deadSessionMeta(id string) (dir string, meta Meta, ok bool) {
	dir, meta, res, err := rs.mg.SessionDir(id)
	if res.Refused || err != nil {
		rs.mg.log.Warn("restore session on start", "session", id, "err", err, "refusal", res.Message)
		return "", Meta{}, false
	}
	return dir, meta, meta.Status.State != wire.SessionExited && !meta.Stopped
}

// autoResumeSession resumes a session whose holder died while it was live,
// or ends it Exited crashed when it cannot be resumed. It runs only when
// agents.restore-sessions-on-start is on; otherwise dead sessions are not
// restored by the start step. A session that was
// Working comes back with a "resumed" Unread; gx types nothing.
func (rs *Resumer) autoResumeSession(id string) {
	rs.mg.Watches.MetaMu.Lock()
	defer rs.mg.Watches.MetaMu.Unlock()
	dir, meta, ok := rs.deadSessionMeta(id)
	if !ok {
		return
	}
	reason := rs.resumeRefusal(meta).Message
	if reason == "" {
		ended := meta
		meta.RestoredAt = time.Time{}
		if meta.Status.State == wire.SessionWorking {
			rs.mg.raiseUnread(&meta)
			meta.Unread.Resumed = meta.Unread.Unread
		}
		err := rs.startResumedHolder(dir, &meta, time.Now().Add(resumeCrashWindow))
		if err == nil {
			return
		}
		meta, reason = ended, err.Error()
	}
	rs.mg.log.Info("session not auto-resumed", "session", id, "reason", reason)
	rs.mg.endFailedStart(dir, &meta)
}
