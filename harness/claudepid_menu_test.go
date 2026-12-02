package harness

import (
	"testing"
	"time"
)

const dialogOpenFields = `,"status":"waiting","waitingFor":"dialog open"`

func TestPidWatcher_RateLimitMenu(t *testing.T) {
	t.Parallel()
	menuBlocked := Status{State: Blocked, Blocked: BlockedDialog, Message: claudeDialogOpen}
	cases := []struct {
		name    string
		limited bool // a 429 is in the transcript
		match   bool // the screen shows the menu
		want    Status
		message string
	}{
		{"menu without a transcript limit", false, true, Status{State: RateLimited}, ""},
		{"menu after a 429", true, true, rateLimited, rateLimited.Message},
		{"another dialog", false, false, menuBlocked, ""},
		{"another dialog after a 429", true, false, menuBlocked, rateLimited.Message},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			spawned := time.Now()
			w, sessions, tr := rateLimitWatcher(t, spawned)
			w.menu = func() bool { return c.match }
			if c.limited {
				appendLine(t, tr, sessionLimitLine(spawned.Add(time.Second)))
			}
			writePidFile(t, sessions, spawned, dialogOpenFields)
			w.poll()

			if got := w.Status(); got != c.want {
				t.Errorf("Status = %+v, want %+v", got, c.want)
			}
			message, _, limited := w.RateLimitMessage()
			if wantLimited := c.limited || c.match; limited != wantLimited || message != c.message {
				t.Errorf("RateLimitMessage = %q, %v; want %q, %v", message, limited, c.message, wantLimited)
			}
			if got := w.Ready(); got != "" {
				t.Errorf("Ready = %q with a dialog open, want none", got)
			}
		})
	}
}

// The screen may be drawn after the pid file write, so its change alone must be
// announced, and a closed menu leaves no limit behind.
func TestPidWatcher_RateLimitMenuFollowsScreenAndStatus(t *testing.T) {
	t.Parallel()
	spawned := time.Now()
	w, sessions, _ := rateLimitWatcher(t, spawned)
	drawn, reads := false, 0
	w.menu = func() bool { reads++; return drawn }
	changes := 0
	w.OnChange(func() { changes++ })

	writePidFile(t, sessions, spawned, `,"status":"busy"`)
	w.poll()
	if reads != 0 {
		t.Errorf("screen read %d times with no dialog open, want 0", reads)
	}
	writePidFile(t, sessions, spawned, dialogOpenFields)
	w.poll()
	before := changes
	drawn = true
	w.poll()
	if got := w.Status(); got.State != RateLimited || changes != before+1 {
		t.Fatalf("menu drawn late: Status = %+v, %d changes; want RateLimited, 1", got, changes-before)
	}

	writePidFile(t, sessions, spawned, `,"status":"idle"`)
	w.poll()
	if got := w.Status(); got.State != Idle {
		t.Errorf("after the dialog closed: Status = %+v, want Idle", got)
	}
	if _, _, limited := w.RateLimitMessage(); limited {
		t.Error("after the dialog closed: still limited")
	}
}
