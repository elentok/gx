package nativerunner_test

import (
	"bytes"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/agentrunner/claudeui"
	"github.com/elentok/gx/agentrunner/screen"
	gxharness "github.com/elentok/gx/harness"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
)

// attachTo opens an attach stream on s's holder, the way a person's live panel
// does.
func attachTo(t *testing.T, p *nativerunner.Pty, s agentrunner.Session) *holder.HolderAttach {
	t.Helper()
	c, err := holder.DialHolder(filepath.Join(p.Root, s.Label))
	if err != nil {
		t.Fatal(err)
	}
	a, err := c.Attach()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.Close() })
	return a
}

func startPersonInputPty(t *testing.T, p *nativerunner.Pty) agentrunner.Session {
	t.Helper()
	s, err := p.Start(agentrunner.StartOptions{Label: "e-01", Epic: "e", Cwd: t.TempDir(), Kind: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Stop(s) })
	return s
}

func fakeKeysTyped(t *testing.T, p *nativerunner.Pty, s agentrunner.Session) string {
	t.Helper()
	in, err := os.ReadFile(agentfake.TUIInputPath(ptyHome(p), s.SessionID))
	if err != nil {
		t.Fatal(err)
	}
	return string(in)
}

func waitFakeKeys(t *testing.T, p *nativerunner.Pty, s agentrunner.Session, want string) {
	t.Helper()
	if !testutil.Poll(10*time.Second, 10*time.Millisecond, func() bool {
		return strings.Contains(fakeKeysTyped(t, p, s), want)
	}) {
		t.Fatalf("keys typed = %q; want it to hold %q", fakeKeysTyped(t, p, s), want)
	}
}

// pressAsPerson presses x on a, the session's first attach, once it owns the
// input again, and waits for the child to read it. The child shows gx's keys
// before gx's batch ends, and until then the holder drops a's keys. a's own
// owner reports can lag that batch, so a fresh attach asks who owns now.
func pressAsPerson(t *testing.T, p *nativerunner.Pty, s agentrunner.Session, a *holder.HolderAttach) {
	t.Helper()
	if !testutil.Poll(10*time.Second, 10*time.Millisecond, func() bool {
		probe := attachTo(t, p, s)
		defer func() { _ = probe.Close() }()
		for {
			m, err := probe.Next()
			if err != nil {
				t.Fatal(err)
			}
			if m.Type == holder.StreamOwner {
				// A probe never owns, so gx or a does.
				return !m.Owner.GX
			}
		}
	}) {
		t.Fatal("the attach never owned the input again")
	}
	if err := a.SendKey(screen.Key{Code: 'x', Text: "x"}); err != nil {
		t.Fatal(err)
	}
	// After gx's Enter: a prompt may hold an x of its own.
	waitFakeKeys(t, p, s, "\rx")
}

func TestPty_PersonInputAfterGxTypedEndsNudgesWithoutError(t *testing.T) {
	t.Parallel()
	p := newPty(t)
	p.PromptGrace = 5 * time.Second
	s := startPersonInputPty(t, p)
	ptyControl(t, p, s, agentfake.Control{Action: agentfake.ActionStall})
	a := attachTo(t, p, s)

	done := make(chan error, 1)
	start := time.Now()
	go func() { done <- p.Prompt(s, "do it") }()
	waitFakeKeys(t, p, s, "do it\r")
	pressAsPerson(t, p, s, a)

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Prompt = %v; want nil once a person typed", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Prompt kept waiting after a person typed")
	}
	if elapsed := time.Since(start); elapsed >= p.PromptGrace {
		t.Errorf("Prompt took %v; want it to end before the first nudge at %v", elapsed, p.PromptGrace)
	}
	if got := fakeKeysTyped(t, p, s); got != "do it\rx" {
		t.Errorf("keys typed = %q; want the prompt and the person's key, no nudge", got)
	}
}

func TestPty_AttachWithNoKeysSendsNoPersonInput(t *testing.T) {
	t.Parallel()
	p := newPty(t)
	s := startPersonInputPty(t, p)
	events, stop, err := p.PersonInput(s)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	a := attachTo(t, p, s)

	select {
	case <-events:
		t.Fatal("person input event from an attach that sent no keys")
	case <-time.After(300 * time.Millisecond):
	}
	if err := a.SendKey(screen.Key{Code: 'x', Text: "x"}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-events:
	case <-time.After(10 * time.Second):
		t.Fatal("no person input event after a key")
	}
}

