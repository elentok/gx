package sessions

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/elentok/gx/server/sessions/alerting"
	"github.com/elentok/gx/server/sessions/chat"
	"github.com/elentok/gx/server/sessions/switchstate"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/subagent"

	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/sound"
)

// sessionWatches runs one watchSession per live session for the server's
// lifetime.
type sessionWatches struct {
	mu      sync.Mutex
	stopped bool
	Stop    chan struct{}
	running sync.WaitGroup
	// MetaMu serializes the watches' meta read-modify-writes.
	MetaMu sync.Mutex
}

func NewSessionWatches() *sessionWatches {
	return &sessionWatches{Stop: make(chan struct{})}
}

func (w *sessionWatches) Start(watch func()) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.stopped {
		return
	}
	w.running.Add(1)
	go func() {
		defer w.running.Done()
		watch()
	}()
}

// Context is cancelled when the watches stop. release frees it early.
func (w *sessionWatches) Context() (ctx context.Context, release context.CancelFunc) {
	ctx, release = context.WithCancel(context.Background())
	go func() {
		select {
		case <-w.Stop:
			release()
		case <-ctx.Done():
		}
	}()
	return ctx, release
}

func (w *sessionWatches) IsStopped() bool {
	select {
	case <-w.Stop:
		return true
	default:
		return false
	}
}

// Close ends every watch, which records nothing for its stream's end, and
// waits for them.
func (w *sessionWatches) Close() {
	w.mu.Lock()
	if !w.stopped {
		w.stopped = true
		close(w.Stop)
	}
	w.mu.Unlock()
	w.running.Wait()
}

