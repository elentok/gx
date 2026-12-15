# Suite time jump (faster-go-tests/09)

Answered on 2026-12-15 from files on disk. No test was run. Repo read at commit `0974fd1b3`
(branch `faster-go-tests-design`). Data: `~/.local/share/gx/brief/*-go-test.log` and
`brief/index/*.jsonl` (Dec 8-14), `~/.local/share/gx/check/<run>/test.log`. Ticket 01
(`docs/research/faster-go-tests-01-timing-data.md`, branch `research/faster-go-tests-timing-data`) gave the
data map. Ticket 04 (`docs/research/faster-go-tests-04-fixture-flow-time.md`, branch
`research/faster-go-tests-fixture-time`, read at `52135d5e2`) says where one fixture test spends its time;
it is not repeated here.

## Answer in short

- The jump is in wall time, not in work. Between two `gx check` runs of the same test set (Dec 13 09:33 and
  Dec 13 15:56 local) the `go` step went 848 s to 1,102 s and `server` 914 s to 1,154 s. Only 15 tests were new
  (12 s of test time). The same 11,995 tests took 24% more summed time (2,084 s to 2,581 s).
- The slowdown hit everything alike: tests under 100 ms got 1.35x slower, tests over 5 s got 1.21x slower, tests in
  `testutil/gxfixture/*` got 1.24x and all other tests 1.23x. In the same run the `race` step went 333 s to 436 s and
  the `web` (vitest) step 573 s to 1,554 s. This is machine contention (load average at the end of the run: 39 vs
  20), not a changed shared piece. The cause of the load is not in the data (see Open points).
- A hand run of `main` on Dec 13 at 13:45 (started by hand: no `check_run` or `check_kind` in the index, so it had no `race`/`web` steps beside it as far as the index shows) took
  749 s `go` and 720 s `server` at load 9 with the same tests. So the suite itself did not slow down on Dec 13.
- Real growth in work from Dec 8 to Dec 14 (both `gx check` runs): 469 new leaf tests = 252 s of test time, about
  11% of the go-step summed time. 166 s of it are 60 new tests in `limitsflows` (spend page, spend limit, gateway
  scenarios). 39 s are 8 tests in the new `envflows`, and 19 s is one new test in `testutil/spendspeed`.
- Of the Dec 8 to Dec 14 wall rise (768 s to 1,134 s `go`, about 366 s): about 115 s is new tests (252 s of test time
  at the run's parallelism of about 2.2) and about 250 s is old tests that run slower under load (562 s more test time
  for the same 11,621 tests). These are estimates from two runs.
- No shared setup piece (gxfixture start, seeding, `waitReady`, servertest, repo template, `TestMain`) changed in a
  way that explains the jump. The harness files last changed on Dec 8 (limits, seed, main), Dec 10 (args, serve)
  and Dec 12-13 (limitburn, startup, env, migrate, serve). Dec 13 21:37 is after the jump and the runs after it show no
  step.
- Fixing a shared piece would still help most tests, but for a different reason than a regression: `gxfixture`
  tests are 5.7% of the tests and 62-66% of the top-level test time, and git-spawning packages and fixture packages
  suffer most from contention (details below).

## When the jump happened

`time` in the index is the start of the step (it equals the UTC log name plus two hours). Clean (check_kind `test`)
runs, `go` / `server` wall seconds, load average at start and end (`load_start`/`load_end`), and test count:

| Start (local) | go s | server s | load start-end | tests (go) | Notes |
| --- | --- | --- | --- | --- | --- |
| Dec 8 09:51 | 768 | 815 | 16 - 20 | 11,631 | early baseline (item usage-cost-watch review-merge-cost 2) |
| Dec 8 08:16-16:09 (5 runs) | 742-870 | 809-947 | 7-20 - 18-28 | 11,589-11,698 | |
| Dec 12 20:30-21:56 (3 runs) | 870-899 | 917-951 | 16-17 - 20-23 | 11,996 | |
| Dec 13 08:40 / 09:33 | 900 / 848 | 956 / 914 | 16-17 - 20-22 | 11,996 | last runs before the jump |
| Dec 13 13:28 / 13:45 (main, not `gx check`) | 824 / 749 | 864 / 720 | 8-9 - 6-17 | 11,998 | quiet; comparison run |
| Dec 13 15:56 | 1,102 | 1,154 | 14 - 39 | 12,011 | first slow run; web 1,554 s, race 436 s |
| Dec 13 17:18 / 17:55 | 991 / 955 | 1,063 / 1,063 | 17-18 - 31-62 | 12,011 | |
| Dec 13 20:25 | 1,115 | 1,201 | 23 - 49 | 12,049 | |
| Dec 14 15:09 | 1,095 | 1,122 | 11 - 44 | 12,106 | |
| Dec 14 16:01 | 1,134 | 1,128 | 29 - 49 | 12,090 | clean Dec 14 run used in ticket 01 |
| Dec 14 20:55 / 22:53 | 1,878 / 1,983 | 1,984 / 2,037 | 92-62 - 114-69 | 12,143 / 12,166 | machine overloaded (load 60-120) |

- No full run exists between Dec 13 13:45 and 15:56, so the jump started inside that two-hour window. Commits on
  `main` in it: only `98ac0b3af` (changelog, 14:13). Other commits that day: `9f891cdde` 10:54 (hourly spend impl 2),
  `6b0434e28` 12:46 (speed up spend import migration), `8a1b09eb9` 12:48 (Spend button on the Stats page).
  None touches a shared test helper.
- Test count barely moves in the window (11,998 to 12,011).
- Step times of the same `gx check` runs (`check/<run>/test.log`):

| Run | race | go | server | web | burst |
| --- | --- | --- | --- | --- | --- |
| Dec 8 07:51 `20261208T075125` | 315 | 773 | 820 | 519 | 16 |
| Dec 12 `20261212T195552` | 333 | 904 | 957 | 606 | 18 |
| Dec 13 `20261213T073240` | 333 | 853 | 918 | 573 | 18 |
| Dec 13 `20261213T155539` | 436 | 1,109 | 1,160 | 1,554 | 21 |
| Dec 13 `20261213T182429` | 447 | 1,123 | 1,209 | 1,846 | 18 |
| Dec 14 `20261214T140126` | 408 | 1,139 | 1,134 | 1,184 | 19 |

All four parallel steps (`race`, `go`, `server`, `web`) rose together on Dec 13 afternoon. `scripts/test.sh:90-108`
runs them in parallel and sizes them to about 8 of 12 cores, so any extra load from outside slows all of them.
`scripts/test.sh` and `check/` did not change between Dec 8 and Dec 14 until `0974fd1b3` (Dec 14 20:18, after all the
clean runs above).

## Per package: which gained most

Top-level test seconds per package (sum of `Elapsed` of tests without `/`), from the raw `go-test.log` of the `go`
step. The `server` step packages are all under `./server/...`; see the note at the end of this section.

Dec 13 09:33 (`20261213T073302`) to Dec 13 15:56 (`20261213T155602`), same test set (8,241 to 8,256 top-level tests,
total 1,892 s to 2,402 s, +510 s):

| Package | Before s | After s | Delta s | Tests |
| --- | --- | --- | --- | --- |
| `testutil/gxfixture/webflows` | 344 | 461 | +117 | 103 / 103 |
| `testutil/gxfixture/limitsflows` | 150 | 227 | +77 | 68 / 73 (5 new) |
| `testutil/gxfixture/loginflows` | 127 | 184 | +57 | 16 / 16 |
| `testutil/gxfixture/designflows` | 342 | 390 | +48 | 92 / 92 |
| `testutil/gxfixture` | 147 | 175 | +28 | 105 / 105 |
| `scripts` | 45 | 64 | +19 | 58 / 58 |
| `cmd/skills` | 11 | 28 | +17 | 70 / 70 |

Dec 8 09:51 (`20261208T075143`) to Dec 14 16:01 (`20261214T140154`), total 1,740 s to 2,369 s (+629 s):