func TestPty_AttachWithNoKeysLeavesNudgesAlone(t *testing.T) {
	t.Parallel()
	p := newPty(t)
	p.PromptGrace = 100 * time.Millisecond
	s := startPersonInputPty(t, p)
	ptyControl(t, p, s, agentfake.Control{Action: agentfake.ActionStall})
	attachTo(t, p, s)

	if err := p.Prompt(s, "do it"); !errors.Is(err, agentrunner.ErrNotDelivered) {
		t.Fatalf("Prompt = %v; want ErrNotDelivered, the nudges still run", err)
	}
}

func TestOwner_PtyNudgeStepsAreBatchesAndWaitsHoldNothing(t *testing.T) {
	t.Parallel()
	p := newPty(t)
	p.PromptGrace = 100 * time.Millisecond
	s := startPersonInputPty(t, p)
	ptyControl(t, p, s, agentfake.Control{Action: agentfake.ActionStall})
	a := attachTo(t, p, s)

	owners := make(chan holder.AttachOwner, 64)
	go func() {
		for {
			m, err := a.Next()
			if err != nil {
				return
			}
			if m.Type == holder.StreamOwner {
				owners <- m.Owner
			}
		}
	}()

	if err := p.Prompt(s, "do it"); !errors.Is(err, agentrunner.ErrNotDelivered) {
		t.Fatalf("Prompt = %v; want ErrNotDelivered", err)
	}
	// The attach starts as the owner; every step then reports gx, then back.
	var got []holder.AttachOwner
	for len(owners) > 0 {
		got = append(got, <-owners)
	}
	if len(got) < 5 || !got[0].Self {
		t.Fatalf("owner reports = %+v; want the initial owner then gx/self pairs", got)
	}
	// 2 nudge Enters, a clear and a retype give several steps beyond the first.
	for i, o := range got[1:] {
		if want := i%2 == 0; o.GX != want || o.Self == want {
			t.Fatalf("owner report %d = %+v; want strictly alternating gx and self", i+1, o)
		}
	}
	if len(got)%2 != 1 {
		t.Errorf("owner reports = %+v; want every batch to end back with the attach", got)
	}
}

func draftPty(t *testing.T) *nativerunner.Pty {
	t.Helper()
	p := newPty(t)
	p.Env = append(p.Env, agentfake.TUIDraftEnv+"=old draft")
	return p
}

func TestPty_PromptWaitsForDraftToGo(t *testing.T) {
	t.Parallel()
	p := draftPty(t)
	p.PromptGrace = 10 * time.Second
	s := startPersonInputPty(t, p)
	a := attachTo(t, p, s)

	done := make(chan error, 1)
	go func() { done <- p.Prompt(s, "do it") }()
	select {
	case err := <-done:
		t.Fatalf("Prompt returned %v while the draft was in the input", err)
	case <-time.After(300 * time.Millisecond):
	}
	if got := fakeKeysTyped(t, p, s); got != "" {
		t.Fatalf("keys typed = %q; want none while a draft is in the input", got)
	}

	if err := a.SendKey(screen.Key{Code: 'u', Mod: screen.ModCtrl}); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Prompt = %v; want nil once the draft is gone", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Prompt kept waiting after the draft went")
	}
	if got := fakeKeysTyped(t, p, s); !strings.HasSuffix(got, "do it\r") {
		t.Errorf("keys typed = %q; want the prompt typed after the draft went", got)
	}
}

// promptWithDraft starts a session whose input holds draft, records whether gx
// pressed an `i` in it, and prompts. It returns the keys the fake read.
func promptWithDraft(t *testing.T, draft string, gxTypedI bool) (string, error) {
	t.Helper()
	p := newPty(t)
	p.Env = append(p.Env, agentfake.TUIDraftEnv+"="+draft)
	p.PromptGrace = 200 * time.Millisecond
	s := startPersonInputPty(t, p)
	if gxTypedI {
		gxharness.RecordInputPress(s.SessionID)
	}
	err := p.Prompt(s, "do it")
	return fakeKeysTyped(t, p, s), err
}

