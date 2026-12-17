package budget

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/ralphloop/notify"
	"github.com/elentok/gx/server/broker"
	harnesschoice "github.com/elentok/gx/server/harness"
	"github.com/elentok/gx/server/index"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/settings"
	"github.com/elentok/gx/subscription"
	"github.com/elentok/gx/testutil"
)

// chatBudget is a Budget wired to a fake Slack webhook that records each body.
// sent waits for n bodies, then returns every body seen.
func chatBudget(t *testing.T, state subscription.State, set settings.Settings) (*Budget, func(n int) []string) {
	t.Helper()
	var mu sync.Mutex
	var bodies []string
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		bodies = append(bodies, string(b))
		mu.Unlock()
	}))
	t.Cleanup(hook.Close)
	chat := notify.NewServerChat(notify.ServerChatConfig{
		SlackWebhookURL: hook.URL, GateStatePath: filepath.Join(t.TempDir(), "gate.json"), FlushInterval: 50 * time.Millisecond,
	})
	t.Cleanup(chat.Close)
	var h settings.Holder
	h.Store(&set)
	b := &Budget{
		cfg:      Config{ExtraUsageCheck: func() subscription.State { return state }},
		settings: &h,
		chat:     chat,
	}
	sent := func(n int) []string {
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			mu.Lock()
			got := len(bodies)
			mu.Unlock()
			if got >= n {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		time.Sleep(300 * time.Millisecond) // anything extra would show up now
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), bodies...)
	}
	return b, sent
}

func TestExtraUsage_WarnsAndNotifiesOncePerDay(t *testing.T) {
	t.Parallel()
	b, sent := chatBudget(t, subscription.StateEnabled, settings.Settings{})
	now := time.Now()
	for i := 0; i < 2; i++ {
		if !b.CheckExtraUsage(now) {
			t.Fatalf("check %d: not warned, want the warning", i)
		}
	}
	got := sent(1)
	if len(got) != 1 || !strings.Contains(got[0], "extra usage") {
		t.Fatalf("sends = %v, want one extra-usage notice", got)
	}

	// A new day announces again.
	b.CheckExtraUsage(now.AddDate(0, 0, 1))
	if got := sent(2); len(got) != 2 {
		t.Fatalf("sends = %v, want a second notice the next day", got)
	}
}

func TestExtraUsage_OffOrSuppressedStaysQuiet(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		state subscription.State
		set   settings.Settings
	}{
		"disabled":   {subscription.StateDisabled, settings.Settings{}},
		"suppressed": {subscription.StateEnabled, settings.Settings{SuppressExtraUsageWarning: true}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b, sent := chatBudget(t, tc.state, tc.set)
			if b.CheckExtraUsage(time.Now()) {
				t.Fatal("warned")
			}
			if got := sent(-1); len(got) != 0 {
				t.Fatalf("sends = %v, want none", got)
			}
		})
	}
}

// withStore points b at a ticket store, and returns the log it writes.
func withStore(b *Budget, store string) *strings.Builder {
	logged := &strings.Builder{}
	b.log = slog.New(slog.NewTextHandler(logged, nil))
	b.idx = index.New(store, broker.New(1), b.log)
	b.projects = projects.NewRegistry(func() projects.Env { return projects.Env{TicketStore: store} }, b.log, b.idx, b.settings, nil, nil, nil)
	b.harness = harnesschoice.New(harnesschoice.Deps{Index: b.idx, Projects: b.projects, Settings: b.settings})
	return logged
}

func TestExtraUsage_StartCheckRunsWhenAnyDefaultIsClaude(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		global, project string
		notices         int
	}{
		"global codex":                   {global: "codex", project: `{}`, notices: 0},
		"global claude":                  {global: "claude", project: `{}`, notices: 1},
		"global unset":                   {global: "", project: `{}`, notices: 1},
		"project overrides to claude":    {global: "codex", project: `{"agents":{"default-harness":"claude"}}`, notices: 1},
		"project overrides to codex":     {global: "codex", project: `{"agents":{"default-harness":"codex"}}`, notices: 0},
		"global claude, codex overrides": {global: "claude", project: `{"agents":{"default-harness":"codex"}}`, notices: 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			store := t.TempDir()
			testutil.WriteFile(t, filepath.Join(store, "proj"), "project.json", tc.project)
			b, sent := chatBudget(t, subscription.StateEnabled, settings.Settings{AgentsDefaultHarness: tc.global})
			withStore(b, store)
			b.StartExtraUsageCheck(time.Now())
			if got := sent(tc.notices); len(got) != tc.notices {
				t.Fatalf("sends = %v, want %d", got, tc.notices)
			}
		})
	}
}

func TestExtraUsage_StartCheckUsesGlobalDefaultWhenProjectsFailToList(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	testutil.WriteFile(t, dir, "not-a-dir", "")
	b, sent := chatBudget(t, subscription.StateEnabled, settings.Settings{AgentsDefaultHarness: "codex"})
	logged := withStore(b, filepath.Join(dir, "not-a-dir"))
	b.StartExtraUsageCheck(time.Now())
	if got := sent(-1); len(got) != 0 {
		t.Fatalf("sends = %v, want none", got)
	}
	if !strings.Contains(logged.String(), "list projects") {
		t.Fatalf("log = %q, want the list failure", logged.String())
	}
}
