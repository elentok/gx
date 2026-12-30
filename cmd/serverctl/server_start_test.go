package serverctl

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/server/servertest"
)

func TestServerStart_ReapsTheSpawnedChild(t *testing.T) {
	child := exec.Command("true")

	exited, err := startAndReap(child)
	if err != nil {
		t.Fatal(err)
	}

	select {
	case <-exited:
	case <-time.After(5 * time.Second):
		t.Fatal("exited was not closed")
	}
	if err := syscall.Kill(child.Process.Pid, 0); err == nil {
		t.Errorf("pid %d is still alive", child.Process.Pid)
	}
}

func TestServerStart_AlreadyRunningReportsPidAndDoesNotSpawn(t *testing.T) {
	h := servertest.Start(t)
	var out bytes.Buffer
	spawn := func() (<-chan struct{}, error) { t.Error("spawned a second server"); return nil, nil }

	if err := runServerStart(context.Background(), h.Client, &out, startPlan{spawn: spawn}); err != nil {
		t.Fatal(err)
	}
	if want := "already running (pid " + strconv.Itoa(os.Getpid()) + ")\n"; out.String() != want {
		t.Errorf("output = %q, want %q", out.String(), want)
	}
}
