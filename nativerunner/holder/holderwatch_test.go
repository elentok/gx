package holder_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner/screen"
	agentharness "github.com/elentok/gx/harness"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/testutil/agentfake"
)

// startTestHolder runs a holder in-process and dials it once holder.sock
// answers; finished closes when the holder returns.
func startTestHolder(t *testing.T, dir string, h agentharness.Harness, argv []string) (c *holder.HolderClient, finished chan struct{}) {
	t.Helper()
	finished = make(chan struct{})
	go func() {
		defer close(finished)
		_ = holder.RunTestHolder(dir, h, argv)
	}()
	waitFor(t, "holder.sock answers", func() bool {
		var err error
		c, err = holder.DialHolder(dir)
		return err == nil
	})
	return c, finished
}

func TestHolderWatch_StreamsStatusConversationAndExit(t *testing.T) {
	dir := shortTempDir(t)
	stop := filepath.Join(dir, "stop")
	w := &settableWatcher{}
	child := `printf '\033[1mbold\033[0m\n'; while [ ! -e "$1" ]; do sleep 0.05; done; exit 4`
	c, finished := startTestHolder(t, dir, settableHarness{w: w}, []string{"sh", "-c", child, "sh", stop})
	t.Cleanup(func() {
		_ = c.Stop()
		<-finished
	})
	if !c.Supports(holder.OpWatch) {
		t.Fatal("ping does not list watch")
	}
	watch, err := c.Watch()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = watch.Close() })

	next := func() holder.WatchMessage {
		t.Helper()
		m, err := watch.Next()
		if err != nil {
			t.Fatalf("watch: %v", err)
		}
		return m
	}
	if m := next(); m.Type != holder.StreamStatus || m.Status.State != agentharness.Starting {
		t.Errorf("first message = %+v; want the Starting status", m)
	}
	blocked := agentharness.Status{State: agentharness.Blocked, Blocked: agentharness.BlockedQuestion, Message: "Red or blue?"}
	w.set(blocked, "")
	if m := next(); m.Type != holder.StreamStatus || m.Status != blocked {
		t.Errorf("after a status change = %+v; want %+v", m, blocked)
	}
	w.set(blocked, "conv-1")
	if m := next(); m.Type != holder.StreamStatus || m.ConversationID != "conv-1" || m.Status != blocked {
		t.Errorf("after a conversation id change = %+v; want conv-1", m)
	}

	if err := os.WriteFile(stop, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if m := next(); m.Type != holder.StreamExit || m.ExitCode != 4 {
		t.Errorf("on exit = %+v; want exit code 4", m)
	}
	// The exit is only sent once the last screen is saved.
	last, err := os.ReadFile(filepath.Join(dir, holder.LastScreenFile))
	if err != nil || !strings.Contains(string(last), "bold") || !strings.Contains(string(last), "\x1b[") {
		t.Errorf("last screen = %q, %v; want styled rows", last, err)
	}
	if m, err := watch.Next(); err == nil {
		t.Errorf("after exit got %+v; want the stream closed", m)
	}
}

func TestHolderWatch_MissedTurnCountAloneSendsAStatus(t *testing.T) {
	dir := shortTempDir(t)
	w := &settableWatcher{}
	c, finished := startTestHolder(t, dir, settableHarness{w: w}, []string{"sh", "-c", "sleep 30"})
	t.Cleanup(func() {
		_ = c.Stop()
		<-finished
	})
	watch, err := c.Watch()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = watch.Close() })
	next := func() holder.WatchMessage {
		t.Helper()
		m, err := watch.Next()
		if err != nil {
			t.Fatalf("watch: %v", err)
		}
		return m
	}
	if m := next(); m.MissedTurns != 0 {
		t.Fatalf("first message missed turns = %d, want 0", m.MissedTurns)
	}

	w.setMissed(1)

	if m := next(); m.Type != holder.StreamStatus || m.MissedTurns != 1 {
		t.Errorf("after the count rose = %+v; want a status with 1 missed turn", m)
	}
}

