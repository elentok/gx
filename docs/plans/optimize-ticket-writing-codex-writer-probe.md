# Codex writer state probe (optimize-ticket-writing/15)

Question: do the unproven Codex facts from "Writer hand in assumptions" hold in a real run?

## Setup (free, no model calls)

- [x] Create `~/otw15/` with a new `home/` (also `CODEX_HOME`), a ticket store and a small git repo.
      It stays outside `/tmp` and `$TMPDIR`. Codex can always write there, so a store in those
      folders would prove nothing about the roots gx adds.
- [x] Start a second gx server with `env -i` and that `HOME`, on a free local web port and with no
      store push remote. Check that it uses its own socket and that the live server sees nothing.
- [x] Add one disposable map epic whose Codex Design session uses the probe model.
- [x] In the disposable home only, replace the installed `gx-design` skill with the probe script.
      The launch path and the writable roots stay the ones gx builds.
- [x] Add a Codex role for `writer_3` whose model provider points at a closed local port. Check that
      Codex loads the role.
- [x] Copy `~/.codex/auth.json` into the disposable home without the refresh token.

## Paid run (one session, `gx designs open`)

- [x] Spawn `writer_1`, `writer_2` and `writer_3` with those `task_name` values.
- [x] `writer_1` runs `gx tickets section --append` on the disposable map, writes a file beside a
      draft manifest in the map folder, then ends.
- [x] `writer_2` waits on a long command. The main agent stops it with `interrupt_agent`.
- [x] `writer_3` runs with the broken role, to end in a turn error.
- [x] While three subagents run, spawn `writer_4` and record the refusal. After one finishes, spawn
      `writer_4` again to see whether the slot is free.
- [x] Send `writer_1` a `followup_task` and let it finish.

Stop the run after 15 minutes. One repeat is allowed if a setup fault ends it early.

## Record

- [x] For each child rollout, the turn events (`task_started`, `task_complete` with or without
      `error`, `turn_aborted`) and the parent's `SubAgentActivity` events. Print event names, keys
      and status values only.
- [x] Say for each writer whether gx could read running, finished and failed.
- [x] If no turn error reaches the disk, report the failed shape as unproven. No further attempts.
- [x] Stop the second server and delete the copied login.
- [x] Save the findings on branch `research/optimize-ticket-writing-codex-writer-state`.
