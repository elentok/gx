---
name: gx-cleanup
description:
  Judge a project's Unclear cleanup rows - inspect each one with read-only sub-agents and record
  "safe to remove" or "keep" advice for the Person to read on the Cleanup page. It only advises and
  removes nothing.
disable-model-invocation: true
---

# gx Cleanup

The gx server lists old work (branches, worktrees, chats, finished epics) on the Cleanup page and
gives each row a verdict. You judge only the rows it marks `unclear`, and record one advice for each.
The Person removes things on that page.

**You only advise.** Change nothing in the repo or the ticket store: no removing, no merging, no new
tickets. Never ask the Person to confirm anything.

## Step 1: read the rows

The project is the one your prompt or the Person names, else this repo's (the folder name that
`gx tickets root` prints). Run:

```
gx server cleanup --project <p> --json
```

If it fails, report the error and stop.

Each entry of `rows` has `id`, `kind`, `name`, `verdict`, `reason`, `parts` (the branch, worktree,
chat or epic the row holds), `token` and, when already judged, `advice`.

- A prompt that lists rows as `<id> (state <token>)`: judge those.
- Typed by the Person with no list: judge every row with `verdict: "unclear"`.

A listed row that is gone or no longer `unclear` needs no advice: name it in your report.

## Step 2: inspect each row

Dispatch one sub-agent per row, all in parallel. Give each:

- the row from Step 1
- what to read: the diff of each branch against trunk, the age of its last commit, the uncommitted
  files of its worktree, and any related ticket and run-log state under `<root>/<epic>/`
  (`gx tickets root` for `<root>`; gx-investigate's "Where state lives" section has the shape of
  `run-log.jsonl`)

Require exactly one of `safe` or `keep`, plus one or two sentences of evidence. `safe` means that
removing every part of the row loses no work that matters. Anything else is `keep`, and the reason
says why: the work needs a manual rebase or cherry-pick, or it is unclear and needs the Person's
eyes.

**These sub-agents are read-only.** Say so in every prompt. They never move HEAD or a branch ref:
no `git reset`, `git checkout`, `git switch`, `git rebase`, `git commit` or `git branch -f`. To
check whether work applies to trunk, use `git merge-tree`, which touches no working tree.

## Step 3: record the advice

For each judged row, run `gx server cleanup-advise` with the row's `id` and the `token` of the report
that the sub-agent inspected:

```
gx server cleanup-advise --project <p> --item '<id>' --state <token> --verdict <safe|keep> --reason '<evidence>'
```

A refusal that says the row changed means the work moved on: read the report again, inspect that row
again, and advise with its new token. Do this once; if it is refused again, report the row.

## Step 4: report

Tell the Person that the advice is on the Cleanup page. Give one line per row: its name, the verdict
and the reason. Name the rows that got no advice, and why.