| Package | Before s | After s | Delta s | What |
| --- | --- | --- | --- | --- |
| `testutil/gxfixture/limitsflows` | 108 (47) | 208 (78) | +100 | mostly new tests (31 new top-level) |
| `testutil/gxfixture/designflows` | 332 | 375 | +43 | same 92 tests, slower |
| `git` | 19 | 54 | +35 | same 147 tests, 2.8x |
| `cmd/tickets` | 35 | 68 | +33 | same 142 tests, 1.9x |
| `testutil/gxfixture/loginflows` | 118 | 148 | +31 | same 16 tests |
| `testutil/gxfixture` | 137 | 165 | +28 | |
| `cmd/brief` | 53 | 80 | +26 | same 110 tests |
| `testutil/gxfixture/webflows` | 360 | 386 | +26 | |
| `cmd/check` | 59 | 84 | +25 | same 69 tests |
| `cmd/gitops` | 16 | 40 | +24 | same 78 tests, 2.5x |
| `scripts` | 35 | 59 | +24 | 5 new tests |
| `cmd/ticketsdraft` | 11 | 34 | +23 | 42 new tests (13 s) |
| `testutil/spendspeed` | 0 | 19 | +19 | new package, 4 tests |

- New tests (469 leaf tests, 252 s): `limitsflows` 60 tests 166 s; `envflows` 8 tests 39 s; `spendspeed` 4 tests
  19 s (one test, `TestSmallSeed_PrintsAMedianForEachMeasure`, is 19 s alone); `cmd/ticketsdraft` 57 tests 13 s. The
  leaf sum over-counts parallel subtests, so it does not equal the top-level delta.
- Old tests got slower (same tests, only load differs): for 24 packages with the same test count and at least 8 s
  before, the sum went 1,263 s to 1,574 s (1.25x). The biggest ratios are packages that spawn many `git` or `gx`
  processes: `git` 2.79x, `cmd/gitops` 2.51x, `git/rangediff` 1.99x, `cmd/tickets` 1.93x, `cmd/skills` 1.62x. The
  fixture flow packages grew less in ratio (designflows 1.13x, webflows 1.07x) but more in seconds, because they are
  the largest.
- Tests by size, Dec 8 to Dec 14, same 11,621 tests: under 100 ms 1.84x (60 s to 110 s), 100 ms-1 s 1.54x, 1-5 s 1.27x,
  over 5 s 1.07x. The shorter the test, the bigger the ratio: that is a fixed overhead per test or per process
  (spawn, file system), not a longer test body.
- `server` step: its per-package times are in the `server` logs (`20261208T075143.832427000`,
  `20261214T140154.399713000`). Wall 815 s to 1,128 s (+38%), about the same as the `go` step (+48%). I did not break
  the `server` step down per package; the time ratio and the same load window say the same cause.

## Shared pieces: did one change?

- Files under `testutil/gxfixture/*.go`, `testutil/agentfake`, `testutil/servertest` (no change), `testutil/repo.go` (no
  change) since Dec 8 (`git log --since=2026-12-08`): `main.go` Dec 8 (usage-cost-watch, chat-question-tab), `seed.go`
  Dec 8 (multi-impl-slice-pages), `limits.go` Dec 8, `args.go`/`main.go` Dec 10, `serve.go` Dec 10, `limitburn.go` Dec 12
  and Dec 13, `startup.go` Dec 12 and Dec 13, and `59a143db0` Dec 13 21:37 (env-vars: `devbuild.go`, `env.go`,
  `migrate.go`, `serve.go`, `startup.go`). None of them is inside the jump window (Dec 13 13:45-15:56). The
  `59a143db0` change came after it and the `go` step stays at 1,115-1,139 s on Dec 13 20:25 and Dec 14 afterwards.
- `waitReady` (`testutil/gxfixture/main.go`), the `gx` spawn per call, git repo creation (`testutil.TempRepo` copies a
  shared template, `testutil/repo.go:42-65`, no change since before Dec 8) and `TestMain` hooks: no commit in the
  window touched them (see the `git log` above).
- Per-test cost of a shared piece cannot be measured from these logs: `go test -json` has no phase times (ticket 04
  also says no phase timing exists). The proxy used here is the per-size ratio above.
