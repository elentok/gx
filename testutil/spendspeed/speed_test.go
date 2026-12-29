package spendspeed

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/spendseed"
)

// fake is a measure whose runs all take d.
func fake(name string, limit, d time.Duration) Measure {
	return Measure{Name: name, Limit: limit, Run: func() (time.Duration, error) { return d, nil }}
}

func TestCheck_LimitsFailAtOrOver(t *testing.T) {
	ms := []Measure{
		fake("read-under", ReadLimit, ReadLimit-time.Millisecond),
		fake("read-at", ReadLimit, ReadLimit),
		fake("poll-under", PollLimit, PollLimit-time.Millisecond),
		fake("poll-over", PollLimit, PollLimit+time.Millisecond),
	}
	var out bytes.Buffer
	failed, err := Check(&out, ms)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"read-at", "poll-over"}; !slices.Equal(failed, want) {
		t.Errorf("failed = %v, want %v", failed, want)
	}
}

func TestCheck_OneSlowRunDoesNotFailTheMedian(t *testing.T) {
	runs := []time.Duration{time.Second, 10 * time.Millisecond, 10 * time.Millisecond, 10 * time.Millisecond, 10 * time.Millisecond}
	m := Measure{Name: "m", Limit: ReadLimit, Run: func() (time.Duration, error) {
		d := runs[0]
		runs = runs[1:]
		return d, nil
	}}
	var out bytes.Buffer
	failed, err := Check(&out, []Measure{m})
	if err != nil || len(failed) != 0 {
		t.Fatalf("failed = %v, err = %v", failed, err)
	}
	if !strings.Contains(out.String(), "median") {
		t.Errorf("no median in %q", out.String())
	}
}

func TestStop_SignalsTheFixtureAndWaitsForIt(t *testing.T) {
	// Codex refuses `gxfixture stop`, so Stop must not depend on it.
	t.Setenv("CODEX_SANDBOX", "seatbelt")
	cmd, pid := testutil.StartWrappedSleeper(t)
	f := &Fixture{cmd: cmd, pid: strconv.Itoa(pid)}
	done := make(chan error, 1)
	go func() { done <- f.Stop() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("Stop did not return: the fixture was not signalled")
	}
	if err := syscall.Kill(pid, 0); err != syscall.ESRCH {
		t.Fatalf("kill -0 %d = %v, want the fixture gone", pid, err)
	}
}

func TestPoll_TimedPassReadsTheFilesTouchedBeforeIt(t *testing.T) {
	home, state := t.TempDir(), t.TempDir()
	if _, err := spendseed.Small(1, time.Now()).WriteFiles(home); err != nil {
		t.Fatal(err)
	}
	data := filepath.Join(home, "data")
	project := filepath.Join(data, "gx", "tickets", "proj")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "project.json"), []byte(`{"name":"proj"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	f := &Fixture{Env: []string{"HOME=" + home, "XDG_DATA_HOME=" + data}, StateDir: state}
	poll := f.Poll()
	if _, err := poll(); err != nil {
		t.Fatal(err)
	}
	if len(f.touched) == 0 {
		t.Fatal("poll touched no files")
	}
	sizes := func() map[string]int64 {
		st, err := spendstore.Open(filepath.Join(state, spendstore.FileName))
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		got := map[string]int64{}
		for _, p := range f.touched {
			prog, _, err := st.Progress(p)
			if err != nil {
				t.Fatal(err)
			}
			got[p] = prog.Size
		}
		return got
	}
	before := sizes()
	if _, err := poll(); err != nil {
		t.Fatal(err)
	}
	after := sizes()
	for _, p := range f.touched {
		if after[p] <= before[p] {
			t.Errorf("%s: checkpoint size %d -> %d, want it to grow", p, before[p], after[p])
		}
	}
}
