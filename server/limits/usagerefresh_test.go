package limits_test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
)

func refreshServer(t *testing.T, opts ...func(*server.Config)) *servertest.Harness {
	t.Helper()
	return servertest.StartWithStore(t, t.TempDir(), append([]func(*server.Config){servertest.WithTestHolder()}, opts...)...)
}

// beforeReading runs the shell lines in front of the fake program name; it goes
// after WithReadingPrograms.
func beforeReading(t *testing.T, name, lines string) func(*server.Config) {
	t.Helper()
	wrapper := filepath.Join(t.TempDir(), name)
	return func(c *server.Config) {
		lookPath := c.LookPath
		fake, err := lookPath(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(wrapper, []byte("#!/bin/sh\n"+lines+"\nexec '"+fake+"'\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		c.LookPath = func(file string) (string, error) {
			if file == name {
				return wrapper, nil
			}
			return lookPath(file)
		}
	}
}

func refreshUsage(t *testing.T, h *servertest.Harness) wire.UsageRefreshResult {
	t.Helper()
	res, err := h.Client.Admin.UsageRefresh(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// assertRefreshed checks one provider's state and, for ok, its two percentages.
func assertRefreshed(t *testing.T, name string, got wire.UsageRefreshProvider, state wire.UsageRefreshState, percents ...float64) {
	t.Helper()
	var read []float64
	for _, w := range []*wire.LimitWindow{got.FiveHour, got.SevenDay} {
		if w != nil {
			read = append(read, w.UsedPercentage)
		}
	}
	if got.State != state || !slices.Equal(read, percents) {
		t.Errorf("%s = %s %v, want %s %v", name, got.State, read, state, percents)
	}
}

func TestUsageRefresh_ReturnsOneResultPerProvider(t *testing.T) {
	h := refreshServer(t, servertest.WithReadingPrograms(t))

	res := refreshUsage(t, h)

	assertRefreshed(t, "claude", res.Claude, wire.UsageRefreshStateOK, 41, 5)
	assertRefreshed(t, "codex", res.Codex, wire.UsageRefreshStateOK, 12, 7)
	u := usageSummary(t, h)
	if u.Limits.FiveHour == nil || u.Limits.FiveHour.UsedPercentage != 41 || u.Codex == nil || u.Codex.FiveHour == nil || u.Codex.FiveHour.UsedPercentage != 12 {
		t.Errorf("summary = %+v, want the read numbers", u)
	}
}

func TestUsageRefresh_OneFailsOtherSucceeds(t *testing.T) {
	h := refreshServer(t, servertest.WithReadingPrograms(t), beforeReading(t, "claude", "exit 1"))

	res := refreshUsage(t, h)

	assertRefreshed(t, "claude", res.Claude, wire.UsageRefreshStateFailed)
	assertRefreshed(t, "codex", res.Codex, wire.UsageRefreshStateOK, 12, 7)
	if u := usageSummary(t, h); u.Codex == nil || u.Codex.SevenDay == nil || u.Codex.SevenDay.UsedPercentage != 7 {
		t.Errorf("summary = %+v, want codex's number stored", u)
	}
}

func TestUsageRefresh_NoCodexIsSkipped(t *testing.T) {
	h := refreshServer(t, servertest.WithReadingPrograms(t, "codex"))

	res := refreshUsage(t, h)

	assertRefreshed(t, "claude", res.Claude, wire.UsageRefreshStateOK, 41, 5)
	assertRefreshed(t, "codex", res.Codex, wire.UsageRefreshStateSkipped)
}

func TestUsageRefresh_ProgramsSeeTheServersAccountFolders(t *testing.T) {
	dir := t.TempDir()
	dumpEnv := func(name string) func(*server.Config) {
		return beforeReading(t, name, "/usr/bin/env > '"+filepath.Join(dir, name)+"'")
	}
	h := refreshServer(t,
		servertest.WithEnv("CLAUDE_CONFIG_DIR="+t.TempDir(), "CODEX_HOME="+t.TempDir()),
		servertest.WithReadingPrograms(t), dumpEnv("claude"), dumpEnv("codex"))

	refreshUsage(t, h)

	for _, name := range []string{"claude", "codex"} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		seen := strings.Split(string(data), "\n")
		for _, key := range []string{"HOME", "CLAUDE_CONFIG_DIR", "CODEX_HOME"} {
			if want := key + "=" + h.Env(key); !slices.Contains(seen, want) {
				t.Errorf("%s did not see %q", name, want)
			}
		}
	}
}

// waitingRefreshes counts the in-process server's requests waiting for a
// reading. Nothing the server publishes says that a second request joined.
func waitingRefreshes() int {
	buf := make([]byte, 1<<22)
	return strings.Count(string(buf[:runtime.Stack(buf, true)]), "limits.(*Limits).Refresh(")
}

func waitForRefresh(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for !cond() {
		select {
		case <-deadline:
			t.Fatal("timed out waiting for " + what)
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// Not parallel: waitingRefreshes counts across the whole test process.
func TestUsageRefresh_SecondRequestJoinsTheRunningReading(t *testing.T) {
	dir := t.TempDir()
	release := filepath.Join(dir, "release")
	releaseFakes := func() {
		if err := os.WriteFile(release, nil, 0o644); err != nil {
			t.Error(err)
		}
	}
	hold := func(name string) func(*server.Config) {
		return beforeReading(t, name, "echo run >> '"+filepath.Join(dir, name)+"'\n"+
			"while [ ! -f '"+release+"' ]; do /bin/sleep 0.02; done")
	}
	h := refreshServer(t, servertest.WithReadingPrograms(t), hold("claude"), hold("codex"))
	t.Cleanup(releaseFakes)

	type answer struct {
		res wire.UsageRefreshResult
		err error
	}
	answers := make(chan answer, 2)
	call := func() {
		res, err := h.Client.Admin.UsageRefresh(context.Background())
		answers <- answer{res, err}
	}
	go call()
	go call()
	waitForRefresh(t, "two waiting requests", func() bool { return waitingRefreshes() == 2 })
	releaseFakes()

	first, second := <-answers, <-answers
	if first.err != nil || second.err != nil {
		t.Fatal(first.err, second.err)
	}
	assertRefreshed(t, "claude", first.res.Claude, wire.UsageRefreshStateOK, 41, 5)
	assertRefreshed(t, "codex", first.res.Codex, wire.UsageRefreshStateOK, 12, 7)
	if !reflect.DeepEqual(first.res, second.res) {
		t.Errorf("results differ: %+v and %+v", first.res, second.res)
	}
	assertLaunches := func(want int) {
		t.Helper()
		for _, name := range []string{"claude", "codex"} {
			data, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Count(string(data), "run"); got != want {
				t.Errorf("%s launches = %d, want %d", name, got, want)
			}
		}
	}
	assertLaunches(1)

	refreshUsage(t, h)
	assertLaunches(2)
}

func TestUsageRefresh_WebServesWrite(t *testing.T) {
	h := refreshServer(t, func(c *server.Config) { c.WebAddr = "127.0.0.1:0" }, servertest.WithReadingPrograms(t))
	hs, err := h.Client.Handshake(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	cookie := servertest.Login(t, h.StateDir, hs.WebURL)

	code, out := servertest.WebPostJSON(t, hs.WebURL+"/v1/usage/refresh", `{}`, cookie, "", servertest.JSONPost(hs.WebURL))

	if code != http.StatusOK {
		t.Fatalf("web refresh = %d %s", code, out)
	}
	var res wire.UsageRefreshResult
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("body %q: %v", out, err)
	}
	assertRefreshed(t, "claude", res.Claude, wire.UsageRefreshStateOK, 41, 5)
}
