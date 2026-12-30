package runexec

import (
	"bytes"
	"io"
	"strings"
	"testing"
	"time"
)

func TestExecute_ChildGetsOnlyTheGivenEnv(t *testing.T) {
	t.Setenv("BRIEF_LEAK", "leaked")
	out, exit, err := Execute("/usr/bin/env", nil, t.TempDir(), []string{"BRIEF_PROBE=yes"}, io.Discard, 0, nil)
	if err != nil || exit != 0 {
		t.Fatalf("exit = %d, err = %v", exit, err)
	}
	if got := strings.TrimSpace(string(out)); got != "BRIEF_PROBE=yes" {
		t.Errorf("child env = %q, want only BRIEF_PROBE=yes", got)
	}
}

func TestExecute_OutputReachesTheLogFile(t *testing.T) {
	var logFile bytes.Buffer
	out, exit, err := Execute("/bin/sh", []string{"-c", "echo one; echo two >&2; exit 3"}, t.TempDir(), nil, &logFile, 0, nil)
	if err != nil || exit != 3 {
		t.Fatalf("exit = %d, err = %v, want exit 3", exit, err)
	}
	if want := "one\ntwo\n"; logFile.String() != want || string(out) != want {
		t.Errorf("log = %q, out = %q, want %q", logFile.String(), out, want)
	}
}

// The child ignores nothing and outlives the test by far, so only a stop can
// end it.
const sleepForever = "exec sleep 60"

func TestExecute_HangStopsTheRunAndNamesTheTest(t *testing.T) {
	var logFile bytes.Buffer
	script := `echo '{"Action":"run","Package":"p","Test":"TestStuck"}'; ` + sleepForever
	out, exit, err := Execute("/bin/sh", []string{"-c", script}, t.TempDir(), []string{"PATH=/bin"}, &logFile, 100*time.Millisecond, nil)
	if err != nil || exit != ExitFail {
		t.Fatalf("exit = %d, err = %v, want exit %d", exit, err, ExitFail)
	}
	for name, got := range map[string]string{"out": string(out), "log": logFile.String()} {
		if !strings.Contains(got, "HUNG: TestStuck") {
			t.Errorf("%s = %q, want the hung test named", name, got)
		}
	}
}

func TestExecute_InterruptStopsTheRun(t *testing.T) {
	interrupt := make(chan struct{})
	close(interrupt)
	_, exit, err := Execute("/bin/sh", []string{"-c", sleepForever}, t.TempDir(), []string{"PATH=/bin"}, io.Discard, 0, interrupt)
	if err != nil || exit != ExitFail {
		t.Errorf("exit = %d, err = %v, want exit %d", exit, err, ExitFail)
	}
}
