# Step balance of `scripts/test.sh` (faster-go-tests/13)

Answered on 2026-12-15 from files on disk. No test was run and no new full run was made. Repo files read at commit
`0974fd1b3` (branch `faster-go-tests-design`): `scripts/test.sh`, `brief/gotest.go`, `brief/env_test.go`. Kept `gx brief`
logs: `~/.local/share/gx/brief/*-go-test.log` and `brief/index/*.jsonl` (they expire after 14 days, so the Dec 13 and
Dec 14 logs go away about Dec 27-28). Untracked evidence in the main checkout (read, not copied):
`/Users/david/dev/gx/main/docs/research/test-suite-baseline-2026-12-14.md` (commit `d922b9b3` of `main`, per that file).
Ticket 04, 09 and 11 Resolutions were read with `gx tickets show faster-go-tests/<n> --section Resolution`.
Ticket 09's file is `docs/research/faster-go-tests-09-suite-time-jump.md` on branch
`research/faster-go-tests-suite-time-jump`; this note uses its per-run tables and does not repeat them.

## Answer in short

- No reorder or rebalance of the `go` and `server` steps buys more than about 1 to 4% of Go wall time. The two steps already
  end together (1,139 s and 1,134 s in the Dec 14 run), and both keep their two package slots 83-96% full (average packages running 1.65-1.91 of 2).
- The best candidate is one shared pool of four package slots (`go` and `server` merged), longest package first. The model
  gives 46 s (4.5%) on the loaded Dec 14 run and 27 s (3.8%) on the quiet Dec 13 run. It changes step names, reports and
  the fixture-binary env, so I would not put it in the spec.
- Longest-first inside each step gives 6 s (go, loaded) and 21 s (go, quiet), under 3%. Moving packages between the
  two steps gives the same 44-46 s as the merge only on paper: the steps already end together in real time.
- The large effect on Go wall time is load from outside the two steps, not their order. The `e2e` step (Playwright) starts
  when `race` ends and overlaps the whole fixture-package window. Its share is not measurable from kept data (see
  "Not measured").
- Recommendation: put no step reorder or rebalance in the spec. Reduce the sum of package time first (tickets 04 and 12);
  that shortens both steps and any ordering gain scales down with it. Details in "Recommendation".

## How the steps run now

Source: `scripts/test.sh` at `0974fd1b3` (line numbers are from that file) and `brief/gotest.go:46-86`.

- Before any step, one serial phase builds `gx` and the fixture binaries (`scripts/test.sh:53-62`). It is not in any
  step time.
- Four steps start at the same moment (`scripts/test.sh:102-108`):
  - `race`: 5 PTY-runner packages under `-race`, `GOMAXPROCS=1` (`:102`).
  - `go`: every other package (about 340 packages in the logs) with `GX_TEST_FIXTURE_BIN_DIR` set; the burst test is skipped (`:104`).
  - `server`: `./server/...` (about 125 packages), no fixture-bin env (`:106`).
  - `web`: `make web-test` with 1 vitest worker (`:108`).
- `e2e` is added only with `GX_TEST_E2E=1` (set by `gx check --full`). It starts when `race` ends, with `GOMAXPROCS=2`
  (`:110-116`).
- `burst` starts after every step above has ended, alone (`:122-123`).
- Package order inside `go` and `server` is the order of `go list ./...`, which is alphabetical by import path (`:73-77`).
  Nothing sorts by cost.
- CPU budget: `goTestProcs` is two fifths of `GX_TEST_CPUS` (default half the cores, so 6 on 12 cores), so
  `GOMAXPROCS=2` per `go` and `server` run (`brief/gotest.go:75-86`). `go test` then runs `-p` = `GOMAXPROCS` = 2 packages
  at a time per step. The budget is by environment variable; the packages' child processes (git, fixture servers) are
  not counted (`scripts/test.sh:7-9`).
