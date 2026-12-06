# Idle cost of the urgent read (gx:follow-up-priority/03)

Question: does reading the urgent mark on every scheduler claim pass keep gx idle-cheap (spec claim C17)?

## Answer

Yes. No cache is needed. At 8 waiting Judges the read adds about 0.08% CPU on a 2 s poll, and about 0.3 ms per pass. A cheap cache (stat, then read on change) is optional and only worth it above roughly 40 waiting Judges.

## Method

- Source of the cost shape: `server/sched/claim.go` `KeepClaiming` runs a pass every `index.DefaultPollInterval` (2 s, `server/index/watch.go:20`). A pass calls `queuedJudges`, then `claimJudges`. When the Judge cap is reached the loop `break`s, but `queuedJudges` still lists every open judge, and a sort by urgency would need the mark of each one first.
- The read per waiting Judge is two file reads: the Judge record JSON (`server/judges/records.go` `load`, to get the follow-up address) and the follow-up ticket file (read plus `schema.ParseTicketFromRaw`, the worst case).
- Throwaway harness: `docs/research/follow-up-priority-03-idle-cost-bench.go.txt` on this branch (a Go test file; copy it to `tickets/schema/idlecost_research_test.go` to run; `RESEARCH_WINDOW=180 RESEARCH_N=8` for the idle loop, `-bench ResearchPass` for per-pass cost). It writes a scratch fixture under `t.TempDir()` (a 3 KB follow-up file and a record of about 0.8 KB per Judge) and never touches the real gx store. Run under `scripts/proc-cap`, Apple M6, darwin/arm64.
- Idle loop: a 2 s ticker, one pass per tick, 180 s window per mode, CPU from `getrusage` (user plus system) as accumulated time over the window, as `idle-cost-audit` says.

## Numbers

Idle loop, 8 waiting Judges, 180 s each:

| Mode                                          | CPU in window | Idle CPU |
| --------------------------------------------- | ------------- | -------- |
| without the read (loop and ticker only)       | 6.3 ms        | 0.0035%  |
| with record load + follow-up read + full parse | 153 ms        | 0.085%   |

The with-read figure includes a cold-cache first pass and the wake-up cost, so it is higher than the steady per-pass benchmark below. It is an upper bound for the read.

Per-pass cost (`go test -bench`, warm cache):

| Waiting Judges | record only | + file read | + read + full parse | + stat only |
| -------------- | ----------- | ----------- | ------------------- | ----------- |
| 8              | 0.11 ms     | 0.19 ms     | 0.28 ms             | 0.13 ms     |
| 40             | 0.70 ms     | 1.16 ms     | 1.47 ms             | 0.59 ms     |

At 40 Judges and one pass per 2 s that is 0.07% CPU in the warm case. A cache (stat) saves about 0.8 ms per pass at 40 Judges, so it moves nothing noticeable.

## Against the idle-cost-audit bar

- Subprocesses spawned on the timer: none. The read is `os.ReadFile` and a YAML parse in process.
- Timer rate: unchanged. The read adds no timer, it rides the existing 2 s claim tick (plus kicks).
- Idle CPU: 0.085% added at 8 Judges. This is below the 0.12% to 0.58% idle numbers recorded in the reference audit, but it is an addition on the same process, so it is not free.

## Caveats

- This measures the added read in isolation, not a whole gx server. No full server was run: a fixture with a Judge cap reached needs agent fixtures, and the claim pass's existing cost (index lookups, `Frontier`) is the same with or without the read. The added figure is the number that matters for the decision.
- The harness mimics the record and the follow-up with a plain `Ticket`. The real follow-up ticket has more frontmatter. Parse cost grows with the frontmatter, not the body, so the real number will be near this one.
- Pass cost is linear in waiting Judges. If a backlog of hundreds of waiting Judges becomes real, read the mark only for the Judges that `queuedJudges` returns, and consider a stat-keyed cache then.
- Cheaper without a cache: read only the Judges that are still open and not already running (`queuedJudges` already drops those in the Registry). When the pass breaks early on the cap, still sort first, so all open Judges need the mark. No shortcut there.

## Denied probe

One command was denied by the permission classifier: a `ls` of the real gx store's follow-ups folder, run only to look at a real follow-up file for its size. It was not retried. The fixture uses a plausible 3 KB file instead, and the numbers do not depend on the real file beyond the caveat above.
