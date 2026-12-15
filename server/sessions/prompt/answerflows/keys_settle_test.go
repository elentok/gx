package prompt_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/sessions/prompt"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/agentfake"
)

const settleRedraw = 40 * time.Millisecond

// startSettleSession is an Idle claude session whose screen redraws a moment
// after a key, so a read right after the send still shows the old rows.
func startSettleSession(t *testing.T, tune func(*server.Config)) launchFixture {
	t.Helper()
	f := startLaunchSessionWith(t, tune, agentfake.TUIRedrawDelayEnv+"="+settleRedraw.String())
	// The session is Idle before gx types the launch command, and text a test
	// types then mixes with it. So the record comes first.
	f.WaitForUserRecord(t)
	servertest.WaitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionIdle })
	return f
}

func (f launchFixture) keys(t *testing.T, req wire.SessionKeysRequest) wire.SessionResult {
	t.Helper()
	req.ID = f.ID
	res, err := f.H.Client.Sessions.Keys(f.Ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// mustKeys is keys for a request the session has to accept.
func (f launchFixture) mustKeys(t *testing.T, req wire.SessionKeysRequest) wire.SessionResult {
	t.Helper()
	res := f.keys(t, req)
	if res.Refused {
		t.Fatalf("keys %+v refused: %s: %s", req, res.Reason, res.Message)
	}
	return res
}

// Large: a slow settle could block other requests, which needs the live server and a pane.
func TestSessionKeysSettle(t *testing.T) {
	t.Parallel()
	t.Run("ReturnsTheRedrawnScreen", func(t *testing.T) {
		t.Parallel()
		// The fake's redraw lag makes a settle racy: two reads can both land
		// before the redraw. So the text is on screen before the settling
		// request, and the result holds it whichever screen the settle reads.
		f := startSettleSession(t, nil)
		f.mustKeys(t, wire.SessionKeysRequest{Text: "settled-text"})
		servertest.WaitFor(t, 5*time.Second, "the typed text on screen", func() bool {
			scr, err := f.H.Client.Sessions.Screen(f.Ctx, f.ID)
			return err == nil && strings.Contains(strings.Join(scr.Rows, "\n"), "settled-text")
		})
		res := f.mustKeys(t, wire.SessionKeysRequest{Text: "x", Settle: true})
		if got := strings.Join(res.Rows, "\n"); !strings.Contains(got, "settled-text") {
			t.Errorf("rows = %q, want the typed text on the redrawn screen", got)
		}
	})

	t.Run("WithoutTheFlagReturnsNoRows", func(t *testing.T) {
		t.Parallel()
		f := startSettleSession(t, nil)
		res := f.mustKeys(t, wire.SessionKeysRequest{Text: "plain-text"})
		if len(res.Rows) != 0 {
			t.Errorf("result = %+v, want a success with no rows", res)
		}
	})

	t.Run("GuardedRequestsIgnoreTheFlag", func(t *testing.T) {
		t.Parallel()
		f := startSettleSession(t, nil)
		for name, req := range map[string]wire.SessionKeysRequest{
			"only_blocked": {Key: "Esc", OnlyBlocked: true, Settle: true},
			"permission":   {Permission: "allow", Settle: true},
		} {
			if res := f.keys(t, req); len(res.Rows) != 0 {
				t.Errorf("%s: rows = %q, want none", name, res.Rows)
			}
		}
	})

	t.Run("ReleasesMetaMuWhileSettling", func(t *testing.T) {
		t.Parallel()
		// A slow step keeps the settle in flight long after the redraw.
		f := startSettleSession(t, func(c *server.Config) {
			c.KeysSettleStep = 600 * time.Millisecond
			c.KeysSettleCap = 5 * time.Second
		})
		settled := make(chan wire.SessionResult, 1)
		go func() {
			res := f.keys(t, wire.SessionKeysRequest{Text: "slow-text", Settle: true})
			// Not mustKeys: Fatal off the test goroutine would leave settled empty.
			if res.Refused {
				t.Errorf("settling keys refused: %s: %s", res.Reason, res.Message)
			}
			settled <- res
		}()
		servertest.WaitFor(t, 5*time.Second, "the typed text on screen", func() bool {
			scr, err := f.H.Client.Sessions.Screen(f.Ctx, f.ID)
			return err == nil && strings.Contains(strings.Join(scr.Rows, "\n"), "slow-text")
		})
		f.mustKeys(t, wire.SessionKeysRequest{Key: "Esc"})
		select {
		case <-settled:
			t.Error("the settle ended before the second keys call returned; want it still in flight")
		default:
		}
		<-settled
	})

	t.Run("CodexSessionReturnsRows", func(t *testing.T) {
		t.Parallel()
		f := rigs.StartCodexPromptSession(t)
		res := f.Keys(t, wire.SessionKeysRequest{Text: "codex-text", Settle: true})
		if res.Refused || len(res.Rows) == 0 {
			t.Errorf("result = %+v, want rows", res)
		}
	})
}

// scripted returns a read function that plays out reads in order, repeating
// the last one; an entry with err set fails.
type scriptedRead struct {
	rows []string
	err  error
}

func scripted(reads ...scriptedRead) func() ([]string, error) {
	i := 0
	return func() ([]string, error) {
		r := reads[min(i, len(reads)-1)]
		i++
		return r.rows, r.err
	}
}

func TestSettleScreen(t *testing.T) {
	t.Parallel()
	a, b := []string{"a"}, []string{"b"}
	boom := errors.New("boom")
	tests := map[string]struct {
		reads []scriptedRead
		want  []string
	}{
		"stable screen returns after two equal reads": {[]scriptedRead{{rows: a}, {rows: a}}, a},
		"screen changing on the second read returns the new rows": {
			[]scriptedRead{{rows: a}, {rows: b}, {rows: b}}, b},
		"read error returns the last rows": {
			[]scriptedRead{{rows: a}, {rows: b}, {err: boom}}, b},
		"first read error returns none": {[]scriptedRead{{err: boom}}, nil},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := prompt.SettleScreen(scripted(tc.reads...), time.Millisecond, time.Second)
			if !slices.Equal(got, tc.want) {
				t.Errorf("rows = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSettleScreen_NeverSettlingReturnsTheLastRowsAtTheCap(t *testing.T) {
	t.Parallel()
	n := 0
	read := func() ([]string, error) {
		n++
		return []string{string(rune('a' + n%26))}, nil
	}
	start := time.Now()
	got := prompt.SettleScreen(read, 5*time.Millisecond, 50*time.Millisecond)
	if len(got) != 1 || got[0] != string(rune('a'+n%26)) {
		t.Errorf("rows = %v after %d reads, want the last one read", got, n)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("took %v, want it to stop near the cap", elapsed)
	}
}
