package mockcapture

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/elentok/gx/testutil/gxfixture/stableroot"
)

// TestShipGate_RealFixtureSave is the only run of StartGxFixture against the
// worktree's real fixture.
func TestShipGate_RealFixtureSave(t *testing.T) {
	b := openShipGateBrowser(t)
	worktree, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	base, err := filepath.EvalSymlinks(stableroot.Base)
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(base, "gxf-stable")
	running := func() []int {
		pids, err := stableroot.Running(root, 0)
		if err != nil {
			t.Error(err)
		}
		return pids
	}
	var pids []int
	start := func(ctx context.Context, _ string, env []string, scenario string) (Fixture, error) {
		fixture, err := StartGxFixture(ctx, worktree, env, scenario)
		if err != nil {
			return fixture, err
		}
		stop := fixture.Stop
		fixture.Stop = func() error {
			found := running()
			if len(found) == 0 {
				t.Errorf("no process names %s while the %s fixture runs", root, scenario)
			}
			pids = append(pids, found...)
			return stop()
		}
		return fixture, nil
	}
	states := []fixtureState{
		{Name: "epics", Width: 1280, Height: 800, Scenario: "ready", Page: "#/epics"},
		{Name: "session", Width: 1280, Height: 800, Scenario: "agents", Page: "session_1"},
	}

	saved, err := captureFixtureStates(b, start, states, nil, nil)

	if err != nil {
		t.Fatal(err)
	}
	if len(saved.sections) != len(states) {
		t.Fatalf("saved %d states, want %d", len(saved.sections), len(states))
	}
	for _, section := range saved.sections {
		// Only the signed-in shell has a sidebar.
		if !strings.Contains(section.text, `data-mock-part="sidebar"`) {
			t.Errorf("state %s is not the signed-in app:\n%.3000s", section.name, section.text)
		}
	}
	if _, err := os.Stat(root); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("fixture root %s is left: %v", root, err)
	}
	for _, pid := range slices.Concat(pids, running()) {
		if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
			t.Errorf("fixture process %d is still alive: %v", pid, err)
		}
	}
}
