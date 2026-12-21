package sessions

import (
	"testing"

	"github.com/elentok/gx/server/wire"
)

func TestAnyWebVisible(t *testing.T) {
	t.Parallel()
	f := NewFocusReports()
	if f.AnyWebVisible() {
		t.Fatal("no tab connected, but a tab is visible")
	}
	f.SetTabVisible("web-1", true)
	if !f.AnyWebVisible() {
		t.Error("a visible tab is not seen")
	}
	// A page-level report that leaves a page says nothing about the tab.
	f.report(wire.FocusReport{Client: "web-1", Web: true})
	if !f.AnyWebVisible() {
		t.Error("a page report hid the tab")
	}
	f.report(wire.FocusReport{Client: "web-1", Web: true, Focused: false, Tab: true})
	if f.AnyWebVisible() {
		t.Error("a hidden tab counts as visible")
	}
	f.report(wire.FocusReport{Client: "web-1", Web: true, Focused: true, Tab: true})
	f.Disconnect("web-1")
	if f.AnyWebVisible() {
		t.Error("a closed tab counts as visible")
	}
}

func TestTabReportIgnoredFromTUI(t *testing.T) {
	t.Parallel()
	f := NewFocusReports()
	f.Connect("tui")
	f.report(wire.FocusReport{Client: "tui", Focused: true, Tab: true})
	if f.AnyWebVisible() {
		t.Error("a TUI counts as a visible web tab")
	}
}