func TestPty_LoneIGxTypedIsClearedBeforeThePrompt(t *testing.T) {
	t.Parallel()
	keys, err := promptWithDraft(t, "i", true)
	if err != nil || !strings.HasSuffix(keys, "do it\r") || !strings.HasPrefix(keys, "\x15") {
		t.Fatalf("Prompt = %v, keys = %q; want one Ctrl+U then the prompt", err, keys)
	}
}

// A read between a resize and the child's next output is untrusted, so the
// draft check neither clears the `i` nor waits on it; the prompt types on.
func TestPty_ResizedReadIsNotTrustedByTheDraftCheck(t *testing.T) {
	t.Parallel()
	p := newPty(t)
	p.Env = append(p.Env, agentfake.TUIDraftEnv+"=i")
	p.PromptGrace = 200 * time.Millisecond
	s := startPersonInputPty(t, p)
	if err := os.WriteFile(filepath.Join(p.Root, s.Label, holder.ResizeBeforeReadFile), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	gxharness.RecordInputPress(s.SessionID)
	if err := p.Prompt(s, "do it"); err != nil {
		t.Fatalf("Prompt = %v; want it to type on past the untrusted read", err)
	}
	keys := fakeKeysTyped(t, p, s)
	if strings.Contains(keys, "\x15") || !strings.HasSuffix(keys, "do it\r") {
		t.Errorf("keys = %q; want the prompt typed with no clear key", keys)
	}
}

func TestPty_DraftsGxDidNotTypeStay(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		draft    string
		gxTypedI bool
	}{
		"longer draft after an i press": {"ix", true},
		"one-letter i gx did not type":  {"i", false},
		"a person's whole draft":        {"old draft", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			keys, err := promptWithDraft(t, tc.draft, tc.gxTypedI)
			if !errors.Is(err, claudeui.ErrInputNotEmpty) || !errors.Is(err, agentrunner.ErrNotDelivered) {
				t.Fatalf("Prompt = %v; want ErrNotDelivered holding ErrInputNotEmpty", err)
			}
			if strings.Contains(err.Error(), "after clearing") {
				t.Errorf("error = %q; want wording that claims no clear", err)
			}
			if keys != "" {
				t.Errorf("keys = %q; want nothing typed", keys)
			}
		})
	}
}

// A clear that leaves one `i` gets one more round, logged with a capture.
func TestPty_ExtraClearRoundRemovesTheILeftByTheFirst(t *testing.T) {
	t.Parallel()
	p := newPty(t)
	p.Env = append(p.Env, agentfake.TUIDraftEnv+"=i", agentfake.TUIClearLeavesIEnv+"=1")
	p.PromptGrace = 200 * time.Millisecond
	var logs bytes.Buffer
	p.SetLog(slog.New(slog.NewJSONHandler(&logs, nil)))
	s := startPersonInputPty(t, p)
	gxharness.RecordInputPress(s.SessionID)

	if err := p.Prompt(s, "do it"); err != nil {
		t.Fatalf("Prompt = %v; want delivered after the extra round", err)
	}
	if got := logs.String(); !strings.Contains(got, "extra clear round") || !strings.Contains(got, `"screen":`) {
		t.Errorf("log = %s; want the extra round with a capture", got)
	}
}

// A clear key that changes nothing on gx's own `i` is a hung pane.
func TestPty_ClearIgnoredOnGxI_IsHungPane(t *testing.T) {
	t.Parallel()
	p := newPty(t)
	p.Env = append(p.Env, agentfake.TUIDraftEnv+"=i", agentfake.TUIClearIgnoredEnv+"=1")
	p.PromptGrace = 200 * time.Millisecond
	s := startPersonInputPty(t, p)
	gxharness.RecordInputPress(s.SessionID)

	err := p.Prompt(s, "do it")
	var hung *claudeui.HungPaneError
	if !errors.As(err, &hung) || !errors.Is(err, agentrunner.ErrNotDelivered) {
		t.Fatalf("Prompt = %v; want a HungPaneError that is ErrNotDelivered", err)
	}
}
