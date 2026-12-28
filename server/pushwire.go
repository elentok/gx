package server

import (
	"net/http"
	"time"

	"github.com/elentok/gx/ralphloop/notify"
	"github.com/elentok/gx/server/notifyadapters"
	"github.com/elentok/gx/server/webauth"
	"github.com/elentok/gx/server/webpush"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets/schema"
)

const pushClientTimeout = 15 * time.Second

// badgeCount is the app icon badge: Actionable sessions plus Paused tickets.
func badgeCount(sessions []wire.SessionInfo, ts []wire.TicketInfo) int {
	n := 0
	for _, s := range sessions {
		if s.IsActionable() {
			n++
		}
	}
	for _, t := range ts {
		if t.EpicIsMap {
			continue
		}
		switch t.Status {
		case string(schema.StatusPaused), string(schema.StatusLegacyAnswer), string(schema.StatusLegacyRepair):
			n++
		}
	}
	return n
}

// newChannelDeps is what every notification channel reads from s. New sets the
// Player again once it has wrapped it.
func newChannelDeps(s *Server) *notifyadapters.Deps {
	return &notifyadapters.Deps{
		Settings: &s.settings, Quiet: s.rest.Quiet, Player: s.cfg.Player, Notifier: s.cfg.Notifier,
		GateStatePath: s.cfg.Chat.GateStatePath, BreakerClear: s.cfg.ChannelBreakerClear, BreakerNow: s.cfg.ChannelBreakerNow,
		Events: s.events, Log: s.log, WebURL: s.WebURL,
	}
}

// pushSwitchOn is the server-wide Push switch. The kind list does not apply to
// it: the badge and the routes ask only this.
func pushSwitchOn(s *Server) bool {
	ch, ok := notifyadapters.ChannelFrom(&s.settings, notify.ChannelPush)
	return ok && ch.Enabled
}

// pushContact is the contact email the push service requires, "" when unset or
// when no settings are loaded.
func pushContact(s *Server) string {
	cur := s.settings.Load()
	if cur == nil {
		return ""
	}
	return cur.WebPushContact
}

// liveBadge counts the badge from live state, 0 while the Push switch is off.
// The push sender calls it, and the snapshot handler calls badgeCount on the
// lists it already holds.
func liveBadge(s *Server) int {
	if !pushSwitchOn(s) {
		return 0
	}
	sessions, _ := s.queue.ListSessionsWithQueue()
	return badgeCount(sessions, s.idx.Snapshot().Tickets)
}

// newPush builds the dispatcher. It is called before the Manager, Writer and
// Recovery, which all hold s.push; the web listener binds later, so the
// subscription adapter reads the gate through s each time.
func newPush(s *Server, quiet func() bool) *webpush.Dispatcher {
	client := s.cfg.PushHTTPClient
	if client == nil {
		client = &http.Client{Timeout: pushClientTimeout}
	}
	sender := &webpush.Sender{
		Client:  client,
		Keys:    s.vapid,
		Contact: func() string { return s.settings.Load().WebPushContact },
		Quiet:   quiet,
	}
	return &webpush.Dispatcher{
		Subs:  pushSubs{s},
		Send:  sender.Send,
		Badge: func() int { return liveBadge(s) },
		On:    func() bool { return pushSwitchOn(s) },
		Cap: func(notice, send func()) {
			if quiet() { // the sender drops it; a Rest period adds no attempt
				send()
				return
			}
			s.channels.Capped(notify.ChannelPush, notice, send)
		},
		Notice: webpush.Event{Title: "gx: Push paused", Body: s.channels.BreakerNotice("Push"), Path: "/", Tag: "notice:push-breaker"},
		Merge:  s.cfg.PushMergeDelay,
		Log:    s.log,
	}
}

// pushAdapter is the Push channel of the router: the switch and the kind list
// apply here, the dispatcher then checks the switch again after its merge hold.
// s is set once the Server exists.
type pushAdapter struct{ s *Server }

func (p *pushAdapter) Send(n notify.PushNote) {
	if p.s == nil {
		return
	}
	if !p.s.channels.ChannelAllows(notify.ChannelPush, n.Kind, n.System) || pushContact(p.s) == "" {
		return
	}
	// A visible tab shows the toast, so the push would only repeat it.
	if p.s.focus != nil && p.s.focus.AnyWebVisible() && p.s.channels.ChannelAllows(notify.ChannelWebToast, n.Kind, n.System) {
		return
	}
	tag := n.Tag
	if tag == "" {
		tag = n.Target.Tag(n.Kind)
	}
	send := sessionPush(p.s)
	if n.Merged {
		send = bannerPush(p.s)
	}
	send.SendPush(n.Title, n.Body, n.Target.Path(), tag, n.Urgent)
}

// Preflight is what the channel would do with a note of kind now.
func (p *pushAdapter) Preflight(kind string, system bool) string {
	if p.s == nil || pushContact(p.s) == "" {
		return notify.OutcomeUnconfigured
	}
	return p.s.channels.Preflight(notify.ChannelPush, kind, system)
}

// pushService is the push routes' view of the server. The routes run only
// behind the web login, so the gate exists by then.
func pushService(s *Server) *webpush.Service {
	return &webpush.Service{
		Store:      s.web.Gate(),
		Dispatcher: s.push,
		Contact:    func() string { return s.settings.Load().WebPushContact },
		On:         func() bool { return pushSwitchOn(s) },
		PublicKey:  s.vapid.Public,

		AllowHTTPEndpoints: s.cfg.PushAllowHTTPEndpoints,
	}
}

// pushSubs adapts the web login gate, which exists only while the web listener is bound.
type pushSubs struct{ s *Server }

func (p pushSubs) gate() *webauth.Gate {
	if p.s.web == nil {
		return nil
	}
	return p.s.web.Gate()
}

func (p pushSubs) PushTargets() []webauth.PushTarget {
	if g := p.gate(); g != nil {
		return g.PushTargets()
	}
	return nil
}

func (p pushSubs) PushSubscriptionOf(loginID string) (webauth.PushSubscription, bool) {
	if g := p.gate(); g != nil {
		return g.PushSubscriptionOf(loginID)
	}
	return webauth.PushSubscription{}, false
}

func (p pushSubs) DeletePushSubscriptionIfEndpoint(loginID, endpoint string) error {
	if g := p.gate(); g != nil {
		return g.DeletePushSubscriptionIfEndpoint(loginID, endpoint)
	}
	return nil
}