// watchSession records the session's status and conversation id from its
// holder's watch stream until the stream ends. A stream that ends without an
// exit while the server is up means the holder died: Exited crashed, with no
// retry. Any exit before crashUntil is crashed too. A reconnect attaches to a
// session that may already be mid-turn, so only an idle-to-busy edge it sees
// makes a turn Live; a watch from launch sees every turn start.
func (mg *Manager) watchSession(dir, id string, run int, crashUntil time.Time, reconnect bool) {
	update := func(change func(*Meta) bool) {
		mg.UpdateSessionMetaOrWarn(dir, id, func(m *Meta) bool { return m.Run == run && change(m) })
	}
	var codexThread string
	stopCodex := func() {}
	defer func() { stopCodex() }()
	recordExit := func(exit string) {
		// A switched agent that ends before idle has failed its switch.
		if sw, ok := mg.switches.Take(id, run); ok {
			NewResumer(mg, nil).failSwitch(dir, id, run, sw)
			return
		}
		if time.Now().Before(crashUntil) {
			exit = wire.SessionExitCrashed
		}
		update(func(m *Meta) bool { return mg.recordHolderExit(dir, m, exit) })
		NoteLoginError(mg, dir, id)
	}
	// A switch that never reached idle ends with its run.
	defer mg.switches.Take(id, run)
	stream, err := mg.openSessionWatch(dir)
	if err != nil {
		if !mg.Watches.IsStopped() {
			mg.log.Warn("session watch", "session", id, "err", err)
			recordExit(savedSessionExit(dir))
		}
		return
	}
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-mg.Watches.Stop:
		case <-done:
		}
		_ = stream.Close()
	}()
	first := mg.prompter.NewFirstPrompt(dir, id, run)
	defer first.Stop()
	poll := mg.chat.NewPoll(dir, id)
	defer poll.Close()
	defer mg.chat.StopPreviewWatch(id)
	// settle is closed to end the wait of the last idle edge's settleTurn.
	var settle chan struct{}
	endSettle := func() {
		if settle != nil {
			close(settle)
			settle = nil
		}
	}
	defer endSettle()
	seenBusy, sawIdle, attaching := false, !reconnect, reconnect
	// dialog is the last message's dialog signal; a holder that sends none
	// leaves it "".
	dialog := ""
	missedBase := -1
	for {
		msg, err := stream.Next()
		if err != nil {
			if !mg.Watches.IsStopped() {
				recordExit(savedSessionExit(dir))
			}
			return
		}
		switch msg.Type {
		case holder.StreamStatus:
			st := SessionStatusOf(msg.Status)
			var newCodexThread string
			var prompt, signal string
			var next, nextMeta, design = (*wire.NextPrompt)(nil), Meta{}, chat.DesignRef{}
			idleEdge, unconfirmed, published := false, false, false
			// An idle whose turn start this watch did not see (an idle-to-busy
			// edge) is not Live, e.g. a turn already running at connect.
			live := seenBusy
			// The first message sets the baseline; a later rise while idle is a
			// turn that began and ended between the holder's polls.
			missedTurn := missedBase >= 0 && msg.MissedTurns > missedBase && st.State == wire.SessionIdle
			missedBase = msg.MissedTurns
			// A turn also ends while Working with Background: the agent is
			// waiting for input even though its background task is still alive.
			busy := !st.Promptable()
			if busy {
				endSettle()
			}
			seenBusy = busy && (seenBusy || sawIdle)
			sawIdle = !busy
			// Before the update publishes the new status, so the poll's baseline
			// is no later than the page's read of the chat.
			poll.SetActive(st.State == wire.SessionStarting || st.State == wire.SessionWorking)
			update(func(m *Meta) bool {
				// A stop records the exit itself, and a status the stream sent
				// before it must not revive the session.
				if m.Status.State == wire.SessionExited {
					return false
				}
				changed := false
				if prev := m.Info().Status; prev != st {
					if raisesUnread(prev.State, st.State, msg.Status.Cancelled) {
						mg.raiseUnread(m)
						mg.Banners.Trigger(m.ID, unreadSound(st.State), "")
					}
					// The released dialog is gone once the turn ends. Not on any
					// other exit from Blocked: the hook ending passes through a
					// busy status before Claude's own dialog shows as Blocked
					// again, and that dialog must stay released.
					if prev.State == wire.SessionBlocked && st.State == wire.SessionIdle {
						mg.ForgetReleasedAsks(m.ID)
					}
					m.Status, m.StatusChangedAt = st, time.Now()
					if st.State == wire.SessionBlocked && prev.State != st.State {
						m.BlockedAt = m.StatusChangedAt
					}
					changed = true
					// A switched agent that is idle is alive: the record takes the switch.
					if st.State == wire.SessionIdle {
						if sw, ok := mg.switches.Take(id, run); ok {
							if sw.Back {
								mg.switches.SetFailure(id, switchstate.Failure{Attempted: sw.Attempted, Old: sw.Model})
							} else {
								mg.recordSwitchNow(m, sw.Model, sw.Effort)
							}
						}
					}
					if st.Promptable() {
						m.ReportedStep, m.ReportedTitle = "", ""
					}
					if st.Promptable() && !prev.Promptable() {
						idleEdge = true
						if m.IsStepped() {
							design = chat.DesignRef{Conversation: m.ConversationID, Ticket: m.Ticket, Flow: m.FlowRef(), Live: live}
						}
					}
				}
				// The status did not change, so no edge raised these.
				if missedTurn && !idleEdge {
					mg.raiseUnread(m)
					mg.Banners.Trigger(m.ID, unreadSound(st.State), "")
					idleEdge, changed = true, true
					if m.IsStepped() {
						design = chat.DesignRef{Conversation: m.ConversationID, Ticket: m.Ticket, Flow: m.FlowRef(), Live: true}
					}
				}
				// The first status of an attach also checks, so a restart between
				// idle and the first message keeps the rollback.
				// A harness may also check on a non-idle state it allows (Codex's
				// Blocked), on its edge.
				unconfirmed = m.SwitchUnconfirmed && firstReplyReaderFor(m.Harness).StateOK(st.State) &&
					(idleEdge || (st.State != wire.SessionIdle && changed) || attaching)
				if msg.ConversationID != "" && msg.ConversationID != m.ConversationID {
					mg.Conv.SaveTotals(m.ConvSession(), m.ConversationID)
					harness.CarryEditorOverride(m.ConversationID, msg.ConversationID)
					m.ChatID = m.ChatIdentity()
					m.ConversationID = msg.ConversationID
					m.CodexTurnID = ""
					mg.Conv.Record(m.ConvSession())
					changed = true
				}
				if m.CodexAppServer && msg.ConversationID != "" && msg.ConversationID != codexThread {
					newCodexThread = msg.ConversationID
					changed = changed || m.CodexTurnID != ""
					m.CodexTurnID = ""
				}
				if m.AutoName && msg.DisplayName != "" && msg.DisplayName != m.Name {
					m.Name = msg.DisplayName
					changed = true
				}
				if idleEdge {
					design.HoldAdvance = m.NextPrompt != nil
					next, nextMeta = mg.prompter.TakeNext(m), *m
					changed = changed || next != nil
				}
				if m.FirstPrompt != "" {
					if sig := first.Observe(st.State, msg.Ready); sig != "" {
						prompt, signal, m.FirstPrompt = m.FirstPrompt, sig, ""
						changed = true
					}
				}
				published = changed
				return changed
			})
			if next != nil {
				mg.prompter.SendNext(dir, id, nextMeta, next)
			}
			if newCodexThread != "" {
				stopCodex()
				codexThread = newCodexThread
				stopCodex = mg.watchCodexApp(dir, id, codexThread, run)
			}
			// A dialog-only change leaves the meta equal, and the page reads the
			// cards again only on a session update.
			if msg.Dialog != dialog && !published {
				mg.events.Publish(wire.EventSessionChanged, id)
			}
			dialog = msg.Dialog
			if missedTurn {
				mg.events.Publish(wire.EventSessionChatChanged, id)
			}
			first.NoteState(st.State)
			// The block ended. After the update, so no card read starts it again.
			if st.State != wire.SessionBlocked || st.Kind != "question" {
				mg.chat.StopPreviewWatch(id)
			}
			mg.Banners.NoteFailure(id)
			mg.Blocks.Note(id, st.State == wire.SessionBlocked)
			if st.State == wire.SessionBlocked {
				mg.Banners.NoteQuestionCards(id)
			}
			// Marked before the Design check reads the transcript.
			mark, marked := chat.TurnMark{}, false
			if idleEdge {
				mark, marked = mg.prompter.MarkTurn(dir, id)
			}
			// After the mark, so a line flushed after this read still grows the
			// transcript for the settle step.
			if !busy {
				NoteLoginError(mg, dir, id)
			}
			if design.Conversation != "" {
				mg.prompter.DetectDesignActionable(dir, id, design)
			}
			if marked {
				endSettle()
				cancel := make(chan struct{})
				settle = cancel
				mg.Watches.Start(func() { mg.prompter.SettleTurn(dir, id, mark, design, cancel) })
			}
			if unconfirmed {
				if settle == nil {
					settle = make(chan struct{})
				}
				cancel := settle
				mg.Watches.Start(func() { NewResumer(mg, nil).confirmSwitch(dir, id, run, cancel) })
			}
			attaching = false
			if prompt != "" {
				first.Start(signal, prompt)
			}
		case holder.StreamInput:
			first.PersonInput()
			update(mg.prompter.PersonInput(id))
		case holder.StreamExit:
			recordExit(sessionExitOf(msg.ExitCode))
			return
		}
	}
}

