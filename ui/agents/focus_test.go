package agents

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/ui/tickets/tabapi"

	tea "charm.land/bubbletea/v2"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/ui/uisettings"
	"github.com/elentok/gx/viewmodel"
)

func TestLastViewedFile_FollowsTheDirsStateDir(t *testing.T) {
	state := t.TempDir()
	dirs := config.DirsFrom([]string{"HOME=" + t.TempDir(), "XDG_STATE_HOME=" + state})

	if got, want := LastViewedFile(dirs), filepath.Join(state, "gx", "agents-last-viewed"); got != want {
		t.Fatalf("LastViewedFile = %q, want %q", got, want)
	}
	if got := LastViewedFile(config.Dirs{}); got != "" {
		t.Fatalf("LastViewedFile with no dirs = %q, want empty", got)
	}
}

// openedModel opens the tab on sessions, remembering lastViewed (none when
// empty) in a temp file.
func openedModel(t *testing.T, f *fakeSessionClient, lastViewed string, sessions ...wire.SessionInfo) Model {
	t.Helper()
	path := filepath.Join(t.TempDir(), "last-viewed")
	if lastViewed != "" {
		if err := os.WriteFile(path, []byte(lastViewed+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m := newTestModel(f, uisettings.Settings{}).WithLastViewedFile(path)
	// Runs before TempDir's cleanup: a late save would race its removal.
	t.Cleanup(func() { waitIdle(t, m.reporter) })
	m.term.SessionsDir = "/sessions"
	m.dial = (&fakeHolders{attaches: map[string]*fakeAttach{}}).dial
	m.termProgram = "iTerm.app"
	m = update1(t, m, tea.WindowSizeMsg{Width: 80, Height: 12})
	return withState(t, m, &viewmodel.State{Sessions: sessions}, tabapi.ServerLinkUp)
}

func waitIdle(t *testing.T, r *focusReporter) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		r.mu.Lock()
		sending := r.sending
		r.mu.Unlock()
		if !sending {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("focus reporter never went idle")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func attentionSessions() []wire.SessionInfo {
	return []wire.SessionInfo{
		{ID: "a", Project: "gx", Status: idleStatus},
		{ID: "b", Project: "gx", Status: idleStatus, Unread: wire.SessionUnread{Unread: true}},
		{ID: "c", Project: "gx", Status: wire.SessionStatus{State: wire.SessionBlocked}},
	}
}

func assertFocus(t *testing.T, m Model, terminal bool, session string) {
	t.Helper()
	if m.terminalFocused != terminal || m.selectedID() != session {
		t.Fatalf("terminal focused %v on %q, want %v on %q", m.terminalFocused, m.selectedID(), terminal, session)
	}
}

func TestFocus_OpensOnTheSessionViewedLast(t *testing.T) {
	m := openedModel(t, &fakeSessionClient{}, "a", attentionSessions()...)
	assertFocus(t, m, true, "a")
}

func TestFocus_OpensOnTheFirstSessionNeedingAttention(t *testing.T) {
	for name, lastViewed := range map[string]string{"none viewed": "", "viewed one is gone": "zz"} {
		t.Run(name, func(t *testing.T) {
			m := openedModel(t, &fakeSessionClient{}, lastViewed, attentionSessions()...)
			assertFocus(t, m, true, "c")
		})
	}
}

func TestFocus_OpensOnUnreadWithNothingActionable(t *testing.T) {
	m := openedModel(t, &fakeSessionClient{}, "", attentionSessions()[:2]...)
	assertFocus(t, m, true, "b")
}

// unmarkedSessions are Blocked Queue, Design and Triage agents, and an Unread
// Triage one: none of them needs attention.
func unmarkedSessions() []wire.SessionInfo {
	blocked := wire.SessionStatus{State: wire.SessionBlocked}
	return []wire.SessionInfo{
		{ID: "queue", Project: "gx", Status: blocked, Queue: true},
		{ID: "design", Project: "gx", Status: blocked, Design: true, Flow: "design"},
		{ID: "triage", Project: "gx", Status: blocked, Flow: "triage"},
		{ID: "triage-unread", Project: "gx", Status: idleStatus, Flow: "triage",
			Unread: wire.SessionUnread{Unread: true}},
	}
}

func TestFocus_OpensOnTheSidebarWithOnlyUnmarkedAgents(t *testing.T) {
	sessions := append([]wire.SessionInfo{{ID: "a", Project: "gx", Status: idleStatus}}, unmarkedSessions()...)
	m := openedModel(t, &fakeSessionClient{}, "", sessions...)
	assertFocus(t, m, false, "a")
}

func TestFocus_OpensOnTheSidebarWithNothingNeedingAttention(t *testing.T) {
	m := openedModel(t, &fakeSessionClient{}, "", attentionSessions()[0])
	assertFocus(t, m, false, "a")
}

func TestFocus_OpensOnTheSidebarHintWithNoSessions(t *testing.T) {
	m := openedModel(t, &fakeSessionClient{}, "")
	assertFocus(t, m, false, "")
	if !strings.Contains(plainView(m), "c new session") {
		t.Fatalf("no new-session hint:\n%s", plainView(m))
	}
}

func TestFocus_LaterSnapshotsKeepTheFocus(t *testing.T) {
	m := openedModel(t, &fakeSessionClient{}, "", attentionSessions()[0])
	m = withState(t, m, &viewmodel.State{Sessions: attentionSessions()}, tabapi.ServerLinkUp)
	assertFocus(t, m, false, "a")
}

func leaveAndReturn(t *testing.T, m Model) Model {
	t.Helper()
	m.OnPageDeactivated()
	return update1(t, m, m.OnPageActivated()())
}

func TestFocus_TabMemoryKeepsFocusAndSession(t *testing.T) {
	t.Run("terminal", func(t *testing.T) {
		m := openedModel(t, &fakeSessionClient{}, "b", attentionSessions()...)
		assertFocus(t, leaveAndReturn(t, m), true, "b")
	})
	t.Run("sidebar", func(t *testing.T) {
		m := openedModel(t, &fakeSessionClient{}, "", attentionSessions()[0], attentionSessions()[1])
		m = m.toggleFocus()
		m = press(t, m, "k")
		assertFocus(t, leaveAndReturn(t, m), false, "a")
	})
}

func TestFocus_ReportsFocusBlurSessionAndTab(t *testing.T) {
	f := &fakeSessionClient{}
	m := openedModel(t, f, "", attentionSessions()[0], attentionSessions()[1])
	report := func(focused bool, session string) wire.FocusReport {
		return wire.FocusReport{Client: FocusClient, Focused: focused, Session: session, TermProgram: "iTerm.app"}
	}
	f.waitReport(t, report(true, "b"))

	m = update1(t, m, tea.BlurMsg{})
	f.waitReport(t, report(false, "b"))

	m = update1(t, m, tea.FocusMsg{})
	f.waitReport(t, report(true, "b"))

	m = m.toggleFocus()
	m = press(t, m, "k")
	f.waitReport(t, report(true, "a"))

	m.OnPageDeactivated()
	f.waitReport(t, report(true, ""))

	update1(t, m, m.OnPageActivated()())
	f.waitReport(t, report(true, "a"))
}

func TestFocus_RefusedReportIsResent(t *testing.T) {
	f := &fakeSessionClient{focusResult: wire.SessionResult{Refused: true}}
	m := openedModel(t, f, "", attentionSessions()[0])
	want := wire.FocusReport{Client: FocusClient, Focused: true, Session: "a", TermProgram: "iTerm.app"}
	f.waitReport(t, want)

	f.mu.Lock()
	f.focusResult, f.reports = wire.SessionResult{}, nil
	f.mu.Unlock()
	// The refusal is forgotten off the update loop; any later update resends.
	deadline := time.Now().Add(2 * time.Second)
	for {
		update1(t, m, tea.WindowSizeMsg{Width: 80, Height: 12})
		f.mu.Lock()
		n := len(f.reports)
		f.mu.Unlock()
		if n > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("refused report was never resent")
		}
		time.Sleep(5 * time.Millisecond)
	}
	f.waitReport(t, want)
}

func TestFocus_SavesTheSessionOnScreen(t *testing.T) {
	f := &fakeSessionClient{}
	m := openedModel(t, f, "", attentionSessions()[0], attentionSessions()[1])
	m = m.toggleFocus()
	press(t, m, "k")
	f.waitReport(t, wire.FocusReport{Client: FocusClient, Focused: true, Session: "a", TermProgram: "iTerm.app"})

	waitIdle(t, m.reporter)
	m.reporter.mu.Lock()
	path := m.reporter.lastViewedPath
	m.reporter.mu.Unlock()
	if got := NewModel(nil, nil, uisettings.Settings{}).WithLastViewedFile(path).lastViewed; got != "a" {
		t.Fatalf("saved last viewed %q, want a", got)
	}
}

func TestFocus_ViewEnablesFocusReporting(t *testing.T) {
	if !NewModel(nil, nil, uisettings.Settings{}).View().ReportFocus {
		t.Fatal("focus reporting off: focus and blur would never arrive")
	}
}
