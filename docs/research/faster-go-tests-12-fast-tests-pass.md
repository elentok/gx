# Is a pass over the Go tests under 1 s worth it?

Map ticket research. Read-only: no tests, no benchmarks. The raw timings come from the baseline run's kept `go test -json` file (see Probe commands).

## Recommendation

- Skip the duplicate-hunting pass now. Run a small, narrow version only if the final measure after the slow-tail cleanup misses 15 min.
- If it runs, scope it to the 0.5-1 s band (1,525 tests, 1,072 s) and fix shared fixture setup first. Dedupe is second: the duplicates found in this band are cheap.
- Why: the 10,712 sub-1 s tests hold only 17% of summed time (1,624 s of 9,437 s). Even a 15% cut there saves under 1 min of wall time. The gap is about 16 min (31 -> 15), and the slow tail holds 83%.

## Sub-1 s tests: how much time they hold

Source: `gotest.json` of the baseline run (top-level tests only; same filter as `/Users/david/dev/gx/main/docs/research/test-suite-baseline-2026-12-14.md` lines 61-62). My totals match the baseline: 12,965 tests, 9,437 s, 2,253 tests >= 1 s holding 7,813 s (83%).

| Band | Tests | Summed s | Share of 9,437 s |
| --- | --- | --- | --- |
| >= 1 s | 2,253 | 7,813 | 83% |
| 0.5 s to < 1 s | 1,525 | 1,072 | 11% |
| 0.1 s to < 0.5 s | 1,675 | 494 | 5% |
| < 0.1 s | 7,512 | 58 | 0.6% |
| All sub-1 s | 10,712 | 1,624 | 17% |

- 5,775 tests report exactly 0.00 s. About 7,500 tests cost 58 s in total. These are free to keep.
- The sub-1 s cost sits in the 0.5-1 s band: 14% of the sub-1 s tests hold 66% of its time (1,072 of 1,624 s).
- The baseline was a contended run (two other `go test` runs active). Runs alone took 25-30% less (baseline report, "The 5 failures" section, last paragraph). So the real sub-1 s time is probably about 1,150-1,250 s.

### Sub-1 s time by package (top 12 of 376 packages)

| Sub-1 s s | Sub-1 s tests | Package |
| --- | --- | --- |
| 46.1 | 108 | server/sessions |
| 42.2 | 138 | ui/status |
| 36.7 | 94 | server/judges |
| 36.1 | 66 | server/web |
| 35.7 | 66 | server/epics/epicflows |
| 34.8 | 76 | server/ticketops |
| 34.0 | 86 | server/webauth |
| 33.5 | 131 | server/epics |
| 31.2 | 125 | cmd/agent |
| 30.5 | 101 | server/stats |
| 30.3 | 52 | server/designs |
| 29.8 | 88 | cmd/ticketsdraft |

By area (sub-1 s s, sub-1 s tests, >= 1 s s in the same area): cmd 276 / 1,507 / 646; ui 188 / 2,174 / 65; server/sessions 153 / 567 / 915; server/epics 85 / 228 / 49; git 68 / 227 / 169; ralphloop 49 / 707 / 67; nativerunner 44 / 251 / 77; server/sched 40 / 156 / 663.

- The spread is flat. The top package holds 46 s (2.8% of 1,624 s). 129 of 376 packages have a 0.5-1 s test; 59 of them have 10 or more and hold 897 s. A package-by-package pass means touching about 60 packages for about 900 s of summed time.
- No package-level win exists, unlike the slow tail, where one package (`testutil/gxfixture/designflows`) holds 694 s (baseline report, "Slowest packages").

## Signs of duplicates

What I found is mostly near-duplicates of cheap tests. The cost in them is fixture setup, not the assertion.

