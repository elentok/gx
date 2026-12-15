package agents

import (
	"flag"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/ui/agents/agentstyle"
	"github.com/elentok/gx/ui/tickets/tabapi"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/ui"
	"github.com/elentok/gx/ui/uisettings"
	"github.com/elentok/gx/viewmodel"
)

var update = flag.Bool("update", false, "rewrite the golden files")

// fixtureSessions interleaves projects so grouping is exercised, and covers
// every status, both marks, +bg, a Session ticket and a Design session.
func fixtureSessions() []wire.SessionInfo {
	return []wire.SessionInfo{
		{ID: "s1", Name: "fix login", Project: "gx", Ticket: "gx:auth/03",
			Status: wire.SessionStatus{State: wire.SessionWorking, Background: true},
			Unread: wire.SessionUnread{Unread: true}},
		{ID: "s2", Name: "nvim", Project: "dotfiles",
			Status: wire.SessionStatus{State: wire.SessionExited}, Exit: wire.SessionExitCrashed,
			Actionable: wire.SessionActionable{Reason: "crashed"}},
		{ID: "s3", Name: "docs", Project: "gx", Ticket: "gx:map/01",
			Status: wire.SessionStatus{State: wire.SessionIdle}},
		{ID: "s4", Name: "review", Project: "gx", Status: wire.SessionStatus{State: wire.SessionBlocked},
			Unread: wire.SessionUnread{Unread: true}},
		{ID: "s5", Name: "zsh", Project: "dotfiles",
			Status: wire.SessionStatus{State: wire.SessionExited}, Exit: wire.SessionExitClean},
		{ID: "s6", Name: "limits", Project: "dotfiles", Status: wire.SessionStatus{State: wire.SessionRateLimited}},
		{ID: "s7", Project: "dotfiles", Status: wire.SessionStatus{State: wire.SessionStarting}},
	}
}

func sidebarModel(t *testing.T, nerd bool, sessions []wire.SessionInfo, width, height int) Model {
	t.Helper()
	dirs := config.DirsFrom([]string{"HOME=" + t.TempDir()})
	m := newTestModel(&fakeSessionClient{}, uisettings.Settings{UseNerdFontIcons: nerd, Dirs: dirs})
	// Start on the first session in the sidebar, past the opening focus.
	m.opened = true
	m.sidebar.showQueue, m.sidebar.showDesign = true, true
	m = withState(t, m, &viewmodel.State{Sessions: sessions}, tabapi.ServerLinkUp)
	return update1(t, m, tea.WindowSizeMsg{Width: width, Height: height})
}

func update1(t *testing.T, m Model, msg tea.Msg) Model {
	t.Helper()
	next, _ := m.Update(msg)
	return settle(next.(Model))
}

// settle waits until the attach's queued writes reached the holder.
func settle(m Model) Model {
	if a := m.attach; a != nil {
		a.WaitWrites()
	}
	return m
}

func press(t *testing.T, m Model, k string) Model {
	t.Helper()
	code := rune(k[0])
	switch k {
	case "down":
		code = tea.KeyDown
	case "up":
		code = tea.KeyUp
	default:
		return update1(t, m, tea.KeyPressMsg{Code: code, Text: k})
	}
	return update1(t, m, tea.KeyPressMsg{Code: code})
}

func TestSidebar_Golden(t *testing.T) {
	for name, tc := range map[string]struct {
		nerd, terminalFocused bool
	}{
		"sidebar_nerd_focused":   {nerd: true},
		"sidebar_nerd_unfocused": {nerd: true, terminalFocused: true},
		"sidebar_ascii_focused":  {},
	} {
		t.Run(name, func(t *testing.T) {
			m := sidebarModel(t, tc.nerd, fixtureSessions(), 70, 14)
			m.terminalFocused = tc.terminalFocused
			assertGolden(t, name, m.View().Content)
		})
	}
}