- Slot arithmetic: `go` and `server` each hold 2 package slots with `GOMAXPROCS=2` each, so up to 4 cores each, 8 together,
  plus `race` 1 and `web` 1 is 10, and `e2e` adds 2 for 12 on a 12-core machine. The comment at `scripts/test.sh:99-101` says
  "server two", which counts one package; the code gives it the same 2 slots as `go`. The header claim "about 8 cores"
  therefore holds only for the Go steps' typical use, not as a cap. This is arithmetic from the code; real CPU use was not measured.
- `-parallel` doubling (`serverParallelFactor`, `brief/gotest.go:22-26`, `:65-67`) applies only when the literal argument
  `./server` is in the argument list. `scripts/test.sh:106` passes `./server/...`, so the doubling does not apply to the
  `server` step. Tests in `brief/env_test.go:138-139` cover only the literal `./server`. I did not measure what
  doubling would change; it is a separate lever from step balance.

## Per-step wall time and load

Step times of the `gx check --full` runs (`check/<run>/test.log`; ticket 09 table, plus the Dec 14 run read again):

| Run | race | go | server | web | e2e | burst | Notes |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Dec 8 `20261208T075125` | 315 | 773 | 820 | 519 | 851 | 16 | |
| Dec 13 `20261213T073240` | 333 | 853 | 918 | 573 | 867 | 18 | load 16 at start |
| Dec 13 `20261213T155539` | 436 | 1,109 | 1,160 | 1,554 | 1,065 | 21 | first slow run |
| Dec 14 `20261214T140126` | 408 | 1,139 | 1,134 | 1,184 | 1,052 | 19 | load 29 at start; `test` step total 1,499 s |
| Dec 13 13:45 hand run | about 265 | 749 | 720 | about 476 | none | n/a | load 9 at start; no `playwright` entry in the index in that window |

- The Dec 14 run is not a quiet run: the index shows `load_start` 29.45, `load_end` 48.99-51.43 and many `gx check` guard,
  `vitest` and `playwright` entries from other sessions between 15:55 and 16:30. At 12 cores this is 2.4 load per core,
  above the 1.5 line of ticket 11. The only low-load full run kept is the Dec 13 13:45 hand run (load 9, 0.78 per core).
- `go` and `server` end together in every run above, so there is no step whose idle cores a rebalance could use.
- Inside a step, the slots are close to full. Average packages running (both slots = 2.0), Dec 14: `go` 1.79, `server` 1.65.
  Dec 13 13:45: `go` 1.87, `server` 1.91. The gap to 2.0 includes time a slot spends building a test binary before the
  package's `start` event, which `go test -json` does not time (see "Not measured").
- Slowest packages by span (start to end event), Dec 14 loaded run:
  - `go`: `designflows` 253 s, `limitsflows` 243 s, `webflows` 239 s, `testutil/gxfixture` 152 s, `gxfixture/loginflows` 83 s.
  - `server`: `prompt/promptflows` 143 s, `sched/loginflows` 136 s, `prflow` 130 s, `merge` 116 s, `sched/launchtest` 97 s.
- Same packages, quiet Dec 13 13:45 run: `designflows` 209, `webflows` 196, `limitsflows` 122, `gxfixture` 119,
  `loginflows` 60; `promptflows` 122, `sched/loginflows` 106, `prflow` 85, `merge` 78, `launchtest` 73.
- Summed package spans: `go` 1,394 s quiet, 2,017 s loaded (1.45x); `server` 1,369 s quiet, 1,853 s loaded (1.35x).
  Part of the loaded rise is new tests (ticket 09: +252 s of leaf time, mostly `limitsflows`, which went 122 to 243 s).
- Where the heavy fixture packages sit: in the loaded run, `designflows` started at 495 s, `limitsflows` at 649 s,
  `webflows` at 859 s into the step. `race` ended at 408 s. So the heavy fixture packages of `go` run after `race`
  ended and before `web` ended (1,184 s), and for the whole `--full` run beside `e2e` (408 s to 1,460 s).