| Sign | Example (worktree paths) | Cost / note |
| --- | --- | --- |
| Same test name in 4 view packages: the "open help" tests | `ui/stashlist/open_help_test.go:11,19,39`, `ui/worktrees/open_help_test.go:28,39,58`, `ui/log/open_help_test.go:16,42`, `ui/status/open_help_test.go:30,62` | Each asserts "help opens / does not open under a modal / search ends". `TestOpenHelpOpensHelp` costs 0.71 s in stashlist, 0.40 s in worktrees, 0.14 s in status, 0 s in log (timings from `gotest.json`) |
| Same behavior asserted twice in one package | `ui/worktrees/model_help_test.go:16` (`TestQuestionMarkOpensHelpOverlay`, 0.55 s) and `ui/worktrees/open_help_test.go:28` (`TestOpenHelpOpensHelp`, 0.40 s): both build the same model and check that the help modal opens | Merge candidate. The first adds a viewport-size check (`model_help_test.go:39`) |
| Same shape in `ui/stashlist` | `ui/stashlist/model_test.go:45` (`TestQuestionMarkOpensHelpOverlay`, 0.72 s) and `open_help_test.go:11` (0.71 s) | The first adds a `View()` content check |
| Command tests with a shared prefix | `cmd/tickets`: 45 `TestExecute_TicketsSet_*` tests in `tickets_set_test.go`, `tickets_set_address_test.go`, `tickets_finish_guard*_test.go`, `tickets_set_map_stamp_test.go` (e.g. `tickets_set_test.go:374,396,436,459,477,495`, the `IterationStatus*` family) | Sub-1 s total 0.9 s for 45 tests. Cheap and mostly distinct behaviors, so little to gain |
| Table-driven style is already common | 606 test files use `tests := []struct`, `cases := []struct` or a `for _, tc/tt := range` loop (Probe commands, step 6) | Many near-copies are already merged. The 0.00 s clusters (`tickets` `TestEpic_RenderedStatus` 32 tests, `cmd/agent` `TestExecute_AgentContextWindow` 25) cost 0 s, so merging them saves nothing |

- Root cause behind the 0.4-0.85 s cost: each worktrees test calls `testutil.TempBareRepoWithWorktrees` (`testutil/repo.go:179-191`). It runs a clone, a fetch, two config commands, and per name a `worktree add`, `config`, `add` and `commit`, all as git subprocesses. `TempBareRepo` (`testutil/repo.go:116-130`) also clones and fetches. Only `TempRepo` (`testutil/repo.go:43-51`) copies a shared template. The stashlist helper `newReadyModel` (`ui/stashlist/model_test.go:33-43`) runs two more git commands (`mustStashFile`, `ui/stashlist/list_panel_test.go:30-40`) after a `TempRepo`.
- `TempBareRepoWithWorktrees` has 58 calls in 19 test files. 1,129 calls to `testutil.Temp(Bare)Repo*` exist in 370 test files (Probe commands, step 6). A template copy for the bare-with-worktrees shape is one helper change, not 1,500 test edits. I did not measure the gain.
- Prior passes: commits `1a3c2f0af` (prune 30 duplicate slow fixture tests in designflows and limitsflows) and `f15216f1b` (remove redundant tests and speed up Go test setup; it added the `TempRepo` template). The classification reports show the duplicates in the slow tail were large: designflows deleted 11 tests (123.74 s) and merged 2 (14.02 s) (`/Users/david/dev/gx/main/docs/research/test-classification/applied_designflows.md` lines 5-26); limitsflows deleted 14 tests (103.91 s) and merged 3 (37.98 s) (`.../applied_limitsflows.md` lines 5-26). That is about 6-9 s per deleted test. A sub-1 s test is 0.15 s on average (1,624 s / 10,712).
- Not verified: I read 4 duplicate groups and 2 fixture helpers. I did not read the full 10,712. The share of duplicates in the whole band is unknown. The cheap-model classification tables cover only slow tests (>= 1 s), so no table exists for the sub-1 s band.

## Rough time estimate versus the slow-tail cleanup

Assumptions (all rough):

- Wall time scales with summed time at the baseline's effective concurrency. Baseline: 9,437 s summed in about 40 min wall (2,400 s) = about 3.9x. Source: baseline report lines 8-11.
- Baseline wall for the Go steps is about 31 min (given in the question; the 40 min run had two other runs active). Target is <= 15 min, so the cut needed is about 16 min, or about 52% of wall time.
- A removed or sped-up test saves its summed seconds / 3.9 of wall time. Package build and link time is ignored.
- The 0.5-1 s timings are inflated by contention. I use the raw numbers as an upper bound.