func TestHolderWatch_PersonKeysWakeWatchersPlainKeysDoNot(t *testing.T) {
	dir := shortTempDir(t)
	c, finished := startTestHolder(t, dir, settableHarness{w: &settableWatcher{}}, []string{"sh", "-c", echoChild})
	t.Cleanup(func() {
		_ = c.Stop()
		<-finished
	})
	watch, err := c.Watch()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = watch.Close() })
	if m, err := watch.Next(); err != nil || m.Type != holder.StreamStatus {
		t.Fatalf("first message = %+v, %v; want the status", m, err)
	}

	wantCount := func(after string, want int64) {
		t.Helper()
		if got, known, err := c.PersonInputs(); err != nil || !known || got != want {
			t.Errorf("person count %s = %d, %v, %v; want %d", after, got, known, err, want)
		}
	}
	wantCount("at start", 0)

	// Plain keys come first: if they woke the stream, StreamInput would
	// arrive before the one the person keys send.
	if err := c.SendKeys("a\r"); err != nil {
		t.Fatal(err)
	}
	wantCount("after plain keys", 0)
	if err := c.SendPersonKeys("b\r"); err != nil {
		t.Fatal(err)
	}
	if m, err := watch.Next(); err != nil || m.Type != holder.StreamInput {
		t.Fatalf("after person keys = %+v, %v; want StreamInput", m, err)
	}
	waitForScreen(t, c, "got:b")

	// A person's text counts too, pasted or not.
	for _, paste := range []bool{false, true} {
		if err := c.TypePersonTextBy("c\r", paste); err != nil {
			t.Fatal(err)
		}
		if m, err := watch.Next(); err != nil || m.Type != holder.StreamInput {
			t.Fatalf("after person text (paste=%v) = %+v, %v; want StreamInput", paste, m, err)
		}
	}
	wantCount("after person keys and text", 3)

	a, err := c.Attach()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.Close() })
	if err := a.SendKey(screen.Key{Code: 'd', Text: "d"}); err != nil {
		t.Fatal(err)
	}
	if m, err := watch.Next(); err != nil || m.Type != holder.StreamInput {
		t.Fatalf("after an attach key = %+v, %v; want StreamInput", m, err)
	}
	wantCount("after an attach key", 4)
}

func TestHolderClient_PersonKeysWithoutTheOpFallBackToKeys(t *testing.T) {
	holder.SetHolderOptionalOps(t, []string{holder.OpWatch})
	_, c, _ := startHolder(t, echoChild)
	if c.Supports(holder.OpPersonKeys) {
		t.Fatal("holder lists person-keys")
	}
	waitForScreen(t, c, "ready")
	if err := c.SendPersonKeys("k\r"); err != nil {
		t.Fatal(err)
	}
	waitForScreen(t, c, "got:k")
	if err := c.TypePersonTextBy("t\r", false); err != nil {
		t.Fatal(err)
	}
	waitForScreen(t, c, "got:t")
}

func TestHolderWatch_IdleStreamDoesNoPeriodicWork(t *testing.T) {
	dir := shortTempDir(t)
	w := &settableWatcher{}
	c, finished := startTestHolder(t, dir, settableHarness{w: w}, []string{"sh", "-c", "sleep 30"})
	t.Cleanup(func() {
		_ = c.Stop()
		<-finished
	})
	watch, err := c.Watch()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = watch.Close() })
	if m, err := watch.Next(); err != nil || m.Type != holder.StreamStatus {
		t.Fatalf("first message = %+v, %v; want a status", m, err)
	}

	before := w.statusReads()
	time.Sleep(500 * time.Millisecond)
	if after := w.statusReads(); after != before {
		t.Errorf("an idle watch read the status %d more times; want none", after-before)
	}

	working := agentharness.Status{State: agentharness.Working}
	w.set(working, "")
	if m, err := watch.Next(); err != nil || m.Status != working {
		t.Errorf("after a change = %+v, %v; want %+v", m, err, working)
	}
}

func TestHolderWatch_ClosesWithoutExitWhenHolderDies(t *testing.T) {
	dir := shortTempDir(t)
	launcher := exec.Command(os.Args[0], "--session-id", "s", "--dir", dir, "--", "sh", "-c", "sleep 30")
	launcher.Env = append(os.Environ(), holder.HolderLaunchEnv+"=1")
	out, err := launcher.Output()
	if err != nil {
		t.Fatalf("launcher: %v", err)
	}
	pid, err := strconv.Atoi(string(out))
	if err != nil {
		t.Fatalf("launcher printed %q", out)
	}
	t.Cleanup(func() { _ = syscall.Kill(-pid, syscall.SIGKILL) })
	var c *holder.HolderClient
	waitFor(t, "holder.sock answers", func() bool {
		c, err = holder.DialHolder(dir)
		return err == nil
	})
	watch, err := c.Watch()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = watch.Close() })
	if m, err := watch.Next(); err != nil || m.Type != holder.StreamStatus {
		t.Fatalf("first message = %+v, %v; want a status", m, err)
	}

	if err := syscall.Kill(pid, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	if m, err := watch.Next(); err == nil {
		t.Errorf("after the holder died got %+v; want the stream closed without exit", m)
	}
}