- Overlap of the fixture-flow packages with each other is already high and does not differ between the quiet and the loaded
  run. The average number of other packages running (both Go steps) during `designflows` was 2.82 loaded and 2.93 quiet;
  the average number of other fixture-flow packages was 1.93 loaded and 2.06 quiet (`overlap_pkg.py` below). So the
  run-to-run difference does not come from how the Go packages overlap each other.
- Inflation of single fixture tests (ticket 04 says 2-13x). That figure compares the baseline run (`-p 3 -parallel 4
  GOMAXPROCS=4`, two other `go test` runs active, `test-suite-baseline-2026-12-14.md`) with a run alone. The same tests
  inside `scripts/test.sh` runs (this note, `jq` on the kept logs):

| Test | Baseline run | `test.sh`, Dec 14 (loaded) | `test.sh`, Dec 13 13:45 (quiet) | Alone (ticket 04) |
| --- | --- | --- | --- | --- |
| `TestDeliverCards` | 49 s | 47.1 s | 40.5 s | 14.8 s |
| `TestReclaim_DeadClaimWithWorkPauses` | 59 s | 26.4 s | 16.5 s | 4.6 s |
| `TestLimitBurnFixture_ShapesSeedTheHistory` | 71 s | 21.9 s | 11.4 s | 36.2 s |
| `TestCommandsScenario_SlowStartsAndFlagIsChecked` | 41 s | 17.8 s | 11.9 s | n/a |

  The `test.sh` run is already well below the baseline for three of four tests. `TestLimitBurnFixture_ShapesSeedTheHistory`
  "alone" (36.2 s, ticket 04) is slower than inside both `test.sh` runs; the cause is not in the data (the test may have
  changed or been measured differently), so I do not use it as a load reference. Within `test.sh`, loaded vs quiet
  is 1.1x to 1.6x for these tests, not 2-13x.

## Candidate changes

All gains are from replaying the measured package spans on a fixed number of slots (`replay.py` below). A package keeps
the span it had in the measured run, so load stays in the numbers, and the replay cannot see compile time, the
test binary link or contention changes. "Real order" is the order the packages started. The replay of the real order gives
1,014 s (`go`) and 928 s (`server`) where the steps really took 1,127 s and 1,122 s: the model leaves out 113 s and 194 s
that the real steps spent between package spans. A gain is only credible if it is clearly larger than that unmodelled part.

| # | Change | Loaded Dec 14 | Quiet Dec 13 13:45 | Credible? |
| --- | --- | --- | --- | --- |
| 1 | Longest package first inside `go` and `server` | `go` 1,014 to 1,008 s (6 s, 0.6%); `server` 928 to 926 s (2 s) | `go` 718 to 697 s (21 s, 2.9%); `server` 0 s | Within noise on loaded, small on quiet |
| 2 | Only the 3-10 slowest `go` packages first | 1,014 to 1,015 s (none) | 718 to 700 s (18 s) | Same as 1; a hand list saves nothing more |
| 3 | Move work between `go` and `server` until they end together | model: both about 967 s (about 46 s on the longer step) | model: both about 691 s (27 s) | No: they already end together in real time (1,139 / 1,134 s) |
| 4 | One shared pool of 4 slots, longest first | 993 to 968 s against 1,014 (46 s, 4.5%) | 718 to 691 s (27 s, 3.8%) | Upper bound of any reorder; sum/4 is 967 and 691 |
| 5 | Move a light step out of the loaded window | not measurable (see below) | not measurable | Waiting for a measured run |

Notes per candidate:

1. Start slowest first. The three slowest `go` packages are already late in the list (start rank 171, 192, 216 of 342)
   and each runs 240-250 s, so the end of the step is a long package. But the tail is short: `webflows` (the last long
   package) ended at 1,097 s of 1,127 s. A fixed sort needs a list of package costs that goes stale as packages change
   (`limitsflows` doubled in 6 days), and the sort would live in `scripts/test.sh` or `brief/gotest.go`.