func assertGolden(t *testing.T, name, text string) {
	t.Helper()
	golden := filepath.Join("testdata", name+".golden")
	if *update {
		if err := os.WriteFile(golden, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if text != string(want) {
		t.Errorf("render mismatch (run with -update to accept)\ngot:\n%s\nwant:\n%s", ansi.Strip(text), ansi.Strip(string(want)))
	}
}

func TestMarks_QueueAndDesignAgentsShowNone(t *testing.T) {
	icons := ui.IconSet{Unread: "U", SuggestedAction: "A"}
	flagged := wire.SessionInfo{
		Status: wire.SessionStatus{State: wire.SessionBlocked},
		Unread: wire.SessionUnread{Unread: true}, Actionable: wire.SessionActionable{Reason: "blocked"}}
	if got := ansi.Strip(agentstyle.Marks(flagged, icons)); got != "U A " {
		t.Fatalf("plain marks = %q, want both", got)
	}
	for name, s := range map[string]wire.SessionInfo{"queue": flagged, "design": flagged} {
		s.Queue, s.Design = name == "queue", name == "design"
		if got := strings.TrimSpace(ansi.Strip(agentstyle.Marks(s, icons))); got != "" {
			t.Errorf("%s marks = %q, want none", name, got)
		}
	}
}

func TestMarks_TriageAgentShowsNoneAndAnUnboldName(t *testing.T) {
	icons := ui.IconSet{Unread: "U", SuggestedAction: "A"}
	triage := wire.SessionInfo{Name: "triage", Flow: "triage",
		Status: wire.SessionStatus{State: wire.SessionBlocked},
		Unread: wire.SessionUnread{Unread: true}, Actionable: wire.SessionActionable{Reason: "blocked"}}
	if got := strings.TrimSpace(ansi.Strip(agentstyle.Marks(triage, icons))); got != "" {
		t.Errorf("triage marks = %q, want none", got)
	}
	if got, want := sessionLabel(triage, icons), agentstyle.NameRead.Render("triage"); got != want {
		t.Errorf("triage label = %q, want the read style %q", got, want)
	}
}

func TestSidebar_GroupsByProjectInCreationOrder(t *testing.T) {
	m := sidebarModel(t, false, fixtureSessions(), 70, 14)
	var names []string
	for _, s := range m.sessions {
		names = append(names, s.ID)
	}
	if got := strings.Join(names, " "); got != "s1 s3 s4 s2 s5 s6 s7" {
		t.Fatalf("sidebar order = %q", got)
	}
}

func TestSidebar_JKAndArrowsMoveTheSelection(t *testing.T) {
	m := sidebarModel(t, false, fixtureSessions(), 70, 14)
	for _, step := range []struct {
		key  string
		want string
	}{
		{"j", "s3"}, {"down", "s4"}, {"k", "s3"}, {"up", "s1"}, {"k", "s1"},
	} {
		m = press(t, m, step.key)
		if got := m.selectedID(); got != step.want {
			t.Fatalf("after %s: selected %s, want %s", step.key, got, step.want)
		}
	}
}

func click(x, y int) tea.MouseClickMsg {
	return tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}
}

func TestSidebar_ClickSelectsAndFocusesTheSession(t *testing.T) {
	m := sidebarModel(t, false, fixtureSessions(), 70, 14)
	// Row 0 is the header, then the gx project's header, s1, s3, s4.
	m = update1(t, m, click(5, 4))
	if got := m.selectedID(); got != "s4" {
		t.Fatalf("selected %s, want s4", got)
	}
	if !m.terminalFocused {
		t.Fatal("terminal not focused after clicking a live session")
	}

	// From the focused terminal, an Exited session leaves the sidebar focused.
	m = update1(t, m, click(5, 7))
	if got := m.selectedID(); got != "s2" {
		t.Fatalf("selected %s, want s2", got)
	}
	if m.terminalFocused {
		t.Fatal("terminal focused after clicking an Exited session")
	}
}

func TestSidebar_ClickOffASessionRowDoesNothing(t *testing.T) {
	m := sidebarModel(t, false, fixtureSessions(), 70, 14)
	for _, c := range []tea.MouseClickMsg{
		click(5, 0), click(5, 1), click(5, 5), click(5, 13), click(sidebarWidth, 4),
		{X: 5, Y: 4, Button: tea.MouseMiddle}, {X: 40, Y: 4, Button: tea.MouseRight},
	} {
		if got := update1(t, m, c); got.selectedID() != "s1" || got.terminalFocused {
			t.Fatalf("%+v: selected %s, focused %v; want s1 in the sidebar", c, got.selectedID(), got.terminalFocused)
		}
	}
}

func rightClick(x, y int) tea.MouseClickMsg {
	return tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseRight}
}

