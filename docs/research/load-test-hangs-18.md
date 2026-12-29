# Does a fixture stop after its parent dies in a SIGQUIT hang kill?

Research for `gx:load-test-hangs/18` (claim C21 of the map). Code read and probes run at commit `c2417437d`, on 2026-12-29, macOS (Darwin 27.2.0), go 1.27.5.

## Answer

- **Yes.** A fixture started by the test harness (`launchProc`) stops after a `SIGQUIT` hang kill, with every process it started. This holds for a direct `go test`, under `scripts/proc-cap` as it is, and under `proc-cap` without its `QUIT` forward.
- **`SIGQUIT` and `SIGINT` give the same result and about the same times.** The fixture is gone in 0.3 to 1s, the last process in 1.5s or less, and its temp root is removed.
- **The spec needs no extra cleanup for fixtures.**
- Two small leftovers exist. Neither changes that answer:
  - A fixture that two lifetime tests start **inside the run's process group** dies from `SIGQUIT` without cleanup. This is new, and small (below).
  - A detached fixture (`gxfixture start`) outlives the kill with **both** signals. This happens today.

## How a fixture stops

- `launchProc` gives the fixture its own process group (`testutil/gxfixture/fixturetest/fixturetest.go:315`). The group kill does not reach it.
- The fixture polls its parent pid every second and unwinds when it changes (`testutil/gxfixture/lifetime/lifetime.go:24-39`). It stops the server, then the agent holders, and removes its root (`testutil/gxfixture/shutdown.go`, `testutil/gxfixture/main.go`).
- The server and holders also watch the fixture's pid, `GX_OWNER_PID` (`testutil/gxfixture/env.go:75`, `syshealth/ownerwatch.go`, `nativerunner/holder/holder.go`).
- The test binary is the parent. It dies from the signal, with or without `proc-cap` above it.

## `brief`'s kill

- A hang kill sends one signal to the run's group and then only waits (`brief/childproc/signal.go:26-50`, `brief/brief.go:556-590`). There is **no later `SIGKILL`** and no `WaitDelay`. So `brief` does nothing after the signal that could cut a fixture's cleanup short.
- `Wait` returned in 80 to 220ms in every run, also when processes survived. No survivor held the run's output pipe.

## Results

The probe signals the group of a `go test` that runs a test which starts fixtures and then sleeps. It records the process tree before the signal and watches it for 20s. `SIGINT` goes through `childproc.RunForwardingSignals`, as `brief` does. `SIGQUIT` is the same signal call with the other signal.

### Harness fixtures with agents and process trees

Two fixtures: `restart-sessions`, whose three fake agents each got a tree of sleepers two shells deep in its own process group, and `codex-queue`.

| Run | Signal | Processes | Survivors | Fixtures gone | Last gone | `Wait` |
| --- | --- | --- | --- | --- | --- | --- |
| direct | `SIGINT` | 43 | 0 | 0.5s, 0.8s | 1.5s | 180ms |
| direct | `SIGQUIT` | 43 | 0 | 0.7s | 1.5s | 180ms |
| `proc-cap` | `SIGINT` | 43 | 0 | 0.5s | 1.1s | 80ms |
| `proc-cap` | `SIGQUIT` | 45 | 0 | 0.7s | 1.5s | 220ms |
| no `QUIT` forward | `SIGINT` | 45 | 0 | 0.6s, 0.7s | 1.3s | 170ms |
| no `QUIT` forward | `SIGQUIT` | 43 | 0 | 0.7s | 1.2s | 160ms |

The process count moves a little with short-lived `sleep 1` and `git` processes.

- The dump starts with `SIGQUIT: quit` for a direct run and without the forward. With today's `proc-cap` it starts with `fatal error: semasleep on Darwin signal stack`, as `gx:load-test-hangs/08` found.

### A restarted, detached server

The test runs `gx server stop` and `gx server start` against its fixture. The new server is detached (parent pid 1, own group), and its env has no `GX_OWNER_PID`. The fixture still stops it, because its shutdown runs `gx server stop` once the first server has exited (`testutil/gxfixture/shutdown.go`).

| Run | Signal | Survivors | Last gone |
| --- | --- | --- | --- |
| direct | `SIGINT` | 0 | 1.0s |
| `proc-cap` | `SIGQUIT` | 0 | 0.9s |
| no `QUIT` forward | `SIGQUIT` | 0 | 0.9s |