2. A hand-made "top N first" list has the same limit.
3. Moving packages. The steps differ in sum (2,017 vs 1,853 s of spans, loaded), but real ends are equal because the
   `server` step spends more time between spans. A package moved to `server` also loses `GX_TEST_FIXTURE_BIN_DIR`
   (`scripts/test.sh:104` sets it only for `go`; `:106` does not), so a fixture-flow package cannot move without a change
   in the `server` step's env. The theoretical lower bound of 3 is the same as 4.
4. A shared pool. `-p 4` with `GOMAXPROCS=2` gives the same 4 package slots and the same worst-case 8 cores as two
   steps with 2 slots each, so the Go budget stays the same by arithmetic. What changes: one report instead of two (the
   names `go` and `server` are used by `gx check`, ticket 09 and 11 and by `scripts/test_sh_test.go`), the `-skip` and fixture
   env apply to all packages, and one failing package's output is in one log. This is the one change that is also the
   "correct" structure: with two fixed pools, whichever step has less work leaves its slots idle.
   Estimated gain 27-46 s of about 1,130 s; the model's missing 113-194 s is larger than the gain, so the real gain may
   be smaller or lost in the noise of a +/-24% load swing (ticket 09).
5. Light steps out of the loaded window. The candidates are:
   - `web` (vitest, 1 worker): runs the whole time (476-1,554 s), but it is one core and it started with `tsc` and install
     at 0 s; moving it later lengthens the wall of the whole check (it ended last on Dec 13 15:56).
   - `race` (1 core, 265-436 s): it already ends before the fixture packages of `go` start (408 s vs 495 s). Moving it later
     would put it into the heavy window. It is already outside it.
   - `e2e` (Playwright, `GOMAXPROCS=2` plus browsers): it is not light. It covers 408 s to 1,460 s of the Dec 14 run. Starting it after
     `go` and `server` end would remove it from the Go window but add its 1,052 s to the `--full` wall (about 1,499 s now to about
     2,250 s). Not a Go-wall candidate unless the Person accepts a longer `--full` run.
   Without a run that differs only in the `e2e` step (or only in `web`), the kept data cannot give a number for 5. The Dec 13
   13:45 hand run (no `e2e`) is 12-17% faster than the Dec 13 07:33 `--full` run (`go` 749 s vs 848-900 s), but the
   load at start differs (9 vs 16), the runs are 4-6 hours apart, so I do not attribute the gap to `e2e`.

## Recommendation

- Put no reorder or rebalance of `go` and `server` in the spec. The best candidate (4, shared pool) models at
  27-46 s of about 1,130 s, below the 113-194 s of time the model does not explain, and it adds a structural change
  (merged reports, step names used elsewhere). If the Person wants one anyway, choose 4 and not 1 or 3: 1 saves
  almost nothing and needs a cost list that goes stale, 3 does not change real wall.
- The cheaper way to a shorter Go wall is the sum of package time: the fixture start and seed work of ticket 04 and the
  fast-test pass of ticket 12. Every 100 s cut from the summed package time takes about 25 s from each step (4 slots)
  with no reordering, and it makes the tail effect smaller still.
- Ask the final measure of ticket 11 to record the per-step times of one `gx check --full` and the load. It already
  records the Go steps. If the result is above 15 min (ticket 14), the one experiment worth making next is two full runs
  that differ only in `e2e` (`GX_TEST_E2E=1` on and off) at a load per core of 1.5 or lower. That is the only way to put a
  number on candidate 5.
- Separate finding for the cleanup pass (not step balance, not measured): the `-parallel` doubling for the `server`
  step is dead code for `./server/...` (see "How the steps run now").

## Not measured

- How much of the Go wall each other step costs. No kept run varies one step. The index has no run of `test.sh` with
  `e2e` off and with a low load per core other than the single Dec 13 13:45 run.
