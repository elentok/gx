package claudelogin_test

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/claudelogin"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/claudefake"
)

// restRig is a server with a Bedtime, a fake Rest clock at noon and every
// channel on.
type restRig struct {
	h     *servertest.Harness
	fake  *claudefake.Fake
	clock *servertest.RestClock
	chats func() string

	mu     sync.Mutex
	toasts []notice
}

func startRest(t *testing.T, opts ...func(*server.Config)) *restRig {
	t.Helper()
	mh := config.DefaultMentalHealthConfig()
	mh.Enabled = true
	mh.Bedtime.Enabled = true
	mh.Bedtime.Start, mh.Bedtime.End = "22:00", "06:00"
	r := &restRig{fake: claudefake.New(t), clock: servertest.NewRestClock(time.Date(2026, 1, 5, 12, 0, 0, 0, time.Local))}
	chats, slack, telegram := withChats(t)
	r.chats = func() string { return slackText(slack) + "\n" + telegram.all() }
	r.h = start(t, r.fake, append([]func(*server.Config){onChannels, chats, servertest.WithMentalHealth(mh),
		servertest.WithRestClock(r.clock), func(c *server.Config) { c.WebAddr = "127.0.0.1:0" }}, opts...)...)
	waitState(t, r.h, claudelogin.StateLoggedIn)
	r.watchToasts(t)
	return r
}

// watchToasts records the login toasts of the running server. The web toast has
// no quiet check of its own, so it shows what the login sent during a rest.
func (r *restRig) watchToasts(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	evs := events(ctx, t, r.h)
	go func() {
		for ev := range evs {
			if ev.Type == wire.EventNotificationToast && ev.Path == loginPage {
				r.mu.Lock()
				r.toasts = append(r.toasts, notice{ev.Title, ev.Body})
				r.mu.Unlock()
			}
		}
	}()
}

func (r *restRig) sentToasts() []notice {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.toasts)
}

// bedtime moves the clock from noon into the Rest period.
func (r *restRig) bedtime() { r.h.AdvanceRest(r.clock, 11*time.Hour) }

// morning moves the clock past the Rest period's end.
func (r *restRig) morning() { r.h.AdvanceRest(r.clock, 8*time.Hour) }

// settle changes the login and waits until gx has acted on the new state.
func (r *restRig) settle(t *testing.T, change func(), want claudelogin.State) {
	t.Helper()
	change()
	waitState(t, r.h, want)
	waitChecks(t, r.fake, 3)
}

func (r *restRig) logOut(t *testing.T) {
	t.Helper()
	r.settle(t, func() { logOut(r.fake, claudefake.APILoggedOut) }, claudelogin.StateLoggedOut)
}

func (r *restRig) lock(t *testing.T) {
	t.Helper()
	r.settle(t, func() { r.fake.Update(lock) }, claudelogin.StateLocked)
}

func (r *restRig) logIn(t *testing.T) {
	t.Helper()
	r.settle(t, func() { logIn(r.fake) }, claudelogin.StateLoggedIn)
}

// wantSent waits for exactly want, as toasts and as banners, and lets some
// checks pass so that a repeat would show.
func (r *restRig) wantSent(t *testing.T, want ...notice) {
	t.Helper()
	servertest.WaitState(t, wait, "the login toasts", func() (bool, string) {
		got := r.sentToasts()
		return len(got) >= len(want), strings.Join(titles(got), ", ")
	})
	waitNotices(t, r.h, want...)
	waitChecks(t, r.fake, 3)
	if got := r.sentToasts(); !slices.Equal(got, want) {
		t.Fatalf("toasts = %+v, want %+v", got, want)
	}
	if got := loginNotices(r.h); !slices.Equal(got, want) {
		t.Fatalf("banners = %+v, want %+v", got, want)
	}
}

// Large: a rest could leak a notice to a channel or send a stale one at its end, which needs the live timer and server.
func TestClaudeLoginNotifyRestSendsTheCurrentNoticeAtItsEnd(t *testing.T) {
	for name, tc := range map[string]struct {
		before, during func(*restRig, *testing.T)
		sentBefore     []notice
		atEnd          notice
	}{
		"logout": {during: (*restRig).logOut, atEnd: loggedOutNotice},
		"lock":   {during: (*restRig).lock, atEnd: lockedNotice},
		"changed cause": {
			during: func(r *restRig, t *testing.T) { r.logOut(t); r.lock(t) },
			atEnd:  lockedNotice,
		},
		"restore": {
			before: (*restRig).lock, sentBefore: []notice{lockedNotice},
			during: (*restRig).logIn, atEnd: restoredNotice,
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := startRest(t)
			if tc.before != nil {
				tc.before(r, t)
				r.wantSent(t, tc.sentBefore...)
			}
			pushesBefore := len(r.h.Pushes.Sent())

			r.bedtime()
			tc.during(r, t)
			if got := r.sentToasts(); !slices.Equal(got, tc.sentBefore) {
				t.Fatalf("toasts during the rest = %+v, want %+v", got, tc.sentBefore)
			}
			if got := loginNotices(r.h); !slices.Equal(got, tc.sentBefore) {
				t.Fatalf("banners during the rest = %+v, want %+v", got, tc.sentBefore)
			}
			if got := len(r.h.Pushes.Sent()); got != pushesBefore {
				t.Fatalf("pushes during the rest = %+v", r.h.Pushes.Sent()[pushesBefore:])
			}
			if got := r.chats(); strings.Contains(got, tc.atEnd.body) {
				t.Fatalf("chats during the rest:\n%s", got)
			}

			r.morning()
			r.wantSent(t, append(slices.Clone(tc.sentBefore), tc.atEnd)...)
			servertest.WaitState(t, wait, "the chats", func() (bool, string) {
				got := r.chats()
				return strings.Contains(got, tc.atEnd.body), got
			})
		})
	}
}

// Large: a problem that ended inside a rest could still be announced afterwards, which needs the live loop and rest timer.
func TestClaudeLoginNotifyRestHidesAProblemThatEndedInIt(t *testing.T) {
	r := startRest(t)
	r.bedtime()
	r.lock(t)
	r.logIn(t)
	r.morning()

	// The next notice comes alone: neither the lock nor its end was sent.
	r.logOut(t)
	r.wantSent(t, loggedOutNotice)
}

// Large: a restart could lose a held notice or send it during the rest, which needs a real server restart.
func TestClaudeLoginNotifyRestHeldNoticeSurvivesARestart(t *testing.T) {
	r := startRest(t)
	r.bedtime()
	r.lock(t)
	r.h.Restart(t)
	r.watchToasts(t)
	waitChecks(t, r.fake, 3)
	if got := r.sentToasts(); len(got) != 0 {
		t.Fatalf("toasts during the rest = %+v", got)
	}

	r.morning()
	r.wantSent(t, lockedNotice)
}

// Large: a rest that ended while the server was down could drop or repeat its notice, which needs a real server restart.
func TestClaudeLoginNotifyRestThatEndedWhileTheServerWasDown(t *testing.T) {
	r := startRest(t)
	r.bedtime()
	r.lock(t)
	if got := r.sentToasts(); len(got) != 0 {
		t.Fatalf("toasts during the rest = %+v", got)
	}
	r.h.RestartAfter(t, func() { r.clock.Advance(8 * time.Hour) })

	waitNotices(t, r.h, lockedNotice)
	waitChecks(t, r.fake, 3)
	if got := loginNotices(r.h); !slices.Equal(got, []notice{lockedNotice}) {
		t.Fatalf("banners = %+v, want the locked notice once", got)
	}
}
