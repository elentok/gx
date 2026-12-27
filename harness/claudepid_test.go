package harness

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/transcript"
)

func writePidFile(t *testing.T, dir string, startedAt time.Time, fields string) {
	t.Helper()
	data := fmt.Sprintf(`{"pid":4242,"sessionId":"conv-1","startedAt":%d%s}`, startedAt.UnixMilli(), fields)
	if err := os.WriteFile(filepath.Join(dir, "4242.json"), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestPidWatcher_IgnoresFileFromBeforeSpawn(t *testing.T) {
	dir := t.TempDir()
	spawned := time.Now()
	w := newPidWatcher(dir, 4242, spawned)

	writePidFile(t, dir, spawned.Add(-time.Hour), `,"status":"idle"`)
	w.poll()
	if s, _ := w.PidState(); s != nil {
		t.Fatalf("stale file from a reused pid read as %+v", *s)
	}
	if got := w.Status(); got.State != Starting {
		t.Fatalf("stale file: Status = %+v, want Starting", got)
	}

	// Claude's startedAt is a little after the spawn; slack covers rounding.
	writePidFile(t, dir, spawned.Add(-time.Second), `,"status":"idle"`)
	w.poll()
	if s, turn := w.PidState(); s == nil || s.Status != ClaudeIdle || turn != 0 {
		t.Fatalf("fresh file: got %v at turn %d", s, turn)
	}
}

func TestPidWatcher_FreshIdleIsNotATurn(t *testing.T) {
	dir := t.TempDir()
	spawned := time.Now()
	w := newPidWatcher(dir, 4242, spawned)

	writePidFile(t, dir, spawned, ``)
	w.poll()
	writePidFile(t, dir, spawned, `,"status":"idle"`)
	w.poll()
	if s, turn := w.PidState(); s == nil || s.Status != ClaudeIdle || turn != 0 {
		t.Fatalf("fresh idle: got %v at turn %d, want idle at turn 0", s, turn)
	}
	writePidFile(t, dir, spawned, `,"status":"busy"`)
	w.poll()
	if _, turn := w.PidState(); turn != 1 {
		t.Fatalf("busy after idle: turn = %d, want 1", turn)
	}
}

func TestPidWatcher_FirstNonIdleReadCounts(t *testing.T) {
	for _, status := range []string{"busy", "shell"} {
		t.Run(status, func(t *testing.T) {
			dir := t.TempDir()
			spawned := time.Now()
			w := newPidWatcher(dir, 4242, spawned)
			writePidFile(t, dir, spawned, `,"status":"`+status+`"`)
			w.poll()
			if _, turn := w.PidState(); turn != 1 {
				t.Fatalf("first %s read: turn = %d, want 1", status, turn)
			}
		})
	}
}

func TestPidWatcher_Ready(t *testing.T) {
	spawned := time.Now()
	newWatcher := func(t *testing.T) (*PidWatcher, string, *time.Time) {
		dir := t.TempDir()
		w := newPidWatcher(dir, 4242, spawned)
		clock := spawned
		w.now = func() time.Time { return clock }
		return w, dir, &clock
	}
	pidIdle := func(t *testing.T, w *PidWatcher, dir string) {
		writePidFile(t, dir, spawned, `,"status":"idle"`)
		w.poll()
	}

	t.Run("not ready before any signal", func(t *testing.T) {
		w, dir, _ := newWatcher(t)
		writePidFile(t, dir, spawned, `,"status":"busy"`)
		w.poll()
		if got := w.Ready(); got != "" {
			t.Fatalf("Ready = %q, want none", got)
		}
	})
	t.Run("pid file idle alone", func(t *testing.T) {
		w, dir, _ := newWatcher(t)
		pidIdle(t, w, dir)
		if got := w.Ready(); got != ReadyPidFile {
			t.Fatalf("Ready = %q, want %q", got, ReadyPidFile)
		}
	})
	t.Run("OSC 7501 alone", func(t *testing.T) {
		w, _, _ := newWatcher(t)
		w.Program(ProgramReport{State: "done", Progress: -1})
		if got := w.Ready(); got != ReadyOSC7501 {
			t.Fatalf("Ready = %q, want %q", got, ReadyOSC7501)
		}
	})
	t.Run("earliest signal wins and stays", func(t *testing.T) {
		w, dir, clock := newWatcher(t)
		w.Program(ProgramReport{State: "done", Progress: -1})
		*clock = clock.Add(time.Second)
		pidIdle(t, w, dir)
		if got := w.Ready(); got != ReadyOSC7501 {
			t.Fatalf("OSC first: Ready = %q, want %q", got, ReadyOSC7501)
		}

		w, dir, clock = newWatcher(t)
		pidIdle(t, w, dir)
		*clock = clock.Add(time.Second)
		w.Program(ProgramReport{State: "done", Progress: -1})
		if got := w.Ready(); got != ReadyPidFile {
			t.Fatalf("pid file first: Ready = %q, want %q", got, ReadyPidFile)
		}
	})
	t.Run("ignored while blocked", func(t *testing.T) {
		w, _, _ := newWatcher(t)
		w.Program(ProgramReport{State: "blocked", Kind: "permission", Progress: -1})
		if got := w.Ready(); got != "" {
			t.Fatalf("Blocked: Ready = %q, want none", got)
		}
		w.Program(ProgramReport{State: "done", Progress: -1})
		if got := w.Ready(); got == "" {
			t.Fatal("after Blocked ended: Ready = none, want a signal")
		}
	})
}

func TestPidWatcher_IgnoresFileWithoutStartedAt(t *testing.T) {
	dir := t.TempDir()
	w := newPidWatcher(dir, 4242, time.Now())
	if err := os.WriteFile(filepath.Join(dir, "4242.json"), []byte(`{"pid":4242,"status":"idle"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	w.poll()
	if s, _ := w.PidState(); s != nil {
		t.Fatalf("file without startedAt read as %+v", *s)
	}
}

func TestPidWatcher_OnChangeOnlyOnChange(t *testing.T) {
	dir := t.TempDir()
	spawned := time.Now()
	w := newPidWatcher(dir, 4242, spawned)
	changes := 0
	w.OnChange(func() { changes++ })

	w.poll()
	if changes != 0 {
		t.Fatalf("no file: %d changes, want 0", changes)
	}
	writePidFile(t, dir, spawned, `,"status":"busy"`)
	w.poll()
	w.poll()
	if changes != 1 {
		t.Fatalf("first status, polled twice: %d changes, want 1", changes)
	}
	writePidFile(t, dir, spawned, `,"status":"waiting","waitingFor":"permission prompt"`)
	w.poll()
	if changes != 2 {
		t.Fatalf("new status: %d changes, want 2", changes)
	}
	w.Hold()
	w.Release()
	if changes != 3 {
		t.Fatalf("release: %d changes, want 3", changes)
	}
}

func TestPidWatcher_ReportsSessionStatus(t *testing.T) {
	dir := t.TempDir()
	spawned := time.Now()
	w := newPidWatcher(dir, 4242, spawned)
	w.poll()
	if got := w.Status(); got != (Status{State: Starting}) {
		t.Fatalf("before the file: Status = %+v, want Starting", got)
	}
	if got := w.ConversationID(); got != "" {
		t.Fatalf("before the file: ConversationID = %q, want empty", got)
	}

	cases := []struct {
		fields string
		want   Status
	}{
		{`,"status":"busy"`, Status{State: Working}},
		{`,"status":"shell"`, Status{State: Working, Background: true}},
		{`,"status":"idle"`, Status{State: Idle}},
		{`,"status":"waiting","waitingFor":"permission prompt"`, Status{State: Blocked, Blocked: BlockedPermission, Message: "permission prompt"}},
		{`,"status":"waiting","waitingFor":"input needed"`, Status{State: Blocked, Blocked: BlockedQuestion, Message: "input needed"}},
		{`,"status":"waiting","waitingFor":"dialog open"`, Status{State: Blocked, Blocked: BlockedDialog, Message: "dialog open"}},
	}
	for _, c := range cases {
		writePidFile(t, dir, spawned, c.fields)
		w.poll()
		if got := w.Status(); got != c.want {
			t.Errorf("%s: Status = %+v, want %+v", c.fields, got, c.want)
		}
	}
	if got := w.ConversationID(); got != "conv-1" {
		t.Errorf("ConversationID = %q, want conv-1", got)
	}
}

func TestPidWatcher_AskHoldMarkerBlocksOnAQuestion(t *testing.T) {
	deadPid := func() int {
		c := exec.Command("true")
		if err := c.Run(); err != nil {
			t.Fatal(err)
		}
		return c.Process.Pid
	}
	setup := func(t *testing.T, stream string) (*PidWatcher, string) {
		sessions, holder := t.TempDir(), t.TempDir()
		spawned := time.Now()
		w := newPidWatcher(sessions, 4242, spawned)
		writePidFile(t, sessions, spawned, `,"status":"busy"`)
		w.SetAskDir(holder)
		w.poll()
		feedOSC7501(w, stream)
		return w, holder
	}
	blocked := Status{State: Blocked, Blocked: BlockedQuestion}
	for name, stream := range map[string]string{"busy": "", "osc working": "\x1b]7501;state=working:app=claude\a"} {
		t.Run(name, func(t *testing.T) {
			w, holder := setup(t, stream)
			if got := w.Status(); got != (Status{State: Working}) {
				t.Fatalf("before the marker: Status = %+v, want Working", got)
			}
			changes := 0
			w.OnChange(func() { changes++ })
			remove, err := AskHoldMarker(holder, os.Getpid())
			if err != nil {
				t.Fatal(err)
			}
			w.poll()
			if got := w.Status(); got != blocked {
				t.Errorf("held: Status = %+v, want Blocked/question", got)
			}
			remove()
			w.poll()
			if got := w.Status(); got != (Status{State: Working}) {
				t.Errorf("released: Status = %+v, want Working", got)
			}
			if changes != 2 {
				t.Errorf("changes = %d, want one per edge", changes)
			}
		})
	}
	t.Run("a dead pid's marker is ignored and deleted", func(t *testing.T) {
		w, holder := setup(t, "")
		if _, err := AskHoldMarker(holder, deadPid()); err != nil {
			t.Fatal(err)
		}
		w.poll()
		if got := w.Status(); got != (Status{State: Working}) {
			t.Errorf("Status = %+v, want Working", got)
		}
		if askHeld(holder) {
			t.Error("stale marker still counts")
		}
	})
}

// feedOSC7501 hands w every report in a recorded byte stream.
func feedOSC7501(w *PidWatcher, stream string) {
	var p ProgramStatusParser
	_, reports := p.Feed([]byte(stream))
	for _, r := range reports {
		w.Program(r)
	}
}

func TestPidWatcher_ProgramStatusOverPidFile(t *testing.T) {
	b64 := base64.StdEncoding.EncodeToString
	const dialogOpen = `,"status":"waiting","waitingFor":"dialog open"`
	picker := Status{State: Blocked, Blocked: BlockedDialog, Message: "dialog open"}
	t.Run("OSC wins again after the picker closes, and a held ask over it", func(t *testing.T) {
		dir, holder := t.TempDir(), t.TempDir()
		spawned := time.Now()
		w := newPidWatcher(dir, 4242, spawned)
		w.SetAskDir(holder)
		feedOSC7501(w, "\x1b]7501;state=working:app=claude\a")
		writePidFile(t, dir, spawned, dialogOpen)
		w.poll()
		if got := w.Status(); got != picker {
			t.Errorf("open: Status = %+v, want %+v", got, picker)
		}
		remove, err := AskHoldMarker(holder, os.Getpid())
		if err != nil {
			t.Fatal(err)
		}
		w.poll()
		if got := w.Status(); got != (Status{State: Blocked, Blocked: BlockedQuestion}) {
			t.Errorf("held: Status = %+v, want Blocked/question", got)
		}
		remove()
		writePidFile(t, dir, spawned, `,"status":"idle"`)
		w.poll()
		if got := w.Status(); got != (Status{State: Working}) {
			t.Errorf("closed: Status = %+v, want the OSC Working", got)
		}
	})
	cases := []struct {
		name   string
		pid    string // "" leaves the pid file unwritten
		stream string
		want   Status
	}{
		{"osc before the pid file ends Starting", "", "\x1b]7501;state=working:app=claude\a", Status{State: Working}},
		{"working wins over idle", `,"status":"idle"`, "\x1b]7501;state=working:app=claude\a", Status{State: Working}},
		{"done is a finished turn", `,"status":"busy"`, "\x1b]7501;state=working:app=claude\a\x1b]7501;state=done:app=claude\a", Status{State: Idle}},
		{"done with no shell is Idle", `,"status":"idle"`, "\x1b]7501;state=done:app=claude\a", Status{State: Idle}},
		{"done with a background shell is Working +bg", `,"status":"shell"`, "\x1b]7501;state=working:app=claude\a\x1b]7501;state=done:app=claude\a", Status{State: Working, Background: true}},
		{"working with a background shell is Working +bg", `,"status":"shell"`, "\x1b]7501;state=working:app=claude:msg=" + b64([]byte("3 shells still running")) + "\a", Status{State: Working, Background: true}},
		{"a cancel with a background shell stays a cancel", `,"status":"shell"`, "\x1b]7501;state=idle:app=claude\a", Status{State: Idle, Cancelled: true}},
		{"idle is a cancel", `,"status":"busy"`, "\x1b]7501;state=idle:app=claude\x1b\\", Status{State: Idle, Cancelled: true}},
		{"blocked permission", `,"status":"busy"`, "\x1b]7501;state=blocked:app=claude:kind=permission:msg=" + b64([]byte("Allow Bash?")) + "\a", Status{State: Blocked, Blocked: BlockedPermission, Message: "Allow Bash?"}},
		{"blocked question", `,"status":"busy"`, "\x1b]7501;state=blocked:app=claude:kind=question:msg=" + b64([]byte("Which one?")) + "\a", Status{State: Blocked, Blocked: BlockedQuestion, Message: "Which one?"}},
		{"clear falls back to the pid file", `,"status":"shell"`, "\x1b]7501;state=working:app=claude\a\x1b]7501;state=clear:app=claude\a", Status{State: Working, Background: true}},
		{"a task report leaves the session status", `,"status":"idle"`, "\x1b]7501;state=working:app=claude:id=t1\a", Status{State: Idle}},
		{"an open picker wins over working", dialogOpen, "\x1b]7501;state=working:app=claude\a", picker},
		{"an open picker wins over done", dialogOpen, "\x1b]7501;state=done:app=claude\a", picker},
		{"an open picker wins over idle", dialogOpen, "\x1b]7501;state=idle:app=claude\a", picker},
		{"an open picker wins over a blocked question", dialogOpen, "\x1b]7501;state=blocked:app=claude:kind=question\a", picker},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			spawned := time.Now()
			w := newPidWatcher(dir, 4242, spawned)
			if c.pid != "" {
				writePidFile(t, dir, spawned, c.pid)
				w.poll()
			}
			feedOSC7501(w, c.stream)
			if got := w.Status(); got != c.want {
				t.Errorf("Status = %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestPidWatcher_TurnBumps(t *testing.T) {
	dir := t.TempDir()
	spawned := time.Now()
	w := newPidWatcher(dir, 4242, spawned)
	turn := func() int { _, n := w.PidState(); return n }
	want := func(step string, n int) {
		t.Helper()
		if got := turn(); got != n {
			t.Fatalf("%s: turn = %d, want %d", step, got, n)
		}
	}

	writePidFile(t, dir, spawned, `,"status":"busy"`)
	w.poll()
	want("first status", 1)
	feedOSC7501(w, "\x1b]7501;state=working:app=claude\a")
	want("session-wide working", 2)
	feedOSC7501(w, "\x1b]7501;state=working:app=claude:id=t1\a")
	want("per-task working", 2)
	feedOSC7501(w, "\x1b]7501;state=done:app=claude\a")
	want("done", 2)
	writePidFile(t, dir, spawned, `,"status":"waiting","waitingFor":"input needed"`)
	w.poll()
	want("waiting", 3)
	data := fmt.Sprintf(`{"pid":4242,"sessionId":"conv-2","startedAt":%d,"status":"waiting","waitingFor":"input needed"}`, spawned.UnixMilli())
	if err := os.WriteFile(filepath.Join(dir, "4242.json"), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	w.poll()
	want("new sessionId", 4)
	w.poll()
	want("same sessionId", 4)
}

// Claude going from shell to idle only ends a background wait. Counted as a
// turn, it reads as the start of a prompt that is still unsent in the box.
func TestPidWatcher_ShellToIdleIsNotATurn(t *testing.T) {
	rows := []struct {
		name, from, to, session string
		want                    int
	}{
		{name: "shell to idle", from: `"status":"shell"`, to: `"status":"idle"`, session: "conv-1", want: 0},
		{name: "idle to shell", from: `"status":"idle"`, to: `"status":"shell"`, session: "conv-1", want: 1},
		{name: "busy to idle", from: `"status":"busy"`, to: `"status":"idle"`, session: "conv-1", want: 1},
		{name: "waiting to idle", from: `"status":"waiting"`, to: `"status":"idle"`, session: "conv-1", want: 1},
		{name: "shell to idle in a new session", from: `"status":"shell"`, to: `"status":"idle"`, session: "conv-2", want: 1},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			dir := t.TempDir()
			spawned := time.Now()
			w := newPidWatcher(dir, 4242, spawned)
			changes := 0
			w.OnChange(func() { changes++ })

			writePidFile(t, dir, spawned, ","+row.from)
			w.poll()
			_, before := w.PidState()
			changes = 0

			data := fmt.Sprintf(`{"pid":4242,"sessionId":%q,"startedAt":%d,%s}`, row.session, spawned.UnixMilli(), row.to)
			if err := os.WriteFile(filepath.Join(dir, "4242.json"), []byte(data), 0o600); err != nil {
				t.Fatal(err)
			}
			w.poll()

			if _, after := w.PidState(); after-before != row.want {
				t.Errorf("turns added = %d, want %d", after-before, row.want)
			}
			if changes == 0 {
				t.Error("OnChange did not fire for the status change")
			}
		})
	}
}

func TestPidWatcher_MissedTurn(t *testing.T) {
	rows := []struct {
		name         string
		from, to     string
		session      string
		wantTurns    int
		wantMissed   int
		wantOnChange bool
	}{
		{name: "idle with a later stamp", from: `"status":"idle","statusUpdatedAt":1`, to: `"status":"idle","statusUpdatedAt":2`, session: "conv-1", wantTurns: 1, wantMissed: 1, wantOnChange: true},
		{name: "same stamp", from: `"status":"idle","statusUpdatedAt":1`, to: `"status":"idle","statusUpdatedAt":1`, session: "conv-1"},
		{name: "no stamp", from: `"status":"idle"`, to: `"status":"idle"`, session: "conv-1"},
		{name: "stamp appears", from: `"status":"idle"`, to: `"status":"idle","statusUpdatedAt":2`, session: "conv-1"},
		{name: "new session", from: `"status":"idle","statusUpdatedAt":1`, to: `"status":"idle","statusUpdatedAt":2`, session: "conv-2", wantTurns: 1, wantOnChange: true},
		{name: "busy to idle", from: `"status":"busy","statusUpdatedAt":1`, to: `"status":"idle","statusUpdatedAt":2`, session: "conv-1", wantTurns: 1, wantOnChange: true},
		{name: "starting to idle", from: `"statusUpdatedAt":1`, to: `"status":"idle","statusUpdatedAt":2`, session: "conv-1", wantOnChange: true},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			dir := t.TempDir()
			spawned := time.Now()
			w := newPidWatcher(dir, 4242, spawned)
			changes := 0
			w.OnChange(func() { changes++ })
			writePidFile(t, dir, spawned, ","+row.from)
			w.poll()
			_, before := w.PidState()
			changes = 0

			data := fmt.Sprintf(`{"pid":4242,"sessionId":%q,"startedAt":%d,%s}`, row.session, spawned.UnixMilli(), row.to)
			if err := os.WriteFile(filepath.Join(dir, "4242.json"), []byte(data), 0o600); err != nil {
				t.Fatal(err)
			}
			w.poll()

			if _, after := w.PidState(); after-before != row.wantTurns {
				t.Errorf("turns added = %d, want %d", after-before, row.wantTurns)
			}
			if got := w.MissedTurns(); got != row.wantMissed {
				t.Errorf("missed turns = %d, want %d", got, row.wantMissed)
			}
			if (changes > 0) != row.wantOnChange {
				t.Errorf("OnChange calls = %d, want fired = %v", changes, row.wantOnChange)
			}
		})
	}
}

func TestPidWatcher_ProgramState(t *testing.T) {
	w := newPidWatcher(t.TempDir(), 4242, time.Now())
	if got := w.ProgramState(); got != "" {
		t.Fatalf("before a report: %q", got)
	}
	feedOSC7501(w, "\x1b]7501;state=working:app=claude\a")
	if got := w.ProgramState(); got != "working" {
		t.Fatalf("after working: %q", got)
	}
	feedOSC7501(w, "\x1b]7501;state=working:app=claude:id=t1\a")
	feedOSC7501(w, "\x1b]7501;state=idle:app=claude:id=t1\a")
	if got := w.ProgramState(); got != "working" {
		t.Fatalf("after a task report: %q", got)
	}
	feedOSC7501(w, "\x1b]7501;state=clear:app=claude\a")
	if got := w.ProgramState(); got != "" {
		t.Fatalf("after clear: %q", got)
	}
}

func TestPidWatcher_ConversationIDFollowsPidFile(t *testing.T) {
	dir := t.TempDir()
	spawned := time.Now()
	w := newPidWatcher(dir, 4242, spawned)
	for _, id := range []string{"conv-1", "conv-2"} {
		data := fmt.Sprintf(`{"pid":4242,"sessionId":%q,"startedAt":%d,"status":"idle"}`, id, spawned.UnixMilli())
		if err := os.WriteFile(filepath.Join(dir, "4242.json"), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		w.poll()
		if got := w.ConversationID(); got != id {
			t.Fatalf("ConversationID = %q, want %q", got, id)
		}
	}
}

// rateLimitWatcher is a watcher on conv-1, whose transcript is at the path
// returned, under the config dir that holds the sessions dir.
func rateLimitWatcher(t *testing.T, spawned time.Time) (w *PidWatcher, sessions, transcriptPath string) {
	t.Helper()
	cfg := t.TempDir()
	sessions = filepath.Join(cfg, "sessions")
	project := filepath.Join(cfg, "projects", "-repo")
	for _, d := range []string{sessions, project} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	// An empty transcript is found on the first poll, before any backoff.
	transcriptPath = filepath.Join(project, "conv-1.jsonl")
	appendLine(t, transcriptPath, "")
	return newPidWatcher(sessions, 4242, spawned), sessions, transcriptPath
}

func TestPidWatcher_CleanTranscriptClearsStaleShell(t *testing.T) {
	spawned := time.Now()
	w, sessions, path := rateLimitWatcher(t, spawned)
	var logs bytes.Buffer
	w.log = slog.New(slog.NewTextHandler(&logs, nil))

	writePidFile(t, sessions, spawned, `,"status":"shell"`)
	w.poll()
	if got := w.Status(); got.State != Idle || got.Background {
		t.Fatalf("shell with a clean transcript: Status = %+v, want Idle without +bg", got)
	}
	feedOSC7501(w, "\x1b]7501;state=working:app=claude\a")
	if got := w.Status(); got != (Status{State: Working}) {
		t.Errorf("OSC working over a stale shell: Status = %+v, want plain Working", got)
	}
	// Another poll, a new line, a status flap: still one line.
	appendLine(t, path, `{"type":"assistant","message":{}}`)
	w.poll()
	writePidFile(t, sessions, spawned, `,"status":"busy"`)
	w.poll()
	writePidFile(t, sessions, spawned, `,"status":"shell"`)
	w.poll()
	if got := strings.Count(logs.String(), "clearing +bg"); got != 1 {
		t.Fatalf("disagreement logged %d times, want 1:\n%s", got, logs.String())
	}
}

func TestPidWatcher_ShellWithOutstandingTaskStaysBackground(t *testing.T) {
	spawned := time.Date(2026, time.August, 12, 17, 0, 0, 0, time.UTC)
	w, sessions, path := rateLimitWatcher(t, spawned)
	clock := spawned
	w.now = func() time.Time { return clock }
	appendLine(t, path, `{"isSidechain":false,"timestamp":"`+spawned.Format(time.RFC3339)+`","toolUseResult":{"backgroundTaskId":"task-1"}}`)

	writePidFile(t, sessions, spawned, `,"status":"shell"`)
	w.poll()
	if got := w.Status(); got.State != Working || !got.Background {
		t.Fatalf("shell with an outstanding task: Status = %+v, want Working +bg", got)
	}
	clock = spawned.Add(transcript.BackgroundTaskAgedOutCap + time.Second)
	w.poll()
	if got := w.Status(); got.State != Idle || got.Background {
		t.Errorf("shell after the task ages out without a new transcript line: Status = %+v, want Idle", got)
	}
}

func TestPidWatcher_TranscriptSearchBacksOff(t *testing.T) {
	spawned := time.Now()
	w, sessions, tr := rateLimitWatcher(t, spawned)
	if err := os.Remove(tr); err != nil {
		t.Fatal(err)
	}
	clock := spawned
	w.now = func() time.Time { return clock }
	var searches []time.Duration
	find := w.find
	w.find = func(dir, id string) ([]string, error) {
		searches = append(searches, clock.Sub(spawned))
		return find(dir, id)
	}
	writePidFile(t, sessions, spawned, `,"status":"idle"`)
	for range 1000 {
		w.poll()
		clock = clock.Add(pidStatusPoll)
	}
	var gaps []time.Duration
	for i := 1; i < len(searches); i++ {
		gaps = append(gaps, searches[i]-searches[i-1])
	}
	for i := 1; i < len(gaps); i++ {
		if gaps[i] < gaps[i-1] {
			t.Fatalf("gaps between searches shrank: %v", gaps)
		}
	}
	if len(gaps) < 2 || gaps[len(gaps)-1] != transcriptSearchCap || gaps[len(gaps)-2] != transcriptSearchCap {
		t.Fatalf("gaps between searches didn't settle at %v: %v", transcriptSearchCap, gaps)
	}

	appendLine(t, tr, sessionLimitLine(spawned.Add(time.Second)))
	for range int(transcriptSearchCap / pidStatusPoll) {
		w.poll()
		clock = clock.Add(pidStatusPoll)
	}
	if got := w.Status(); got != rateLimited {
		t.Fatalf("transcript written late: Status = %+v, want %+v", got, rateLimited)
	}
}

func appendLine(t *testing.T, path, line string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(line + "\n"); err != nil {
		t.Fatal(err)
	}
}

func sessionLimitLine(at time.Time) string {
	return fmt.Sprintf(`{"type":"assistant","timestamp":%q,"isApiErrorMessage":true,"error":"rate_limit","apiErrorStatus":429,"message":{"content":[{"type":"text","text":"You've hit your session limit · resets 11pm"}]}}`, at.UTC().Format(time.RFC3339Nano))
}

func replyLine(at time.Time) string {
	return fmt.Sprintf(`{"type":"assistant","timestamp":%q,"message":{"content":[{"type":"text","text":"Done."}]}}`, at.UTC().Format(time.RFC3339Nano))
}

var rateLimited = Status{State: RateLimited, Message: "You've hit your session limit · resets 11pm"}

// limitedWatcher has read a nudge prompt and then a limit. set writes the pid
// file and polls.
func limitedWatcher(t *testing.T) (w *PidWatcher, tr string, set func(fields string)) {
	t.Helper()
	spawned := time.Now()
	w, sessions, tr := rateLimitWatcher(t, spawned)
	set = func(fields string) {
		writePidFile(t, sessions, spawned, fields)
		w.poll()
	}
	set(`,"status":"idle"`)
	appendLine(t, tr, `{"type":"user","message":{"content":"continue"}}`)
	appendLine(t, tr, sessionLimitLine(spawned.Add(time.Second)))
	set(`,"status":"idle"`)
	if got := w.Status(); got != rateLimited {
		t.Fatalf("after the limit: Status = %+v, want %+v", got, rateLimited)
	}
	return w, tr, set
}

// A late busy or working signal of the limited turn is not a new turn.
func TestPidWatcher_RateLimitedThroughLateTurnSignals(t *testing.T) {
	w, _, set := limitedWatcher(t)
	signals := []struct {
		name string
		send func()
	}{
		{"busy", func() { set(`,"status":"busy"`) }},
		{"shell", func() { set(`,"status":"shell"`) }},
		{"idle", func() { set(`,"status":"idle"`) }},
		{"OSC working", func() { feedOSC7501(w, "\x1b]7501;state=working:app=claude\a") }},
		{"OSC done", func() { feedOSC7501(w, "\x1b]7501;state=done:app=claude\a") }},
	}
	for _, s := range signals {
		s.send()
		if got := w.Status(); got != rateLimited {
			t.Fatalf("after %s: Status = %+v, want held %+v", s.name, got, rateLimited)
		}
	}
}

func TestPidWatcher_RateLimitReleasedByTranscript(t *testing.T) {
	later := time.Now().Add(time.Minute)
	cases := []struct {
		name, line string
		want       State
	}{
		{"a prompt", `{"type":"user","message":{"content":"retry"}}`, Idle},
		{"a reset line", `{"type":"system","subtype":"informational","content":"Usage limit reset · Continuing automatically"}`, Idle},
		{"a normal reply", replyLine(later), Idle},
		{"a meta line", `{"type":"user","isMeta":true,"message":{"content":"note"}}`, RateLimited},
		{"a tool result", `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1"}]}}`, RateLimited},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w, tr, set := limitedWatcher(t)
			appendLine(t, tr, c.line)
			set(`,"status":"idle"`)
			if got := w.Status(); got.State != c.want {
				t.Fatalf("Status = %+v, want state %v", got, c.want)
			}
		})
	}
}

// The transcript is read before the new pid status is announced.
func TestPidWatcher_NewTurnNeverShowsTheReleasedLimit(t *testing.T) {
	w, tr, set := limitedWatcher(t)
	var seen []Status
	w.OnChange(func() {
		if st, _ := w.PidState(); st.Status == ClaudeBusy {
			seen = append(seen, w.Status())
		}
	})
	appendLine(t, tr, `{"type":"user","message":{"content":"retry"}}`)
	set(`,"status":"busy"`)
	if len(seen) == 0 || seen[0].State != Working {
		t.Fatalf("announced for the new turn: %+v, want Working first", seen)
	}
}

// A grace turn ends normally: the line is claude's only word of the limit.
func TestPidWatcher_RateLimitedByUsageLimitLine(t *testing.T) {
	spawned := time.Now()
	w, sessions, tr := rateLimitWatcher(t, spawned)
	set := func(fields string) {
		writePidFile(t, sessions, spawned, fields)
		w.poll()
	}
	set(`,"status":"busy"`)
	appendLine(t, tr, replyLine(spawned.Add(time.Second)))
	appendLine(t, tr, fmt.Sprintf(`{"type":"system","subtype":"informational","timestamp":%q,"content":"Usage limit reached · set to continue automatically at 3am"}`, spawned.Add(time.Second).UTC().Format(time.RFC3339Nano)))
	set(`,"status":"idle"`)
	want := Status{State: RateLimited, Message: "Usage limit reached · set to continue automatically at 3am"}
	if got := w.Status(); got != want {
		t.Fatalf("after the line: Status = %+v, want %+v", got, want)
	}
}

func TestPidWatcher_IgnoresRateLimitFromBeforeSpawn(t *testing.T) {
	spawned := time.Now()
	w, sessions, tr := rateLimitWatcher(t, spawned)
	appendLine(t, tr, sessionLimitLine(spawned.Add(-time.Hour)))
	writePidFile(t, sessions, spawned, `,"status":"idle"`)
	w.poll()
	if got := w.Status(); got.State != Idle {
		t.Fatalf("resumed past an old limit: Status = %+v, want Idle", got)
	}
}

func TestPidWatcher_Precedence(t *testing.T) {
	dialog := func() bool { return true }
	cases := []struct {
		name    string
		pid     string // "" leaves the pid file unwritten
		limited bool
		stream  string
		want    Status
	}{
		{"dialog before the session", "", false, "", Status{State: Blocked, Blocked: BlockedDialog}},
		{"pid file over a dialog", `,"status":"idle"`, false, "", Status{State: Idle}},
		{"OSC 7501 over a dialog", "", false, "\x1b]7501;state=done:app=claude\a", Status{State: Idle}},
		{"rate limit over a dialog", `,"status":"idle"`, true, "", rateLimited},
		{"pid file Blocked over a rate limit", `,"status":"waiting","waitingFor":"permission prompt"`, true, "", Status{State: Blocked, Blocked: BlockedPermission, Message: "permission prompt"}},
		{"OSC 7501 Blocked over a rate limit", `,"status":"idle"`, true, "\x1b]7501;state=blocked:app=claude:kind=question\a", Status{State: Blocked, Blocked: BlockedQuestion}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			spawned := time.Now()
			w, sessions, tr := rateLimitWatcher(t, spawned)
			w.startup = dialog
			if c.limited {
				appendLine(t, tr, sessionLimitLine(spawned.Add(time.Second)))
			}
			if c.pid != "" {
				writePidFile(t, sessions, spawned, c.pid)
				w.poll()
			}
			feedOSC7501(w, c.stream)
			if got := w.Status(); got != c.want {
				t.Errorf("Status = %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestPidWatcher_HoldFreezesStatus(t *testing.T) {
	dir := t.TempDir()
	spawned := time.Now()
	w := newPidWatcher(dir, 4242, spawned)
	writePidFile(t, dir, spawned, `,"status":"waiting","waitingFor":"permission prompt"`)
	w.poll()
	w.Hold()
	writePidFile(t, dir, spawned, `,"status":"idle"`)
	w.poll()
	if got := w.Status(); got.State != Blocked {
		t.Fatalf("held: Status = %+v, want Blocked", got)
	}
	w.Release()
	if got := w.Status(); got.State != Idle {
		t.Fatalf("released: Status = %+v, want Idle", got)
	}
}

func writePidFileAs(t *testing.T, dir string, pid int, startedAt time.Time, fields string) {
	t.Helper()
	data := fmt.Sprintf(`{"pid":%d,"sessionId":"conv-1","startedAt":%d%s}`, pid, startedAt.UnixMilli(), fields)
	if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%d.json", pid)), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestPidWatcher_FollowsWrappedClaude(t *testing.T) {
	dir := t.TempDir()
	spawned := time.Now()
	w := newPidWatcher(dir, 4242, spawned)
	psRuns := 0
	// 4242 is the wrapper on PATH; it runs 4300, which runs claude as 5000.
	// 6000 is another claude, not below the wrapper.
	w.parents = func() (map[int]int, error) {
		psRuns++
		return map[int]int{4300: 4242, 5000: 4300, 6000: 1}, nil
	}

	writePidFileAs(t, dir, 6000, spawned, `,"status":"idle"`)
	w.poll()
	if s, _ := w.PidState(); s != nil {
		t.Fatalf("another claude's file read as %+v", *s)
	}
	clock := spawned.Add(time.Minute)
	w.now = func() time.Time { return clock }
	w.poll()
	if psRuns != 1 {
		t.Fatalf("ps ran %d times for one rejected file, want 1", psRuns)
	}

	writePidFileAs(t, dir, 5000, spawned, `,"status":"busy"`)
	clock = clock.Add(time.Minute)
	w.poll()
	if got := w.Status(); got.State != Working {
		t.Fatalf("grandchild busy: Status = %+v, want Working", got)
	}
	writePidFileAs(t, dir, 5000, spawned, `,"status":"idle"`)
	w.poll()
	if got := w.Status(); got.State != Idle {
		t.Fatalf("grandchild idle: Status = %+v, want Idle", got)
	}
	if psRuns != 2 {
		t.Fatalf("ps ran %d times, want 2: the found file is followed without a search", psRuns)
	}
}

// pidFileJSON is a pid status file as claude writes it, with the given
// status fields spliced in.
func pidFileJSON(statusFields string) string {
	return `{"pid":4242,"sessionId":"s1","cwd":"/w","startedAt":1,"procStart":"x",` +
		`"version":"2.1.296","kind":"interactive","entrypoint":"cli",` + statusFields + `"updatedAt":2}`
}

func TestParsePidStatus(t *testing.T) {
	tests := []struct {
		name   string
		fields string
		want   PidStatus
	}{
		{"starting", ``, PidStatus{Status: ClaudeStarting}},
		{"busy", `"status":"busy",`, PidStatus{Status: ClaudeBusy}},
		{"idle", `"status":"idle",`, PidStatus{Status: ClaudeIdle}},
	}
	for _, reason := range []string{
		"permission prompt", "input needed", "dialog open",
		"goal proposal", "sandbox request", "worker request",
	} {
		tests = append(tests, struct {
			name   string
			fields string
			want   PidStatus
		}{
			"waiting " + reason,
			`"status":"waiting","waitingFor":"` + reason + `",`,
			PidStatus{Status: ClaudeWaiting, WaitingFor: reason},
		})
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParsePidStatus([]byte(pidFileJSON(tt.fields)))
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("got %+v; want %+v", got, tt.want)
			}
		})
	}
}

func TestClaudeSessionsDirIn(t *testing.T) {
	if got, _ := ClaudeSessionsDirIn([]string{"HOME=/h"}); got != filepath.Join("/h", ".claude", "sessions") {
		t.Errorf("default = %q", got)
	}
	if got, _ := ClaudeSessionsDirIn([]string{"HOME=/h", "CLAUDE_CONFIG_DIR=/cfg"}); got != filepath.Join("/cfg", "sessions") {
		t.Errorf("with CLAUDE_CONFIG_DIR = %q", got)
	}
}