- One shared fixed cost is visible in the data: `testutil/gxfixture/*` is 680 of 11,997 tests (5.7%) but 1,104-1,595 s
  of the 1,700-2,400 s of top-level test time (62-66%). In the new limitsflows tests (spend page, gateway) each fixture
  start costs several seconds (see ticket 04: 6.7-7.5 s per `limit-burn` fixture, mostly seeding with a queued ticket).
  Ticket 04's measures (seed shapes at the seed layer, share read-only fixtures, in-process `apiclient`, fewer
  processes per fixture) hit that cost.

## The few changes that explain the jump, and whether fixing the shared piece helps many tests

1. Machine contention from Dec 13 afternoon (not a commit). Explains about 70% of the wall rise Dec 8 to Dec 14 and all
   of the Dec 13 jump. All step types slowed, even `web` (vitest), so no Go helper is the cause. Fixing a shared piece
   does not remove it, but fewer processes per test helps all tests under load (see below). The suite already
   limits itself to about 8 of 12 cores in `scripts/test.sh:90-108`; a second `gx check` or other work beside it
   erases that margin. Not a code change.
2. New spend-stats tests in `limitsflows` (`21c8fd3c6` Dec 12 22:18 +1,202 lines in 9 files, `eadd5c996` Dec 12
   16:49 +375 lines, `d8a82a716` Dec 13 20:33 +237 lines, `d922b9b3f` Dec 14 16:36 +172 lines): 60 new leaf tests, 166 s.
   Each starts its own fixture (`spend-page`, `spend-limit`, `limit-burn`, `gateway-*` scenarios). The shared piece is the
   fixture start and seed in `testutil/gxfixture` (ticket 04). Fixing it would speed many tests: all 680 tests in the
   tree (62-66% of test time), not just these 60. The prune `1a3c2f0af` (Dec 14 19:49) already removed 30 duplicate slow
   tests in `designflows` and `limitsflows` after the runs analysed here.
3. New `envflows` package (`59a143db0`, Dec 13 21:37): 8 leaf tests, 39 s (each 4.5-6.9 s). Same fixture start and seed
   cost as item 2; one fixture per test.
4. `testutil/spendspeed` (`21c8fd3c6`): one test, 19 s (`TestSmallSeed_PrintsAMedianForEachMeasure`), grew from 6.6 s
   to 19-25 s under load. It times a seed and polls in-process, so it is a speed check that runs inside a loaded
   suite. Fixing a shared piece does not help; moving it out of the loaded run (or using a looser limit) would.
5. Process-spawning old tests that slow most under load: `git` (2.8x), `cmd/gitops` (2.5x), `cmd/tickets` (1.9x),
   `git/rangediff` (2.0x). Each test spawns real `git`/`gx` processes. Fixing a shared piece would help many tests
   only where a helper creates repos or spawns `gx` (`testutil.TempRepo` already copies a template); it is not a
   regression and not one piece.

Net for the cleanup pass: the largest fixed share is the fixture start and seed (item 2 and 3, ticket 04). No single
regression in a helper is behind the jump.

## Open points

- What made the load rise on Dec 13 after 13:45? The index has no other `go-test` run overlapping the slow runs by more
  than 20 s, so it was not a second Go suite run. The `web` step took 2.7x its earlier time in the same run, so
  vitest or browser work from other sessions is a candidate. Not examined: whether the `web` test set grew, and what
  other sessions ran then. A reader can check `gx brief` index entries for other tools in the window (the probe `overlap.py`
  below only lists `go-test`).
- The 1,134 s / 1,128 s of Dec 14 are not the work-only cost of the suite: they contain contention. A quiet-machine full
  run was not made (rule: no new full run).
- Per-test cost of fixture start is not measured in the logs (no phase timing).

## Probe commands

Scripts are given in full. `S` is any writable scratch directory. No full run was started.

