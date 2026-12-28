# What the saved check data can tell about run time and test counts

Research for `gx:check-stats/01`. Code read at `0247c8748`. Data: this machine's
`<data>/check/gx.jsonl` (4,882 records, 2026-11-28 to 2026-12-28) and `<data>/brief/index/`,
read on 2026-12-28. Numbers move as records age out.

## Summary

| Number | From today's data | New record field needed |
| --- | --- | --- |
| Run time | Yes, for every kept record, from `summary.txt` | Yes: a total, so it does not depend on run folders |
| Runs, failed runs | Yes (`exit`) | No |
| Failed tests | Yes, after cleaning the `failed` list | Recommended: a clean count |
| Tests that ran | Only the last 14 days | Yes: a count |
| All tests | Only from a full or fallback run in the last 14 days | Yes: the count, and a "cut off" mark |

## 1. Run time

**Yes, it can be worked out for old records. The best source is not the kinds' durations.**

**Simplest correct way:** modification time of `<data>/check/<run>/summary.txt` minus the `run`
id (the start time in UTC).

- All 4,882 records still have their `summary.txt`.
- It is written after all kinds and the file size check (`check/run.go:314`). Only the record
  append comes after it (`:321`).
- It is wall-clock time, so it would include machine sleep. No case of sleep was looked for.
- Kind log times are a worse source: re-runs write no kind log (`check/retry.go:111`).

**The sum of kind durations** is `format` + `guards` (scope `changed` or `since` only) + the longest
of the other kinds. Compared with `summary.txt`, for runs since 2026-12-14 (where re-runs show in
the index):

| Runs | n | Gap p50 | p90 | p99 | Max |
| --- | --- | --- | --- | --- | --- |
| No test re-run | 1,783 | 1.2 s | 2.7 s | 5.3 s | 15.2 s |
| With a test re-run | 307 | 38 s | 214 s | 3,352 s | 5,911 s |

- The cause of the big gaps: a kind's duration is taken at `check/run.go:453`, **before** the
  re-runs of failing tests (`:462`) and slow tests (`:463`). Minus the re-run index lines, the gap
  is p50 2.1 s, max 18.9 s.
- On 2026-11-28, 249 runs have a sum **larger** than the real time (by up to 24 s). Guards did not
  yet run before the other kinds in those runs. The likely reason is older checkouts, which build
  their own gx; this was not proven.

**Where to measure a total:** in `Run` (`check/run.go`), as `time.Since(started)` after
`r.loadEnd = r.loadAvg()` (`:308`), passed into `newRecord`.

- **The lock wait is outside**: `started` is read after the lock is taken (`check/run.go:215`).
- Also outside: config load, file selection and the fallback `go list` (before `started`), and in
  `cmd/check/check.go` the `--auto` pick, the `--full` preflight and the orphan sweep.

Unknown: whether the person wants "total" to include the lock wait. It is in `lock_wait_ms`.

## 2. Tests that ran

**No, not with a plain sum of `tests`.** It is close for Go and Vitest, and wrong for Playwright.

Take index lines with `check_run` = the run and `check_kind` = `test` exactly, then:

| Tool | Count | `units` means |
| --- | --- | --- |
| `go-test` | `len(tests)` | Pass: finished tests, pass or fail events (subtests and parents included, skips not). Fail: the number of **failures** |
| `vitest` | `len(tests)` | Pass: `numTotalTests` (skipped included). Fail: the number of failures |
| `playwright` | number of `test_durations` keys | Pass: passed + failed (not flaky, not skipped). Fail: the number of failures |
| `tsc` | leave out | 1 on a pass |

- `units` is overwritten with the failure count on any non-zero exit (`brief/brief.go:421`).
- Playwright's `tests` holds **failed tests only** (`brief/playwright.go`, `Parse`). On a pass it is
  empty. `test_durations` comes from the JSON report and lists every test, one per name (browsers
  and repeats merge).
- Go names: `brief/gotest.go`, `Parse`. Vitest: `brief/node.go`, `Parse`.

The checks the ticket asks for:

- **Race runs:** not counted twice. `scripts/test.sh` leaves the race packages out of the `go` step.
- **Re-runs** (failing and slow tests): tagged `check_kind: test-rerun` (`check/run.go:606`, `check/retry.go:110`), so an
  exact match on `test` drops them.
- **Flaky re-runs** are the same thing: excluded by the same match.
- **Real double counts:** only the `./migrations` test of the config's `always` list, when the
  affected pick also holds that package (79 runs, one test each).
- **Same title twice:** Vitest has up to 4 tests with a repeated name in one file. They are real
  tests, so count the list, not unique names.
- **Subtests:** Go counts subtests and their parents. In run `20261227T122225`: 22,648 Go names,
  21,066 leaves, 14,176 top-level.
- **Cut off or crashed steps:** the count is silently low. A hung test killed `./server/...` in run
  `20261227T131436`: 237 names instead of about 7,400. A step that never starts (for example
  Vitest after a failed `tsc` in `make web-test`) leaves no line at all. The only marks are
  `... package failed` or `... build failed` names in `failed`, and the line's `signature`.
- **Skipped tests step** (red guards): zero tests. It must not count as "0 % coverage".
- **A custom test command** that never calls `gx brief` has no names (`check/record.go`,
  `KindRecord.Failed`, says the same for failures).

The two numbers measured before (29,568 and 22,382) are exactly the sum of `len(tests)`, so they
count Playwright's **failures** (20 and 19), not its 138 tests. Counted as above, the runs hold
**29,686** and **22,501**.

**Recommendation:** count in `newRecord` (`check/record.go`), which already scans the run's index
lines, and store the number on the record. Reading the index later is too slow and too short-lived:
one pass in Go over its check-run lines took 2.6 s, and it goes back 14 days.

## 3. All tests

**A `--full` run and a fallback run are equally good. Neither is good when a step was cut off.**
Both run `checks.test.full`, which here is `GX_TEST_E2E=1 scripts/test.sh` (`check/run.go:399`,
`.gx/config.json`).

**The two runs of 2026-12-27:** both fell back because `go.mod` changed (that is why
`affected.picked` is empty). The gap of 7,186 names is the `./server/...` step: 7,425 names in the
first, 237 in the second, where a test hung past 60 s and the run was killed
(`server/budget package failed`). The rest is +3 names in the `go` step.

| Way | Correct? | Cost |
| --- | --- | --- |
| Latest full or fallback run | Only if it is complete. 2 of 12 such runs have a cut-off package | Free. Can be old: the last `--full` run of gx is 2026-12-15 |
| **Largest full or fallback run in a recent window** | Skips cut-off runs by itself. Stays high for the window after tests are deleted. No value if the window has no such run | Free, needs the count on the record |
| `go test -list` + `vitest list` + `playwright test --list` | Lists what exists, but in another unit for Go | Compiles every test binary and loads the web tests |

- `go help testflag`: `-list` "will only list top-level tests. No subtest or subbenchmarks will be
  shown." `./check`: 93 listed against 92 top-level and 140 total names in the run of 12-27.
  `./suitehealth`: 18, 18, 18.
- `-list` on those two small packages took 1.8 s with a warm cache. The cost for all packages was
  not measured.
