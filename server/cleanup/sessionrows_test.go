package cleanup

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/cleanupscan"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
)

// quietSession is a session last used a month before rowsNow.
func quietSession(state string, edit func(*wire.SessionInfo)) wire.SessionInfo {
	s := wire.SessionInfo{ID: "s", Project: "p", Status: wire.SessionStatus{State: state},
		StatusChangedAt: rowsNow.Add(-30 * 24 * time.Hour)}
	if edit != nil {
		edit(&s)
	}
	return s
}

func design(s *wire.SessionInfo) { s.Design, s.Flow, s.Ticket = true, "design", "p:idea/01" }

func TestBuildRows_Chats(t *testing.T) {
	t.Parallel()
	linked := t.TempDir()
	waiting := func(s *wire.SessionInfo) { s.Actionable.Reason = "Confirm" }
	waitingDesign := func(s *wire.SessionInfo) { design(s); waiting(s) }
	cases := []struct {
		name    string
		session wire.SessionInfo
		starred string
		want    string
	}{
		{"exited", quietSession(wire.SessionExited, nil), "", `chat s safe "Exited" | +chat:s`},
		{"idle", quietSession(wire.SessionIdle, nil), "", `chat s safe "Idle" | +chat:s`},
		{"named", quietSession(wire.SessionIdle, func(s *wire.SessionInfo) { s.Name = "fix" }), "",
			`chat fix safe "Idle" | +chat:s`},
		{"idle design", quietSession(wire.SessionIdle, design), "", `chat s safe "Idle" | +chat:s`},
		{"starred", quietSession(wire.SessionExited, nil), "s", `chat s your-call "Starred" | -chat:s`},
		{"starred design", quietSession(wire.SessionIdle, design), "p:idea", `chat s your-call "Starred" | -chat:s`},
		{"waiting by reason", quietSession(wire.SessionIdle, waiting), "",
			`chat s your-call "Waits for your answer" | -chat:s`},
		{"waiting by blocked", quietSession(wire.SessionBlocked, nil), "",
			`chat s your-call "Waits for your answer" | -chat:s`},
		{"design waiting by reason", quietSession(wire.SessionIdle, waitingDesign), "",
			`chat s your-call "Waits for your answer" | -chat:s`},
		{"design waiting by blocked", quietSession(wire.SessionBlocked, design), "",
			`chat s your-call "Waits for your answer" | -chat:s`},
		{"linked dirty worktree", quietSession(wire.SessionExited, func(s *wire.SessionInfo) { s.LinkedWorktree = linked }), "",
			`chat s your-call "Linked worktree has uncommitted changes" | -chat:s`},
		{"no status change since its creation", quietSession(wire.SessionExited, func(s *wire.SessionInfo) {
			s.RunStartedAt, s.StatusChangedAt = s.StatusChangedAt, time.Time{}
		}), "", `chat s safe "Exited" | +chat:s`},
		{"used 6 days ago", quietSession(wire.SessionExited, func(s *wire.SessionInfo) {
			s.StatusChangedAt = rowsNow.Add(-6 * 24 * time.Hour)
		}), "", ""},
		{"quiet but working", quietSession(wire.SessionWorking, nil), "", ""},
		{"queue agent", quietSession(wire.SessionExited, func(s *wire.SessionInfo) { s.Queue = true }), "", ""},
		{"fix agent", quietSession(wire.SessionExited, func(s *wire.SessionInfo) { s.FixOf = "p" }), "", ""},
		{"triage agent", quietSession(wire.SessionExited, func(s *wire.SessionInfo) { s.Flow = "triage" }), "", ""},
		{"another project", quietSession(wire.SessionExited, func(s *wire.SessionInfo) { s.Project = "q" }), "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			// The dirty worktree is too recent for a row of its own.
			got := describeRows(buildRows(rowFacts{
				project: "p", trunk: "main", now: rowsNow,
				scans:    []cleanupscan.WorktreeScan{{Path: linked, Branch: "b", Dirty: true, QuietSince: rowsNow}},
				sessions: []wire.SessionInfo{c.session},
				starred:  func(key string) bool { return key == c.starred },
			}))
			if got != c.want {
				t.Errorf("rows =\n%s\nwant\n%s", got, c.want)
			}
		})
	}
}

func TestBuildRows_LiveSessionHidesWhatItIsInside(t *testing.T) {
	t.Parallel()
	wt := t.TempDir()
	below := filepath.Join(wt, "sub")
	testutil.Mkdir(t, below)
	elsewhere := t.TempDir()
	row := "worktree b safe \"Origin has every commit\" | +worktree:" + wt + " +branch:b"
	cases := []struct {
		name, state, dir, linked, want string
	}{
		{"start folder", wire.SessionWorking, wt, "", ""},
		{"folder below", wire.SessionIdle, below, "", ""},
		{"linked worktree", wire.SessionBlocked, elsewhere, wt, ""},
		{"elsewhere", wire.SessionWorking, elsewhere, "", row},
		{"exited", wire.SessionExited, wt, wt, row},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			// A Queue agent of another project, used just now, gets no Chat row.
			got := describeRows(buildRows(rowFacts{
				project: "p", trunk: "main", now: rowsNow,
				scans: []cleanupscan.WorktreeScan{{Path: wt, Branch: "b", OnOrigin: true, QuietSince: rowsNow.Add(-30 * 24 * time.Hour)}},
				sessions: []wire.SessionInfo{{ID: "s", Project: "q", Queue: true, Dir: c.dir, LinkedWorktree: c.linked,
					Status: wire.SessionStatus{State: c.state}, StatusChangedAt: rowsNow}},
			}))
			if got != c.want {
				t.Errorf("rows =\n%s\nwant\n%s", got, c.want)
			}
		})
	}
}