```sh
S=<scratchpad dir>
B=$HOME/.local/share/gx/brief
I=$B/index
C=$HOME/.local/share/gx/check

# 1. Clean full-run entries with wall time (s), exit, test count, load, branch and log name
jq -r 'select(.tool=="go-test" and (.test_durations|length)>5000 and .check_kind=="test") | [.time, .exit, (.duration_ms/1000|floor), (.test_durations|length), (.args|length), .load_start, .load_end, .check_run, (.log|split("/")|last)] | @tsv' \
  $I/2026-12-08.jsonl $I/2026-12-10.jsonl $I/2026-12-12.jsonl $I/2026-12-13.jsonl $I/2026-12-14.jsonl

# 2. Same, for the hand runs of main (no check_kind) and load
jq -r 'select(.tool=="go-test" and (.test_durations|length)>5000) | [.time, .exit, (.duration_ms/1000|floor), (.test_durations|length), .check_kind, .load_start, .load_end, (.log|split("/")|last)] | @tsv' $I/2026-12-13.jsonl $I/2026-12-14.jsonl

# 3. Step wall times of the compared runs
for r in 20261208T075125.237616000 20261212T195552.003483000 20261213T073240.902097000 20261213T155539.428303000 20261213T182429.214043000 20261214T140126.367172000; do
  echo "== $r"; rg -N "^(PASS|FAIL) +[a-z]+ " $C/$r/test.log | tr '\n' ' '; echo
done

# 4. Per-test maps (ms) of the compared steps out of the index (A=Dec 8, B=Dec 13 hand run, C=Dec 13 15:56, D=Dec 14 16:01, E=Dec 13 09:33)
jq -c 'select(.log|endswith("20261208T075143.829890000-go-test.log")) | .test_durations' $I/2026-12-08.jsonl > $S/td_A.json
jq -c 'select(.log|endswith("20261213T114543.628034000-go-test.log")) | .test_durations' $I/2026-12-13.jsonl > $S/td_B.json
jq -c 'select(.log|endswith("20261213T155602.550224000-go-test.log")) | .test_durations' $I/2026-12-13.jsonl > $S/td_C.json
jq -c 'select(.log|endswith("20261214T140154.400688000-go-test.log")) | .test_durations' $I/2026-12-14.jsonl > $S/td_D.json
jq -c 'select(.log|endswith("20261213T073302.738180000-go-test.log")) | .test_durations' $I/2026-12-13.jsonl > $S/td_E.json

# 5. Per-package sums from the raw logs (script pkgsum.sh below), then compare
for p in "A=20261208T075143.829890000" "B=20261213T114543.628034000" "C=20261213T155602.550224000" "D=20261214T140154.400688000" "E2=20261213T073302.738180000"; do
  sh $S/pkgsum.sh $B/${p#*=}-go-test.log > $S/pk_${p%%=*}.tsv
done
python3 -I $S/cmp.py $S/pk_E2.tsv $S/pk_C.tsv 12      # Dec 13 09:33 -> 15:56
python3 -I $S/cmp.py $S/pk_A.tsv $S/pk_D.tsv 15       # Dec 8 -> Dec 14
python3 -I $S/pkgratio.py $S/pk_A.tsv $S/pk_D.tsv 8   # same-count packages, ratio
python3 -I $S/ratio.py $S/td_E.json $S/td_C.json 6 3  # per-test ratios, new tests
python3 -I $S/ratio.py $S/td_A.json $S/td_D.json 6 4
python3 -I $S/newbypkg.py $S/td_A.json $S/td_D.json   # new leaf tests per package
python3 -I $S/overlap.py $I 20261213T155602.550 2026-12-13,2026-12-14   # other go-test entries overlapping a run

# 6. Commits that touched shared test code since Dec 8
git log --since=2026-12-08 --format='%h %ad %s' --date=format:'%d %H:%M' --name-only -- 'testutil/gxfixture/*.go' testutil/servertest testutil/agentfake 'testutil/*.go' ':!*_test.go'
git log --since=2026-12-08 --format='%h %ad %s' --date=format:'%d %H:%M' -- scripts/test.sh check/ scripts/proc-cap
git log --diff-filter=A --format='%h %ad %s' --date=format:'%d %H:%M' -- testutil/spendspeed/speed_test.go testutil/gxfixture/envflows
```

`$S/pkgsum.sh` (top-level test seconds, count and package wall per package of one log):

