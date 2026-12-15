# Incremental `gx check --auto` in collect rounds

## Goal

A collect round runs `gx check --auto`. With `affected-verify = affected`, every round today runs
`--affected --since <trunk>`, so round 2, 3, ... re-test everything the epic touched. Instead, a
round should run `--affected --since <head of the last passing auto run of this epic>`.

No full run at the end. Every passing round covers the affected set of its own diff, and the next
round covers what changed after it.

## Design

Baseline = the `Head` of the newest run record that:

- is from the same project and the same epic (`Link == ticket`, `Epic == <epic>`),
- was an `--auto` run (new `Auto` field, see below),
- has `Exit == pass` and no `KindFilter`,
- has a `Head` that is an ancestor of the current `HEAD`.

Why these rules:

- **Failed checks carry over by themselves.** A failing round has no passing record, so the next
  round diffs from the last pass. The failing code is still in that diff.
- **Inline fixes are re-checked.** The fix is committed after the auto run, so it is in the next diff.
- **Plain `gx check` runs never count.** They only cover changed files, not affected tests. The
  `Auto` flag keeps them out.
- **Rebase or trunk reset.** The old head is no longer an ancestor, so we fall back to `--since <trunk>`.
- **Missing record** (first round, 30-day retention sweep, other machine) also falls back to trunk.
- **`affected-verify = full`** is unchanged: always `--full`.

The `auto:` line names the baseline, for example
`auto: affected since 3f2a1bc (last passing auto run, round 2)` or
`auto: affected since main (no earlier passing run)`.

## Tasks

### 1. Record

- [x] Add `Auto bool` (`json:"auto,omitempty"`) to `Record` in `check/record.go`.
- [x] Add `Options.Auto bool`; set it from `runCheck` when `--auto` is used; copy it in `newRecord`.
- [x] Test: an `--auto` run writes `auto: true`; a plain run does not. (`cmd/check/check_record_test.go`)

### 2. Find the baseline

- [x] Add `check.LastPassingAuto(recs []Record, epic string) []Record` or similar helper in
      `check/record.go`: filters by the rules above (without the ancestor test), newest first.
- [x] In `autoPick` (`cmd/check/check.go`), when the toggle is `affected` and the branch is an
      iteration branch (`ticketgit.ParseIterationBranch`), read records and take the first whose
      `Head` passes `git merge-base --is-ancestor <head> HEAD`.
- [x] Use it as `since`; otherwise keep `trunk`. Put the source in `autoChoice.line`.
- [x] Any read error falls back to trunk. A broken record file must not fail the run.
- [x] Tests in `cmd/check/check_test.go`:
  - [x] no records -> `since <trunk>`
  - [x] one passing auto record, ancestor -> `since <sha>`
  - [x] newest auto record failed -> uses the older passing one
  - [x] passing record from a plain run (no `Auto`) is ignored
  - [x] record of another epic is ignored
  - [x] record head not an ancestor (rebase) -> trunk
  - [x] toggle `full` -> `--full`, records ignored

### 3. Skill text

- [x] Update `skills/gx-verify-epic/collect-and-lone.md`, step 3: say that `gx check --auto` in a
      later round starts from the last passing round, and that the `auto:` line names the baseline.
      The agent still never picks `--full` or `--affected` by hand.
- [x] Update the `gx check` help text for `--auto` (`cmd/check/check.go`).
- [x] Check `skills/skilltext/test_rules_test.go` for rules that quote the old wording.

### 4. Docs and changelog

- [x] Note the `auto` field in `docs/checks-schema.json` if the record is described there.
- [x] Add a line to `CHANGELOG.md` (`gx-changelog` skill).

## Decisions

- **No full run at the end.** Agreed with the user. Tradeoff: a bug that affected-selection misses
  (for example a config file the affected logic does not map) can survive across rounds. Round 1
  still has the same blind spot today, so this adds no new class of risk.
- **Baseline from run records, not from the table in the collect ticket.** Records already hold
  `Head`, `Epic`, `Exit`. No new ticket fields or schema changes needed.

## Open questions

- Should a *failed* auto run that picked its tests with `--affected` also mark its passed kinds
  as covered? Not now. It needs per-kind baselines and adds a lot of code for a small gain.