- Build and link time of test binaries per package. `go test -json` has no event for it, so the 113-194 s of
  unmodelled time per step could not be split into build time and contention.
- Real CPU use per step. The slot arithmetic above is the maximum from the code.
- Whether the shared-pool model survives real execution; it needs a trial run, which was out of scope (no heavy run).
- The 14-day expiry means a reader after Dec 27 cannot rerun the probes; the numbers above are the record.

## Probe commands

Scripts are given in full. `S` is any writable scratch directory; nothing was run beyond reading logs. The log names are
the Dec 14 loaded run (`go` `20261214T140154.400688000`, `server` `20261214T140154.399713000`) and the Dec 13 13:45 run
(`go` `20261213T114543.628034000`, `server` `20261213T114543.216015000`); the `server` logs are identified by their package list.

```sh
S=<scratchpad dir>
B=$HOME/.local/share/gx/brief
C=$HOME/.local/share/gx/check
GOL=$B/20261214T140154.400688000-go-test.log
SRV=$B/20261214T140154.399713000-go-test.log
GOQ=$B/20261213T114543.628034000-go-test.log
SRVQ=$B/20261213T114543.216015000-go-test.log

# step times of a full run
rg -N -o "^(PASS|FAIL) +(race|go|server|web|e2e|burst) +[0-9]+s" $C/20261214T140126.367172000/test.log
cat $C/20261214T140126.367172000/summary.txt

# per-package span, last finishers and replay of the real order (pkgsched.py below)
python3 -I $S/pkgsched.py $GOL 15
python3 -I $S/pkgsched.py $SRV 15
python3 -I $S/pkgsched.py $GOQ 8
python3 -I $S/pkgsched.py $SRVQ 8

# slot occupancy per 100 s, idle slot seconds (occupancy.py)
python3 -I $S/occupancy.py $GOL $SRV
python3 -I $S/occupancy.py $GOQ $SRVQ

# replay of candidates 1-4 (replay.py)
python3 -I $S/replay.py $GOL $SRV
python3 -I $S/replay.py $GOQ $SRVQ

# overlap of the slowest packages with each other (overlap_pkg.py)
python3 -I $S/overlap_pkg.py $GOL $SRV 10
python3 -I $S/overlap_pkg.py $GOQ $SRVQ 10

# four slow tests in each run
for f in $GOL $SRV $GOQ $SRVQ; do
  jq -r 'select(.Action=="pass" and (.Test=="TestDeliverCards" or .Test=="TestLimitBurnFixture_ShapesSeedTheHistory" or .Test=="TestReclaim_DeadClaimWithWorkPauses" or .Test=="TestCommandsScenario_SlowStartsAndFlagIsChecked")) | "\(.Test)\t\(.Elapsed)"' $f
done

# load and test count of the full runs, and whether other tools ran in the Dec 13 13:15-14:05 window
jq -r 'select(.tool=="go-test" and (.test_durations|length)>5000) | [.time, (.duration_ms/1000|floor), (.test_durations|length), .check_kind, .check_run, .load_start, .load_end, (.log|split("/")|last)] | @tsv' $B/index/2026-12-13.jsonl
jq -r 'select(.time>="2026-12-13T13:15" and .time<"2026-12-13T14:05") | [.time, .tool, (.duration_ms/1000|floor), .check_kind, .load_start] | @tsv' $B/index/2026-12-13.jsonl
jq -r 'select(.time>="2026-12-14T15:55" and .time<"2026-12-14T16:30") | [.time, .tool, (.duration_ms/1000|floor), .check_kind, .load_start, .load_end] | @tsv' $B/index/2026-12-14.jsonl
```

`$S/pkgsched.py` (per-package span, last finishers, replay of the real order and longest-first on 2 slots):