func sessionExitOf(code int) string {
	if code == 0 {
		return wire.SessionExitClean
	}
	return wire.SessionExitCrashed
}

// savedSessionExit is the exit the holder saved before its socket went, for
// a child that exited before the watch connected; without one the holder
// died.
func savedSessionExit(dir string) string {
	data, err := os.ReadFile(filepath.Join(dir, holder.ExitCodeFile))
	if err != nil {
		return wire.SessionExitCrashed
	}
	code, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		return wire.SessionExitCrashed
	}
	return sessionExitOf(code)
}

// openSessionWatch waits for a just-started holder's socket, then opens its
// watch stream.
func (mg *Manager) openSessionWatch(dir string) (*holder.HolderWatch, error) {
	c, err := mg.dialNewHolder(dir)
	if errors.Is(err, errHolderExited) {
		return nil, errors.New("holder exited before its watch opened")
	}
	if err != nil {
		return nil, err
	}
	if !c.Supports(holder.OpWatch) {
		return nil, errors.New("holder does not serve watch")
	}
	return c.Watch()
}

var errHolderExited = errors.New("holder exited")

// dialNewHolder waits for a just-started holder's socket, until the holder
// saves an exit, holderDialTimeout passes or the server stops.
func (mg *Manager) dialNewHolder(dir string) (*holder.HolderClient, error) {
	deadline := time.Now().Add(holderDialTimeout)
	for {
		c, err := holder.DialHolder(dir)
		if err == nil {
			return c, nil
		}
		if _, statErr := os.Stat(filepath.Join(dir, holder.ExitCodeFile)); statErr == nil {
			return nil, errHolderExited
		}
		if time.Now().After(deadline) {
			return nil, err
		}
		select {
		case <-mg.Watches.Stop:
			return nil, err
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// recordHolderExit carries the holder's App Server loss marker into the chat,
// including when gx sees the exit after a restart.
func (mg *Manager) recordHolderExit(dir string, m *Meta, exit string) bool {
	if m.CodexAppServer && !m.Stopped && m.Status.State != wire.SessionExited {
		if _, err := os.Stat(filepath.Join(dir, holder.CodexAppLostFile)); err == nil {
			exit = wire.SessionExitCrashed
			if !slices.Contains(m.Notices, wire.SessionNoticeCodexAppLost) {
				m.Notices = append(m.Notices, wire.SessionNoticeCodexAppLost)
			}
		}
	}
	return mg.recordSessionExit(m, exit)
}

// recordSessionExit records the first exit seen and drops an untyped first
// prompt; a stopped session exits clean whatever the signal left as its code.
func (mg *Manager) recordSessionExit(m *Meta, exit string) bool {
	if m.Status.State == wire.SessionExited {
		return false
	}
	if m.Stopped {
		exit = wire.SessionExitClean
	} else {
		mg.raiseUnread(m)
		// A Done Design exiting cleanly is expected: no banner.
		if exit != wire.SessionExitClean || !alerting.DesignDone(mg.projects, m.IsDesign(), m.Ticket) {
			mg.Banners.Trigger(m.ID, sound.Done, "")
		}
	}
	mg.markExited(m, exit)
	m.FirstPrompt = "" // m.NextPrompt stays on purpose: it outlives the exit, a Restore holds it
	m.CodexTurnID = ""
	// The unknown-command card outlives the person's Stop so Resend works after a restart.
	if !m.Stopped || m.Actionable.Kind != wire.DeliveryUnknownCommand {
		m.Actionable = wire.SessionActionable{}
	}
	return true
}

// markExited moves m to Exited with exit, leaving Unread, FirstPrompt and
// Actionable as saved and firing nothing.
func (mg *Manager) markExited(m *Meta, exit string) {
	mg.Conv.SaveTotals(m.ConvSession(), m.ConversationID)
	mg.ForgetReleasedAsks(m.ID)
	m.Status, m.StatusChangedAt, m.Exit = wire.SessionStatus{State: wire.SessionExited}, time.Now(), exit
	m.AutoAdvanceWaiting = false
	m.RestoreCrashed = exit == wire.SessionExitCrashed && !m.RestoredAt.IsZero() && time.Since(m.RestoredAt) < chat.RestoreCrashWindow
	mg.recordClose(*m)
}

// recordClose keeps what an Exited plain chat was on its conversation record.
func (mg *Manager) recordClose(m Meta) {
	if m.IsPlainChat() {
		mg.Conv.Close(m.ConvSession(), m.CloseRecord())
	}
}

// raisesUnread reports whether a move from one live state to another needs
// the person: a finished turn, a block or a rate limit. Idle from Starting is
// the harness coming up, not a turn.
func raisesUnread(from, to string, cancelled bool) bool {
	if from == to {
		return false
	}
	switch to {
	case wire.SessionIdle:
		return !cancelled && from != wire.SessionStarting
	case wire.SessionBlocked, wire.SessionRateLimited:
		return true
	}
	return false
}

// raiseUnread sets m's Unread unless a focused TUI has it on screen.
func (mg *Manager) raiseUnread(m *Meta) {
	if !mg.Pages.focus.OnScreen(m.ID) {
		m.Unread.Unread = true
	}
}

// sessionWrite adapts a session verb to a POST handler. Refusals are results,
// so they answer 200.
func SessionWrite(do func(wire.SessionRequest) (wire.SessionResult, error)) http.HandlerFunc {
	return sessionWriteAs(nil, do)
}

func sessionWriteAs(check func(wire.SessionRequest) (wire.SessionResult, error), do func(wire.SessionRequest) (wire.SessionResult, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req wire.SessionRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if check != nil {
			res, err := check(req)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			if res.Refused {
				wire.WriteJSON(w, res)
				return
			}
		}
		res, err := do(req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		wire.WriteJSON(w, res)
	}
}

// watchCloser is a running watch. Close returns after it has stopped.
type watchCloser interface{ Close() }

// subagentWatches are the open subagent page watches, by the client that
// opened them.
type subagentWatches struct {
	mu sync.Mutex                           // never held over a watch's Close
	by map[string]map[[2]string]watchCloser // client -> (session, call)
	// closing holds, per client, one channel for each Close in progress on a
	// watch already taken out of by, so endClient can wait for those too.
	closing map[string]map[chan struct{}]struct{}
}

// put keeps w for the client, ending the watch it replaces.
func (s *subagentWatches) put(client string, key [2]string, w watchCloser) {
	s.mu.Lock()
	if s.by == nil {
		s.by = map[string]map[[2]string]watchCloser{}
	}
	if s.by[client] == nil {
		s.by[client] = map[[2]string]watchCloser{}
	}
	old := s.by[client][key]
	s.by[client][key] = w
	if old == nil {
		s.mu.Unlock()
		return
	}
	s.closeAndUnlock(client, old)
}

func (s *subagentWatches) end(client string, key [2]string) {
	s.mu.Lock()
	w := s.by[client][key]
	if w == nil {
		s.mu.Unlock()
		return
	}
	delete(s.by[client], key)
	s.closeAndUnlock(client, w)
}

// endClient ends every watch of a client with no event stream. It returns after
// all of them have stopped, also those another call is still closing.
func (s *subagentWatches) endClient(client string) {
	s.mu.Lock()
	pending := slices.Collect(maps.Keys(s.closing[client]))
	ws := slices.Collect(maps.Values(s.by[client]))
	delete(s.by, client)
	s.closeAndUnlock(client, ws...)
	for _, done := range pending {
		<-done
	}
}

// closeAndUnlock closes ws, which the caller took out of by while holding mu.
// It releases mu first, so no other client waits on the Close.
func (s *subagentWatches) closeAndUnlock(client string, ws ...watchCloser) {
	if len(ws) == 0 {
		s.mu.Unlock()
		return
	}
	done := make(chan struct{})
	if s.closing == nil {
		s.closing = map[string]map[chan struct{}]struct{}{}
	}
	if s.closing[client] == nil {
		s.closing[client] = map[chan struct{}]struct{}{}
	}
	s.closing[client][done] = struct{}{}
	s.mu.Unlock()
	for _, w := range ws {
		w.Close()
	}
	s.mu.Lock()
	delete(s.closing[client], done)
	if len(s.closing[client]) == 0 {
		delete(s.closing, client)
	}
	s.mu.Unlock()
	close(done)
}

// cardWatches are the session watches of the clients whose page shows a working
// card.
type cardWatches struct {
	mu sync.Mutex            // guards by and users, never held over a watch's start or end
	by map[string]*cardWatch // client
}

type cardWatch struct {
	users int // holders and waiters of mu

	mu      sync.Mutex // serializes one client's syncs; guards the fields below
	session string
	w       *chat.SubagentWatch // nil when the client has no watch
}

// lock returns the client's entry, locked. release unlocks it and drops an
// entry with no watch that nobody else waits for.
func (s *cardWatches) lock(client string) (c *cardWatch, release func()) {
	s.mu.Lock()
	if s.by == nil {
		s.by = map[string]*cardWatch{}
	}
	c = s.by[client]
	if c == nil {
		c = &cardWatch{}
		s.by[client] = c
	}
	c.users++
	s.mu.Unlock()
	c.mu.Lock()
	return c, func() {
		defer c.mu.Unlock()
		s.mu.Lock()
		defer s.mu.Unlock()
		c.users--
		if c.users == 0 && c.w == nil {
			delete(s.by, client)
		}
	}
}

// PageWatches follows what the clients' pages show: their focus reports, and
// the watches of the working cards and subagent pages open in the web.
type PageWatches struct {
	mg              *Manager
	focus           *FocusReports
	subagentWatches subagentWatches
	cardWatches     cardWatches
}

// endClient ends the watches of a client whose event stream closed.
func (p *PageWatches) endClient(client string) {
	p.subagentWatches.endClient(client)
	p.syncCardWatch(client)
}

// syncCardWatch starts or stops the client's session watch to match its latest
// focus report. It reads the report under the client's lock, so two quick
// reports cannot leave a stale watch.
func (p *PageWatches) syncCardWatch(client string) {
	mg := p.mg
	c, release := p.cardWatches.lock(client)
	defer release()
	session, watching := p.focus.WatchedSession(client)
	if c.w != nil {
		if watching && c.session == session {
			return
		}
		c.w.Close()
		c.w = nil
	}
	if !watching {
		return
	}
	dir, _, res, err := mg.SessionDir(session)
	if res.Refused || err != nil {
		return
	}
	c.session, c.w = session, chat.WatchSession(mg.chat, session, dir, func() {
		mg.events.PublishEvent(wire.Event{Type: wire.EventSessionSubagentChanged, Address: session, Client: client})
	})
}

// subagentWatchWriteWeb opens or ends the watch of one subagent page.
func (p *PageWatches) subagentWatchWriteWeb(w http.ResponseWriter, r *http.Request) {
	var req subagent.WatchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	wire.WriteJSON(w, p.openSubagentWatch(req))
}

func (p *PageWatches) openSubagentWatch(req subagent.WatchRequest) wire.SessionResult {
	if req.Client == "" || req.Session == "" || req.CallID == "" {
		return Refusal(wire.ReasonSessionBadRequest, "a subagent watch needs a client, a session and a call")
	}
	mg := p.mg
	key := [2]string{req.Session, req.CallID}
	if req.Closed {
		p.subagentWatches.end(req.Client, key)
		return wire.SessionResult{}
	}
	dir, _, res, err := mg.SessionDir(req.Session)
	if res.Refused || err != nil {
		return res
	}
	if !p.focus.Connected(req.Client) {
		// Disconnect marks the client gone before it ends its watches, and this
		// refusal promises that none still runs.
		p.subagentWatches.endClient(req.Client)
		return Refusal(wire.ReasonSubagentWatchUnknownClient, "client "+req.Client+" has no open event stream")
	}
	watch, known := chat.WatchSubagent(mg.chat, req.Session, dir, req.CallID, func() {
		mg.events.PublishEvent(wire.Event{Type: wire.EventSessionSubagentChanged, Address: req.Session, Call: req.CallID, Client: req.Client})
	})
	if !known {
		return Refusal(wire.ReasonUnknownSubagent, "the session has no subagent call "+req.CallID)
	}
	if watch == nil {
		p.subagentWatches.end(req.Client, key)
		return wire.SessionResult{}
	}
	p.subagentWatches.put(req.Client, key, watch)
	// The stream may have closed while the watch started.
	if !p.focus.Connected(req.Client) {
		p.subagentWatches.endClient(req.Client)
	}
	return wire.SessionResult{}
}

// unreadSound is the sound of an Unread raised by a move to state.
func unreadSound(state string) sound.Name {
	if state == wire.SessionBlocked {
		return sound.Attention
	}
	return sound.Done
}
