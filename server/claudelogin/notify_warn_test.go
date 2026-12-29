package claudelogin_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/claudelogin"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/claudefake"
)

const day = 24 * time.Hour

// warnRig fixes the dates of one test: the login clock is moved by a file, and
// the zone puts the test's start at noon, so no step crosses a midnight.
type warnRig struct {
	file string
	now  time.Time
}

func newWarnRig(t *testing.T) warnRig {
	t.Helper()
	utc := time.Now().UTC()
	sinceMidnight := utc.Sub(utc.Truncate(day))
	// Whole minutes: the status JSON drops the seconds of a zone offset.
	zone := time.FixedZone("noon", int((12*time.Hour - sinceMidnight).Truncate(time.Minute).Seconds()))
	return warnRig{file: filepath.Join(t.TempDir(), "login-clock"), now: utc.In(zone)}
}

func (r warnRig) opt(c *server.Config) {
	c.ClaudeLogin.ClockFile, c.ClaudeLogin.Location = r.file, r.now.Location()
}

// advance moves the login clock to offset ahead of real time.
func (r warnRig) advance(t *testing.T, offset time.Duration) {
	t.Helper()
	if err := os.WriteFile(r.file, []byte(offset.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

// endsIn sets the login's end that far from the test's start.
func (r warnRig) endsIn(fake *claudefake.Fake, d time.Duration) {
	end := r.now.Add(d)
	fake.Update(func(s *claudefake.State) { s.LoginExpiresAt = &end })
}

// shownText is the shown date of an end set with endsIn(d).
func (r warnRig) shownText(d time.Duration) string { return r.now.Add(d - 3*day).Format("Jan 2") }

// before is the warning for an end set with endsIn(d), left days ahead of its
// shown date.
func (r warnRig) before(left string, d time.Duration) notice {
	return notice{"⏳ Claude login may end in " + left, "Log in again before " + r.shownText(d) + " so agents keep running."}
}

var (
	todayNotice  = notice{"⏳ Claude login may end today", "Log in again now so agents keep running."}
	passedNotice = notice{"⏳ Claude login may have ended", "Log in again so agents keep running."}
)

// Large: a warning could repeat within a day, skip a day or miss a channel, which needs the live loop sending through a real server.
func TestClaudeLoginWarnFirstThenEveryDay(t *testing.T) {
	r := newWarnRig(t)
	fake := claudefake.New(t)
	r.endsIn(fake, 5*day)
	chats, slack, telegram := withChats(t)
	h := start(t, fake, onChannels, chats, r.opt, func(c *server.Config) { c.WebAddr = "127.0.0.1:0" })

	first := r.before("2 days", 5*day)
	sent := []notice{first}
	waitNotices(t, h, sent...)
	link := h.Server.WebURL() + "/#" + loginPage
	for name, text := range map[string]func() string{
		"slack": func() string { return slackText(slack) }, "telegram": telegram.all,
	} {
		servertest.WaitState(t, wait, name, func() (bool, string) {
			got := text()
			return strings.Contains(got, first.body) && strings.Contains(got, link), got
		})
	}
	servertest.WaitState(t, wait, "the push", func() (bool, string) {
		return slices.ContainsFunc(h.Pushes.Sent(), func(p servertest.Push) bool {
			return p.Title == first.title && p.Body == first.body && p.Path == loginPage
		}), ""
	})

	r.advance(t, 23*time.Hour)
	assertNoNewNotice(t, h, fake, sent...)

	for _, step := range []struct {
		offset time.Duration
		want   notice
	}{
		{day, r.before("1 day", 5*day)},
		{2 * day, todayNotice},
		{3 * day, passedNotice},
		{4 * day, passedNotice},
	} {
		r.advance(t, step.offset)
		sent = append(sent, step.want)
		waitNotices(t, h, sent...)
		assertNoNewNotice(t, h, fake, sent...)
	}
}

// Large: a moved end date could wait for the next day or keep warning for the old one, which needs the live loop re-reading a real status process.
func TestClaudeLoginWarnFollowsTheEndDate(t *testing.T) {
	r := newWarnRig(t)
	fake := claudefake.New(t)
	h := start(t, fake, onChannels, r.opt)
	waitState(t, h, claudelogin.StateLoggedIn)
	assertNoNewNotice(t, h, fake)

	r.endsIn(fake, 30*day)
	assertNoNewNotice(t, h, fake)

	r.endsIn(fake, 9*day)
	first := r.before("6 days", 9*day)
	waitNotices(t, h, first)

	// A new end date does not wait for the next day.
	r.endsIn(fake, 8*day)
	second := r.before("5 days", 8*day)
	waitNotices(t, h, first, second)

	r.endsIn(fake, 40*day)
	waitChecks(t, fake, 3)
	r.advance(t, day)
	assertNoNewNotice(t, h, fake, first, second)
}

// Large: a warning could go out while blocked, or the overdue one be lost or repeated after a restart, which needs real server restarts.
func TestClaudeLoginWarnStopsWhileBlockedAndSendsOneOverdue(t *testing.T) {
	r := newWarnRig(t)
	fake := claudefake.New(t)
	r.endsIn(fake, 10*day)
	h := start(t, fake, onChannels, r.opt)
	sent := []notice{r.before("7 days", 10*day)}
	waitNotices(t, h, sent...)
	expect := func(more ...notice) {
		t.Helper()
		sent = append(sent, more...)
		waitNotices(t, h, sent...)
		assertNoNewNotice(t, h, fake, sent...)
	}

	// A block that ends within the day brings no warning.
	fake.Update(lock)
	expect(lockedNotice)
	fake.Update(unlock)
	expect(restoredNotice)

	fake.Update(lock)
	expect(lockedNotice)
	r.advance(t, day)
	expect()
	// The restore comes first, then the overdue warning.
	fake.Update(unlock)
	expect(restoredNotice, r.before("6 days", 10*day))

	h.Restart(t)
	expect()

	h.RestartAfter(t, func() { r.advance(t, 4*day) })
	expect(r.before("3 days", 10*day))
}

// Large: a rest could leak a warning or send a stale one at its end, which needs the live timer and server.
func TestClaudeLoginWarnRestSendsTheCurrentOneAtItsEnd(t *testing.T) {
	w := newWarnRig(t)
	r := startRest(t, w.opt)

	r.bedtime()
	w.endsIn(r.fake, 9*day)
	waitStatus(t, r.h, "the end date", func(s claudelogin.Status) bool { return !s.ExpiresAt.IsZero() })
	waitChecks(t, r.fake, 3)
	w.advance(t, 2*day)
	waitChecks(t, r.fake, 3)
	if got := r.sentToasts(); len(got) != 0 {
		t.Fatalf("toasts during the rest = %+v", got)
	}
	if got := loginNotices(r.h); len(got) != 0 {
		t.Fatalf("banners during the rest = %+v", got)
	}

	r.morning()
	held := w.before("4 days", 9*day)
	r.wantSent(t, held)

	w.advance(t, 2*day+23*time.Hour)
	r.wantSent(t, held)
	w.advance(t, 3*day)
	r.wantSent(t, held, w.before("3 days", 9*day))
}

// A rest's end sends the held warning without waiting for the next check.
func TestClaudeLoginWarnRestEndSendsBeforeTheNextCheck(t *testing.T) {
	w := newWarnRig(t)
	r := startRest(t, w.opt, func(c *server.Config) { c.ClaudeLogin.CheckInterval = time.Hour })

	r.bedtime()
	w.endsIn(r.fake, 9*day)
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	r.h.Server.ClaudeLogin().Check(ctx)
	if got := loginNotices(r.h); len(got) != 0 {
		t.Fatalf("banners during the rest = %+v", got)
	}

	r.morning()
	waitNotices(t, r.h, w.before("6 days", 9*day))
}