### A kill while the fixture is still starting

| Run | Signal | Delay after the start call | Survivors | Last gone |
| --- | --- | --- | --- | --- |
| direct | `SIGINT` | 0.7s | 0 | 0.4s |
| direct | `SIGINT` | 1.5s | 0 | 0.6s |
| no `QUIT` forward | `SIGQUIT` | 0.7s | 0 | 0.3s |
| no `QUIT` forward | `SIGQUIT` | 1.5s | 0 | 0.6s |
| `proc-cap` | `SIGQUIT` | 1.5s | 0 | 0.6s |

The root was removed where the probe recorded it (all 0.7s runs and the `proc-cap` run). The two other 1.5s runs did not record a root.

### A fixture inside the run's process group

Only `launchUnderShell` does this (`fixturetest/parent.go:15`). It is used by `parent_test.go:24` and `stop_test.go:38`. Here the signal reaches the fixture itself.

| Case | Signal | Survivors | Fixture root |
| --- | --- | --- | --- |
| ready `restart-sessions` | `SIGINT` | 0 | removed |
| ready `restart-sessions` | `SIGQUIT` | 0 | **left on disk** |
| in its web build (as `stop_test.go`) | `SIGINT` | 0 | removed |
| in its web build (as `stop_test.go`) | `SIGQUIT` | **1: the build (`sleep 300`)** | **left on disk** |

- The fixture does not catch `SIGQUIT` (`lifetime.SignalContext` takes `SIGINT` and `SIGTERM` only), so it dies at once. Its server and holders still stop.
- The web build runs in its own process group (`fakebin/web.go:77` calls `childproc.RunQuiet` with a stop channel). Only the fixture can end it, so it runs on. A real `make web-build` ends by itself; the test's fake one ends after 300s.
- This needs a hang inside one of those two tests. The disk cleaner removes `gxf<number>` temp roots after 1h without change (`server/disk/tempsweep.go:20-24`). These two tests use their own `TMPDIR` (`/tmp/gxp<number>`), which that name pattern does not match, so their leftover dir stays.

**Not recommended:** making the fixture catch `SIGQUIT`. `launchProc` sends it to a fixture that does not start in time, to get its goroutine dump.

### A detached fixture (`gxfixture start`)

| Run | Signal | Survivors | Root |
| --- | --- | --- | --- |
| direct | `SIGINT` | 8: fixture, server, 3 holders, 3 agents | left |
| no `QUIT` forward | `SIGQUIT` | 8: the same | left |

A detached fixture ends with the nearest `claude` or `codex` process above `start`, or after two hours (`testutil/gxfixture/detach/detach.go:72-82`). The probe ran under an agent, so the fixture waited for that agent. The `detach` tests stop their fixtures in `t.Cleanup`, which a hang kill skips with either signal (read in `detach_test.go`, not run).

## Claims

| Claim | Proof | Commit |
| --- | --- | --- |
| Harness fixtures and their whole tree stop after a `SIGQUIT` hang kill, direct, under `proc-cap` and without the forward | probe `tree`, six runs | `c2417437d` |
| Same for a restarted detached server, and for a kill during startup | probes `daemon`, `midstart` | `c2417437d` |
| `brief` sends no later signal after the hang kill | `brief/childproc/signal.go`, `brief/brief.go` `execute` | `c2417437d` |
| A fixture in the run's group skips cleanup under `SIGQUIT`, not under `SIGINT` | probes `shell`, `build` | `c2417437d` |
| A detached fixture outlives the kill with both signals | probe `detached` | `c2417437d` |

## Not covered

- `gx brief go-test` itself was not run with `SIGQUIT`, as it does not send it yet. The probe calls its signal helper.
- The Codex app server (`nativerunner/holder/codexapp.go`). No such process showed in the `codex-queue` tree.
- `--stable-root`, Linux, and a heavily loaded machine.

## Probe commands

`$WT` is a checkout at `c2417437d`. `$S` is an empty scratch directory with a `bins` folder. The probe ran under a Claude Code agent, which matters for the `detached` case.

Setup, from `$WT`:

```sh
mkdir -p $S/bins
cp -p scripts/proc-cap $S/proc-cap-noforward
# edit $S/proc-cap-noforward: trap 'forward QUIT' QUIT  ->  trap 'forwarded=1' QUIT
scripts/proc-cap go build -tags gxfixture -o $S/bins/gx .
scripts/proc-cap go build -tags gxfixture -o $S/bins/gxfixture ./testutil/gxfixture
scripts/proc-cap go build -tags gxfixture -o $S/bins/claude ./testutil/agentfake/cmd/fakeclaude
scripts/proc-cap go build -tags gxfixture -o $S/bins/codex ./testutil/agentfake/cmd/fakecodex
scripts/proc-cap go build -tags gxfixture -o $S/bins/gh ./testutil/ghfake/cmd/gh
scripts/proc-cap go build -tags gxfixture -o $S/bins/security ./testutil/claudefake/cmd/security
# write the two files below, then:
go build -o $S/probedrv ./probedrv
```

Runs, from `$WT`, one at a time. The arguments are signal, exec wrapper, case and an optional delay:

```sh
env PROBE_DIR=$S $S/probedrv INT direct tree
env PROBE_DIR=$S $S/probedrv QUIT direct tree
env PROBE_DIR=$S $S/probedrv INT proccap tree
env PROBE_DIR=$S $S/probedrv QUIT proccap tree
env PROBE_DIR=$S $S/probedrv INT noforward tree
env PROBE_DIR=$S $S/probedrv QUIT noforward tree
env PROBE_DIR=$S $S/probedrv INT direct daemon
env PROBE_DIR=$S $S/probedrv QUIT noforward daemon
env PROBE_DIR=$S $S/probedrv QUIT proccap daemon
env PROBE_DIR=$S $S/probedrv INT direct midstart 700ms
env PROBE_DIR=$S $S/probedrv INT direct midstart 1500ms
env PROBE_DIR=$S $S/probedrv QUIT noforward midstart 700ms
env PROBE_DIR=$S $S/probedrv QUIT noforward midstart 1500ms
env PROBE_DIR=$S $S/probedrv QUIT proccap midstart 1500ms
env PROBE_DIR=$S $S/probedrv INT direct shell
env PROBE_DIR=$S $S/probedrv QUIT direct shell
env PROBE_DIR=$S $S/probedrv QUIT noforward shell
env PROBE_DIR=$S $S/probedrv INT direct build
env PROBE_DIR=$S $S/probedrv QUIT direct build
env PROBE_DIR=$S $S/probedrv INT direct detached
env PROBE_DIR=$S $S/probedrv QUIT noforward detached
```

The driver kills its survivors by recorded pid and removes the recorded `gxf` roots. After the `build` case, also remove the two `/tmp/gxp<number>` dirs it printed. The driver changed during the runs: the `bins` marker (needed to see a restarted server) was added before the listed `daemon` runs and the last `QUIT noforward tree` run.

`$WT/testutil/gxfixture/fixturetest/zz_probe_test.go` (never committed):

