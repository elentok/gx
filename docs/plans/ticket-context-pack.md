# Ticket context pack

Goal: idea 1 of `docs/research/cheaper-design-ideas.md`. `gx tickets draft context` prints a code digest
per ticket, so writers stop reading the same files about 80 times each.

Input choice: a pointers file passed with `--pointers`, not a new plan key. The plan YAML refuses unknown
keys, and a plan key would change the plan parser, the spec and every plan the main session writes. The
main session already collects pointers while it explores, so the file costs it one write. The slug
set is checked against the draft's saved render data, so a wrong slug fails fast.

- [x] Read the research doc, the earlier plan and the gx-to-tickets skill files
- [x] `cmd/ticketsdraft/draft_context.go`: pointers parser, digest (signatures, callers, tests, helpers, sizes), `Not read:`
- [x] Reuse `callerFinder` (gopls, rg fallback) and build shared pointers and packages once
- [x] Tests in `cmd/ticketsdraft/draft_context_test.go`
- [x] SKILL.md, publishing.md, writer.md, gx-writer.md: read the pack first, lower the call cap
- [x] Size limits: no change needed (writer.md 15,077 of 15,500, publishing.md 12,108 of 12,500)
- [x] Run ticketsdraft, tickets, skilltext and ticketspec tests

## TypeScript

Tool check: `webui/package.json` has `typescript` (7.x), `vitest` and `@playwright/test`. None of them
answers "who uses this symbol" from the CLI, so usages come from rg, not a new dependency.

- [x] `draft_context_ts.go`: declaration finder for .ts/.tsx (functions, arrow consts, components with their `...Props` type, types, interfaces, classes, `Type.member`)
- [x] Usages: rg word match, `.ts`/`.tsx` only, declaration line excluded, labelled "rg result, not verified" with the check command
- [x] Directory digest: sibling test files with line counts, top-level helper functions (cap 15)
- [x] Shared-once and `Not read:` through the existing machinery
- [x] Tests with TS and TSX fixtures
- [x] Skill text: no Go-only wording to change

## Fixes after a real run

- [x] Helpers come only from the test file of each pointed-at file (cap 8); the directory still lists all test files
- [x] Function and helper signatures print on one line, cut at 120 characters with ` ...`; type bodies keep the 30-line cut
- [x] A file's size line prints once per file per ticket

## gopls budget and declaration line

- [x] `draft context` only: first gopls call may take 30s, the run 45s (`contextGoplsFirst`, `contextGoplsTotal`); `draft` keeps 8s
- [x] rg caller lists in the pack leave out the declaration line

## gopls in-process and call log

- [x] The finder runs `gopls references` in-process. `-remote=auto` never started a daemon (gopls v0.23.0): the dial failed after about 4s, so the attempt and its `noRemote` fallback are gone, for `draft`, `submit` and `context`
- [x] Every gopls call is appended to `<gx state dir>/logs/lsp-calls.jsonl` (`~/.local/state/gx/logs/`), best-effort. Fields: `time` (UTC start), `tool`, `subcommand`, `position` (`file:line:col`), `duration_ms`, `status` (`ok`, `error`, `timeout`), `error`, `fallback_rg` (callers then came from rg), `cwd` (the checkout root), `commit`, `epic` (the `project:epic` the command ran for; the Design's map epic for a Design's drafts; absent in older records). Cached positions run no gopls and log nothing. rg lookups are not logged.

## TypeScript language server

- [x] `.ts`/`.tsx` usages come from TypeScript 7's native server (`<tsc> --lsp --stdio`), labelled `verified at <commit>`, with `includeDeclaration: false`. Signatures stay on the regex scanner (it also gives the declaration position)
- [x] Binary discovery (`findTsc`): from the pointed-at file up to the checkout root, in each `node_modules`, `.pnpm/@typescript+typescript-<os>-<arch>@*/.../lib/tsc` (highest version) or hoisted `@typescript/typescript-<os>-<arch>/lib/tsc`. No node, no package manager. Nothing found: rg, plus `note: no native TypeScript binary under node_modules (TypeScript 7); used rg for N TypeScript symbol(s)`
- [x] One server per project directory per run, started on first use, killed at the end of the run. Budgets `contextLSPFirst` 20s (the first call, with the handshake) and `contextLSPTotal` 40s. A failure (timeout, crash) turns the server off for the run, falls back to rg and prints `note: tsc language server failed (<reason>); used rg for N TypeScript symbol(s)`
- [x] `--no-lsp` also skips the TypeScript server
- [x] The call log (`lsp-calls.jsonl`) takes these calls with `tool: "tsc-lsp"` and `subcommand` set to the LSP method (`initialize`, `textDocument/references`); `position` is `file:line:col`, or the project directory for `initialize`

