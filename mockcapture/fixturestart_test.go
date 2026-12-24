package mockcapture

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/testutil"
)

func TestStartGxFixture_ExitBeforeItsLineNamesTheCause(t *testing.T) {
	bin := t.TempDir()
	script := "#!/bin/sh\n" +
		"echo 'gxfixture: waiting for the other --stable-root run to end' >&2\n" +
		"echo 'gxfixture: unknown scenario \"basic\"' >&2\n" +
		"echo 'exit status 1' >&2\n" +
		"exit 1\n"
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	terminal, err := os.Create(filepath.Join(t.TempDir(), "stderr"))
	if err != nil {
		t.Fatal(err)
	}
	defer terminal.Close()
	real := os.Stderr
	os.Stderr = terminal
	t.Cleanup(func() { os.Stderr = real })

	_, err = StartGxFixture(context.Background(), testutil.TempRepo(t), []string{"PATH=" + bin}, "basic")

	if err == nil || !strings.Contains(err.Error(), `gxfixture basic did not start: gxfixture: unknown scenario "basic"`) {
		t.Errorf("err = %v, want the fixture's last message", err)
	}
	if _, err := terminal.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	printed, err := io.ReadAll(terminal)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"waiting for the other --stable-root run", `unknown scenario "basic"`} {
		if !strings.Contains(string(printed), want) {
			t.Errorf("stderr = %q, want %q", printed, want)
		}
	}
}