func TestHolderWatch_OlderHolderDoesNotListIt(t *testing.T) {
	holder.SetHolderOptionalOps(t, nil)
	dir := shortTempDir(t)
	c, finished := startTestHolder(t, dir, settableHarness{w: &settableWatcher{}}, []string{"sh", "-c", "sleep 30"})
	t.Cleanup(func() {
		_ = c.Stop()
		<-finished
	})
	if c.Supports(holder.OpWatch) {
		t.Error("an older holder lists watch")
	}
}

func TestHolder_SetsAgentSessionInChildEnv(t *testing.T) {
	dir := shortTempDir(t)
	child := `printf 'session=%s\n' "$` + holder.AgentSessionEnv + `"`
	if err := holder.RunTestSessionHolder(dir, settableHarness{w: &settableWatcher{}}, "gx-42", []string{"sh", "-c", child}); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, holder.RawLogFile))
	if !strings.Contains(string(raw), "session=gx-42") {
		t.Errorf("raw.log = %q; want the child to see the gx session id", raw)
	}
}

// settableHarness is a harness whose Watch reports what the test sets.
type settableHarness struct {
	agentharness.Harness
	w *settableWatcher
}

func (h settableHarness) Watch(int, time.Time, agentharness.Screen, <-chan struct{}) (agentharness.Watcher, error) {
	return h.w, nil
}

func (settableHarness) DisplayName([]byte) (string, bool) { return "", false }

type settableWatcher struct {
	mu             sync.Mutex
	status         agentharness.Status
	conversationID string
	onChange       func()
	ready          agentharness.ReadySignal
	missed         int
	// reads counts Status calls.
	reads int
}

func (w *settableWatcher) set(s agentharness.Status, conversationID string) {
	w.mu.Lock()
	w.status, w.conversationID = s, conversationID
	onChange := w.onChange
	w.mu.Unlock()
	if onChange != nil {
		onChange()
	}
}

func (w *settableWatcher) OnChange(f func()) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.onChange = f
}

func (w *settableWatcher) Status() agentharness.Status {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.reads++
	return w.status
}

func (w *settableWatcher) statusReads() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.reads
}

func (w *settableWatcher) ConversationID() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.conversationID
}

func (w *settableWatcher) Program(agentharness.ProgramReport) {}

func (w *settableWatcher) Ready() agentharness.ReadySignal {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.ready
}

func (w *settableWatcher) MissedTurns() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.missed
}

func (w *settableWatcher) setMissed(n int) {
	w.mu.Lock()
	w.missed = n
	onChange := w.onChange
	w.mu.Unlock()
	if onChange != nil {
		onChange()
	}
}

func (w *settableWatcher) setReady(s agentharness.ReadySignal) {
	w.mu.Lock()
	w.ready = s
	onChange := w.onChange
	w.mu.Unlock()
	if onChange != nil {
		onChange()
	}
}

// screenReadyHarness's watcher is ready only once the screen shows "READY",
// and never calls OnChange: the screen is its sole evidence.
type screenReadyHarness struct {
	agentharness.Harness
}

func (screenReadyHarness) Watch(_ int, _ time.Time, scr agentharness.Screen, _ <-chan struct{}) (agentharness.Watcher, error) {
	return &screenReadyWatcher{settableWatcher: &settableWatcher{}, scr: scr}, nil
}

func (screenReadyHarness) DisplayName([]byte) (string, bool) { return "", false }

type screenReadyWatcher struct {
	*settableWatcher
	scr agentharness.Screen
}

func (w *screenReadyWatcher) Ready() agentharness.ReadySignal {
	if strings.Contains(strings.Join(w.scr.Rows(), "\n"), "READY") {
		return agentharness.ReadyOSC7501
	}
	return ""
}