```sh
#!/bin/sh
LOG=$1
jq -r 'select((.Action=="pass" or .Action=="fail") and .Elapsed!=null) |
  if .Test==null then "P\t\(.Package)\t\(.Elapsed)"
  elif (.Test|contains("/")|not) then "T\t\(.Package)\t\(.Elapsed)" else empty end' "$LOG" |
awk -F'\t' '$1=="T"{s[$2]+=$3;n[$2]++} $1=="P"{w[$2]=$3} END{for(k in w)printf "%.1f\t%d\t%.1f\t%s\n", s[k], n[k], w[k], k}' |
sort -t'	' -k4
```

`$S/cmp.py` (per-package delta of two `pkgsum` outputs):

```python
import sys
def load(p):
    d = {}
    for line in open(p):
        s, n, w, k = line.rstrip("\n").split("\t")
        d[k] = (float(s or 0), int(n or 0), float(w))
    return d
a, b = load(sys.argv[1]), load(sys.argv[2])
top = int(sys.argv[3]) if len(sys.argv) > 3 else 15
print("totals old: sum=%.0f n=%d | new: sum=%.0f n=%d" % (
    sum(v[0] for v in a.values()), sum(v[1] for v in a.values()),
    sum(v[0] for v in b.values()), sum(v[1] for v in b.values())))
rows = []
for k in set(a) | set(b):
    o = a.get(k, (0, 0, 0)); n = b.get(k, (0, 0, 0))
    rows.append((n[0] - o[0], k, o, n))
rows.sort(reverse=True)
print("delta_s  old_s(n)  new_s(n)  package")
for d, k, o, n in rows[:top]:
    print("%+7.0f  %6.0f(%d)  %6.0f(%d)  %s" % (d, o[0], o[1], n[0], n[1], k.replace("github.com/elentok/gx", ".")))
new_only = [(k, b[k]) for k in b if k not in a]
print("new packages: %d, their sum %.0f s" % (len(new_only), sum(v[0] for k, v in new_only)))
gone = [(k, a[k]) for k in a if k not in b]
print("removed packages: %d, their sum %.0f s" % (len(gone), sum(v[0] for k, v in gone)))
```

`$S/pkgratio.py` (ratio of packages with the same test count):

```python
import sys
def load(p):
    d = {}
    for line in open(p):
        s, n, w, k = line.rstrip("\n").split("\t")
        d[k] = (float(s or 0), int(n or 0))
    return d
a, b = load(sys.argv[1]), load(sys.argv[2])
minold = float(sys.argv[3])
rows = []
for k in a:
    if k in b and a[k][0] >= minold and a[k][1] == b[k][1]:
        rows.append((b[k][0] / a[k][0], k, a[k], b[k]))
rows.sort(reverse=True)
print("packages with same test count and old sum >= %.0f s: %d" % (minold, len(rows)))
for r, k, o, n in rows[:14]:
    print("%.2fx  %5.1f -> %5.1f s  n=%d  %s" % (r, o[0], n[0], o[1], k.replace("github.com/elentok/gx", ".")))
print("...lowest")
for r, k, o, n in rows[-5:]:
    print("%.2fx  %5.1f -> %5.1f s  n=%d  %s" % (r, o[0], n[0], o[1], k.replace("github.com/elentok/gx", ".")))
tot_o = sum(x[2][0] for x in rows); tot_n = sum(x[3][0] for x in rows)
print("all these: %.0f -> %.0f s (%.2fx)" % (tot_o, tot_n, tot_n / tot_o))
```

`$S/ratio.py` (per-test ratios of two index maps, by group and size, plus top new tests):

