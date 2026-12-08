# `gx merge` owns only the deterministic half of a merge

`gx-merge` (the skill) merges a branch/worktree onto main ff-only, rebasing and resolving conflicts
when needed. We considered putting the whole flow — including running `git rebase` and stopping on
conflicts — into a new `gx merge` Go command, so the skill would just call it once. We instead split
it: `gx merge <branch>` only resolves the arg (worktree-dir name or literal branch) to a real branch
+ base via `git.Worktree`, and attempts `git merge --ff-only`; on failure it reports
`{status, branch, target, worktree_path}` and does nothing else. The skill runs `git rebase` itself and
hands off to `gx-resolving-merge-conflicts` on conflicts, then re-invokes `gx merge` for the final
merge. This keeps the Go command judgment-free (never leaves the repo mid-rebase) and gives
`gx-cleanup`'s existing ff-only-merge step the same command to call instead of duplicating the
resolve-and-attempt logic inline.

**Amendment (configurable trunk):** the ff-only merge runs in the target's worktree, else in the
repo root when its HEAD is the target, else as a direct `update-ref` of the target after an
ancestor check. It never fast-forwards a branch other than the target.

**Amendment (squash, ADR 0055):** `gx merge` now rewrites the epic branch into one commit before it
merges it or reports that it needs a rebase. It still never rebases.
