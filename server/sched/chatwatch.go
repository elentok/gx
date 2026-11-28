package sched

import (
	"errors"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
)

// BlockWatchPoll bounds each Wait of watchBlocked. A short poll would
// cost an idle server a Wait per tick.
const BlockWatchPoll = 30 * time.Second

// WatchChat publishes the changes of the agent of the ticket at addr until the
// run ends, replacing the ticket's earlier watch. It outlives the settle wait: a
// run that waits for a person can still block and unblock. The settle wait never
// returns on a block (a blocked iteration stays running), and the permission
// card is read only when a page fetches, so without this an open page never
// shows the prompt.
func (l *Launcher) WatchChat(r agentrunner.Runner, sess agentrunner.Session, addr string) {
	replaced := make(chan struct{})
	if old, ok := l.chatWatches.Swap(addr, replaced); ok {
		close(old.(chan struct{}))
	}
	// A change between two watches would otherwise be lost.
	l.Events.Publish(wire.EventSessionChanged, queue.AgentID(addr))
	// A block that ended while no watch ran must not hide the next one from the
	// report.
	if st, err := r.Status(sess); err == nil && st.State != agentrunner.StateBlocked {
		l.Blocks.Note(queue.AgentID(addr), false)
	}
	over := make(chan struct{})
	go l.watchDialog(r, sess, addr, replaced, over)
	go func() {
		defer close(over)
		l.watchBlocked(r, sess, addr, replaced)
	}()
}

// watchDialog publishes the agent's chat each time the dialog on its screen
// changes. Claude can report Blocked before it draws the dialog, and the
// server's session watch does not cover Queue agents.
func (l *Launcher) watchDialog(r agentrunner.Runner, sess agentrunner.Session, addr string, replaced, over <-chan struct{}) {
	w, ok := r.(agentrunner.DialogWatcher)
	if !ok {
		return
	}
	changes, stop, err := w.DialogChanges(sess)
	if err != nil {
		l.Log.Warn("watch dialog", "ticket", addr, "err", err)
		return
	}
	defer stop()
	for {
		select {
		case <-replaced:
			return
		case <-over:
			return
		case <-changes:
			l.Events.Publish(wire.EventSessionChanged, queue.AgentID(addr))
		}
	}
}

// watchBlocked publishes a ticket and chat change each time the agent enters or
// leaves a blocked state, until it is replaced, the run is no longer tracked or
// the session ends.
func (l *Launcher) watchBlocked(r agentrunner.Runner, sess agentrunner.Session, addr string, replaced <-chan struct{}) {
	blocked := false
	for {
		until := []agentrunner.State{agentrunner.StateBlocked}
		if blocked {
			until = []agentrunner.State{agentrunner.StateWorking, agentrunner.StateIdle, agentrunner.StateDone}
		}
		_, err := r.Wait(sess, until, BlockWatchPoll)
		select {
		case <-replaced:
			return
		default:
		}
		timedOut := errors.Is(err, agentrunner.ErrTimeout)
		if err != nil && !timedOut {
			l.Blocks.Note(queue.AgentID(addr), false)
			return
		}
		if !timedOut {
			blocked = !blocked
			l.Events.Publish(wire.EventTicketChanged, addr)
			l.Events.Publish(wire.EventSessionChanged, queue.AgentID(addr))
			l.Blocks.Note(queue.AgentID(addr), blocked)
		}
		if _, ok := l.Registry.Tracked(addr); !ok {
			l.Blocks.Note(queue.AgentID(addr), false)
			return
		}
	}
}
