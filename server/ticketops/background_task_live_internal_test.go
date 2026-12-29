package ticketops

import (
	"errors"
	"testing"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/testutil/runnerfake"
	"github.com/elentok/gx/transcript"
)

func TestBackgroundTaskLive(t *testing.T) {
	t.Parallel()
	marker := func(status transcript.BackgroundTaskStatus) transcript.BackgroundTaskReading {
		return transcript.BackgroundTaskReading{Markers: []transcript.BackgroundTaskMarker{{Status: status}}}
	}
	fresh := marker(transcript.BackgroundTaskOutstandingFresh)
	for _, c := range []struct {
		name      string
		reading   transcript.BackgroundTaskReading
		err       error
		noReader  bool
		noSession bool
		codex     bool
		want      bool
	}{
		{name: "outstanding fresh marker", reading: fresh, want: true},
		{name: "turn not ended", reading: transcript.BackgroundTaskReading{AwaitingTurnEnd: true}, want: true},
		{name: "resolved marker", reading: marker(transcript.BackgroundTaskResolved)},
		{name: "aged-out marker", reading: marker(transcript.BackgroundTaskOutstandingAgedOut)},
		{name: "reader error", reading: fresh, err: errors.New("boom")},
		{name: "unreadable transcript", reading: transcript.BackgroundTaskReading{
			FileStatus: transcript.BackgroundTaskUnreadable, Markers: fresh.Markers,
		}},
		{name: "no reader", noReader: true},
		{name: "no session id", reading: fresh, noSession: true},
		{name: "codex background wins", codex: true, want: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			runner := runnerfake.NewRunner()
			sess, err := runner.Start(agentrunner.StartOptions{Label: "agent", Cwd: "/work"})
			if err != nil {
				t.Fatal(err)
			}
			if c.codex {
				runner.SetBackgroundTask(sess.Label, true)
			}
			wantCalls := 1
			if c.noReader || c.codex {
				wantCalls = 0
			}
			if c.noSession {
				sess.SessionID, wantCalls = "", 0
			}
			calls := 0
			var d deps.Deps
			if !c.noReader {
				d.ReadBackgroundTasks = func(cwd, sessionID string) (transcript.BackgroundTaskReading, error) {
					calls++
					if cwd != "/work" || sessionID != sess.SessionID {
						t.Errorf("reader got (%q, %q), want (%q, %q)", cwd, sessionID, "/work", sess.SessionID)
					}
					return c.reading, c.err
				}
			}
			if got := backgroundTaskLive(d, "/work", runner, sess); got != c.want {
				t.Errorf("backgroundTaskLive = %v, want %v", got, c.want)
			}
			if calls != wantCalls {
				t.Errorf("reader calls = %d, want %d", calls, wantCalls)
			}
		})
	}
}
