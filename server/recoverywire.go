package server

import (
	"github.com/elentok/gx/server/queue"
	srvrecovery "github.com/elentok/gx/server/recovery"
	"github.com/elentok/gx/server/ticketwrite"
)

// newRecovery needs s.writer and s.claudeLogin built; the pause hold and
// settings are the server's own, which it also reads.
func newRecovery(s *Server) *srvrecovery.Recovery {
	return srvrecovery.New(srvrecovery.Deps{
		Log: s.log, Settings: &s.settings, Projects: s.projects, Migrator: s.migrator,
		Index: s.idx, Queue: s.queue, Events: s.events, Guards: s.guards, Registry: s.registry,
		Harness: s.harness, Chat: s.chat, Writer: s.writer, Hold: &s.pauseHold,
		CompactRewaitTimeout: s.cfg.CompactRewaitTimeout, Host: recoveryHost{s},
		BetweenArchives: betweenArchives(s), ClaudeLogin: s.claudeLogin,
	})
}

// recoveryHost is recovery.Host.
type recoveryHost struct{ s *Server }

func (h recoveryHost) LiveIteration(address string) (ticketwrite.LiveIter, bool) {
	return h.s.scheduler.LiveIteration(address)
}

// Requeued replays the failures recovery skipped while root was removed. It
// starts a goroutine and returns, as a synchronous investigation queues its child
// and would wait on the queue lock the caller may hold. An epic-level failure is
// not replayed: the scheduler detects the deadlock again.
func (h recoveryHost) Requeued(root queue.RootRef) {
	h.s.guards.GoSettle(func() {
		if h.s.recovery.Replay(root) {
			h.s.scheduler.ForgetDeadlock(root)
		}
		h.s.guards.Kick()
	})
}

// EnsureDraftEpic is queue.Host's.
func (s *Server) EnsureDraftEpic(epicPath string) error { return srvrecovery.EnsureDraftEpic(epicPath) }