```python
import json, sys, statistics as st
a = json.load(open(sys.argv[1])); b = json.load(open(sys.argv[2]))
common = [k for k in a if k in b]
new = [k for k in b if k not in a]
gone = [k for k in a if k not in b]
print("common=%d new=%d gone=%d" % (len(common), len(new), len(gone)))
print("sum old common %.0f s, new common %.0f s; new-only tests %.0f s; gone %.0f s" % (
    sum(a[k] for k in common)/1000, sum(b[k] for k in common)/1000,
    sum(b[k] for k in new)/1000, sum(a[k] for k in gone)/1000))
def grp(k):
    return "gxfixture-tree" if "/testutil/gxfixture" in k else ("server" if "/server/" in k else "other")
for g in ("gxfixture-tree", "server", "other"):
    ks = [k for k in common if grp(k) == g]
    o = sum(a[k] for k in ks)/1000; n = sum(b[k] for k in ks)/1000
    print("%-15s tests=%5d old=%6.0f s new=%6.0f s ratio=%.2f" % (g, len(ks), o, n, n/o if o else 0))
for lo, hi in ((0, 100), (100, 1000), (1000, 5000), (5000, 10**9)):
    ks = [k for k in common if lo <= a[k] < hi]
    o = sum(a[k] for k in ks)/1000; n = sum(b[k] for k in ks)/1000
    print("old %5d-%-9d ms tests=%5d old=%6.0f s new=%6.0f s ratio=%.2f" % (lo, hi, len(ks), o, n, n/o if o else 0))
big = [k for k in common if a[k] >= 1000]
r = sorted(b[k]/a[k] for k in big)
print("tests >=1s: median ratio %.2f  p10 %.2f p90 %.2f" % (st.median(r), r[len(r)//10], r[len(r)*9//10]))
d = sorted(((b[k]-a[k], k) for k in common), reverse=True)[:int(sys.argv[3]) if len(sys.argv) > 3 else 10]
for x, k in d:
    print("  %+7.1f s  %5.1f -> %5.1f  %s" % (x/1000, a[k]/1000, b[k]/1000, k.replace("github.com/elentok/gx", ".")))
nn = sorted(((b[k], k) for k in new), reverse=True)[:int(sys.argv[4]) if len(sys.argv) > 4 else 8]
print("top new tests")
for x, k in nn:
    print("  %6.1f s  %s" % (x/1000, k.replace("github.com/elentok/gx", ".")))
```

`$S/newbypkg.py` (new leaf tests per package):

```python
import json, sys
from collections import defaultdict
a = json.load(open(sys.argv[1])); d = json.load(open(sys.argv[2]))
new = [k for k in d if k not in a]
s = defaultdict(lambda: [0.0, 0])
for k in new:
    pk = k.split(".Test")[0]
    s[pk][0] += d[k] / 1000; s[pk][1] += 1
print("new leaf tests: %d, %.0f s total" % (len(new), sum(v[0] for v in s.values())))
for k, v in sorted(s.items(), key=lambda x: -x[1][0])[:8]:
    print("%6.1f s %4d  %s" % (v[0], v[1], k.replace("github.com/elentok/gx", ".")))
```

`$S/overlap.py` (other `go-test` index entries that overlap one entry's time span):

```python
import json, sys, glob, os
from datetime import datetime, timezone
# index "time" is the START of the step (it equals the UTC log name + 2 h)
idx, start_s, days = sys.argv[1], sys.argv[2], sys.argv[3].split(",")
def ts(s): return datetime.fromisoformat(s).timestamp()
ents = []
for d in days:
    for line in open(os.path.join(idx, d + ".jsonl")):
        try: e = json.loads(line)
        except Exception: continue
        st = ts(e["time"]); dur = e.get("duration_ms", 0) / 1000
        ents.append((st, st + dur, e))
target = [x for x in ents if x[2].get("log", "").split("/")[-1].startswith(start_s)][0]
s, en = target[0], target[1]
print("target window %.0f s" % (en - s))
others = [x for x in ents if x[2] is not target[2] and x[0] < en and x[1] > s and x[2].get("tool") == "go-test"]
runs = {}
for a, b, e in others:
    k = e.get("check_run") or e.get("branch") or "?"
    ov = min(b, en) - max(a, s)
    runs.setdefault(k, []).append((ov, e.get("duration_ms", 0) // 1000, len(e.get("test_durations") or {})))
for k, v in sorted(runs.items()):
    print("%-50s entries=%d max_overlap=%.0f s  durations=%s" % (k[:50], len(v), max(x[0] for x in v), [x[1] for x in v][:4]))
```