```python
import json, sys
from datetime import datetime

# usage: pkgsched.py <go-test.log> [top]
log = sys.argv[1]
top = int(sys.argv[2]) if len(sys.argv) > 2 else 15
pk = {}
first = None
last = None
for line in open(log):
    try:
        e = json.loads(line)
    except Exception:
        continue
    t = datetime.fromisoformat(e["Time"]).timestamp()
    if first is None or t < first:
        first = t
    if last is None or t > last:
        last = t
    if e.get("Test") is not None:
        continue
    p = e["Package"]
    d = pk.setdefault(p, {"start": None, "end": None, "el": None, "act": None, "firstrun": None})
    if e["Action"] == "start":
        d["start"] = t
    if e["Action"] in ("pass", "fail", "skip"):
        d["end"] = t
        d["el"] = e.get("Elapsed")
        d["act"] = e["Action"]
rows = []
for p, d in pk.items():
    if d["end"] is None or d["start"] is None:
        continue
    rows.append((d["end"] - d["start"], p, d))
step = last - first
print("step span %.0f s, packages %d" % (step, len(rows)))
tot = sum(r[0] for r in rows)
print("sum of package spans %.0f s (avg parallel %.2f)" % (tot, tot / step))
rows.sort(reverse=True)
print("slowest packages: span_s start_off end_off pkg")
for w, p, d in rows[:top]:
    print("%6.0f %6.0f %6.0f  %s" % (w, d["start"] - first, d["end"] - first, p.replace("github.com/elentok/gx", ".")))
byend = sorted(rows, key=lambda r: -r[2]["end"])[:5]
print("last to finish:")
for w, p, d in byend:
    print("  end_off %.0f span %.0f %s" % (d["end"] - first, w, p.replace("github.com/elentok/gx", ".")))
order = sorted(rows, key=lambda r: r[2]["start"])
def replay(seq, slots):
    free = [0.0] * slots
    for w in seq:
        i = free.index(min(free))
        free[i] += w
    return max(free)
real = [r[0] for r in order]
lpt = sorted(real, reverse=True)
print("replay 2 slots: real order %.0f s, longest-first %.0f s, lower bound %.0f s" % (replay(real, 2), replay(lpt, 2), max(tot / 2, max(real))))
pos = {id(r): i for i, r in enumerate(order)}
print("start rank (0 = first) of the slowest 10, of %d:" % len(order))
print("  ", [pos[id(r)] for r in rows[:10]])
```

`$S/occupancy.py` (average packages running per 100 s, idle slot seconds; merged count for several logs):

```python
import json, sys
from datetime import datetime

def spans(log):
    st, en = {}, {}
    first = None
    for line in open(log):
        try:
            e = json.loads(line)
        except Exception:
            continue
        t = datetime.fromisoformat(e["Time"]).timestamp()
        first = t if first is None or t < first else first
        if e.get("Test") is not None:
            continue
        p = e["Package"]
        if e["Action"] == "start":
            st[p] = t
        elif e["Action"] in ("pass", "fail", "skip"):
            en[p] = t
    return first, [(st[p], en[p], p) for p in st if p in en and en[p] > st[p]]

def occ(sp, t0, t1, bucket=100):
    out = []
    t = t0
    while t < t1:
        u = min(t + bucket, t1)
        busy = sum(max(0, min(e, u) - max(s, t)) for s, e, _ in sp)
        out.append(busy / (u - t))
        t = u
    return out

allsp = []
t0s = []
for log in sys.argv[1:]:
    f, sp = spans(log)
    t0s.append(f)
    allsp.append(sp)
base = min(t0s)
t1 = max(e for sp in allsp for _, e, _ in sp)
for log, sp in zip(sys.argv[1:], allsp):
    o = occ(sp, base, t1)
    print(log.split("/")[-1])
    print("  avg running per 100 s:", " ".join("%.1f" % x for x in o))
    wall = max(e for _, e, _ in sp) - min(s for s, _, _ in sp)
    busy = sum(e - s for s, e, _ in sp)
    print("  wall %.0f s, busy slot-s %.0f of %.0f (idle %.0f)" % (wall, busy, 2 * wall, 2 * wall - busy))
if len(allsp) > 1:
    merged = [x for sp in allsp for x in sp]
    o = occ(merged, base, t1)
    print("merged running per 100 s:", " ".join("%.1f" % x for x in o))
```

