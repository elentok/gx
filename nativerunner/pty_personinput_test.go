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
	"github.com/elentok/gx/nativerunner/typedprompt"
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

// draftPtyWith is a pty whose input holds draft, with a short prompt grace.
func draftPtyWith(t *testing.T, draft string, env ...string) *nativerunner.Pty {
	t.Helper()
	p := newPty(t)
	p.Env = append(append(p.Env, agentfake.TUIDraftEnv+"="+draft), env...)
	p.PromptGrace = 200 * time.Millisecond
	return p
}

func TestPty_PromptWaitsForDraftToGo(t *testing.T) {
	t.Parallel()
	p := draftPtyWith(t, "old draft")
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

func TestPty_LoneIGxTypedIsClearedBeforeThePrompt(t *testing.T) {
	t.Parallel()
	p := draftPtyWith(t, "i")
	s := startPersonInputPty(t, p)
	gxharness.RecordInputPress(s.SessionID)
	err := p.Prompt(s, "do it")
	keys := fakeKeysTyped(t, p, s)
	if err != nil || !strings.HasSuffix(keys, "do it\r") || !strings.HasPrefix(keys, "\x15") {
		t.Fatalf("Prompt = %v, keys = %q; want one Ctrl+U then the prompt", err, keys)
	}
}

// A read between a resize and the child's next output is untrusted, so the
// draft check neither clears the `i` nor waits on it; the prompt types on.
func TestPty_ResizedReadIsNotTrustedByTheDraftCheck(t *testing.T) {
	t.Parallel()
	p := draftPtyWith(t, "i")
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

// A draft stays and fails the prompt, unless it is gx's own last prompt with
// no person input since: that one is sent with an Enter first.
func TestPty_DraftsStayUnlessOwnUnsent(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		draft       string
		gxTypedI    bool
		saved       string // the prompt gx recorded as typed, "" for none
		personTypes bool   // a person types x after gx did
		env         []string
		resent      bool
	}{
		"longer draft after an i press": {draft: "ix", gxTypedI: true},
		"one-letter i gx did not type":  {draft: "i"},
		"a person's whole draft":        {draft: "old draft"},
		"other text than gx typed":      {draft: "old draft", saved: "older prompt"},
		// The record matches the box, so only the count can stop the Enter.
		"a person typed after gx": {draft: "old draft", saved: "old draftx", personTypes: true},
		"holder with no person count": {draft: "old draft", saved: "old draft",
			env: []string{holder.HolderDropOpEnv + "=" + holder.OpPersonCount}},
		"gx's own unsent prompt": {draft: "old draft", saved: "old draft", resent: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := draftPtyWith(t, tc.draft, tc.env...)
			if tc.resent {
				p.PromptGrace = 3 * time.Second
			}
			s := startPersonInputPty(t, p)
			dir := filepath.Join(p.Root, s.Label)
			if tc.gxTypedI {
				gxharness.RecordInputPress(s.SessionID)
			}
			if tc.saved != "" {
				if err := typedprompt.Save(dir, tc.saved, 0); err != nil {
					t.Fatal(err)
				}
			}
			want := ""
			if tc.personTypes {
				if err := attachTo(t, p, s).SendKey(screen.Key{Code: 'x', Text: "x"}); err != nil {
					t.Fatal(err)
				}
				want = "x"
				waitFakeKeys(t, p, s, want)
			}
			done := make(chan error, 1)
			go func() { done <- p.Prompt(s, "do it") }()
			if !tc.resent {
				err := <-done
				if !errors.Is(err, claudeui.ErrInputNotEmpty) || !errors.Is(err, agentrunner.ErrNotDelivered) {
					t.Fatalf("Prompt = %v; want ErrNotDelivered holding ErrInputNotEmpty", err)
				}
				if strings.Contains(err.Error(), "after clearing") {
					t.Errorf("error = %q; want wording that claims no clear", err)
				}
				if keys := fakeKeysTyped(t, p, s); keys != want {
					t.Errorf("keys = %q; want %q, nothing typed by gx", keys, want)
				}
				return
			}
			testutil.Poll(10*time.Second, 10*time.Millisecond, func() bool {
				return len(done) > 0 || fakeKeysTyped(t, p, s) != ""
			})
			// The old prompt's turn is running: the new one must not be typed yet.
			select {
			case err := <-done:
				t.Fatalf("Prompt = %v, keys = %q; want an Enter, then a wait", err, fakeKeysTyped(t, p, s))
			case <-time.After(300 * time.Millisecond):
			}
			if keys := fakeKeysTyped(t, p, s); keys != "\r" {
				t.Fatalf("keys while busy = %q; want only the Enter", keys)
			}
			ptyControl(t, p, s, agentfake.Control{Action: agentfake.ActionFinish})
			if err := <-done; err != nil {
				t.Fatalf("Prompt = %v; want delivered", err)
			}
			if keys := fakeKeysTyped(t, p, s); keys != "\rdo it\r" {
				t.Errorf("keys = %q; want the Enter, then the new prompt", keys)
			}
			if got, err := os.ReadFile(filepath.Join(dir, typedprompt.File)); !strings.Contains(string(got), `"do it"`) {
				t.Errorf("record = %s, %v; want the new prompt", got, err)
			}
		})
	}
}

// A clear that leaves one `i` gets one more round, logged with a capture.
func TestPty_ExtraClearRoundRemovesTheILeftByTheFirst(t *testing.T) {
	t.Parallel()
	p := draftPtyWith(t, "i", agentfake.TUIClearLeavesIEnv+"=1")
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
	p := draftPtyWith(t, "i", agentfake.TUIClearIgnoredEnv+"=1")
	s := startPersonInputPty(t, p)
	gxharness.RecordInputPress(s.SessionID)

	err := p.Prompt(s, "do it")
	var hung *claudeui.HungPaneError
	if !errors.As(err, &hung) || !errors.Is(err, agentrunner.ErrNotDelivered) {
		t.Fatalf("Prompt = %v; want a HungPaneError that is ErrNotDelivered", err)
	}
}
