# Small writers prototype

Map ticket `optimize-ticket-writing/18`. Throwaway branch `research/optimize-ticket-writing-small-writers`, from `c93a5a21d`. No paid runs.

## What was built

- **Writer groups.** The draft plan has a `writer` number per ticket. `gx tickets draft` refuses a writer with more than 3 tickets, a missing writer from 4 agent-written tickets, and any writer under 4. Verify tickets are not agent-written.
- **Draft files.** For a Design, `draft` keeps `manifest.yaml`, the bodies and the progress file in `<map>/drafts/` and refuses `--manifest`. Other epics need `--manifest`.
- **`gx tickets draft submit <project:epic> <slug>`.** It checks one body and records `written` or `refused` with the problems. A file lock serialises `draft` and `submit`.
- **Checks.** Unfilled or empty parts, `gx` commands and flags, paths, `-run` patterns, packages, vitest and Playwright files, flow ids, banned commands, `{{slug}}` references and mock paths. `publish` and `lint-claims` run the same claim checks.
- **Skill text.** `skills/gx-to-tickets/writer.md` holds the template, seam and map rules and the claim checks. `premises.md` is merged into it. `SKILL.md` keeps slicing, sizing, writer groups and publishing. It went from 37 KB to about 25 KB. `writer.md` is about 2,100 words.
- **Writers.** Claude uses `subagent_type: gx-writer`. Codex uses a normal subagent with `task_name: writer_N`.
- **Code layout.** `cmd/ticketsdraft` holds the draft verbs, moved out of `cmd/ticketsflow` because of its size limit. `cmd/claimlint` holds shared lint inputs. `cmdrules` holds command rules shared with `gx agent guard-bash`.

## Build and use

```sh
go build -o /tmp/gx-small-writers .
```

`bench.py run --pipeline small-writers --gx /tmp/gx-small-writers` installs these skills into the run home and adds the `gx-writer` agent file itself. The file is not on this branch, and `gx skills install` does not install it. For a hand run, copy `docs/research/optimize-ticket-writing-17/agents/gx-writer.md` from branch `research/optimize-ticket-writing-run-script` to `~/.claude/agents/`.

## Choices the tickets did not make

- A writer adds seam and map text under `### Details`. A re-run of `draft` keeps it. Before, a re-run dropped everything a writer added to those two sections.
- A re-run of `draft` checks every handed-in body again and exits 1 if one is refused.
- A name that only an unwritten blocker could create is `pending`, not a miss. The ticket counts as written. The re-run of `draft` and `publish` judge it later.
- Submit runs the checks `publish` runs on that body, and also refuses empty parts. It has no override flag. The writer reports a false alarm, and the main session can use `publish --allow-claim-misses`.
- Banned commands are `npx`, `bunx`, `pnpm dlx` and `pnpm exec` (each with an argument), the `pnpm e2e` script, and `gx brief` or `gx check` piped into `tail`, `head` or `cut`. A fenced code block is not checked, so a ticket can quote evidence.
- The progress file is `<manifest name>.progress.json` with slug, title, writer (0 is the main session), state and problems.
- The writer notes in `<manifest>.<writer>.log` are gone. Submit records progress now.
- With a Design, the map address and the `-impl` address name the same drafts folder.

## Fixed on the way

The flow catalog reader only knew `## N.` headings. The current `CATALOG.md` uses bold list entries, so it found no flows. It now reads both forms and the numbered test titles in `*.e2e.ts`.

## Differences from the tickets

- Tickets 05 and 14 say gx refreshes the server and publishes the Design change after a hand-in. Not built. It belongs to the progress view, which is out of scope.
- The progress file has no `published` or `not written` state. The view would derive both.

## Compatibility with the run script

With this gx, 31 of the 33 tests of `bench.py` pass unchanged. Two fail because `fake_agent.py` passes `--manifest` for a Design map, which this gx refuses. With the fake changed to use `<map>/drafts/` and to call `draft submit`, all 33 pass. That change was made in a scratch copy only. The "today" pipeline must run with today's gx, as planned. `bench.py` itself needs no change.

## Verified, without a model

- `gx brief go-test ./cmdrules ./tickets/... ./cmd/... ./skills/... ./scripts`: 3093 pass, 1 skipped.
- `gx brief go-test ./ralphloop/metrics ./triage ./cmd/evolve`: 160 pass.
- `gx brief go-test -race -count=3 ./cmd/ticketsdraft`: pass.
- The design session reran `go test` on `./cmd/ticketsdraft/`, `./cmd/ticketsflow/` and `./cmdrules/`: pass.
- `gx check`: format, guards and tests pass. Lint failed because `webui/node_modules` is missing in the worktree. No web file changed.
- `skills install` into a temporary HOME holds `writer.md`. The real skill folders did not change.
- The built binary ran `draft`, `submit` and `publish --dry-run` on a temporary store.

## Not verified

- Any real Claude or Codex session: whether writers read only `writer.md`, submit, and fix refusals.
- The `gx-writer` type, its `gx-unslop` preload and its permission to run `submit`.
- Codex writers writing into the drafts folder with this build.
- Writer context size against the 150K goal.
- False alarms of the new checks on new tickets. They were tried on the quoted commands of old tickets only.
- A second breakdown into the same Design after a publish. The drafts manifest keeps old `verify-plan` rows.