func TestSidebar_RightClickSelectsAndOpensTheMenu(t *testing.T) {
	m := update1(t, sidebarModel(t, false, fixtureSessions(), 70, 14), rightClick(5, 4))
	if got := m.selectedID(); got != "s4" {
		t.Fatalf("selected %s, want s4", got)
	}
	if !m.actions.menu.IsOpen || m.terminalFocused {
		t.Fatalf("menu open %v, focused %v; want the menu over the sidebar", m.actions.menu.IsOpen, m.terminalFocused)
	}
}

func TestSidebar_RightClickOffASessionRowOpensNoMenu(t *testing.T) {
	m := sidebarModel(t, false, fixtureSessions(), 70, 14)
	for _, c := range []tea.MouseClickMsg{rightClick(5, 0), rightClick(5, 1), rightClick(40, 4)} {
		if got := update1(t, m, c); got.actions.menu.IsOpen || got.selectedID() != "s1" || got.terminalFocused {
			t.Fatalf("%+v: menu open %v, selected %s, focused %v", c, got.actions.menu.IsOpen, got.selectedID(), got.terminalFocused)
		}
	}
}

func TestSidebar_ClickInTheTerminalFocusesIt(t *testing.T) {
	m := sidebarModel(t, false, fixtureSessions(), 70, 14)
	m = update1(t, m, click(40, 4))
	if got := m.selectedID(); got != "s1" {
		t.Fatalf("selected %s, want s1", got)
	}
	if !m.terminalFocused {
		t.Fatal("terminal not focused after clicking it")
	}

	// An Exited session has no terminal to focus.
	m = update1(t, m, click(5, 7))
	if m = update1(t, m, click(40, 4)); m.selectedID() != "s2" || m.terminalFocused {
		t.Fatal("terminal focused after clicking an Exited session's screen")
	}

	popup := press(t, sidebarModel(t, false, fixtureSessions(), 70, 14), "/")
	if update1(t, popup, click(40, 4)).terminalFocused {
		t.Fatal("terminal focused by a click under the jump popup")
	}
}

func TestSidebar_ClickIsIgnoredUnderAPopup(t *testing.T) {
	m := press(t, sidebarModel(t, false, fixtureSessions(), 70, 14), "/")
	if got := update1(t, m, click(5, 4)); got.selectedID() != "s1" {
		t.Fatalf("selected %s under the jump popup, want s1", got.selectedID())
	}
}

func TestSidebar_SelectionFollowsTheSessionAcrossUpdates(t *testing.T) {
	m := press(t, sidebarModel(t, false, fixtureSessions(), 70, 14), "j")
	sessions := append([]wire.SessionInfo{{ID: "s0", Project: "gx"}}, fixtureSessions()...)
	m = withState(t, m, &viewmodel.State{Sessions: sessions}, tabapi.ServerLinkUp)
	if got := m.selectedID(); got != "s3" {
		t.Fatalf("selected %s after an update, want s3", got)
	}
}

func TestSidebar_SelectionMovesUpWhenTheSelectedSessionGoes(t *testing.T) {
	without := func(id string) []wire.SessionInfo {
		return slices.DeleteFunc(fixtureSessions(), func(s wire.SessionInfo) bool { return s.ID == id })
	}

	m := press(t, press(t, sidebarModel(t, false, fixtureSessions(), 70, 14), "j"), "j")
	above, gone := m.sessions[1].ID, m.sessions[2].ID
	m = withState(t, m, &viewmodel.State{Sessions: without(gone)}, tabapi.ServerLinkUp)
	if got := m.selectedID(); got != above {
		t.Fatalf("selected %s after %s went, want %s above it", got, gone, above)
	}

	// With nothing above, the selection goes to the first session.
	top := sidebarModel(t, false, fixtureSessions(), 70, 14)
	rest := without(top.sessions[0].ID)
	top = withState(t, top, &viewmodel.State{Sessions: rest}, tabapi.ServerLinkUp)
	if got, want := top.selectedID(), orderedSessions(rest)[0].ID; got != want {
		t.Fatalf("selected %s after the top session went, want the first, %s", got, want)
	}
}

