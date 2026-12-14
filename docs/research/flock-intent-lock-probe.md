# flock and the intent lock: does the starvation protection work?

Ticket: scheduled-full-test-runs/17. Spec: `docs/specs/scheduled-full-test-runs.md` (line 11, 146-147 "Intent lock", 213 "Lock order").
Existing code: `check/lock.go` `AcquireFullLock` (lines 53-101).

## Verdict

- **C43 holds** (flock gives no writer priority; shared holders can starve a waiting LOCK_EX). Observed on macOS arm64. Not run on Linux (none available); the Linux kernel source and man page agree.
- **C41 holds** on macOS arm64 for the exact protocol in the spec. Not run on Linux; the protocol only uses plain flock semantics that the Linux source also gives.
- **The intent lock design works as written**, with three conditions the spec should state (see "Conditions and fix"):
  1. A waiting exclusive holder must take the intent lock with a **blocking** `flock(LOCK_EX)` (or, if it polls, it must still *hold* the intent lock while it polls). A writer that only polls the Check lock starves.
  2. `AcquireFullLock` needs the intent step added before its first `LOCK_EX|LOCK_NB`; it has **no poll loop** (see below), so the fix is small.
  3. Every acquisition opens its own file descriptor (own open file description) and the lock files are never inherited by children.
- The lock order intent -> Check -> gate is deadlock free; gate -> Check deadlocks (shown).

## Platforms

| Platform | Run? | Notes |
| --- | --- | --- |
| macOS 27.2 (Darwin 27.2.0) arm64, go1.27.4 | Yes, 3 full runs of `all`, 23 checks each, all PASS | Local machine |
| Linux | **No** | Checked `docker`, `podman`, `colima`, `limactl`, `lima`, `orb` (OrbStack), `multipass`, `vagrant`, `qemu-system-aarch64` (none on PATH); no `~/.colima`, `~/.lima`, `~/.orbstack`, `~/.docker`; no Docker/OrbStack/UTM/Parallels/VMware/VirtualBox in `/Applications`. Cross-compiling with `GOOS=linux` is useless without somewhere to run it, so it was not done. The Linux column below is from the man page and kernel source only, and is **not confirmed by a run**. |

## Primary sources: is the queue FIFO?

macOS, `man 2 flock` (BSD 4.2, local):

- "Requesting a lock on an object that is already locked normally causes the caller to be blocked until the lock may be acquired."
- "A shared lock may be upgraded to an exclusive lock, and vice versa ... this results in the previous lock being released and the new lock applied (possibly after other processes have gained and released the lock)." (conversion is not atomic)
- "Locks are on files, not file descriptors. ... file descriptors duplicated through dup(2) or fork(2) do not result in multiple instances of a lock, but rather multiple references to a single lock."
- The page says nothing about queue order, fairness or priority. The XNU lock implementation source was **not** read; the macOS statement rests on the man page (silent) and the probe (C43 below).