| Option | Summed s saved | Wall time saved |
| --- | --- | --- |
| Delete every sub-1 s test (ceiling, absurd) | 1,624 | about 7 min (about 5.3 min at the 31 min baseline: 17% x 31) |
| Dedupe pass: remove 10% of sub-1 s time | about 160 | about 0.7 min |
| Dedupe pass: remove 20% of sub-1 s time | about 325 | about 1.4 min |
| Fixture speed-up: halve the 0.5-1 s band (template for bare repos, shared setup) | about 536 | about 2.3 min |
| Both of the last two | about 700-860 | about 3-3.7 min |
| Slow-tail cleanup: remove 30% of >= 1 s time (7,813 s) | about 2,340 | about 10 min |
| Slow-tail cleanup: remove 50% | about 3,900 | about 16.7 min |
| Reference: designflows + limitsflows prior prune (about 280 s deleted) | about 280 | about 1.2 min |

- Reading: the sub-1 s pass at best gives 3-4 min of the 16 needed. The slow tail alone has a path to 10-17 min.
- If the slow-tail cleanup lands near 12-13 min of savings, the pass gives about 2-3 min of margin and could close the gap. That is the case for "run only if the measure misses 15 min".
- Cost: touching about 60 packages for about 900 s of summed time. Risk: each deleted test is a small behavior check with a low chance of a flake, so the flake gain is also small.
- Side benefit I did not count: fewer git subprocesses per test lowers the fork load on a loaded machine (see `/Users/david/dev/gx/main/docs/research/test-suite-size-and-guardrails.md` lines 47-49 on `-p` x `-parallel` multiplication). This is the one argument for doing the fixture part early.

## Scope if it runs

- Step 1 (fixture, one change): add a template copy to `TempBareRepo` and `TempBareRepoWithWorktrees` in `testutil/repo.go`, the way `TempRepo` does (`testutil/repo.go:43-63`). Then re-time `ui/worktrees` (100 tests, 46.4 s summed, 85 of them sub-1 s at 26.2 s) as the check.
- Step 2 (only the 0.5-1 s band, top packages): server/sessions, server/epics/epicflows, server/web, server/designs, server/epics, server/judges, ui/status, server/queue, promptflows, server/schedules, ui/worktrees, server/stats (each 22-43 s in that band). Use the existing classification method (tables with a "covered elsewhere" column) on tests of 0.5 s or more only.
- Out of scope: the 7,512 tests under 0.1 s (58 s in total) and the 0.00 s clusters.

## Probe commands

Scratch files were in the session scratchpad. `S` is that directory; `SRC` is the baseline run's kept `go test -json` file, written by the baseline run (its Probe commands section, baseline report lines 54-65, shows the command). It may be deleted; the 14-day expiry that the brief mentions was not checked.

