# Spend records live in one SQLite file

gx's first database is `spend.db` in the state dir (package `spendstore`). It holds one record per
Claude response and one per Codex request, a per-file progress map and day coverage. A collector
fills it once; pages read it fast. There is no stored 15-minute or hourly aggregate: windows are
summed from the records at read time.

## Why SQLite

We measured three options over a year of records. SQLite wins on the numbers that matter:

- Poll update: 0.1 ms.
- 5-hour window query: 0.3 ms.
- Weekly query: 36 ms.
- File size after a year: 495 MB.
- A per-response JSON file fails within a year: one update pass takes 7.0 s.

## Settings

- Driver: `modernc.org/sqlite`, pure Go, so the build needs no cgo.
- WAL journal, so readers do not block the writer.
- `synchronous=NORMAL`: safe with WAL, and the data is a rebuildable cache.
- A busy timeout and immediate write transactions. Several processes may open the file.

## Rules

- A record id is stable (Claude: request id + message id; Codex: `<thread id>#<cumulative
  total_tokens>`). Writes upsert by id, so a re-read never adds a second record.
- The history fill of past tickets uses `history/<session id>`, or
  `history/<project>:<epic>/<ticket>` for a ticket with no session id. A ticket with `model_costs`
  adds `/<model>` to either form. It only adds absent ids.
- A Claude replace keeps the earlier `at` and the copy with more output.
- Group and project are set at first sight; only the group rewrite API changes a group.
- A record may have no time. It stays in day totals and is left out of window sums.

## Licenses of the modules added to `go.mod`

| Module                              | License      |
| ----------------------------------- | ------------ |
| `modernc.org/sqlite`                | BSD-3-Clause |
| `modernc.org/libc`                  | BSD-3-Clause |
| `modernc.org/memory`                | BSD-3-Clause |
| `modernc.org/mathutil`              | BSD-3-Clause |
| `github.com/remyoudompheng/bigfft`  | BSD-3-Clause |
| `github.com/google/uuid`            | BSD-3-Clause |
| `github.com/ncruces/go-strftime`    | MIT          |

`go get` also raised `github.com/dustin/go-humanize` (MIT) and `github.com/mattn/go-isatty` (MIT),
which were already dependencies.

## Read timing (assumption A6)

A6 is the assumption that a custom range of up to 90 days reads from `spend.db` in under 250 ms,
with no stored aggregate. It was measured on a seeded store of 2,378,680 records (821 MB). About
530,000 Claude records fall in the 90-day range, 12.9 times the last 7 days.

| Read (warm OS file cache)   | Time              |
| --------------------------- | ----------------- |
| Claude, 1 date              | 1.4 to 1.8 ms     |
| Claude, 14 dates            | about 18 ms       |
| Claude, 15 dates            | about 17 ms       |
| Claude, 90 dates            | about 102 ms      |
| Codex, 90 dates             | about 12 ms       |
| Both harnesses, 90 dates    | about 114 ms      |

- After `sudo purge` (cold OS file cache), the 90-date Claude read took about 706 ms (one run).
- A6 holds while the index pages are in the OS file cache. The first 90-day read after a reboot or
  a long idle can pass 250 ms at that scale.
- The live db has 224,871 records, about 10 times fewer. It was not measured cold.
- Cost follows the records in the index range, about 0.19 microseconds per record warm. It does not
  follow the index choice, the bucketing or the rows returned.
- Revisit rule: if the cold read matters in practice, add a stored aggregate then.

## Relation to ADR 0046

The token ledger of ADR 0046 (`token-ledger.json`) stays. The Tokens and Spend (est.) cards under
Cost and effort now read `spend.db`. The ledger keeps feeding the other cards: One-off spend, Judge
spend, Claude Agent groups, and limit burn and quota. The spend store is not a full replacement yet.

## Amendment: event tables that cannot be rebuilt

`spend.db` also holds events that only gx saw: the Design step reports and, with small task stats,
the small task runs and their step times. They are kept for good and cannot be rebuilt once the
transcripts age out, so the file as a whole is not a cache: never delete it to fix a problem. They
live here and not in a second database because a run's cost is a sum of the records in this file.
`synchronous=NORMAL` stays. A power loss can lose the newest few events, which we accept for stats.
