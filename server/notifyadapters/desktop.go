// Package notifyadapters holds the Desktop and Web toast channels of the
// notification router, and the gates every server channel shares.
package notifyadapters

import (
	"context"
	"log/slog"
	"slices"
	"time"

	"github.com/elentok/gx/osnotify"
	"github.com/elentok/gx/ralphloop/notify"
	"github.com/elentok/gx/server/broker"
	"github.com/elentok/gx/server/settings"
	"github.com/elentok/gx/server/webpush"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/sound"
)

// Deps is what the channels read from the server. A nil Deps blocks every send.
type Deps struct {
	Settings *settings.Holder
	// Quiet reports a Rest period.
	Quiet         func() bool
	Player        sound.Player
	Notifier      osnotify.Notifier
	GateStatePath string
	BreakerClear  time.Duration
	BreakerNow    func() time.Time
	Events        *broker.Broker
	Log           *slog.Logger
	// WebURL is the web listener's base URL, "" when it is off.
	WebURL func() string
}

// Desktop is the Desktop channel of the router. The switch is a decorator of
// the server's notifier and player (so system banners obey it too); the adapter
// applies the kind list and the Agents settings. It reads the live settings on
// every call, so a reload applies to the next send. Deps is set once the Server
// exists.
type Desktop struct{ Deps *Deps }

func (d *Desktop) Show(n notify.DesktopNote) {
	if !d.Deps.ChannelAllows(notify.ChannelDesktop, n.Kind, n.System) {
		return
	}
	cur := d.Deps.Settings.Load()
	note := osnotify.Notification{Title: n.Title, Body: n.Body, Group: n.Group, Activate: n.Activate, Execute: n.Execute, Link: n.Link}
	if !n.Session {
		path := n.Target.Path()
		note.Body = webpush.CutBody(n.Body, webpush.BodyChars)
		note.Group = "gx-" + n.Kind + ":" + path
		if base := d.Deps.WebURL(); base != "" {
			note.Link = base + "/#" + path
		}
	}
	// The Agents banner setting applies to session banners only.
	banner := !n.Session || cur.AgentsBanners
	playSound := n.Session && n.Sound != "" && cur.AgentsSounds.Enabled
	if !(banner || playSound) || d.Deps.Quiet() {
		return
	}
	// The banner and its sound are one send, and the cap is the last gate.
	d.Deps.Capped(notify.ChannelDesktop, func() {
		d.notify(osnotify.Notification{Title: "gx: Desktop paused", Body: d.Deps.BreakerNotice("Desktop"), Group: "gx-desktop-breaker"})
	}, func() {
		if banner {
			d.notify(note)
		}
		if playSound {
			d.Deps.Player.Play(context.Background(), cur.AgentsSounds, n.Sound)
		}
	})
}

func (d *Desktop) notify(note osnotify.Notification) {
	if err := d.Deps.Notifier.Notify(context.Background(), note); err != nil {
		d.Deps.Log.Warn("desktop banner", "title", note.Title, "error", err)
	}
}

func (d *Desktop) Preflight(kind string, system bool) string {
	return d.Deps.Preflight(notify.ChannelDesktop, kind, system)
}

// ChannelAllows is the adapters' gate: switch and kind list through
// NotifyChannel.Allows, and false for a nil Deps or nil settings.
func (d *Deps) ChannelAllows(name, kind string, system bool) bool {
	if d == nil {
		return false
	}
	ch, ok := ChannelFrom(d.Settings, name)
	return ok && ch.Allows(kind, system)
}

// Preflight is what the channel would do with a note of kind now, in the router's
// order: switch, kind list, breaker. It counts no attempt.
func (d *Deps) Preflight(name, kind string, system bool) string {
	if d == nil {
		return notify.OutcomeUnconfigured
	}
	ch, ok := ChannelFrom(d.Settings, name)
	if !ok {
		return notify.OutcomeUnconfigured
	}
	switch {
	case !ch.Enabled:
		return notify.OutcomeOff
	case !ch.Allows(kind, system):
		return notify.OutcomeUnchecked
	}
	if state, err := notify.LoadNotificationState(d.GateStatePath); err == nil && state.Transports[name].ChannelTripped(d.breakerNow(), d.BreakerClear) {
		return notify.OutcomeTripped
	}
	return notify.OutcomeSent
}

// Capped counts one attempt on a channel against the shared state file, as the
// last gate. It runs notice on the call that trips the breaker (that call is
// dropped too) and send when the attempt goes out.
func (d *Deps) Capped(channel string, notice, send func()) {
	ok, trip := notify.ChannelCap(d.GateStatePath, channel, d.breakerNow(), d.BreakerClear)
	if trip {
		notice()
	}
	if ok {
		send()
	}
}

func (d *Deps) breakerNow() time.Time {
	if d.BreakerNow != nil {
		return d.BreakerNow()
	}
	return time.Now()
}

// BreakerNotice is the body of the notice that a channel tripped its breaker.
func (d *Deps) BreakerNotice(channel string) string {
	clear := d.BreakerClear
	if clear == 0 {
		clear = notify.DefaultChannelBreakerClear
	}
	return channel + " sent too many notifications in a minute, so gx stops it until it has been quiet for " + clear.String() + "."
}

// WebToast is the Web toast channel of the router: the switch and the kind list
// apply here. Nothing is stored, so a page that is not open misses the toast.
// Deps is set once the Server exists.
type WebToast struct{ Deps *Deps }

func (w *WebToast) Show(n notify.WebToastNote) {
	if !w.Deps.ChannelAllows(notify.ChannelWebToast, n.Kind, n.System) {
		return
	}
	w.Deps.Capped(notify.ChannelWebToast, func() {
		w.Deps.Events.PublishEvent(wire.Event{Type: wire.EventNotificationToast, Title: "gx: Web toast paused", Body: w.Deps.BreakerNotice("Web toast"), Path: "/"})
	}, func() {
		w.Deps.Events.PublishEvent(wire.Event{Type: wire.EventNotificationToast, Title: n.Title, Body: n.Body, Path: n.Target.Path()})
	})
}

func (w *WebToast) Preflight(kind string, system bool) string {
	return w.Deps.Preflight(notify.ChannelWebToast, kind, system)
}

// ChannelFrom is the one nil-settings rule: no loaded settings, or an id that is
// not a channel, gives no channel, and every caller then blocks the send.
func ChannelFrom(h *settings.Holder, id string) (settings.NotifyChannel, bool) {
	if h == nil {
		return settings.NotifyChannel{}, false
	}
	cur := h.Load()
	if cur == nil {
		return settings.NotifyChannel{}, false
	}
	return cur.NotifyChannels.ByID(id)
}

// ChatPolicy answers the router from the live settings on every call, so a
// reload applies to the next send. It is a pointer in ServerChatConfig so the
// config stays comparable; Settings is set once the Server exists.
type ChatPolicy struct{ Settings *settings.Holder }

func (p *ChatPolicy) ChannelOn(name string) bool {
	c, ok := ChannelFrom(p.Settings, name)
	return ok && c.Enabled
}

func (p *ChatPolicy) KindChecked(name, id string) bool {
	c, ok := ChannelFrom(p.Settings, name)
	return ok && slices.Contains(c.KindIDs(), id)
}
