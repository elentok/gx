package server_test

import (
	"encoding/json"
	"github.com/elentok/gx/config"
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
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/sessioncost"
	"github.com/elentok/gx/spendstore"
)

const costJumpWait = 10 * time.Second

// costChats records what Slack and Telegram got. Telegram's Markdown escapes are
// dropped, so both read as sent.
type costChats struct {
	slackHook *rigs.SlackHook

	mu       sync.Mutex
	telegram []string
}

func newCostChats(t *testing.T) (*costChats, func(*server.Config)) {
	t.Helper()
	c := &costChats{slackHook: rigs.NewSlackHook(t)}
	bot := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var msg struct {
			Text string `json:"text"`
		}
		if err := json.Unmarshal(body, &msg); err != nil {
			t.Errorf("telegram body %q: %v", body, err)
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		c.telegram = append(c.telegram, strings.ReplaceAll(msg.Text, `\`, ""))
	}))
	t.Cleanup(bot.Close)
	gate := filepath.Join(t.TempDir(), "gate.json")
	return c, func(cfg *server.Config) {
		cfg.Chat = notify.ServerChatConfig{
			SlackWebhookURL: c.slackHook.URL, TelegramBotToken: "token", TelegramChatID: "1", TelegramBaseURL: bot.URL,
			GateStatePath: gate, FlushInterval: servertest.FlushInterval,
		}
	}
}

func (c *costChats) texts() map[string]string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return map[string]string{
		"slack":    strings.Join(c.slackHook.PostsFrom(0), "\n"),
		"telegram": strings.Join(c.telegram, "\n"),
	}
}

// wait waits until both chats hold every one of want.
func (c *costChats) wait(t *testing.T, want ...string) {
	t.Helper()
	servertest.WaitState(t, costJumpWait, strings.Join(want, " + "), func() (bool, string) {
		got := c.texts()
		for _, text := range got {
			for _, w := range want {
				if !strings.Contains(text, w) {
					return false, got["slack"] + "\n---\n" + got["telegram"]
				}
			}
		}
		return true, ""
	})
}

// costChannels checks kinds on every channel. The slice is shared, so a test can
// change what a restarted server reads.
func costChannels(kinds []string) func(*server.Config) {
	return func(c *server.Config) {
		for _, channel := range []string{"desktop", "web-toast", "telegram", "slack", "push"} {
			servertest.WithChannel(channel, true, kinds)(c)
		}
	}
}

// startCostSend is a server whose own hourly check does not run.
func startCostSend(t *testing.T, opts []func(*server.Config), seeds ...costSeed) *servertest.Harness {
	t.Helper()
	h := servertest.Start(t, append(opts, func(c *server.Config) { c.TokenPollInterval = time.Hour })...)
	seedCosts(t, h, seeds...)
	return h
}

// jumpPushes is the pushes that open a cost jump, as "title | body | path", sorted.
func jumpPushes(h *servertest.Harness) (lines, tags []string) {
	for _, p := range h.Pushes.Sent() {
		if strings.Contains(p.Path, "jump=") {
			lines = append(lines, p.Title+" | "+p.Body+" | "+p.Path)
			tags = append(tags, p.Tag)
		}
	}
	slices.Sort(lines)
	return lines, tags
}

func waitJumpPushes(t *testing.T, h *servertest.Harness, n int) {
	t.Helper()
	servertest.WaitState(t, costJumpWait, "the cost jump pushes", func() (bool, string) {
		lines, _ := jumpPushes(h)
		return len(lines) >= n, strings.Join(lines, "\n")
	})
}

func TestCostJump_SendsOneMessagePerHarnessAndGroup(t *testing.T) {
	t.Parallel()
	chats, withChats := newCostChats(t)
	h := startCostSend(t,
		[]func(*server.Config){withChats, costChannels([]string{notifykind.CostJump}), func(c *server.Config) { c.WebAddr = "127.0.0.1:0" }},
		slicesOf(
			jumped("Evolve", 3.5, 5.9),
			[]costSeed{{spendstore.HarnessCodex, "Queue verify", costOlder, flat(5, 0)}, {spendstore.HarnessCodex, "Queue verify", costToday, flat(5, 2)}},
			jumped("Chat", 1, 9),
			jumped("Other", 1, 9),
		)...)
	checkAt(t, h, costToday)
	// A second check finds nothing new and nothing unsent.
	checkAt(t, h, costToday)

	evolve := "$5.90 on average over the last 2 days, 1.7x the $3.50 of the 7 days before."
	// A ratio to free sessions has no number.
	verify := "$2.00 on average over the last 2 days, after 7 days of free sessions."
	const evolvePath, verifyPath = "/stats/spend?jump=claude:Evolve", "/stats/spend?jump=codex:Queue+verify"
	waitJumpPushes(t, h, 2)
	lines, tags := jumpPushes(h)
	want := []string{
		"📈 Claude Evolve cost per session jumped | " + evolve + " | " + evolvePath,
		"📈 Codex Queue verify cost per session jumped | " + verify + " | " + verifyPath,
	}
	if !slices.Equal(lines, want) {
		t.Errorf("pushes = %q, want %q", lines, want)
	}
	if len(tags) == 2 && tags[0] == tags[1] {
		t.Errorf("tags = %q, want two", tags)
	}

	base := h.Server.WebURL() + "/#"
	// Each chat bolds the title in its own way, so the emoji is apart.
	chats.wait(t, "Claude Evolve cost per session jumped", evolve, base+evolvePath,
		"Codex Queue verify cost per session jumped", verify, base+verifyPath)
	for name, text := range chats.texts() {
		if n := strings.Count(text, "cost per session jumped"); n != 2 {
			t.Errorf("%s has %d messages, want 2:\n%s", name, n, text)
		}
		if !strings.Contains(text, "📈") {
			t.Errorf("%s has no 📈:\n%s", name, text)
		}
	}

	h.Restart(t)
	// A later jump is the marker that the restarted server has sent what it would.
	seedCosts(t, h, jumped("Design", 1, 4)...)
	checkAt(t, h, costToday)
	waitJumpPushes(t, h, 3)
	if lines, _ := jumpPushes(h); len(lines) != 3 {
		t.Errorf("pushes after a restart = %q, want only Design added", lines)
	}
}

func TestCostJump_WithTheRowOffNothingIsSentThenOrLater(t *testing.T) {
	t.Parallel()
	chats, withChats := newCostChats(t)
	kinds := []string{notifykind.Disk}
	h := startCostSend(t, []func(*server.Config){withChats, costChannels(kinds)}, jumped("Evolve", 1, 4)...)
	checkAt(t, h, costToday)
	wantWarned(t, h, "Claude/Evolve "+costDay(costToday)+" 4 1")

	h.RestartAfter(t, func() { kinds[0] = notifykind.CostJump })
	seedCosts(t, h, jumped("Design", 1, 4)...)
	checkAt(t, h, costToday)
	waitJumpPushes(t, h, 1)
	chats.wait(t, "Claude Design cost per session jumped")
	if lines, _ := jumpPushes(h); len(lines) != 1 {
		t.Errorf("pushes = %q, want only Design", lines)
	}
	for name, text := range chats.texts() {
		if strings.Contains(text, "Evolve") {
			t.Errorf("%s has the old warning:\n%s", name, text)
		}
		// Without a web address there is no link line.
		if strings.Contains(text, "jump=") || strings.HasSuffix(text, "\n") {
			t.Errorf("%s has a link or an empty line: %q", name, text)
		}
	}
}

func TestCostJump_ASendRightAfterAStartCarriesTheLink(t *testing.T) {
	t.Parallel()
	chats, withChats := newCostChats(t)
	h := servertest.Start(t, withChats, costChannels([]string{notifykind.CostJump}), func(c *server.Config) {
		c.WebAddr = "127.0.0.1:0"
		c.TokenPollInterval = 500 * time.Millisecond
	})
	// The first hourly check of the restarted server finds and sends it.
	h.RestartAfter(t, func() { seedCosts(t, h, jumped("Evolve", 1, 4)...) })
	chats.wait(t, "/#/stats/spend?jump=claude:Evolve")
	chats.wait(t, h.Server.WebURL()+"/#/stats/spend?jump=claude:Evolve")
}

const (
	restBreakLen = 2 * time.Minute
	evolveJumped = "Claude Evolve cost per session jumped"
)

// startCostRest is a server with a warning due and a Break that just started on
// a fake clock.
func startCostRest(t *testing.T) (*servertest.Harness, *servertest.RestClock, *costChats) {
	t.Helper()
	chats, withChats := newCostChats(t)
	clock := servertest.NewRestClock(time.Date(2026, 11, 16, 10, 0, 0, 0, time.Local))
	cfg := config.DefaultMentalHealthConfig()
	cfg.Enabled = true
	cfg.Break = config.MentalHealthBreak{Enabled: true, WorkMinutes: 3, BreakMinutes: int(restBreakLen / time.Minute)}
	h := startCostSend(t, []func(*server.Config){
		withChats, costChannels([]string{notifykind.CostJump}),
		servertest.WithRestClock(clock), servertest.WithMentalHealth(cfg),
	}, jumped("Evolve", 1, 4)...)
	for range cfg.Break.WorkMinutes {
		if _, err := h.Server.Rest().Active(); err != nil {
			t.Fatal(err)
		}
		clock.Advance(time.Minute)
	}
	// The loop leaves the clock at the last minute it counted.
	clock.Advance(-time.Minute)
	if !h.Server.Rest().Quiet() {
		t.Fatal("no Break started")
	}
	return h, clock, chats
}

// wantSent fails unless the stored warnings are sent or all held.
func wantSent(t *testing.T, h *servertest.Harness, sent bool) {
	t.Helper()
	stored, err := sessioncost.StoredWarnings(h.StateDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(stored) == 0 {
		t.Fatal("no stored warning")
	}
	for _, w := range stored {
		if w.Sent != sent {
			t.Fatalf("%s:%s sent = %v, want %v", w.Harness, w.Group, w.Sent, sent)
		}
	}
}

// wantOnce waits for Evolve's message and fails on a second one. A later jump
// is the marker that everything sent before it has arrived.
func wantOnce(t *testing.T, h *servertest.Harness, chats *costChats) {
	t.Helper()
	chats.wait(t, evolveJumped)
	seedCosts(t, h, jumped("Design", 1, 4)...)
	checkAt(t, h, costToday)
	chats.wait(t, "Claude Design cost per session jumped")
	for name, text := range chats.texts() {
		if n := strings.Count(text, evolveJumped); n != 1 {
			t.Errorf("%s has %d Evolve messages, want 1:\n%s", name, n, text)
		}
	}
}

func TestCostJump_HeldDuringABreakAndSentOnceAtItsEnd(t *testing.T) {
	t.Parallel()
	h, clock, chats := startCostRest(t)
	checkAt(t, h, costToday)
	wantSent(t, h, false)
	wantWarned(t, h, "Claude/Evolve "+costDay(costToday)+" 4 1")

	h.Restart(t)
	checkAt(t, h, costToday)
	wantSent(t, h, false)

	h.AdvanceRest(clock, restBreakLen)
	wantSent(t, h, true)
	// A restart drops a message still waiting in its batch.
	chats.wait(t, evolveJumped)
	h.Restart(t)
	wantOnce(t, h, chats)
}

func TestCostJump_AfterAnEarlyUnlockHeldToTheOriginalEnd(t *testing.T) {
	t.Parallel()
	h, clock, chats := startCostRest(t)
	checkAt(t, h, costToday)
	if res, err := h.Server.Rest().Unlock("I'm Dana and I'm addicted to AI"); err != nil || res.Refusal != "" {
		t.Fatalf("unlock = %+v, %v", res, err)
	}
	h.AdvanceRest(clock, restBreakLen-time.Second)
	checkAt(t, h, costToday)
	wantSent(t, h, false)

	h.AdvanceRest(clock, time.Second)
	wantSent(t, h, true)
	wantOnce(t, h, chats)
}

// The runner's own timer sends, with no tick from the test. Its last step
// before the end reads the clock just short of it, and the timer is armed after.
func TestCostJump_AfterAnEarlyUnlockSentByTheTimerWhenTheEndFallsMidStep(t *testing.T) {
	t.Parallel()
	h, clock, chats := startCostRest(t)
	checkAt(t, h, costToday)
	if res, err := h.Server.Rest().Unlock("I'm Dana and I'm addicted to AI"); err != nil || res.Refusal != "" {
		t.Fatalf("unlock = %+v, %v", res, err)
	}
	wantSent(t, h, false)

	clock.Advance(restBreakLen - time.Millisecond)
	clock.AdvanceAfterNextRead(time.Millisecond)
	if _, err := h.Server.Rest().SettingsChanged(); err != nil {
		t.Fatal(err)
	}
	chats.wait(t, evolveJumped)
	wantSent(t, h, true)
	wantOnce(t, h, chats)
}

// No tick tells the server that the quiet time ended.
func TestCostJump_AHeldWarningIsSentByTheNextCheck(t *testing.T) {
	t.Parallel()
	h, clock, chats := startCostRest(t)
	checkAt(t, h, costToday)
	wantSent(t, h, false)

	clock.Advance(restBreakLen)
	checkAt(t, h, costToday)
	wantSent(t, h, true)
	wantOnce(t, h, chats)
}