func TestHolderWatch_ScreenOnlyReadyNeedsNoOtherStatusEvent(t *testing.T) {
	dir := shortTempDir(t)
	show := filepath.Join(dir, "show")
	child := `while [ ! -e "$1" ]; do sleep 0.05; done; echo READY; sleep 30`
	c, finished := startTestHolder(t, dir, screenReadyHarness{}, []string{"sh", "-c", child, "sh", show})
	t.Cleanup(func() {
		_ = c.Stop()
		<-finished
	})
	watch, err := c.Watch()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = watch.Close() })

	if m, err := watch.Next(); err != nil || m.Ready != "" {
		t.Fatalf("first message = %+v, %v; want a status that is not ready", m, err)
	}
	if err := os.WriteFile(show, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if m, err := watch.Next(); err != nil || m.Type != holder.StreamStatus || m.Ready != agentharness.ReadyOSC7501 {
		t.Errorf("after the screen shows ready = %+v, %v; want ready by %q", m, err, agentharness.ReadyOSC7501)
	}
}

func TestHolderWatch_ReportsReadySignal(t *testing.T) {
	dir := shortTempDir(t)
	w := &settableWatcher{}
	c, finished := startTestHolder(t, dir, settableHarness{w: w}, []string{"sh", "-c", "sleep 30"})
	t.Cleanup(func() {
		_ = c.Stop()
		<-finished
	})
	watch, err := c.Watch()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = watch.Close() })

	if m, err := watch.Next(); err != nil || m.Type != holder.StreamStatus || m.Ready != "" {
		t.Fatalf("first message = %+v, %v; want a status that is not ready", m, err)
	}
	w.setReady(agentharness.ReadyOSC7501)
	if m, err := watch.Next(); err != nil || m.Type != holder.StreamStatus || m.Ready != agentharness.ReadyOSC7501 {
		t.Errorf("after ready = %+v, %v; want ready by %q", m, err, agentharness.ReadyOSC7501)
	}
}

func TestHolderWatch_ReportsDialogChanges(t *testing.T) {
	t.Parallel()
	permission := agentfake.BashPermissionDialog("ls")
	overlay := []string{"Question 1/1 (1 unanswered)", "Which color?", "› 1. red", "  2. None of the above", "enter to submit answer"}
	addDir := func(dir string) []string {
		return []string{"Adding a new directory", dir, "❯ 1. Yes, add it", "  2. No"}
	}
	// Each step is a screen that differs from the one before it.
	for name, steps := range map[string][][]string{
		"claude permission": {
			permission,
			swapped(permission, "❯ 1. Yes", "  1. Yes", "  2. No", "❯ 2. No"),
			agentfake.BashPermissionDialog("ls -a"),
		},
		"claude question": {
			agentfake.AskDialogRows("Which color?", "red", "blue"),
			swapped(agentfake.AskDialogRows("Which color?", "red", "blue"), "❯ 1. red", "  1. red", "  2. blue", "❯ 2. blue"),
			agentfake.AskDialogRows("Which size?", "red", "blue"),
		},
		"claude add directory": {addDir("/tmp/a"), addDir("/tmp/b")},
		"codex question": {
			overlay,
			swapped(overlay, "› 1. red", "  1. red", "  2. None of the above", "› 2. None of the above"),
			swapped(overlay, "Which color?", "Which size?"),
		},
		"codex approval": {agentfake.CodexApprovalDialog("ls"), agentfake.CodexApprovalDialog("rm")},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := shortTempDir(t)
			w := &settableWatcher{}
			// The child shows the screen file named by each input line.
			child := `stty -echo; echo ready; while read -r f; do cat "$1/$f"; done`
			c, finished := startTestHolder(t, dir, settableHarness{w: w}, []string{"sh", "-c", child, "sh", dir})
			t.Cleanup(func() {
				_ = c.Stop()
				<-finished
			})
			waitForScreen(t, c, "ready")
			outputs := 0
			// output writes text and a marker, and waits for the screen to show it.
			output := func(text string) {
				t.Helper()
				outputs++
				file := strconv.Itoa(outputs)
				marker := "shown " + file + "."
				if err := os.WriteFile(filepath.Join(dir, file), []byte(text+"\r\n\r\n"+marker), 0o644); err != nil {
					t.Fatal(err)
				}
				if err := c.SendKeys(file + "\r"); err != nil {
					t.Fatal(err)
				}
				waitForScreen(t, c, marker)
			}
			show := func(rows []string) {
				t.Helper()
				output("\x1b[2J\x1b[H" + strings.Join(rows, "\r\n"))
			}
			watch, err := c.Watch()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = watch.Close() })
			// A lost message would block Next for good.
			timer := time.AfterFunc(20*time.Second, func() { _ = watch.Close() })
			t.Cleanup(func() { timer.Stop() })
			var last holder.WatchMessage
			// next skips the messages of a half-drawn screen.
			next := func(what string, ok func(holder.WatchMessage) bool) {
				t.Helper()
				for {
					m, err := watch.Next()
					if err != nil {
						t.Fatalf("waiting for %s: %v; last = %+v", what, err, last)
					}
					last = m
					if ok(m) {
						return
					}
				}
			}

			// A dialog on a session that is not blocked is not read.
			show(steps[0])
			working := agentharness.Status{State: agentharness.Working}
			w.set(working, "")
			next("the working status", func(m holder.WatchMessage) bool { return m.Status == working })
			if last.Dialog != "" {
				t.Errorf("working: dialog = %q, want none", last.Dialog)
			}

			show([]string{"thinking"})
			blocked := agentharness.Status{State: agentharness.Blocked, Blocked: agentharness.BlockedPermission}
			w.set(blocked, "")
			next("the blocked status", func(m holder.WatchMessage) bool { return m.Status == blocked })
			if last.Dialog != "" {
				t.Errorf("blocked with no dialog: dialog = %q, want none", last.Dialog)
			}

			seen := map[string]bool{"": true}
			for i, rows := range steps {
				show(rows)
				next(fmt.Sprintf("a new dialog at step %d", i), func(m holder.WatchMessage) bool { return !seen[m.Dialog] })
				// A redraw can send the half-drawn screen first; a conversation
				// change reads the settled one.
				drawn := fmt.Sprintf("drawn-%d", i)
				w.set(blocked, drawn)
				next(drawn, func(m holder.WatchMessage) bool { return m.ConversationID == drawn })
				settled := last.Dialog
				if seen[settled] {
					t.Errorf("step %d: settled dialog %q was seen before", i, settled)
				}
				seen[settled] = true

				// Output below the dialog leaves it as it is, so the very next
				// message is the conversation change.
				output("\r\n\r\nnoise")
				noisy := fmt.Sprintf("noisy-%d", i)
				w.set(blocked, noisy)
				m, err := watch.Next()
				if err != nil || m.ConversationID != noisy || m.Dialog != settled {
					t.Fatalf("step %d: after other output = %+v, %v; want only %s with the same dialog", i, m, err, noisy)
				}
				last = m
			}

			show([]string{"done"})
			next("the dialog to go", func(m holder.WatchMessage) bool { return m.Dialog == "" })
		})
	}
}

