package claudelogin_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/notifykind"
	"github.com/elentok/gx/ralphloop/notify"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/claudelogin"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/claudefake"
)

type notice struct{ title, body string }

var (
	loggedOutNotice = notice{"🔑 Claude is logged out", "Claude tickets are paused until you log in."}
	lockedNotice    = notice{"🔒 The keychain on the gx Mac is locked",
		"gx starts no new Claude tickets. On the gx Mac, unlock “login” in Keychain Access."}
	restoredNotice = notice{"✅ Claude login works again", "Claude tickets can run again."}
)

const loginPage = "/settings/claude"

// onChannels turns the Claude login kind on for every channel.
func onChannels(c *server.Config) {
	for _, channel := range []string{"desktop", "web-toast", "telegram", "slack", "push"} {
		servertest.WithChannel(channel, true, []string{notifykind.ClaudeLogin})(c)
	}
}

// loginNotices is the Claude login notices among the banners; the server sends
// other kinds too.
func loginNotices(h *servertest.Harness) []notice {
	var out []notice
	for _, b := range h.Banners.Sent() {
		blocking := slices.ContainsFunc([]notice{loggedOutNotice, lockedNotice, restoredNotice},
			func(n notice) bool { return b.Title == n.title })
		// A warning's title names its day count.
		if blocking || strings.HasPrefix(b.Title, "⏳ Claude login") {
			out = append(out, notice{b.Title, b.Body})
		}
	}
	return out
}

func waitNotices(t *testing.T, h *servertest.Harness, want ...notice) {
	t.Helper()
	servertest.WaitState(t, wait, "the login notices", func() (bool, string) {
		got := loginNotices(h)
		return len(got) >= len(want), strings.Join(titles(got), ", ")
	})
	if got := loginNotices(h); !slices.Equal(got, want) {
		t.Fatalf("notices = %+v, want %+v", got, want)
	}
}

func titles(ns []notice) []string {
	var out []string
	for _, n := range ns {
		out = append(out, n.title)
	}
	return out
}

// assertNoNewNotice lets some checks pass, then wants the same notices.
func assertNoNewNotice(t *testing.T, h *servertest.Harness, fake *claudefake.Fake, want ...notice) {
	t.Helper()
	// The third read started after the first two were applied and notified.
	waitChecks(t, fake, 3)
	if got := loginNotices(h); !slices.Equal(got, want) {
		t.Fatalf("notices = %+v, want %+v", got, want)
	}
}

func unlock(s *claudefake.State) { s.KeychainExit = 0 }

func logIn(fake *claudefake.Fake) {
	fake.Update(func(s *claudefake.State) { s.LoggedIn, s.API, s.KeychainExit = true, claudefake.APIOK, 0 })
}

// chatRecorder records the text of every Telegram or Slack post.
type chatRecorder struct {
	mu    sync.Mutex
	texts []string
}

func (r *chatRecorder) add(text string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.texts = append(r.texts, text)
}

func (r *chatRecorder) all() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return strings.Join(r.texts, "\n")
}