func TestSidebar_BTogglesTheSidebar(t *testing.T) {
	m := sidebarModel(t, false, fixtureSessions(), 70, 14)
	m = press(t, m, "b")
	if strings.Contains(ansi.Strip(m.View().Content), "5 live") {
		t.Fatal("sidebar still shown after b")
	}
	m = press(t, m, "b")
	if !strings.Contains(ansi.Strip(m.View().Content), "5 live") {
		t.Fatal("sidebar not back after a second b")
	}
}

func TestSidebar_SpinnerTicksOnlyWhileAWorkingSessionIsVisible(t *testing.T) {
	idle := []wire.SessionInfo{{ID: "a", Project: "gx", Status: wire.SessionStatus{State: wire.SessionIdle}}}
	working := []wire.SessionInfo{{ID: "w", Project: "gx", Status: wire.SessionStatus{State: wire.SessionWorking}}}

	m := newTestModel(&fakeSessionClient{}, uisettings.Settings{})
	m.term.SessionsDir = "" // no attach, so a cmd can only be a tick
	if _, cmd := m.WithServerState(&viewmodel.State{Sessions: idle}, tabapi.ServerLinkUp); cmd != nil {
		t.Fatal("tick scheduled with no Working session")
	}
	next, cmd := m.WithServerState(&viewmodel.State{Sessions: working}, tabapi.ServerLinkUp)
	if cmd == nil {
		t.Fatal("no tick scheduled with a Working session on screen")
	}
	m = next.(Model)

	hidden := press(t, m, "b")
	if _, cmd := hidden.Update(cmd()); cmd != nil {
		t.Fatal("tick re-armed with the sidebar hidden")
	}

	// Many idle sessions push the only Working one below the sidebar's fold.
	var offscreen []wire.SessionInfo
	for range 20 {
		offscreen = append(offscreen, idle[0])
	}
	offscreen = append(offscreen, working...)
	fresh := newTestModel(&fakeSessionClient{}, uisettings.Settings{})
	fresh.term.SessionsDir = ""
	sized := update1(t, fresh, tea.WindowSizeMsg{Width: 70, Height: 10})
	if _, cmd := sized.WithServerState(&viewmodel.State{Sessions: offscreen}, tabapi.ServerLinkUp); cmd != nil {
		t.Fatal("tick scheduled for a Working session scrolled off screen")
	}
}

func TestJump_SpinnerTicksForAWorkingSessionWithTheSidebarHidden(t *testing.T) {
	working := []wire.SessionInfo{{ID: "w", Name: "worker", Project: "gx", Status: wire.SessionStatus{State: wire.SessionWorking}}}
	m := newTestModel(&fakeSessionClient{}, uisettings.Settings{})
	m.term.SessionsDir = ""
	m.hideSidebar = true
	m = withState(t, m, &viewmodel.State{Sessions: working}, tabapi.ServerLinkUp)
	if m.ticking {
		t.Fatal("ticking with the sidebar hidden and no popup")
	}

	next, tick := m.Update(tea.KeyPressMsg{Code: '/', Text: "/"})
	m = next.(Model)
	if tick == nil {
		t.Fatal("no tick scheduled with the popup showing a Working session")
	}
	next, cmd := m.Update(tick())
	if cmd == nil {
		t.Fatal("tick not re-armed while the popup shows a Working session")
	}
	m = next.(Model)

	filtered := typeText(t, m, "zzz")
	if _, cmd := filtered.Update(tick()); cmd != nil {
		t.Fatal("tick re-armed with the Working session filtered out")
	}
	closed := update1(t, m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if _, cmd := closed.Update(tick()); cmd != nil {
		t.Fatal("tick re-armed after the popup closed")
	}
}