```sh
S=<scratchpad dir>
SRC=<baseline scratchpad>/gotest.json   # from the capped full run of 2026-12-14
REPO=<repo worktree>

# 1. Top-level test times (same filter as the baseline report)
jq -r 'select((.Action=="pass" or .Action=="fail") and .Test!=null and (.Test|contains("/")|not)) | "\(.Elapsed)\t\(.Package)\t\(.Test)"' $SRC > $S/tests.tsv
wc -l $S/tests.tsv    # 12965

# 2. Bands (all / >=1 s / <1 s / <0.1 / 0.1-0.5 / 0.5-1 / exact zero)
awk -F'\t' '{t=$1; n++; T+=t; if(t>=1){n1++;T1+=t}else{ns++;Ts+=t; if(t<0.1){nl++;Tl+=t} else if(t<0.5){nm++;Tm+=t} else {nh++;Th+=t}}; if(t==0)z++} END{printf "all n=%d T=%.0f\nge1 n=%d T=%.0f\nlt1 n=%d T=%.0f\n<0.1 n=%d T=%.0f\n0.1-0.5 n=%d T=%.0f\n0.5-1 n=%d T=%.0f\nzero=%d\n",n,T,n1,T1,ns,Ts,nl,Tl,nm,Tm,nh,Th,z}' $S/tests.tsv

# 3. Sub-1 s time by package, and for the 0.5-1 s band
awk -F'\t' '$1<1{s[$2]+=$1;c[$2]++} END{for(k in s)printf "%.1f\t%d\t%s\n",s[k],c[k],k}' $S/tests.tsv | sort -nr | head -20
awk -F'\t' '$1>=0.5&&$1<1{s[$2]+=$1;c[$2]++} END{for(k in s)printf "%.1f\t%d\t%s\n",s[k],c[k],k}' $S/tests.tsv | sort -nr | head -12
awk -F'\t' '$1>=0.5&&$1<1{c[$2]++;s[$2]+=$1} END{n=0;for(k in c){n++; if(c[k]>=10){m++;ms+=s[k]}} print n" pkgs with 0.5-1s tests; "m" pkgs with >=10 such, "ms" s"}' $S/tests.tsv

# 4. By area (first path segment; server/ and testutil/ use two), sub-1 s s, count, >=1 s s
awk -F'\t' '{k=$2; sub(/github.com\/elentok\/gx\//,"",k); split(k,a,"/"); g=a[1]; if(a[1]=="server"||a[1]=="testutil")g=a[1]"/"a[2]; if($1<1){s[g]+=$1;c[g]++}else{l[g]+=$1}} END{for(k in s)printf "%.0f\t%d\t%.0f\t%s\n",s[k],c[k],l[k],k}' $S/tests.tsv | sort -nr | head -14

# 5. Duplicates: same name in 3+ packages; shared-prefix clusters of 8+ sub-1 s tests
awk -F'\t' '$1<1{c[$3]++; s[$3]+=$1} END{for(k in c) if(c[k]>=3) printf "%d\t%.2f\t%s\n",c[k],s[k],k}' $S/tests.tsv | sort -nr | head -15
awk -F'\t' '$1<1{ p=$3; split(p,a,"_"); pre=a[1]"_"a[2]; s[$2" "pre]+=$1; c[$2" "pre]++} END{for(k in c) if(c[k]>=8) printf "%d\t%.1f\t%s\n",c[k],s[k],k}' $S/tests.tsv | sort -nr | head -20
grep -P "TestOpenHelp|TestQuestionMarkOpensHelp" $S/tests.tsv
rg -n "func (TestOpenHelpWithModalOpenDoesNothing|TestOpenHelpOpensHelp|TestQuestionMarkOpensHelpOverlay)\b" --glob "*_test.go" $REPO

# 6. Fixture usage
rg -l "testutil\.Temp(Bare)?Repo|git init|\"init\"" --glob "*_test.go" $REPO | wc -l      # 370 files
rg -o "testutil\.Temp(Bare)?Repo\w*\(" --glob "*_test.go" $REPO | wc -l                    # 1129 hits
rg -c "TempBareRepoWithWorktrees" --glob "*_test.go" $REPO | awk -F: '{s+=$2;n++} END{print n" files "s" calls"}'   # 19 files 58 calls
rg -c "tests := \[\]struct|cases := \[\]struct|for _, tc := range|for _, tt := range" --glob "*_test.go" $REPO | wc -l   # 606 files
grep -P "ui/worktrees\t" $S/tests.tsv | awk -F'\t' '{n++;T+=$1; if($1<1){m++;S+=$1}} END{print n,T,m,S}'   # 100 46.43 85 26.24
```

Sources read: `/Users/david/dev/gx/main/docs/research/test-suite-baseline-2026-12-14.md`, `/Users/david/dev/gx/main/docs/research/test-suite-size-and-guardrails.md`, `/Users/david/dev/gx/main/docs/research/test-classification/applied_designflows.md`, `applied_limitsflows.md`, `testutil_gxfixture_webflows.md` (header and first rows), and the test and helper files cited above in the worktree.