// withChats points Slack and Telegram at recorders. Telegram's Markdown escapes
// are dropped, so both read as sent.
func withChats(t *testing.T) (opt func(*server.Config), slack *rigs.SlackHook, telegram *chatRecorder) {
	t.Helper()
	slack = rigs.NewSlackHook(t)
	telegram = &chatRecorder{}
	bot := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var msg struct {
			Text string `json:"text"`
		}
		if err := json.Unmarshal(body, &msg); err != nil {
			t.Errorf("telegram body %q: %v", body, err)
		}
		telegram.add(strings.ReplaceAll(msg.Text, `\`, ""))
	}))
	t.Cleanup(bot.Close)
	gate := filepath.Join(t.TempDir(), "gate.json")
	return func(c *server.Config) {
		c.Chat = notify.ServerChatConfig{
			SlackWebhookURL: slack.URL, TelegramBotToken: "token", TelegramChatID: "1", TelegramBaseURL: bot.URL,
			GateStatePath: gate, FlushInterval: servertest.FlushInterval,
		}
	}, slack, telegram
}

func slackText(slack *rigs.SlackHook) string { return strings.Join(slack.PostsFrom(0), "\n") }

// waitToast waits for the next toast with one of the login titles.
func waitToast(t *testing.T, evs <-chan wire.Event, want notice) {
	t.Helper()
	timeout := time.After(wait)
	for {
		select {
		case ev, ok := <-evs:
			if !ok {
				t.Fatal("the event stream closed")
			}
			if ev.Type != wire.EventNotificationToast || !strings.Contains(ev.Title, "Claude") && !strings.Contains(ev.Title, "keychain") {
				continue
			}
			if ev.Title != want.title || ev.Body != want.body || ev.Path != loginPage {
				t.Fatalf("toast = %q %q %q, want %+v", ev.Title, ev.Body, ev.Path, want)
			}
			return
		case <-timeout:
			t.Fatalf("no toast %q", want.title)
		}
	}
}

func TestClaudeLoginNotifyDeliversOnEveryChannel(t *testing.T) {
	fake := claudefake.New(t)
	chats, slack, telegram := withChats(t)
	h := start(t, fake, onChannels, chats, func(c *server.Config) { c.WebAddr = "127.0.0.1:0" })
	waitState(t, h, claudelogin.StateLoggedIn)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	evs := events(ctx, t, h)
	link := h.Server.WebURL() + "/#" + loginPage

	steps := []struct {
		do   func()
		want notice
	}{
		{func() { logOut(fake, claudefake.APILoggedOut) }, loggedOutNotice},
		{func() { fake.Update(lock) }, lockedNotice},
		{func() { logIn(fake) }, restoredNotice},
	}
	var sent []notice
	for _, step := range steps {
		step.do()
		sent = append(sent, step.want)
		waitNotices(t, h, sent...)
		waitToast(t, evs, step.want)
		for name, text := range map[string]func() string{
			"slack": func() string { return slackText(slack) }, "telegram": telegram.all,
		} {
			servertest.WaitState(t, wait, name+" "+step.want.title, func() (bool, string) {
				got := text()
				// Each chat bolds the title in its own way, so the emoji is apart.
				emoji, title, _ := strings.Cut(step.want.title, " ")
				return strings.Contains(got, emoji) && strings.Contains(got, title) && strings.Contains(got, step.want.body), got
			})
		}
	}

	var pushed []servertest.Push
	for _, p := range h.Pushes.Sent() {
		if p.Path == loginPage {
			pushed = append(pushed, p)
		}
	}
	if len(pushed) != len(sent) {
		t.Fatalf("pushes = %+v", pushed)
	}
	for i, p := range pushed {
		if p.Title != sent[i].title || p.Body != sent[i].body || p.Tag != pushed[0].Tag || p.Tag == "" {
			t.Errorf("push %d = %+v, want %+v tagged %q", i, p, sent[i], pushed[0].Tag)
		}
	}
	var groups []string
	for _, b := range h.Banners.Sent() {
		if strings.Contains(b.Link, loginPage) {
			groups = append(groups, b.Group)
		}
	}
	if len(groups) != len(sent) || len(slices.Compact(slices.Clone(groups))) != 1 || groups[0] == "" {
		t.Errorf("desktop groups = %q", groups)
	}
	for name, text := range map[string]string{"slack": slackText(slack), "telegram": telegram.all()} {
		if got := strings.Count(text, link); got != len(sent) {
			t.Errorf("%s has %d links %q, want %d:\n%s", name, got, link, len(sent), text)
		}
	}
	for _, c := range fake.Calls() {
		if slices.Contains(c.Args, "login") {
			t.Errorf("a sign-in started: %q", c.Args)
		}
	}
}

func TestClaudeLoginNotifyWithoutAWebURLSendsNoLink(t *testing.T) {
	fake := claudefake.New(t)
	chats, slack, telegram := withChats(t)
	h := start(t, fake, onChannels, chats)
	waitState(t, h, claudelogin.StateLoggedIn)

	fake.Update(lock)
	waitNotices(t, h, lockedNotice)
	for name, text := range map[string]func() string{
		"slack": func() string { return slackText(slack) }, "telegram": telegram.all,
	} {
		servertest.WaitState(t, wait, name, func() (bool, string) {
			return strings.Contains(text(), lockedNotice.body), text()
		})
		if got := text(); strings.Contains(got, loginPage) {
			t.Errorf("%s has a link: %s", name, got)
		}
	}
}

// Large: a repeated check or a restart could resend a notice for the same cause, which needs a real server restart.
func TestClaudeLoginNotifyOncePerEpisodeAndCause(t *testing.T) {
	fake := claudefake.New(t)
	h := start(t, fake, onChannels)
	waitState(t, h, claudelogin.StateLoggedIn)
	login := h.Server.ClaudeLogin()

	logOut(fake, claudefake.APILoggedOut)
	waitNotices(t, h, loggedOutNotice)
	checkAgain(t, login)
	checkAgain(t, login)
	assertNoNewNotice(t, h, fake, loggedOutNotice)

	fake.Update(lock)
	waitNotices(t, h, loggedOutNotice, lockedNotice)
	if _, err := login.CheckKeychain(context.Background()); err != nil {
		t.Fatal(err)
	}
	assertNoNewNotice(t, h, fake, loggedOutNotice, lockedNotice)

	// Still logged out once unlocked: the cause changes back.
	fake.Update(unlock)
	waitNotices(t, h, loggedOutNotice, lockedNotice, loggedOutNotice)

	h.Restart(t)
	assertNoNewNotice(t, h, fake, loggedOutNotice, lockedNotice, loggedOutNotice)

	// The restart kept what was sent, so the restore is still due, once.
	logIn(fake)
	checkAgain(t, h.Server.ClaudeLogin())
	waitNotices(t, h, loggedOutNotice, lockedNotice, loggedOutNotice, restoredNotice)
	assertNoNewNotice(t, h, fake, loggedOutNotice, lockedNotice, loggedOutNotice, restoredNotice)

	// The next episode sends again.
	fake.Update(lock)
	waitNotices(t, h, loggedOutNotice, lockedNotice, loggedOutNotice, restoredNotice, lockedNotice)
}

func TestClaudeLoginNotifyNothingForUnclear(t *testing.T) {
	fake := claudefake.New(t)
	opt, advance := specSchedule(t)
	h := start(t, fake, onChannels, opt)
	waitState(t, h, claudelogin.StateLoggedIn)

	revoke(fake)
	advance("5m")
	waitState(t, h, claudelogin.StateUnclear)
	logIn(fake)
	checkAgain(t, h.Server.ClaudeLogin())
	waitState(t, h, claudelogin.StateLoggedIn)

	// The locked notice comes alone: neither unclear nor its end sent anything.
	fake.Update(lock)
	if _, err := h.Server.ClaudeLogin().CheckKeychain(context.Background()); err != nil {
		t.Fatal(err)
	}
	waitNotices(t, h, lockedNotice)
}

func TestClaudeLoginNotifyNotApplicableEndsTheEpisode(t *testing.T) {
	fake := claudefake.New(t)
	h := start(t, fake, onChannels)
	waitState(t, h, claudelogin.StateLoggedIn)
	fake.Update(lock)
	waitNotices(t, h, lockedNotice)

	fake.Update(func(s *claudefake.State) { s.AuthMethod = "api_key" })
	waitState(t, h, claudelogin.StateNotApplicable)

	// No restore, and the next locked state is a new episode.
	fake.Update(func(s *claudefake.State) { s.AuthMethod = "claude.ai" })
	h.Restart(t)
	waitNotices(t, h, lockedNotice, lockedNotice)
}