// swapped is rows with each old row of the pairs replaced by its new one.
func swapped(rows []string, pairs ...string) []string {
	out := slices.Clone(rows)
	for i := 0; i < len(pairs); i += 2 {
		out[slices.Index(out, pairs[i])] = pairs[i+1]
	}
	return out
}

func TestComposerSeen_SetOnceAndStays(t *testing.T) {
	// ❯ then U+00A0 is the composer; the later line is a repaint.
	_, c, _ := startHolder(t, `printf 'booting\n'; sleep 0.3; printf '\342\235\257\302\240Try\n'; printf 'drawn\n'; while read -r l; do :; done`)
	waitFor(t, "composer seen", func() bool {
		seen, known, err := c.ComposerSeen()
		return err == nil && known && seen
	})
	waitForScreen(t, c, "drawn")
	if seen, _, _ := c.ComposerSeen(); !seen {
		t.Error("flag cleared after later output")
	}
}

func TestComposerSeen_MenuStreamStaysUnset(t *testing.T) {
	// A menu draws ❯ then a cursor move (ESC[4G), never ❯ plus U+00A0.
	_, c, _ := startHolder(t, `printf '\342\235\257\033[4G No, exit\nmenu-drawn\n'; while read -r l; do :; done`)
	waitForScreen(t, c, "menu-drawn")
	seen, known, err := c.ComposerSeen()
	if err != nil || !known || seen {
		t.Errorf("ComposerSeen = %v, %v, %v; want unset on a known holder", seen, known, err)
	}
}

func TestComposerSeen_OldHolderReadsUnknown(t *testing.T) {
	holder.SetHolderOptionalOps(t, nil)
	_, c, _ := startHolder(t, echoChild)
	seen, known, err := c.ComposerSeen()
	if err != nil || known || seen {
		t.Errorf("ComposerSeen = %v, %v, %v; want unknown", seen, known, err)
	}
}
