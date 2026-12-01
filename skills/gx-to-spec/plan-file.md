# The ticket plan file

`docs/specs/<epic-slug>.tickets.yaml` holds the ticket list, the code facts, the verify plan and the
claim list. Write it after the spec, once no design question is open. create-tickets runs it as it is
and does no planning, so it must be complete. The spec stays free of file paths: they go here.

Change files with a file edit (Edit) or file write (Write) only.

## Tickets

Plan the tickets by [gx-to-tickets](../gx-to-tickets/SKILL.md): sizing, slices, blockers, mock check
rules, the plan file keys and the writer groups. Explore the code yourself. Publish nothing and write no
ticket body. Add to each ticket:

- `stories`: the numbers of the spec's user stories it covers. Every story is in a ticket.
- `creates`: every name it adds that does not exist yet, as it is cited: path, symbol, `gx` command or
  flag, `flow N`, test name. An unlisted new name is reported as missing.

Plan no verify or code-review ticket.

## Verify plan

Under the `verify` key, in the format of [verify-planning.md](../gx-to-tickets/verify-planning.md). Leave
it out only when the spec has no user-visible behaviour.

## Claims

Every claim about current code or behaviour, in the spec and in this file, is one entry under `claims`:

```yaml
claims:
  - id: C1
    claim: handleExport returns 404 for an unknown epic and writes no file.
    file: server/export.go
    func: handleExport
    commit: 1a2b3c4
    tickets: [export-api]
    status: verified
```

- `claim`: one short line on what the code does (behaviour, signature, what a test helper needs). No
  copied code.
- Proof: `file` and `func`, a read-only `command`, or the `probe` ticket that ran it.
- `commit`: `git rev-parse --short HEAD` when you read the proof.
- `tickets`: the tickets that need it. The verified claims are the only code facts their writers get, so
  give each ticket the facts its writer would otherwise explore for. Such a claim names its `file`, and
  its `func` in a code file. A claim only the spec rests on has no `tickets`.
- `status`: `verified` only when you opened the proof or ran the command yourself, else `not-verified`.
- A claim only a real run can settle: `status: not-verified` and `needs_run: true`. Name it in your
  final answer.
- `check`, `wrong_claims` entries and `claim_passes` are written by gx. You add only what "Fixes" names.

## Check

Run `gx tickets check-plan <project:epic>` from the worktree and fix every miss. A miss you can show to be
a false alarm stays: say why in your final answer.

## Fixes

When your prompt asks for fixes, run `gx tickets claims report <project:epic>`.

- For each `wrong_claims` entry with no `fix`: correct the spec and the plan. Give the claim its new
  text, proof, `commit` and `status`, or remove it. Add `fix`, one line saying what changed, to the entry.
- A fix that changes a design decision (behaviour, scope, parity, runners): change nothing. Add
  `design: true` and the proposed change as `fix`, and return it as a question with a suggested answer.
  Apply the person's answer when you get it.
- A closed probe: put its answer in the claim, the spec and the plan, and remove `needs_run`.
- Then do "Check".
