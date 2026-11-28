package serverctl

import (
	"os"
	"runtime"
	"testing"

	"github.com/elentok/gx/config"
)

func writePlist(t *testing.T, a *launchdAgent) {
	t.Helper()
	if err := os.MkdirAll(a.agentsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	content, err := a.plist()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(a.plistPath(), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRestartBinary_UsesTheInstalledAgentsProgram(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "darwin" {
		t.Skip("launchd agents exist on macOS only")
	}
	dirs := config.DirsFrom([]string{"HOME=" + t.TempDir()})
	stateDir := t.TempDir()
	a, err := newLaunchdAgent(dirs, stateDir)
	if err != nil {
		t.Fatal(err)
	}
	a.exe = "/opt/gx/bin/gx"
	writePlist(t, a)

	if got := restartBinary(dirs, stateDir); got != a.exe {
		t.Errorf("restartBinary = %q, want %q", got, a.exe)
	}
}

func TestInstalledBinary_ReadsTheProgramFromThePlist(t *testing.T) {
	t.Parallel()
	a, _ := newTestAgent(t)
	a.exe = "/opt/gx & co/gx"
	if _, ok := a.installedBinary(); ok {
		t.Fatal("installedBinary ok before install")
	}
	writePlist(t, a)
	got, ok := a.installedBinary()
	if !ok || got != "/opt/gx & co/gx" {
		t.Errorf("installedBinary = %q, %v", got, ok)
	}
}