```go
package fixturetest

// Probe for gx:load-test-hangs/18. Never committed as code.

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
)

type probeReady struct {
	TestPID  int
	Fixtures []int
	Roots    []string
}

func probePublish(t *testing.T, ready probeReady) {
	t.Helper()
	ready.TestPID = os.Getpid()
	raw, _ := json.Marshal(ready)
	path := os.Getenv("PROBE_READY")
	if err := os.WriteFile(path+".tmp", raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path+".tmp", path); err != nil {
		t.Fatal(err)
	}
}

func probeSleepers(t *testing.T) {
	t.Helper()
	r := Start(t, "restart-sessions")
	var ctls []string
	if !testutil.Poll(20*time.Second, 100*time.Millisecond, func() bool {
		ctls, _ = filepath.Glob(filepath.Join(r.Home(), ".claude", "agentfake", "*.ctl"))
		return len(ctls) >= 3
	}) {
		t.Fatalf("control FIFOs: %v", ctls)
	}
	for _, ctl := range ctls {
		if err := agentfake.SendControl(ctl, agentfake.Control{Action: agentfake.ActionDescendants, Count: 2, Depth: 2}); err != nil {
			t.Fatal(err)
		}
	}
	time.Sleep(2 * time.Second)
	c := Launch(t, t.Cleanup, "codex-queue", nil, "--fakecodex", FakeCodexBin)
	time.Sleep(3 * time.Second)
	probePublish(t, probeReady{Fixtures: []int{r.cmd.Process.Pid, c.cmd.Process.Pid}, Roots: []string{r.Root(), c.Root()}})
}

func TestZZProbeHang(t *testing.T) {
	switch os.Getenv("PROBE_CASE") {
	case "tree":
		probeSleepers(t)
	case "daemon":
		// The server is stopped and started again through the CLI, so the new one
		// is detached and its env has no GX_OWNER_PID.
		r := Start(t, "restart-sessions")
		t.Logf("stop: %s", r.Gx(t, "server", "stop"))
		t.Logf("start: %s", r.Gx(t, "server", "start"))
		time.Sleep(3 * time.Second)
		probePublish(t, probeReady{Fixtures: []int{r.cmd.Process.Pid}, Roots: []string{r.Root()}})
	case "midstart":
		// The driver signals while this start is still running.
		probePublish(t, probeReady{})
		Start(t, "restart-sessions")
	case "shell":
		// A fixture in the run's own process group, as launchUnderShell starts it.
		parent, pid, err := launchUnderShell(os.Environ(), "--gx", GxBin, "--fakeclaude", FakeBin,
			"--fakegh", FakeGHBin, "--fakesecurity", FakeSecurityBin, "restart-sessions")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = parent.Process.Kill() })
		time.Sleep(8 * time.Second)
		probePublish(t, probeReady{Fixtures: []int{pid}})
	case "build":
		// As stop_test.go: a fixture in the run's group that is in its web build,
		// with a make that never ends.
		tools := t.TempDir()
		makePID := filepath.Join(tools, "make.pid")
		writeTool(t, tools, "make", "echo $$ > "+makePID+".tmp\nmv "+makePID+".tmp "+makePID+"\nexec sleep 300\n")
		roots := shortRootDir(t)
		parent, pid, err := launchUnderShell(toolEnv(tools, roots), "--web-build", "ready")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = parent.Process.Kill() })
		testutil.WaitFor(t, 20*time.Second, "the web build", func() bool {
			_, err := os.Stat(makePID)
			return err == nil
		})
		found, _ := filepath.Glob(filepath.Join(roots, "gxf*"))
		t.Logf("roots dir %s holds %v", roots, found)
		probePublish(t, probeReady{Fixtures: []int{pid}, Roots: found})
	case "detached":
		cmd := exec.Command(FixtureBin, "start", "--gx", GxBin, "--fakeclaude", FakeBin, "--fakegh", FakeGHBin,
			"--fakesecurity", FakeSecurityBin, "restart-sessions")
		var errOut strings.Builder
		cmd.Stderr = &errOut
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("start: %v\n%s", err, errOut.String())
		}
		var res struct {
			PID      int    `json:"pid"`
			StateDir string `json:"state_dir"`
		}
		if err := json.Unmarshal(out, &res); err != nil || res.PID == 0 {
			t.Fatalf("start output: %v %s", err, out)
		}
		probePublish(t, probeReady{Fixtures: []int{res.PID}, Roots: []string{filepath.Dir(filepath.Dir(res.StateDir))}})
	default:
		t.Skip("probe only")
	}
	time.Sleep(time.Hour)
}
```

`$WT/probedrv/main.go` (never committed):

