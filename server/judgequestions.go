package server

import (
	"fmt"
	"sync"

	"github.com/elentok/gx/ralphloop/notify"
	"github.com/elentok/gx/server/judges"
	"github.com/elentok/gx/tickets"
)

// judgeQuestions sends one grouped notice while Judge questions wait. The latch
// is read from the asking follow-ups on each rescan, so a question that ends in
// any way (answered, closed, moved) releases it. The first rescan of a run only
// seeds the latch: a restart must not announce the questions already waiting,
// and a notice may be lost, never doubled.
type judgeQuestions struct {
	mu      sync.Mutex
	seeded  bool
	waiting bool
}

// scanJudgeQuestions is a rescan step.
func (s *Server) scanJudgeQuestions() {
	var asking []judges.Asking
	for dir, epics := range s.idx.Loaded() {
		asking = append(asking, judges.AskingIn(tickets.ProjectName(dir), epics)...)
	}
	q := &s.judgeQuestions
	q.mu.Lock()
	notice := q.seeded && !q.waiting && len(asking) > 0
	q.seeded, q.waiting = true, len(asking) > 0
	q.mu.Unlock()
	if !notice {
		return
	}
	detail := asking[0].Question
	if len(asking) > 1 {
		detail = fmt.Sprintf("%d questions wait for you.", len(asking))
	}
	s.chat.Notice(notify.ServerNotice{
		Kind: notify.NoticeJudgeQuestion, Emoji: "❓", Title: "a Judge asks a question", Detail: detail,
		Target: notify.Target{FollowUps: true},
	})
}