`$S/replay.py` (candidates 1-4: replay the measured spans on 2 or 4 slots in a chosen order):

```python
import json, sys
from datetime import datetime

# usage: replay.py <go-log> <server-log>
def spans(log):
    st, en = {}, {}
    for line in open(log):
        try:
            e = json.loads(line)
        except Exception:
            continue
        if e.get("Test") is not None:
            continue
        t = datetime.fromisoformat(e["Time"]).timestamp()
        p = e["Package"]
        if e["Action"] == "start":
            st[p] = t
        elif e["Action"] in ("pass", "fail", "skip"):
            en[p] = t
    return sorted(((st[p], en[p] - st[p], p) for p in st if p in en))

def replay(seq, slots):
    free = [0.0] * slots
    for w in seq:
        i = free.index(min(free))
        free[i] += w
    return max(free)

g = spans(sys.argv[1])
s = spans(sys.argv[2])
gw = [w for _, w, _ in g]
sw = [w for _, w, _ in s]
print("go     2 slots: real order %.0f, longest-first %.0f" % (replay(gw, 2), replay(sorted(gw, reverse=True), 2)))
print("server 2 slots: real order %.0f, longest-first %.0f" % (replay(sw, 2), replay(sorted(sw, reverse=True), 2)))
allw = gw + sw
print("one pool 4 slots: interleaved real order %.0f, longest-first %.0f, sum/4 %.0f" % (
    replay([w for _, w, _ in sorted(g + s)], 4), replay(sorted(allw, reverse=True), 4), sum(allw) / 4))
for n in (3, 5, 10):
    gs = sorted(gw, reverse=True)[:n] + [w for w in gw if w not in sorted(gw, reverse=True)[:n]]
    print("go top %d first: %.0f" % (n, replay(gs, 2)))
tg, ts = sum(gw), sum(sw)
print("sum go %.0f sum server %.0f; go/2=%.0f server/2=%.0f; largest go %.0f largest server %.0f" % (tg, ts, tg / 2, ts / 2, max(gw), max(sw)))
```

`$S/overlap_pkg.py` (how many other packages and fixture-flow packages run during each slow package):

```python
import json, sys
from datetime import datetime

# usage: overlap_pkg.py <go-log> <server-log> [<top>]
def spans(log):
    st, en = {}, {}
    for line in open(log):
        try:
            e = json.loads(line)
        except Exception:
            continue
        if e.get("Test") is not None:
            continue
        t = datetime.fromisoformat(e["Time"]).timestamp()
        p = e["Package"]
        if e["Action"] == "start":
            st[p] = t
        elif e["Action"] in ("pass", "fail", "skip"):
            en[p] = t
    return [(st[p], en[p], p.replace("github.com/elentok/gx", ".")) for p in st if p in en]

g = spans(sys.argv[1])
s = spans(sys.argv[2])
top = int(sys.argv[3]) if len(sys.argv) > 3 else 8
allsp = g + s
t0 = min(a for a, _, _ in allsp)
def fx(p):
    return p.startswith("./testutil/gxfixture") or p.startswith("./server/") and p.endswith(("flows", "launchtest", "tokenpolltests"))
rows = sorted(allsp, key=lambda r: -(r[1] - r[0]))[:top]
print("pkg span start_off | avg other pkgs running | avg other fixture-flow pkgs running")
for a, b, p in rows:
    w = b - a
    oth = sum(max(0, min(b, e) - max(a, st)) for st, e, q in allsp if q != p) / w
    ofx = sum(max(0, min(b, e) - max(a, st)) for st, e, q in allsp if q != p and fx(q)) / w
    print("%-45s %4.0f s  %5.0f | %.2f | %.2f" % (p, w, a - t0, oth, ofx))
```
