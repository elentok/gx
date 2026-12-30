package servertest

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/osnotify"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/settings"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/sound"
	"github.com/elentok/gx/testutil/agentfake"
)

// WithAlerts turns the agent banners and sounds on or off.
func WithAlerts(banners, sounds bool) func(*server.Config) {
	return func(c *server.Config) {
		c.Settings.AgentsBanners = banners
		c.Settings.AgentsSounds.Enabled = sounds
	}
}

// WithChannel sets one notification channel's switch and kind list. channel is
// "desktop", "web-toast", "telegram", "slack" or "push". A nil kinds keeps the
// harness's list for that channel; an empty non-nil list checks no kind.
func WithChannel(channel string, on bool, kinds []string) func(*server.Config) {
	return func(c *server.Config) {
		n := &c.Settings.NotifyChannels
		var ch *settings.NotifyChannel
		switch channel {
		case "desktop":
			ch = &n.Desktop
		case "web-toast":
			ch = &n.WebToast
		case "telegram":
			ch = &n.Telegram
		case "slack":
			ch = &n.Slack
		case "push":
			ch = &n.Push
			if c.Settings.WebPushContact == "" {
				c.Settings.WebPushContact = "me@example.com" // Push needs a contact email
			}
		default:
			panic("servertest.WithChannel: unknown channel " + channel)
		}
		ch.Enabled = on
		if kinds != nil {
			ch.Kinds = kinds
		}
	}
}

// WithMentalHealth sets the Mental health settings.
func WithMentalHealth(m config.MentalHealthConfig) func(*server.Config) {
	return func(c *server.Config) { c.Settings.MentalHealth = m }
}

// RestClock is a fake clock for the Rest engine. It is safe for concurrent use.
type RestClock struct {
	mu   sync.Mutex
	t    time.Time
	next time.Duration
}

// NewRestClock starts the clock at t.
func NewRestClock(t time.Time) *RestClock { return &RestClock{t: t} }

// Now is the clock's time.
func (c *RestClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.t
	c.t, c.next = c.t.Add(c.next), 0
	return now
}

// AdvanceAfterNextRead moves the clock forward by d once Now has been read one
// more time, as real time does between two reads.
func (c *RestClock) AdvanceAfterNextRead(d time.Duration) {
	c.mu.Lock()
	c.next = d
	c.mu.Unlock()
}

// Advance moves the clock forward by d. It does not tick the engine; use
// Harness.AdvanceRest for that.
func (c *RestClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

// AdvanceRest moves clock forward by d, then runs one Rest tick without waiting.
func (h *Harness) AdvanceRest(clock *RestClock, d time.Duration) {
	clock.Advance(d)
	_, _ = h.Server.Rest().Tick()
}

// WithRestClock gives the Rest engine the fake clock.
func WithRestClock(c *RestClock) func(*server.Config) {
	return func(cfg *server.Config) { cfg.RestClock = c.Now }
}

// StartBannerSession starts a fake session named fix-build with banners and
// sounds on, and brings it to Working.
func StartBannerSession(t *testing.T, opts ...func(*server.Config)) (*Harness, context.Context, <-chan wire.Event, string, string) {
	t.Helper()
	h, ctx, evs, id, conv := StartFakeSessionWith(t, wire.CreateSessionRequest{Name: "fix-build"}, append([]func(*server.Config){WithAlerts(true, true)}, opts...)...)
	Reach(ctx, t, h, evs, id, conv, agentfake.Control{State: "working"}, wire.SessionWorking)
	return h, ctx, evs, id, conv
}

// Reach reports c to the fake agent and waits for the session to reach state.
func Reach(ctx context.Context, t *testing.T, h *Harness, evs <-chan wire.Event, id, conv string, c agentfake.Control, state string) {
	t.Helper()
	Report(t, conv, c)
	WaitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Status.State == state })
}

// WaitAlerts waits past the banner delay and returns what was sent.
func WaitAlerts(h *Harness, want int) ([]osnotify.Notification, []sound.Name) {
	Poll(3*SessionBannerDelay, func() bool {
		return len(h.Banners.Sent()) >= want && len(h.Sounds.Played()) >= want
	})
	if want == 0 {
		time.Sleep(2 * SessionBannerDelay) // negative wait: an alert would fire within the banner delay
	}
	return h.Banners.Sent(), h.Sounds.Played()
}

// OpenTUI opens a flushed event stream as client, returning its close.
func OpenTUI(ctx context.Context, t *testing.T, h *Harness, client string) context.CancelFunc {
	t.Helper()
	tuiCtx, drop := context.WithCancel(ctx)
	t.Cleanup(drop)
	evs, err := h.Client.EventsAs(tuiCtx, 0, client)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for range evs {
		}
	}()
	return drop
}

// ReportFocus sends a focus report and fails on a refusal.
func ReportFocus(ctx context.Context, t *testing.T, h *Harness, r wire.FocusReport) {
	t.Helper()
	res, err := h.Client.Sessions.ReportFocus(ctx, r)
	if err != nil || res.Refused {
		t.Fatalf("report focus = %+v, %v", res, err)
	}
}

// IdleWithAction brings the session Idle and raises an Actionable carrying
// action.
func IdleWithAction(ctx context.Context, t *testing.T, h *Harness, evs <-chan wire.Event, id, conv string, action ...string) {
	t.Helper()
	Report(t, conv, agentfake.Control{State: "idle"})
	WaitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionIdle })
	res, err := h.Client.Sessions.MarkActionable(ctx, wire.MarkActionableRequest{ID: id, Reason: "ready", Action: action})
	if err != nil || res.Refused {
		t.Fatalf("mark actionable = %+v, %v", res, err)
	}
}

// ScreenHas reports whether the holder's screen shows text.
func ScreenHas(t testing.TB, c *holder.HolderClient, text string) bool {
	t.Helper()
	rows, _, err := c.Screen(0)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Contains(strings.Join(rows, "\n"), text)
}

// WaitForScreen waits for the holder's screen to show text.
func WaitForScreen(t *testing.T, c *holder.HolderClient, text string) {
	t.Helper()
	waitForScreen(t, c, text, 10*time.Second)
}

func waitForScreen(t testing.TB, c *holder.HolderClient, text string, timeout time.Duration) {
	t.Helper()
	if !Poll(timeout, func() bool { return ScreenHas(t, c, text) }) {
		t.Fatalf("timed out waiting for the screen to show %q\n%s", text, screenDump(c))
	}
}