```go
// probedrv is the driver of the gx:load-test-hangs/18 probe. It runs the probe
// test in its own process group through brief's childproc, signals the group
// as `gx brief go-test` does and watches every process the run started. It
// signals only that group and the PIDs it recorded.
//
// usage: probedrv <INT|QUIT> <direct|proccap|noforward> <case> [delay]
// env: PROBE_DIR (scratch dir: bins/, proc-cap-noforward)
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/elentok/gx/brief/childproc"
)

type proc struct {
	pid, ppid, pgid int
	stat, command   string
}

func ps() map[int]proc {
	out, err := exec.Command("ps", "-axww", "-o", "pid=,ppid=,pgid=,stat=,command=").Output()
	if err != nil {
		panic(err)
	}
	m := map[int]proc{}
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) < 5 {
			continue
		}
		p := proc{stat: f[3], command: strings.Join(f[4:], " ")}
		p.pid, _ = strconv.Atoi(f[0])
		p.ppid, _ = strconv.Atoi(f[1])
		p.pgid, _ = strconv.Atoi(f[2])
		m[p.pid] = p
	}
	return m
}

// tracked is the run's process tree plus every process that names a marker.
func tracked(all map[int]proc, leader int, extra []int, markers []string) map[int]proc {
	set := map[int]proc{}
	for pid, p := range all {
		if pid == os.Getpid() {
			continue
		}
		named := slices.ContainsFunc(markers, func(m string) bool { return strings.Contains(p.command, m) })
		if named || pid == leader || slices.Contains(extra, pid) {
			set[pid] = p
		}
	}
	for grew := true; grew; {
		grew = false
		for pid, p := range all {
			if _, ok := set[pid]; ok {
				continue
			}
			if _, ok := set[p.ppid]; ok {
				set[pid] = p
				grew = true
			}
		}
	}
	return set
}

type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

type ready struct {
	TestPID  int
	Fixtures []int
	Roots    []string
}

func main() {
	sigName, execKind, testCase := os.Args[1], os.Args[2], os.Args[3]
	var delay time.Duration
	if len(os.Args) > 4 {
		delay, _ = time.ParseDuration(os.Args[4])
	}
	dir := os.Getenv("PROBE_DIR")
	wt, _ := os.Getwd()
	bins := filepath.Join(dir, "bins")
	readyPath := filepath.Join(dir, "ready.json")
	_ = os.Remove(readyPath)

	argv := []string{"test", "-json", "-count=1", "-timeout=5m", "-run", "^TestZZProbeHang$"}
	switch execKind {
	case "proccap":
		argv = append(argv, "-exec", filepath.Join(wt, "scripts/proc-cap"))
	case "noforward":
		argv = append(argv, "-exec", filepath.Join(dir, "proc-cap-noforward"))
	}
	argv = append(argv, "./testutil/gxfixture/fixturetest")
	cmd := exec.Command("go", argv...)
	cmd.Env = append(os.Environ(), "GOTRACEBACK=all", "GX_TEST_FIXTURE_BIN_DIR="+bins,
		"PROBE_CASE="+testCase, "PROBE_READY="+readyPath)
	// Not an *os.File, so Wait also waits for the pipe to close, as brief does.
	out := &syncBuf{}
	cmd.Stdout, cmd.Stderr = out, out

	stop := make(chan struct{})
	done := make(chan error, 1)
	go func() { done <- childproc.RunForwardingSignals(cmd, stop) }()

	var r ready
	for deadline := time.Now().Add(90 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		raw, err := os.ReadFile(readyPath)
		if err == nil && json.Unmarshal(raw, &r) == nil {
			break
		}
		select {
		case err := <-done:
			fmt.Println("run ended before ready:", err)
			fmt.Println(out.String())
			os.Exit(1)
		default:
		}
		if time.Now().After(deadline) {
			fmt.Println("never ready")
			fmt.Println(out.String())
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGINT)
			os.Exit(1)
		}
	}
	time.Sleep(delay)

	leader := cmd.Process.Pid
	markers := slices.Clone(r.Roots)
	before := tracked(ps(), leader, r.Fixtures, markers)
	// A case that could not report its root: find it by the pid record of a
	// tracked fixture.
	if len(r.Roots) == 0 {
		records, _ := filepath.Glob("/private/tmp/gxf*/fixture.pid")
		for _, path := range records {
			raw, _ := os.ReadFile(path)
			var rec struct {
				PID int `json:"pid"`
			}
			if json.Unmarshal(raw, &rec) != nil {
				continue
			}
			if p, ok := before[rec.PID]; ok && strings.Contains(p.command, bins) {
				r.Roots = append(r.Roots, filepath.Dir(path))
			}
		}
		markers = slices.Clone(r.Roots)
	}
	// Only this probe runs these binaries, so the bin dir finds a process that
	// detached from the tree, such as a restarted server.
	markers = append(markers, bins+"/")
	before = tracked(ps(), leader, r.Fixtures, markers)
	for _, p := range before {
		if p.ppid == 1 {
			fmt.Printf("detached before the signal: pid=%d pgid=%d %.80s\n", p.pid, p.pgid, strings.ReplaceAll(p.command, dir, "$S"))
		}
	}
	start := time.Now()
	if sigName == "INT" {
		close(stop) // exactly brief's hang kill today
	} else if err := syscall.Kill(-leader, syscall.SIGQUIT); err != nil {
		panic(err)
	}

	// Watch for 20s. Processes that appear after the signal are tracked too.
	gone := map[int]time.Duration{}
	seen := map[int]proc{}
	for pid, p := range before {
		seen[pid] = p
	}
	var waitAfter time.Duration
	var waitErr error
	for time.Since(start) < 20*time.Second {
		all := ps()
		var live []int
		for pid, p := range seen {
			now, ok := all[pid]
			if ok && !strings.HasPrefix(now.stat, "Z") && now.command == p.command {
				live = append(live, pid)
			} else if _, done := gone[pid]; !done {
				gone[pid] = time.Since(start)
			}
		}
		for pid, p := range tracked(all, 0, live, markers) {
			if _, ok := seen[pid]; !ok && !strings.HasPrefix(p.stat, "Z") {
				seen[pid] = p
			}
		}
		if waitAfter == 0 {
			select {
			case waitErr = <-done:
				waitAfter = time.Since(start)
			default:
			}
		}
		if waitAfter != 0 && len(gone) == len(seen) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}

	fmt.Printf("== %s %s %s delay=%s\n", sigName, execKind, testCase, delay)
	fmt.Printf("run group=%d test=%d fixtures=%v roots=%v\n", leader, r.TestPID, r.Fixtures, r.Roots)
	if waitAfter == 0 {
		fmt.Println("Wait: DID NOT RETURN in 20s")
	} else {
		fmt.Printf("Wait returned after %s: %v\n", waitAfter.Round(10*time.Millisecond), waitErr)
	}

	pids := make([]int, 0, len(seen))
	for pid := range seen {
		pids = append(pids, pid)
	}
	slices.Sort(pids)
	groups := map[string]int{}
	var survivors []int
	for _, pid := range pids {
		p := seen[pid]
		where := "other-group"
		if p.pgid == leader {
			where = "run-group"
		}
		name := p.command
		for _, root := range r.Roots {
			name = strings.ReplaceAll(name, root, "$ROOT")
		}
		name = strings.ReplaceAll(name, dir, "$S")
		name = strings.ReplaceAll(name, wt, "$WT")
		if len(name) > 90 {
			name = name[:90]
		}
		when, ok := gone[pid]
		state := "SURVIVED"
		if ok {
			state = "gone " + when.Round(100*time.Millisecond).String()
		} else {
			survivors = append(survivors, pid)
		}
		_, early := before[pid]
		late := ""
		if !early {
			late = " (new after signal)"
		}
		key := fmt.Sprintf("%-11s %-14s %s%s", where, state, name, late)
		groups[key]++
		if !ok {
			fmt.Printf("  survivor pid=%d ppid=%d pgid=%d %s\n", pid, p.ppid, p.pgid, name)
		}
	}
	fmt.Printf("processes tracked=%d survivors=%d\n", len(seen), len(survivors))
	keys := make([]string, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		fmt.Printf("  %3dx %s\n", groups[k], k)
	}
	text := out.String()
	for _, mark := range []string{"SIGQUIT: quit", "semasleep", "signal: interrupt", "exit status"} {
		fmt.Printf("output has %q: %v\n", mark, strings.Contains(text, mark))
	}
	_ = os.WriteFile(filepath.Join(dir, fmt.Sprintf("out-%s-%s-%s.log", sigName, execKind, testCase)), []byte(text), 0o600)

	for _, root := range r.Roots {
		_, err := os.Stat(root)
		fmt.Printf("fixture root left on disk: %v\n", err == nil)
	}

	// Clean up only what was recorded.
	now := ps()
	for _, pid := range survivors {
		if p, ok := now[pid]; ok && p.command == seen[pid].command {
			fmt.Println("  killing survivor", pid)
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	}
	time.Sleep(time.Second)
	// These roots belong to this run's fixtures only.
	for _, root := range r.Roots {
		if strings.HasPrefix(root, "/private/tmp/gxf") {
			_ = os.RemoveAll(root)
		}
	}
}
```

The semasleep header of a log: `rg -m1 'fatal error: semasleep|SIGQUIT: quit' -o $S/out-QUIT-<wrapper>-<case>.log`.