- [Vitest's CLI docs](https://vitest.dev/guide/cli) describe `vitest list --json`; the current
  version parses files statically, and `webui` uses `^3.0.0`, which was not probed.
- [Playwright's docs](https://playwright.dev/docs/test-cli): `--list` will "Collect all the tests
  and report them, but do not run."
- A listing is also tied to one repo's tools. gx would need it for each project's test command.

**Simplest correct choice:** the largest complete full or fallback total in the last N days (N = 14
is a fair start), with runs that have a `package failed` or `build failed` entry left out. Use the
same counting rule for the top and the bottom of the share. When no such run exists, show the count
with no share.

For scale: 48 auto runs without a fallback ran 3,348 to 25,747 tests (median 17,737, about 60 % of
29,686).

## 4. Failed tests

**No. The list is not one entry per failed test.**

| Question | Answer |
| --- | --- |
| Each test once? | No. A test that failed **and** was slow is there twice: `failed` + slow names (`check/record.go:254`). 124 cases, plus 1 other |
| Slow tests included? | Yes, also slow tests that passed |
| Parents of failed subtests? | No. The Go parser keeps leaves only (`brief/gotest.go`, `hasFailingSubtest`). 0 cases in the data |
| Red on the base too? | Yes. The record knows no base. The finish gate works it out later (`cmd/tickets/tickets_finish_guard.go:401`) |
| Flaky tests (passed on re-run)? | No (`check/record.go:252`). But with more than 10 failures nothing is re-run (`check/retry.go:42`); 57 kind entries had more than 10 names |

- The list can hold things that are not tests: `<pkg> package failed` or a build or file failure
  (40 entries), and `vitest unhandled errors`.
- `guards` kind entries are Go tests too (1,388 kind entries). `lint` and `typecheck` names are
  findings, not tests.
- **Counting rule for old records:** take the `test` kind; remove **one** entry for each name in
  `slow`; then drop the non-test entries. Removing every copy of a slow name would also lose tests
  that really failed.
- `suitehealth` (`recordFailed`) and the daily-run red ticket (`schedules/dailyrun/red.go`,
  `LoadRedKinds`) remove by name, so they appear to drop a test that both failed and was slow. This
  is read from the code, not reproduced.

## 5. History

| Data | Kept | Deleted by |
| --- | --- | --- |
| Records `<project>.jsonl` | 30 days (`check/record.go:22`) | The next `gx check` of **the same project** (`appendRecord`). Idle files are never swept: temp-folder files from 10-28 are still here |
| Run folders `<data>/check/<run>/` | 30 days | Same call, `sweepRunDirs`, by folder time |
| Test names (brief index) and brief logs | 14 days (`brief/sweep.go:11`) | Any `gx brief` run (`brief/brief.go:361`) |

The missing index lines before 2026-12-14 are this 14-day sweep. 1,406 of 3,322 kept runs with a
test step have lines, all of them from 12-14 on.

Readers of the records today, and the effect of 90 days:

| Reader | Effect |
| --- | --- |
| Finish gate (`cmd/tickets/tickets_finish_guard.go:116`) | Older passes and base failures of the same tree now count |
| `PassingElsewhere` (`check/record.go`, on a refusal, reads every file) | Slower, not noticeable |
| `--auto` baseline (`cmd/check/check.go:353`) | An idle epic can reuse an older head. It is still an ancestor, so more is tested than changed since |
| `gx brief health` (`suitehealth/health.go`) | **Changes its numbers**: no time window, so pass rate and streak cover 90 days. Runs with no index line count as origin `agent` |
| `gx brief failures` list (`suitehealth/runs.go`) | None (last n runs) |
| `gx evolve` (`cmd/evolve/evolve_checks.go`) | Small: the slower-run baseline is easier to fill |
| Daily-run red ticket (`cmd/schedules/dailyrun_red.go`) | None for the red run; a longer list to search |
| New Checks section | Gets a full 90-day range |

Size and speed (`check.ReadRecords`, best of 5):

| | Records | Size | Read |
| --- | --- | --- | --- |
| 30 days, real | 4,882 | 5.8 MB | 15 ms |
| 90 days, the same file three times | 14,646 | 17.3 MB | 48 ms |

- 90 days is an estimate: it assumes the same pace as the last month.
- Each `gx check` also reads the whole file to sweep it, so it pays about the same again.
- gx's run folders hold 18 MB of content (all of `<data>/check` takes 113 MB on disk). If they
  follow the records to 90 days, expect about three times that. They do not need to: give records
  their own retention.

## 6. Projects

**What makes them:** `gx check` files a record under the repo folder's name when the repo has no
ticket-store project (`check/record.go`, `ResolveProject`).

On this machine 28 record files exist. 20 have no store project of that name:

- **15 from gx worktrees** (11-15 to 12-03, among them `logout-impl-item-10`). Until 12-03,
  `gx check` swallowed a config load error and used the folder name. Commit `6d56b160d`
  (`gx:ready-follow-ups/83`) made that exit 2. The 12-02 and 12-03 files fit this; the cause of the
  single 11-15 file was not checked.
- **5 from temp folders** (`tmp.*`, `r`, `scr`): scratch repos where someone, likely an agent, ran
  `gx check` with the real data folder. **This still happens** (last on 12-21).

**Stats page project names:** they do not come from record files. The web page takes them from the
epic list of the ticket store, plus the `project` in the URL (`webui/src/stats/StatsPage.tsx:615`).
The server matches that name with `tickets.ProjectName` (`server/stats/statsbuild.go:86`), the same
name records are filed under for registered projects.

For the Checks section: a registered project with no epic is not in the dropdown, and "All
projects" must decide whether to read folder-named files. **Recommendation:** read only files of
registered projects.

## Open points for the rules ticket

- Is a run with `--kind` (611 records) a run to count?
- Do guard tests count as tests that ran and tests that failed?
- Does "failed runs" include a run that failed only on lint or format?
- A run that was killed, or ended with exit 2, writes no record.

## Probe commands

All commands read the real data folder and write only to `$SCRATCH` (and the Go build cache).

```sh
REPO=<gx checkout at 0247c8748>
SCRATCH=<empty folder>
python3 -I "$SCRATCH/check_stats_probe.py"           # sections 1 to 6 (under a minute)
cd "$REPO" && go test -list . ./check ./suitehealth  # section 3
cd "$REPO" && go help testflag                       # section 3, the -list text
du -sh ~/.local/share/gx/check                       # section 5, size on disk
# For the two Go probes, save each as $REPO/probe_tmp/main.go (not committed), then:
cd "$REPO" && go run ./probe_tmp ~/.local/share/gx "$SCRATCH/ninety"  # record read times
cd "$REPO" && go run ./probe_tmp ~/.local/share/gx                    # index pass time
```

`check_stats_probe.py`:

```python
"""Every number in check-stats-01, from the saved check data. Reads only.

Usage: python3 -I check_stats_probe.py [<gx data dir>]
"""
import collections, datetime as dt, glob, json, os, re, sys

DATA = os.path.expanduser(sys.argv[1] if len(sys.argv) > 1 else "~/.local/share/gx")
CHECK = os.path.join(DATA, "check")
recs = [json.loads(l) for l in open(os.path.join(CHECK, "gx.jsonl"))]

# Index lines of check runs, by run id.
runs = collections.defaultdict(list)
for path in [os.path.join(DATA, "brief", "index.jsonl")] + sorted(glob.glob(os.path.join(DATA, "brief", "index", "*.jsonl"))):
    for line in open(path, "rb"):
        if b'"check_run"' not in line:
            continue
        e = json.loads(line)
        runs[e["check_run"]].append({
            "kind": e.get("check_kind", ""), "tool": e["tool"], "args": e.get("args") or [],
            "exit": e["exit"], "units": e.get("units", 0), "names": e.get("tests") or [],
            "failed": e.get("failed") or [], "durn": len(e.get("test_durations") or {}),
            "dur": e.get("duration_ms", 0),
        })


def pct(v, p):
    v = sorted(v)
    return round(v[max((p * len(v) + 99) // 100, 1) - 1], 2)


def lines(run):
    return [e for e in runs.get(run, []) if e["kind"] == "test"]


def test_kind(r):
    return next((k for k in r["kinds"] if k["kind"] == "test"), None)


print("records", len(recs), recs[0]["time"], recs[-1]["time"])

print("\n# 1. run time")
gaps, over, missing = collections.defaultdict(list), collections.Counter(), 0
for r in recs:
    summary = os.path.join(CHECK, r["run"], "summary.txt")
    if not os.path.exists(summary):
        missing += 1
        continue
    start = dt.datetime.strptime(r["run"][:22], "%Y%m%dT%H%M%S.%f").replace(tzinfo=dt.timezone.utc).timestamp()
    k = {x["kind"]: x["duration_ms"] / 1000 for x in r["kinds"]}
    fmt = k.pop("format", 0)
    k.pop("filesize", None)
    guards = k.pop("guards", 0) if r["scope"] in ("changed", "since") else 0
    gap = os.path.getmtime(summary) - start - (fmt + guards + max(k.values(), default=0))
    if gap < -1:
        over[r["time"][:10]] += 1
    if r["time"] >= "2026-12-14":  # index lines exist, so re-runs are visible
        rr = [e for e in runs.get(r["run"], []) if e["kind"].endswith("-rerun")]
        gaps["re-run" if rr else "no re-run"].append(gap)
        if rr:
            gaps["re-run, minus re-run lines"].append(gap - sum(e["dur"] for e in rr) / 1000)
print("records without summary.txt", missing, "| estimate over by >1s, by day", dict(over))
for name, g in gaps.items():
    print(f"gap (summary - estimate), {name}: n={len(g)} p50={pct(g,50)} p90={pct(g,90)} p99={pct(g,99)} max={max(g):.1f} over30s={sum(x>30 for x in g)}")

print("\n# 2/3. test counts")
cov = [(r, bool(lines(r["run"]))) for r in recs if test_kind(r) and test_kind(r)["status"] != "skip"]
print("test kind ran: with index lines", sum(c for _, c in cov), "of", len(cov), "| first day with lines", min(r["time"][:10] for r, c in cov if c))
cross = collections.Counter()
vitest_twice = 0
for r in recs:
    seen = collections.Counter((e["tool"], n) for e in lines(r["run"]) for n in set(e["names"]))
    for (tool, n), v in seen.items():
        if v > 1:
            cross[n.split(".Test")[0]] += v - 1
    for e in lines(r["run"]):
        if e["tool"] == "vitest":
            vitest_twice = max(vitest_twice, len(e["names"]) - len(set(e["names"])))
print("names in two lines of one run", dict(cross), "| max repeated vitest titles in one line", vitest_twice)
for tool in ("go-test", "vitest", "playwright"):
    for failing in (False, True):
        s = [e for x in runs.values() for e in x if e["tool"] == tool and (e["exit"] != 0) == failing]
        print(f"{tool} {'fail' if failing else 'pass'}: lines={len(s)} units==len(tests):{sum(e['units']==len(e['names']) for e in s)} units==len(failed):{sum(e['units']==len(e['failed']) for e in s)}")
print("full/fallback runs: run | all | go leaf | go top | per step | cut-off entries")
for r in recs:
    fb = (r.get("affected") or {}).get("fallback")
    ls = lines(r["run"])
    if not ls or not (r["scope"] == "full" or fb):
        continue
    steps, gonames, cut, rawsum = collections.Counter(), set(), [], 0
    for e in ls:
        a = e["args"]
        rawsum += len(e["names"])
        if e["tool"] == "go-test":
            step = "race" if "-race" in a else "server" if "./server/..." in a else "burst" if "./testutil/gxfixture" in a else "go"
            gonames |= set(e["names"])
        else:
            step = "e2e" if e["tool"] == "playwright" else e["tool"]
        steps[step] += e["durn"] if step == "e2e" else len(e["names"])
        cut += [f.split("gx/")[-1] for f in e["failed"] if f.endswith((" package failed", " build failed", " file failed"))]
    parents = set()
    for n in gonames:
        while "/" in n.split(".Test", 1)[-1]:
            n = n.rsplit("/", 1)[0]
            parents.add(n)
    top = sum("/" not in n.split(".Test", 1)[-1] for n in gonames)
    print(" ", r["run"][:15], "full" if r["scope"] == "full" else "fallback:" + fb.get("file", ""), "| all", sum(steps.values()) - steps["tsc"], "sum len(tests)", rawsum, "| leaf", len(gonames - parents), "top", top, "|", dict(steps), "|", cut)
auto = sorted(sum(e["durn"] if e["tool"] == "playwright" else len(e["names"]) for e in lines(r["run"]))
              for r in recs if r.get("auto") and not (r.get("affected") or {}).get("fallback") and lines(r["run"]))
print("auto runs without fallback: n", len(auto), "tests min/p50/max", auto[0], auto[len(auto) // 2], auto[-1])
print("full-scope records per day", dict(sorted(collections.Counter(r["time"][5:10] for r in recs if r["scope"] == "full").items())))

print("\n# 4. failed list")
c = collections.Counter()
for r in recs:
    for k in r["kinds"]:
        f = k.get("failed") or []
        if not f:
            continue
        n = collections.Counter(f)
        slow = set(k.get("slow") or [])
        c["kind entries with failed: " + k["kind"]] += 1
        c["names twice and slow"] += sum(v > 1 and x in slow for x, v in n.items())
        c["names twice and not slow"] += sum(v > 1 and x not in slow for x, v in n.items())
        if k["kind"] == "test":
            c["test entries with >10 names"] += len(n) > 10
            c["package/build/file entries"] += sum(x.endswith((" package failed", " build failed", " file failed")) for x in f)
            c["parent listed with its subtest"] += any("/" in x.split(".Test", 1)[-1] and x.rsplit("/", 1)[0] in n for x in n if ".Test" in x)
for k, v in sorted(c.items()):
    print(k, v)

print("\n# 5. size")
size = sum(os.path.getsize(os.path.join(d, f)) for r in recs for d, _, fs in os.walk(os.path.join(CHECK, r["run"])) for f in fs)
print("gx.jsonl MB", round(os.path.getsize(os.path.join(CHECK, "gx.jsonl")) / 1e6, 2), "| run dirs MB", round(size / 1e6, 1), "| all jsonl MB", round(sum(map(os.path.getsize, glob.glob(os.path.join(CHECK, "*.jsonl")))) / 1e6, 2))

print("\n# 6. record files with no ticket-store project of that name")
store = os.path.join(DATA, "tickets")
projects = set(os.listdir(store))
files = glob.glob(os.path.join(CHECK, "*.jsonl"))
shapes = collections.defaultdict(list)
for path in files:
    if os.path.basename(path)[:-6] in projects:
        continue
    rs = [json.loads(l) for l in open(path)]
    wt = rs[-1]["worktree"]
    shape = "temp dir" if re.match(r"(/private)?(/tmp/|/var/folders/)", wt) else "worktree of gx" if "/dev/gx/" in wt else "other"
    shapes[shape].append((rs[0]["time"][:10], rs[-1]["time"][:10]))
print("record files", len(files))
for shape, v in shapes.items():
    print(shape, "files", len(v), "from", min(a for a, _ in v), "to", max(b for _, b in v), "last-record days", sorted({b for _, b in v}))
```

Record read times:

```go
package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/elentok/gx/check"
)

func timeRead(label, dataDir string) {
	best := time.Hour
	n := 0
	for range 5 {
		start := time.Now()
		recs, err := check.ReadRecords(dataDir, "gx")
		if err != nil {
			panic(err)
		}
		best, n = min(best, time.Since(start)), len(recs)
	}
	info, err := os.Stat(check.RecordPath(dataDir, "gx"))
	if err != nil {
		panic(err)
	}
	fmt.Printf("%s: %d records, %.1f MB, best of 5 %s\n", label, n, float64(info.Size())/1e6, best)
}

func main() {
	real, scratch := os.Args[1], os.Args[2]
	timeRead("30 days", real)
	data, err := os.ReadFile(check.RecordPath(real, "gx"))
	if err != nil {
		panic(err)
	}
	if err := os.MkdirAll(filepath.Join(scratch, "check"), 0o755); err != nil {
		panic(err)
	}
	if err := os.WriteFile(check.RecordPath(scratch, "gx"), bytes.Repeat(data, 3), 0o600); err != nil {
		panic(err)
	}
	timeRead("90 days (3x copy)", scratch)
}
```

Index pass time:

```go
package main

import (
	"fmt"
	"os"
	"time"

	"github.com/elentok/gx/brief"
)

func main() {
	start := time.Now()
	lines, names := 0, 0
	err := brief.ScanIndex(os.Args[1], `"check_run"`, func(e brief.IndexEntry) {
		lines++
		names += len(e.Tests)
	})
	if err != nil {
		panic(err)
	}
	fmt.Printf("%d check-run lines, %d names, %s\n", lines, names, time.Since(start))
}
```