Linux, `flock(2)` (https://man7.org/linux/man-pages/man2/flock.2.html, fetched through a summarizing tool, quotes as returned):

- "A call to flock() may block if an incompatible lock is held by another process."
- "Locks created by flock() are associated with an open file description"; duplicate fds from fork/dup "refer to the same lock"; the lock is released by LOCK_UN on any duplicate "or when all such file descriptors have been closed."
- "Converting a lock (shared to exclusive, or vice versa) is not guaranteed to be atomic: the existing lock is first removed, and then a new lock is established."
- The page does not discuss queueing, ordering, starvation or priority.

Linux kernel, `fs/locks.c` (https://raw.githubusercontent.com/torvalds/linux/master/fs/locks.c, fetched through a summarizing tool; function names and quotes as returned):

- `flock_lock_inode` scans only the list of **granted** locks (`ctx->flc_flock`) for a conflict. Queued waiters are not looked at, so a compatible new request (LOCK_SH while only LOCK_SH is granted) is granted even when a LOCK_EX waiter is queued. That is C43.
- `flock_lock_inode_wait` sleeps on the blocker and then calls `flock_lock_inode` again: the woken waiter re-checks from scratch.
- `locks_wake_up_blocks` / `__locks_wake_up_blocks` wake every waiter of the released blocker, head first. The comment above `__locks_insert_block` says: "We use a circular list so that processes can be easily woken up in the order they blocked. The documentation doesn't require this but it seems like the reasonable thing to do."
- So the wake order follows the blocking order, but nothing hands the lock to a specific waiter. Woken waiters re-race with each other and with new arrivals. **The queue is not FIFO-granting, and nothing in the documentation promises order.**

Conclusion on FIFO: neither OS documents or guarantees FIFO. On Linux the wake order is blocking order but the grant is a re-race. The design must not rely on kernel queue order; the intent lock is what creates the ordering.

## C43: shared holders can starve a waiting LOCK_EX

Claim source: spec line 11 and the design reason for the intent lock. Probe: `raw` and `stream` scenarios.

What the probe did (macOS):

- `raw`: S1 takes LOCK_SH at 0 ms and holds 800 ms. W requests blocking LOCK_EX at 102 ms. S2 requests LOCK_SH at 202 ms (after W).
  - Result: S2 got the lock at **202 ms** while W was waiting. W got the lock at 1005 ms, only after S1 and S2 both released.
- `stream`: 30 shared holders start every 100 ms (0 to 2900 ms), each holds 400 ms, so 3 to 4 always overlap. W requests LOCK_EX at 151 ms.
  - Result: W acquired at **3304 ms**, the same millisecond the last stream holder released. 28 of 28 later shared arrivals got the lock before W.

Verdict:

- macOS: **confirmed**. A waiting LOCK_EX has no priority over new LOCK_SH, so a steady stream starves the writer.
- Linux: **not run**. `flock_lock_inode` (above) only checks granted locks, so it predicts the same result.

## C41: the intent lock protocol

Claim source: spec line 147 (intent lock) and line 146 (shared holders do not block each other). Probe: `proto`, `proto-intent-first`, `protostream`.

Protocol tested exactly as the spec describes:

- Shared holder: open intent and Check files (own fds), `LOCK_EX` on intent (blocking), `LOCK_SH` on Check (blocking), close the intent fd, run, close the Check fd.
- Exclusive waiter: `LOCK_EX` on intent (blocking), `LOCK_EX` on Check (blocking), run, then release both. Two release orders were tested: Check then intent (`proto`) and intent then Check (`proto-intent-first`).

What the probe did and showed (macOS, one run; the other two runs gave the same PASS set):

- S1, S2, S3 (shared) start at 0 ms and hold 1000 ms. W (exclusive) arrives at 300 ms. S4 and S5 (shared) arrive at 502 ms.
  - S1, S2, S3 all acquired Check at 0 ms: **shared holders overlap**, intent is held only for microseconds, so they do not block each other.
  - W got the intent lock at 300 ms, immediately, and Check at **1002 ms**, the same millisecond S1, S2 and S3 released. W waited only for the already running holders and was not delayed by anything else.
  - S4 and S5 (arrived after W) blocked on the intent lock. They did **not** run before W. They got intent and Check at 1303 ms, the moment W released, and overlapped each other (released together at 1605 ms). **New arrivals queue behind the writer.**
  - Same result with release order intent then Check (S4, S5 acquired at 1302 ms).
- `protostream`: the same 30-holder stream as in C43, with the protocol. W requested at 152 ms and acquired at **502 ms**, while the stream ran until 3302 ms. 0 of 28 later arrivals ran before W. Compare C43 without the intent lock: W waited until 3304 ms.

Verdict:

- macOS: **confirmed**: shared holders do not block each other; an exclusive waiter holding the intent lock keeps new shared holders out; it waits only for the holders already running.
- Linux: **not run**. The protocol uses only: exclusive flock is exclusive, shared flock is shared, and a blocked waiter is woken when the blocker goes away. The kernel source supports all three.

Release order notes:

- Both release orders worked. Prefer **Check first, then intent**: new shared arrivals then take intent and find Check free at once. With intent first, one shared holder takes intent and blocks on Check (holding only the intent lock) until the writer releases Check. That is harmless but briefly blocks the next exclusive waiter on intent for no reason.
- In the stream test the writer got the intent lock at once. Shared holders hold intent for microseconds and all intent requests are exclusive, so a writer is not starved on the intent lock itself. This was shown only under the stream load above, not proven.

## Ordering and deadlock hazards

Probe: `gate` and `death` scenarios (macOS).

- A shared holder blocked on the intent lock holds **nothing else**: it takes intent before it takes Check. A shared holder that holds intent and blocks on Check (only possible with the intent-first release above) holds only the intent lock. Neither case forms a cycle, because a holder of Check never waits for intent: the intent lock is taken before Check, always.
- Cleaner order intent -> Check (exclusive) -> Go gate (`gx-gocache.lock`): S1 held Check shared and took the gate shared; the cleaner arrived at 201 ms, got intent, waited for Check, and got Check and gate at 1004 ms right after S1 released. No deadlock. A `gx brief` (gate shared only, no Check) that arrived at 1252 ms during the clean blocked until the cleaner released at 1307 ms, as the spec says. Verdict: the order works.
- Reverse order (gate first, then Check) deadlocks: the cleaner holds the gate and waits for Check; S1 holds Check and waits for the gate. Both gave up after the 1.5 s timeout of the polling probe. This is why spec line 213 says "always Check lock, then gate". Confirmed.
- Death of the intent holder: a holder process took the intent lock and a waiter blocked on it. After `kill -9` of the holder, the waiter acquired the lock in the same millisecond (300 ms). A holder that exits normally without calling unlock (after 400 ms) released it at exit (402 ms). So a killed or crashed run cannot leave the intent lock held, as for the existing Check lock (`check/lock.go` lines 18-23 comment). This holds only while no other process shares the open file description (see conditions).

## Existing `AcquireFullLock` (`check/lock.go`)

Read in full (lines 53-101). The brief expected a "non-blocking poll loop". There is **no loop**:

- Line 66: one `syscall.Flock(fd, LOCK_EX|LOCK_NB)`. On success it returns at once (line 68).
- Lines 70-73: any error other than `EWOULDBLOCK` is returned.
- Lines 75-89: on `EWOULDBLOCK` it reads the holder, prints the waiting line and writes the waiting file.
- Line 90: one **blocking** `syscall.Flock(fd, LOCK_EX)`. This is the wait.

So the non-blocking call is only a fast path to know whether to print and record "waiting". The wait itself is blocking, which is the form the intent design needs. Relevance:

- A *polling* writer cannot hold the intent lock implicitly. It would starve exactly as in C43 (probe `polling`, first case: a writer that polls Check with LOCK_NB every 20 ms against the stream acquired at 3311 ms, only after the stream ended; the same 30-holder stream took 3304 ms in the plain C43 run).
- A polling writer that **holds** the intent lock (taken with a blocking flock) and polls Check with LOCK_NB acquired at 513 ms (second case). So polling is fine as long as intent is held first. The existing code does not poll, so this only matters if someone later replaces line 90 with a poll loop (for example to watch a cancel signal).

How the intent lock must be taken:

- The intent lock is taken **blocking** (`LOCK_EX`, no `LOCK_NB`) by every shared and exclusive acquirer, before the Check lock. A non-blocking try on intent followed by a poll would put the acquirer back in the race, and nothing queues polling callers.
- For the "waiting" display the NB-first trick still works, applied to the intent lock and then to the Check lock: try NB; on `EWOULDBLOCK` print the line and write the waiting file; then block. A shared acquirer that waits only on the intent lock should also write the waiting file (today only the Check-lock wait does).

## Conditions and fix

The design works as written. Changes to make it correct in code, to put into the spec or the implementation ticket:

1. **Blocking intent lock.** Both roles take the intent lock with a blocking `LOCK_EX`. State this in spec line 147: "takes the intent lock (blocking)". In `AcquireFullLock` add the intent step before line 66 and, for an exclusive acquirer, keep the intent fd open until after the Check lock is released. Release order: Check first, then intent.
2. **Own open file description per acquisition.** `flock` locks belong to the open file description (macOS and Linux man pages above). Each acquisition does its own `open`, never `dup` or inherits the fd, and the fd is close-on-exec (Go's `os.OpenFile` sets it) so that a child process (the test command) cannot keep the Check or intent lock after the parent dies. A shared holder closes the intent fd right after taking Check shared; it must not keep it open while the tests run.
3. **Do not rely on kernel queue order.** Neither OS promises FIFO among waiters. The design does not need it: a second exclusive waiter just waits on the intent lock like a shared arrival; who among them goes first is not specified, and the spec should not promise an order.
4. **Lock order stays** intent, then Check, then gate. Never take the gate before Check; never wait for intent while holding Check or the gate.
5. **Do not convert in place.** Do not upgrade a shared Check lock to exclusive on the same fd: both man pages say conversion is not atomic (the old lock is dropped first). A full run that finds out late that it needs exclusive (a fallback) must release and re-acquire through the protocol (intent, then Check exclusive), not convert.

## Not covered

- Linux behavior was not run (no Linux available; see Platforms). Spec stories that depend on it (story 2a test) should run on CI Linux if the project has it.
- macOS flock source (XNU) was not read.
- Network filesystems and NFS flock emulation: the state dir is local, not tested.
- No gx tool misbehaved during this research; no follow-up filed.

## Probe commands

Set up the variable, write the two files below into it, build, run. The probe runs real timers (about 25 s for `all`), uses temporary lock files in `os.MkdirTemp`, and prints PASS/FAIL checks. Nothing here touches the repo.

```sh
SCRATCH=/path/to/scratchpad          # any empty working directory
mkdir -p "$SCRATCH/flockprobe"
# write go.mod and main.go (below) into "$SCRATCH/flockprobe"
cd "$SCRATCH/flockprobe"
go build -o flockprobe .
./flockprobe all > out-darwin.txt 2>&1      # all scenarios
./flockprobe raw                            # single scenarios: raw stream proto proto-intent-first protostream polling gate death
```

Linux (not run in this research, no Linux available; to run it on a Linux machine, build there with the same commands, or cross-compile and copy):

```sh
GOOS=linux GOARCH=amd64 go build -o flockprobe-linux .
```

Look for Linux first with:

```sh
docker info; which podman colima limactl lima orb multipass vagrant qemu-system-aarch64
```

`go.mod`:

```
module flockprobe

go 1.22
```

`main.go`:

```go
// flockprobe: checks claims about flock(2) queueing and the gx "intent lock" protocol.
// Usage: flockprobe <scenario>   scenarios: raw stream proto proto-intent-first protostream polling gate death all
package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"syscall"
	"time"
)

const (
	SH = syscall.LOCK_SH
	EX = syscall.LOCK_EX
	NB = syscall.LOCK_NB
)

var dir string

type rec struct {
	mu    sync.Mutex
	t0    time.Time
	at    map[string]int64
	order []string
}

func newRec() *rec { return &rec{t0: time.Now(), at: map[string]int64{}} }
func (r *rec) mark(k string) {
	r.mu.Lock()
	r.at[k] = time.Since(r.t0).Milliseconds()
	r.order = append(r.order, k)
	r.mu.Unlock()
}
func (r *rec) get(k string) int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	if v, ok := r.at[k]; ok {
		return v
	}
	return -1
}
func (r *rec) dump(prefixFilter func(string) bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, k := range r.order {
		if prefixFilter == nil || prefixFilter(k) {
			fmt.Printf("  %6d ms  %s\n", r.at[k], k)
		}
	}
}
func check(desc string, ok bool) {
	s := "PASS"
	if !ok {
		s = "FAIL"
	}
	fmt.Printf("  [%s] %s\n", s, desc)
}

func open(name string) *os.File {
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		panic(err)
	}
	return f
}
func lock(f *os.File, how int) {
	for {
		err := syscall.Flock(int(f.Fd()), how)
		if err == syscall.EINTR {
			continue
		}
		if err != nil {
			panic(err)
		}
		return
	}
}

// lockWithin polls LOCK_NB until d passes; it reports whether the lock was taken.
func lockWithin(f *os.File, how int, d time.Duration) bool {
	end := time.Now().Add(d)
	for {
		if err := syscall.Flock(int(f.Fd()), how|NB); err == nil {
			return true
		}
		if time.Now().After(end) {
			return false
		}
		time.Sleep(10 * time.Millisecond)
	}
}
func sleepUntil(r *rec, d time.Duration) { time.Sleep(d - time.Since(r.t0)) }
func ms(n int) time.Duration            { return time.Duration(n) * time.Millisecond }

// raw roles: only the Check lock.
func rawSh(r *rec, wg *sync.WaitGroup, name string, start, hold time.Duration) {
	wg.Add(1)
	go func() {
		defer wg.Done()
		sleepUntil(r, start)
		f := open("check")
		r.mark(name + ".request")
		lock(f, SH)
		r.mark(name + ".acquired")
		time.Sleep(hold)
		r.mark(name + ".release")
		f.Close()
	}()
}
func rawEx(r *rec, wg *sync.WaitGroup, name string, start, hold time.Duration) {
	wg.Add(1)
	go func() {
		defer wg.Done()
		sleepUntil(r, start)
		f := open("check")
		r.mark(name + ".request")
		lock(f, EX)
		r.mark(name + ".acquired")
		time.Sleep(hold)
		r.mark(name + ".release")
		f.Close()
	}()
}

// protocol roles, exactly as the spec describes.
// Shared: intent (blocking, exclusive) -> Check shared -> release intent -> run -> release Check.
func protoSh(r *rec, wg *sync.WaitGroup, name string, start, hold time.Duration) {
	wg.Add(1)
	go func() {
		defer wg.Done()
		sleepUntil(r, start)
		in, ck := open("intent"), open("check")
		r.mark(name + ".request")
		lock(in, EX)
		r.mark(name + ".intent")
		lock(ck, SH)
		r.mark(name + ".acquired")
		in.Close()
		time.Sleep(hold)
		r.mark(name + ".release")
		ck.Close()
	}()
}

// Exclusive: intent (blocking) -> Check exclusive (blocking) -> run -> release both.
func protoEx(r *rec, wg *sync.WaitGroup, name string, start, hold time.Duration, intentFirst bool) {
	wg.Add(1)
	go func() {
		defer wg.Done()
		sleepUntil(r, start)
		in, ck := open("intent"), open("check")
		r.mark(name + ".request")
		lock(in, EX)
		r.mark(name + ".intent")
		lock(ck, EX)
		r.mark(name + ".acquired")
		time.Sleep(hold)
		r.mark(name + ".release")
		if intentFirst {
			in.Close()
			ck.Close()
		} else {
			ck.Close()
			in.Close()
		}
	}()
}

func has(s, suffix string) bool { return len(s) >= len(suffix) && s[len(s)-len(suffix):] == suffix }

func scenarioRaw() {
	fmt.Println("== raw: Check lock only. S1 SH holds 0-800ms; W LOCK_EX requests at 100ms; S2 LOCK_SH requests at 200ms (after W).")
	dir, _ = os.MkdirTemp("", "fp")
	r := newRec()
	var wg sync.WaitGroup
	rawSh(r, &wg, "S1", 0, ms(800))
	rawEx(r, &wg, "W", ms(100), ms(100))
	rawSh(r, &wg, "S2", ms(200), ms(800))
	wg.Wait()
	r.dump(nil)
	check("C43: S2 (arrived after W) got the lock while W still waited (no writer priority)", r.get("S2.acquired") < r.get("W.acquired") && r.get("S2.acquired") >= 0)
	check("W only got the lock after both S1 and S2 released", r.get("W.acquired") >= r.get("S2.release"))
}

func streamSetup(r *rec, wg *sync.WaitGroup, sh func(*rec, *sync.WaitGroup, string, time.Duration, time.Duration)) int {
	n := 0
	for i := 0; i < 30; i++ {
		sh(r, wg, fmt.Sprintf("S%02d", i), ms(i*100), ms(400))
		n++
	}
	return n
}

func countJoined(r *rec, n int, wReq, wAcq int64) (joined int) {
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("S%02d", i)
		if r.get(name+".request") > wReq && r.get(name+".acquired") >= 0 && (wAcq < 0 || r.get(name+".acquired") < wAcq) {
			joined++
		}
	}
	return
}

func scenarioStream(proto bool) {
	label := "raw (no intent lock)"
	if proto {
		label = "protocol (intent lock)"
	}
	fmt.Printf("== stream, %s: 30 shared holders start every 100ms (0..2900ms), each holds 400ms (so 3-4 overlap always). W exclusive requests at 150ms, holds 100ms.\n", label)
	dir, _ = os.MkdirTemp("", "fp")
	r := newRec()
	var wg sync.WaitGroup
	var n int
	if proto {
		n = streamSetup(r, &wg, protoSh)
		protoEx(r, &wg, "W", ms(150), ms(100), false)
	} else {
		n = streamSetup(r, &wg, rawSh)
		rawEx(r, &wg, "W", ms(150), ms(100))
	}
	wg.Wait()
	var lastRel int64
	for i := 0; i < n; i++ {
		if v := r.get(fmt.Sprintf("S%02d.release", i)); v > lastRel {
			lastRel = v
		}
	}
	fmt.Printf("  W requested at %d ms, acquired at %d ms; last stream holder released at %d ms\n", r.get("W.request"), r.get("W.acquired"), lastRel)
	j := countJoined(r, n, r.get("W.request"), r.get("W.acquired"))
	fmt.Printf("  shared holders that arrived after W and got the lock before W: %d of %d late arrivals\n", j, n-2)
	if proto {
		check("W acquired within ~one hold (<=700ms) of its request, long before the stream ended", r.get("W.acquired")-r.get("W.request") <= 700 && r.get("W.acquired") < lastRel-1000)
		check("no shared holder that arrived after W ran before W", j == 0)
	} else {
		check("C43: W starved until the stream ended (acquired after the last stream release)", r.get("W.acquired") >= lastRel)
		check("C43: many late shared holders got in before W", j > 5)
	}
}

func scenarioProto(intentFirst bool) {
	order := "Check then intent"
	if intentFirst {
		order = "intent then Check"
	}
	fmt.Printf("== proto: S1,S2,S3 shared start 0 hold 1000ms; W exclusive arrives 300ms (holds 300ms, releases %s); S4,S5 shared arrive 500ms (hold 300ms).\n", order)
	dir, _ = os.MkdirTemp("", "fp")
	r := newRec()
	var wg sync.WaitGroup
	for _, n := range []string{"S1", "S2", "S3"} {
		protoSh(r, &wg, n, 0, ms(1000))
	}
	protoEx(r, &wg, "W", ms(300), ms(300), intentFirst)
	protoSh(r, &wg, "S4", ms(500), ms(300))
	protoSh(r, &wg, "S5", ms(500), ms(300))
	wg.Wait()
	r.dump(nil)
	ov := r.get("S1.acquired") < r.get("S2.release") && r.get("S2.acquired") < r.get("S1.release") && r.get("S3.acquired") < r.get("S1.release")
	check("S1,S2,S3 overlap (shared holders do not block each other)", ov)
	check("W got the intent lock at once (shared holders hold intent only briefly)", r.get("W.intent")-r.get("W.request") < 100)
	lastOld := max64(r.get("S1.release"), r.get("S2.release"), r.get("S3.release"))
	check("W acquired Check only after the 3 running holders released, and promptly (<150ms) after", r.get("W.acquired") >= lastOld && r.get("W.acquired")-lastOld < 150)
	check("S4,S5 (arrived after W) did NOT run before W (queued behind it)", r.get("S4.acquired") >= r.get("W.release") && r.get("S5.acquired") >= r.get("W.release"))
	check("S4 and S5 overlap each other once W is done", r.get("S4.acquired") < r.get("S5.release") && r.get("S5.acquired") < r.get("S4.release"))
	fmt.Printf("  S4/S5 wait after W.release: S4 %d ms, S5 %d ms\n", r.get("S4.acquired")-r.get("W.release"), r.get("S5.acquired")-r.get("W.release"))
}

func max64(a ...int64) int64 {
	m := a[0]
	for _, v := range a {
		if v > m {
			m = v
		}
	}
	return m
}

func scenarioPolling() {
	fmt.Println("== polling: writer polls Check with LOCK_NB every 20ms (the loop style of a poller) while a shared stream (30 x 100ms apart, 400ms hold) runs. 3.5s deadline.")
	for _, useIntent := range []bool{false, true} {
		dir, _ = os.MkdirTemp("", "fp")
		r := newRec()
		var wg sync.WaitGroup
		n := streamSetup(r, &wg, protoSh)
		if !useIntent {
			// shared holders still use the protocol, but the writer ignores the intent lock
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			sleepUntil(r, ms(150))
			ck := open("check")
			var in *os.File
			r.mark("W.request")
			if useIntent {
				in = open("intent")
				lock(in, EX)
				r.mark("W.intent")
			}
			if lockWithin(ck, EX, ms(3500)) {
				r.mark("W.acquired")
				time.Sleep(50 * time.Millisecond)
				ck.Close()
			} else {
				r.mark("W.gaveup")
			}
			if in != nil {
				in.Close()
			}
		}()
		wg.Wait()
		_ = n
		fmt.Printf("  polling writer, holds intent lock while polling = %v: W.request %d ms, acquired %d ms, gaveup %d ms\n", useIntent, r.get("W.request"), r.get("W.acquired"), r.get("W.gaveup"))
		if useIntent {
			check("polling writer that HOLDS the intent lock (blocking) gets in within ~1s", r.get("W.acquired") > 0 && r.get("W.acquired") < 1200)
		} else {
			check("polling writer WITHOUT the intent lock starves (shared stream wins every poll) or gets in only by luck late", r.get("W.acquired") < 0 || r.get("W.acquired") > 1500)
		}
	}
}

func scenarioGate() {
	fmt.Println("== gate: lock order. S1 holds Check SH then takes gate SH (a brief run inside a test run).")
	// good order
	dir, _ = os.MkdirTemp("", "fp")
	r := newRec()
	var wg sync.WaitGroup
	wg.Add(3)
	go func() { // S1: test run
		defer wg.Done()
		ck, g := open("check"), open("gate")
		lock(ck, SH)
		r.mark("S1.check")
		time.Sleep(ms(100))
		lock(g, SH)
		r.mark("S1.gate")
		time.Sleep(ms(500))
		g.Close()
		time.Sleep(ms(400))
		r.mark("S1.release")
		ck.Close()
	}()
	go func() { // cleaner: intent -> Check EX -> gate EX
		defer wg.Done()
		sleepUntil(r, ms(200))
		in, ck, g := open("intent"), open("check"), open("gate")
		r.mark("C.request")
		lock(in, EX)
		lock(ck, EX)
		r.mark("C.check")
		lock(g, EX)
		r.mark("C.gate")
		time.Sleep(ms(300))
		r.mark("C.release")
		g.Close()
		ck.Close()
		in.Close()
	}()
	go func() { // brief: gate shared only, arrives while the cleaner holds the gate
		defer wg.Done()
		sleepUntil(r, ms(1250))
		g := open("gate")
		r.mark("B.request")
		lock(g, SH)
		r.mark("B.gate")
		g.Close()
	}()
	wg.Wait()
	r.dump(nil)
	check("order intent->Check->gate: no deadlock; cleaner got Check after S1 released it", r.get("C.check") >= r.get("S1.release") && r.get("C.gate") >= 0)
	check("a brief (gate SH only) that arrives during the clean blocks until the cleaner releases", r.get("B.gate") >= r.get("C.release"))

	// bad order: cleaner takes gate first, then waits for Check
	dir, _ = os.MkdirTemp("", "fp")
	r = newRec()
	var s1ok, cok bool
	wg.Add(2)
	go func() {
		defer wg.Done()
		ck, g := open("check"), open("gate")
		lock(ck, SH)
		time.Sleep(ms(300))
		s1ok = lockWithin(g, SH, ms(1500))
		r.mark("S1.done")
	}()
	go func() {
		defer wg.Done()
		sleepUntil(r, ms(100))
		ck, g := open("check"), open("gate")
		lock(g, EX)
		cok = lockWithin(ck, EX, ms(1500))
		r.mark("C.done")
	}()
	wg.Wait()
	fmt.Printf("  bad order (cleaner: gate then Check): S1 got gate=%v, cleaner got Check=%v\n", s1ok, cok)
	check("bad order deadlocks (both gave up after 1.5s)", !s1ok && !cok)
}

func scenarioDeath() {
	fmt.Println("== death: holder process takes the intent lock; a waiter blocks on it; the holder dies.")
	for _, mode := range []string{"kill-9", "exit"} {
		dir, _ = os.MkdirTemp("", "fp")
		holdMs := "0"
		if mode == "exit" {
			holdMs = "400"
		}
		cmd := exec.Command(os.Args[0], "holder", dir, holdMs)
		out, _ := cmd.StdoutPipe()
		if err := cmd.Start(); err != nil {
			panic(err)
		}
		bufio.NewReader(out).ReadString('\n')
		r := newRec()
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			f := open("intent")
			r.mark("waiter.request")
			lock(f, EX)
			r.mark("waiter.acquired")
		}()
		if mode == "kill-9" {
			time.Sleep(ms(300))
			r.mark("holder.kill")
			cmd.Process.Kill()
		}
		cmd.Wait()
		r.mark("holder.reaped")
		wg.Wait()
		fmt.Printf("  mode=%s (holder pid %d)\n", mode, cmd.Process.Pid)
		r.dump(nil)
		check(mode+": waiter got the lock after the holder died, within 100ms of reaping", r.get("waiter.acquired") >= 0 && r.get("waiter.acquired")-r.get("holder.reaped") < 100)
	}
}

func holder() {
	dir = os.Args[2]
	f := open("intent")
	lock(f, EX)
	fmt.Println("ready")
	d := 60 * time.Second
	if n, _ := strconv.Atoi(os.Args[3]); n > 0 {
		d = ms(n)
	}
	time.Sleep(d)
	os.Exit(0) // no explicit unlock: the kernel must release the lock
}

func main() {
	fmt.Printf("GOOS=%s GOARCH=%s go=%s\n", runtime.GOOS, runtime.GOARCH, runtime.Version())
	if len(os.Args) < 2 {
		fmt.Println("scenario needed")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "holder":
		holder()
	case "raw":
		scenarioRaw()
	case "stream":
		scenarioStream(false)
	case "protostream":
		scenarioStream(true)
	case "proto":
		scenarioProto(false)
	case "proto-intent-first":
		scenarioProto(true)
	case "polling":
		scenarioPolling()
	case "gate":
		scenarioGate()
	case "death":
		scenarioDeath()
	case "all":
		scenarioRaw()
		scenarioStream(false)
		scenarioProto(false)
		scenarioProto(true)
		scenarioStream(true)
		scenarioPolling()
		scenarioGate()
		scenarioDeath()
	}
}
```