## Python

Proof of concept with pyrefly 1.4.0 (`pyrefly lsp`, stdio): `initialize` takes 3-8ms, the first
`references` 70-190ms on a 227-file, 65k-line project, later ones about 1ms. Two findings shape the
code: with no `pyproject.toml` or `pyrefly.toml` it indexes nothing and answers with the open file's
uses only, and with the default `--indexing-mode lazy-non-blocking-background` the first answers miss
other files (indexing runs behind them). `lazy-blocking` waits for the index.

- [x] `draft_context_py.go`: declaration finder for `.py`/`.pyi` (def, async def, class with its decorators and body cut at 30 lines, top-level assignments, `Class.method` and `Class.attribute` at the class body's indent)
- [x] Helpers: top-level defs of the own test file that do not start with `test`. Own test files of `d/x.py`: `d/test_x.py`, `d/x_test.py`, `d/tests/test_x.py`, `tests/test_x.py`. The directory lists `test_*.py`, `*_test.py` and `conftest.py`
- [x] Usages from `pyrefly lsp --indexing-mode lazy-blocking`, one server per project directory (the nearest one holding `pyrefly.toml` or `pyproject.toml`), same budgets, same client, `includeDeclaration: false`. A line with two uses is listed once
- [x] Binary discovery (`findPyrefly`): `.venv/bin/pyrefly` or `venv/bin/pyrefly` from the file's directory up to the checkout root, then `PATH`. Missing binary or config: rg, plus `note: no pyrefly in .venv/bin, venv/bin or on PATH; ...` or `note: no pyproject.toml or pyrefly.toml from the file up to the checkout root; used rg for N Python symbol(s)`. No config means no server: its partial answer would read as verified
- [x] Log tool `pyrefly-lsp`; empty, failed and timed-out answers log and note as for the TypeScript server. `--no-lsp` skips it
- [x] The TypeScript server code is now per-language (`lspLang`, `lspServers`); `gx evolve` groups by tool, so it needs no change

## Rename to lsp

- [x] The log is `lsp-calls.jsonl` (same directory), since gopls and the TypeScript server share it. The old `gopls-calls.jsonl` is no longer written and is not migrated
- [x] `--no-gopls` is now `--no-lsp` ("find callers and usages with rg only, never a language server"). The old name is removed, with no alias

## Empty answers

- [x] A server that answers `references` with no locations is treated as a failed answer for that symbol: the log line has `status: "empty"`, `error: "empty result"` and `fallback_rg: true`, and rg answers. `status` is now `ok`, `error`, `timeout` or `empty`
- [x] The note reads `note: gopls returned no references; used rg for N symbol(s)` and `note: tsc language server returned no references; used rg for N TypeScript symbol(s)`. An empty answer does not switch the server off (unlike a failure)
- [x] A symbol with no callers still reads sensibly: the server's empty answer logs as `empty`, rg finds none, and the pack prints `callers: rg result, not verified: none found; check: ...` plus the note. So a real "no callers" case costs one note line and an `empty` log line, which is the price of catching a broken workspace

## Evolve digest of the LSP log

- [x] Shared `lspcalls` package (record, path, append, windowed read), used by `ticketsdraft` and `evolve`
- [x] `gx evolve inputs` prints an `### LSP calls` block (`lsp` in the JSON) built by code; no new command, because `evolve inputs` is already the bounded code step the model reads
- [x] gx-evolve skill and `docs/specs/gx-evolve.md`: anomalies are `bug` findings; the model never reads the log

## Epic in the log

- [x] Every record carries `epic`: the Design (map epic) for a Design's `draft` and `draft context`, else the epic argument with its project
- [x] Evolve counts the records of the epic and, for a Slice, its Design (`slicelookup.DesignOf`). The time window is gone: a Slice is created at publish, after its Design's drafts ran, so a window from its `created_at` would miss them. Records with no `epic` are skipped and counted, not an anomaly

## Log rotation

- [x] `lspcalls` reuses the server log's `lifecycle.RotatingFile`: past `MaxBytes` (5 MB) the live file moves to `lsp-calls.jsonl.1`, `.1` to `.2`, and the oldest is dropped (`MaxFiles` 3, about 15 MB in all)
- [x] Each append holds an exclusive `flock` on `lsp-calls.jsonl.lock`, so two gx processes never rotate at once or interleave a line. A failed lock still appends; a failed rotation appends to the live file unrotated. Nothing fails the command
- [x] `lspcalls.Read` (used by `gx evolve inputs`) reads `.2`, `.1`, then the live file, so a span across a rotation is read whole; an unreadable rotated file is skipped
