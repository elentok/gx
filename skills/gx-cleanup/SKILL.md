---
name: gx-cleanup
description:
  Scan this repo's epics and branches for cleanup opportunities (archivable done epics,
  mergeable done-but-unmerged epics, deletable merged branches/worktrees), investigate the
  cases the deterministic scan can't resolve on its own, present one confirmable plan, and
  on confirm execute the safe half (archive, safe deletes, review-ticket stubs,
  housekeeping) plus the ff-only merges, in the same run, off the same confirm.
disable-model-invocation: true
---

# gx Cleanup

## Background

A repo driven by ralph-loop accumulates epics in the ticket store (`gx tickets root`) and the branches/worktrees it
created for them long after they stop being useful: epics fully done and already merged, epics
fully done but never merged, and iteration/feature/other branches whose commits already merged
elsewhere. `gx cleanup scan` classifies all of this deterministically from git and ticket state.
This skill turns that classification into a report you can act on: it investigates the handful of
cases the scan can't resolve on its own, then stops at a single confirm. On confirm, the
mechanically-safe actions — archiving, deleting cleanly-merged branches/worktrees, stamping out
review-ticket stubs, and housekeeping — run immediately (see "Step 6" below), and the ff-only
merge candidates run immediately after, in the same invocation (see "Step 7" below).

## Step 1: scan

Run:

```
gx cleanup scan --json
```

If it fails (e.g. trunk is missing or `project.json` is unreadable), report the error and stop —
take no action at all, since every "merged?" check depends on trunk.

Trunk is `project.json`'s `trunk`, else the repo's detected default. The `merged_to_main` fields
below are checked against trunk despite their name. An epic's `merged_to_main` reads its
`merged_at` stamp first and falls back to branch ancestry only when unstamped, so a merged epic
whose branch is already deleted still reads as merged — archive it, never offer it for merging.

The result has three parts:

- **`epics`** — one entry per non-`.archive` directory under the ticket store root (`gx tickets root`): `all_done`,
  `merged_to_main`, `has_code_review_ticket`, `code_review_done`, and `pr_number`/`pr_url` when the
  epic has a pull request.
- **`worktrees`** — one entry per local branch other than trunk, plus one per detached-HEAD
  worktree: `kind`
  (`"iteration"` | `"feature"` | `"other"` | `"detached"`), `active` (recent commit or uncommitted changes —
  never propose an action against this one), `dirty` (the worktree at `path` has uncommitted
  changes), `epic`/`ticket_id`/`ticket_done` and the flag that follows it
  (whether the commits already reached the target; iteration branches only), `merged_to_main` (feature/other branches only), `delete_mode`
  (`"-d"` or `"-D"`, the `git branch` flag the scan proved safe; empty when not proven merged), and `recommendation`
  (`"delete"`, `"merge"`, or `""` when the scan itself can't call it — always `""` when `active`
  is true), and `pr_number` on the feature branch of an unmerged epic with a pull request (match on
  this field, not on `epic`, which holds the branch name). A `"detached"` entry has no `branch` (it has `path` and `head`) and never a
  recommendation: report it, and never propose a branch delete for it. Iteration branches of
  archived epics are scanned too, so they can read `"delete"`. The standing `one-offs` epic
  never appears in `epics`.
- **`housekeeping`** — a legacy-only check: tracked files that leaked under the old `.scratch`
  tree and whether `.gitignore` covers it. Epics no longer live there.

## Step 2: classify

**Epics:**

| condition | verdict |
|---|---|
| `all_done && merged_to_main` | archive — unambiguous |
| `!all_done` | still in progress — report only, no action |
| `all_done && !merged_to_main && pr_number` | waiting on its pull request (name `pr_url`) — report only. The person merges it on GitHub: no merge, no investigation, no other action for that merge |
| `all_done && !merged_to_main && !pr_number && has_code_review_ticket && !code_review_done` | waiting on review — report only, no action yet |
| `all_done && !merged_to_main && !pr_number && has_code_review_ticket && code_review_done` | merge candidate, review already satisfied ("case 2.1") — unambiguous |
| `all_done && !merged_to_main && !pr_number && !has_code_review_ticket` | **ambiguous ("case 2.2")** — needs both investigation (Step 3) and your pick between adding a review ticket or merging ff-only skipping review (Step 4) |

**Worktrees/branches:**

| condition | verdict |
|---|---|
| `problem` is set (`"broken record"` or `"cannot be read"`) | the worktree's state is unknown — report only: no investigation, never delete or remove |
| `active` | in-progress work — report only, no action, regardless of `recommendation` |
| `!active && recommendation == "delete"` | safe delete — unambiguous |
| `!active && recommendation == "" && pr_number` | waiting on its pull request — report only: no investigation, no drafted rebase or cherry-pick commands |
| `!active && recommendation == "" && !pr_number` | **ambiguous** — not cleanly cherry-picked/merged; needs investigation |

## Step 3: investigate ambiguous items

For every ambiguous item from Step 2 (case-2.2 epics, and non-active branches the scan left
unrecommended that carry no `pr_number`), dispatch one investigation sub-agent per item —
independent items, so run them in parallel. Give each sub-agent:

- the item's scan fields from Step 1
- for a case-2.2 epic: the diff between the epic's feature branch and trunk
- for a branch: the diff between the branch and its merge target — the epic's feature branch
  for `kind == "iteration"`, trunk for `kind == "feature"`/`"other"` — plus its last
  commit's age
- any related ticket/run-log state under `<root>/<epic>/` (`gx tickets root` for `<root>`; see
  gx-investigate's "Where state lives" section for `run-log.jsonl`'s shape)

Require it to return exactly one of:

- `safe to delete`
- `needs manual rebase/cherry-pick` — plus the drafted git commands (never run them)
- `unclear — needs your eyes`

plus 1-2 sentences of evidence backing that call. A bare "needs more investigation" is not a valid
answer — if a sub-agent returns one, send it back once telling it to commit to one of the three.

**Guardrail — these sub-agents are read-only against shared git state.** They must never run a
command that moves HEAD or a branch ref in a worktree they didn't create themselves — no
`git reset`, `git checkout <branch>`, `git switch`, `git branch -D/-f`, etc. against trunk or any
other shared/pre-existing worktree. Say so explicitly in every investigation prompt. For "does this
apply cleanly" checks (cherry-pick/merge dry-runs), use `git merge-tree` — it computes the result
without touching any working tree or HEAD, so there's nothing to leave dirty or forget to undo. If
an agent genuinely needs a real working tree (e.g. to run a build/test after a hypothetical apply),
add a fresh worktree by hand and point it there, instead of at an existing worktree; remove that
worktree when the agent is done. Or run the check inline.

## Step 4: two-way choice for case-2.2 epics

For every case-2.2 epic (done, unmerged, no pull request, no code-review ticket), ask: add a code-review ticket
(`gx tickets ensure-code-review <epic>`) before merging, or merge ff-only and skip review. Collect
every pick in this same round, alongside the rest of the report — don't interleave one confirm per
epic with the summary table in Step 5.

## Step 5: report and confirm

Build:

- **An inline summary table**, one line per proposed action: item name, action
  (archive/merge/delete/rebase/skip), a confidence/risk tag (`safe` / `needs-rebase` / `unclear`),
  and for case-2.2 epics the picked path from Step 4.
- **Full investigation detail** — every sub-agent's evidence, diffs, and drafted commands —
  written to a scratch file *outside* the ticket store root (it isn't a ticket and
  `gx cleanup scan` would otherwise pick up a stray directory there as an "epic"); a plain temp
  file is fine. Reference it by path in the summary — never inline the detail.

Present the table plus the scratch file path and get one confirm covering the whole plan.

## Step 6: execute the safe half

On confirm, run the mechanically-safe actions below directly — no further per-item prompting. The
ff-only-merge path (case-2.1 merge candidates and the "merge, skip review" pick for case-2.2) is
**not** executed here — it's queued and executed next, in Step 7, off this same confirm.

- **Archive** (`all_done && merged_to_main` epics): `root=$(gx tickets root); mv "$root/<epic>" "$root/.archive/<epic>"`
  (create `$root/.archive` first if missing) — a plain filesystem move inside the store, no git
  staging or commit in the repo. Before the move, run `gx server epics mark-merged <project:epic>`
  so the merge is recorded; the skill never writes `merged_at` itself, and a refusal does not stop
  the archive.
- **Safe deletes** (branches/worktrees with `recommendation == "delete"`, or investigated as "safe
  to delete" in Step 3): run `git worktree remove <path>` if the entry has a `path`, then
  `git branch <delete_mode> <branch>` — `delete_mode` is the scan's field: `-d`, or `-D` when the
  scan proved the commits merged by patch-id (cherry-picked commits are not ancestors, so `-d`
  would refuse them). When the entry has no `delete_mode` (an investigated "safe to delete"),
  use `-d`. git refuses to delete a branch still checked out in a worktree.
  Never pass `--force` to `git worktree remove`, and never use `-D` unless the scan gave it. If git
  refuses (dirty worktree or not fully merged — the scan's or an investigation's classification
  was wrong), stop for that item only: leave it as-is, and add it to an end-of-run failure list
  with the equivalent force command (`git worktree remove --force <path>` /
  `git branch -D <branch>`) printed for you to run manually — never run the force command
  yourself. A `dirty` worktree is never removed.
- **Case-2.2 "add review ticket" picks**: run `gx tickets ensure-code-review <epic>`, then flag
  the epic as needs-review in the end-of-run report. Do not attempt to merge it in this run.
- **Housekeeping**: if `housekeeping.TrackedFiles` is non-empty, `git rm --cached <file>` for each.
  If `housekeeping.GitignoreHasScratch` is false, append a `.scratch/` entry to `.gitignore`
  (legacy guard against the old tree being committed).

Work through archive, safe-delete, case-2.2, then housekeeping, collecting failures as you go
rather than stopping the whole run on the first one. End with a short report: what ran, the failure
list with its manual force commands (if any), then proceed to Step 7 to run the queued merges.

## Step 7: execute — ff-only merge path

On confirm, execute the merge candidates from Step 6 — case-2.1 epics (already have a done
code-review ticket) and case-2.2 epics where the Step 4 pick was "merge ff-only" — one at a time,
in order. A rebase/conflict or check failure on one epic aborts only that epic's merge; report it
and move on to the next.

For each merge-candidate epic, invoke the [gx-merge](../gx-merge/SKILL.md) skill inline — same
conversation/context, not a detached sub-agent — with the epic's branch, and follow its steps as
written.

- `gx-merge` reports `"merged"` in its Step 1: the epic is merged onto the result's `target` —
  record it as done (naming `target`) and move to the next epic.
- `gx-merge` stops (any of its stop conditions, e.g. a plain command error in its Step 1, or
  checks its Step 4 can't clear): leave trunk untouched, record the reason (with any check output)
  for the end-of-run summary, and move on to the next epic. Don't fix failures beyond what
  `gx-merge`'s own fixer and flaky-test triage do, or force the merge through.

Never push to a remote at any point in this step — pushing stays an explicit, separate action for
the user.

Once every queued epic has been processed, report an end-of-run summary: which epics merged
cleanly, which needed a rebase (and merged after it), and which were aborted and why.
