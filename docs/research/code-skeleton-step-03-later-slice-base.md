# How a later Slice gets the design branch's code

Map ticket `gx:code-skeleton-step/03`. Sources are the repo at commit da664fc5c (main), read as code. No live probe was run.

## Answer

- A later Slice's epic is blocked by the Slice before it, and a Slice of a split waits until that blocker has **merged** (`merged_at` stamped). It does not wait for "done".
- The later Slice's feature branch is created from **trunk's current tip** when its first ticket is claimed. That is always after the earlier Slice merged.
- So a later Slice cannot start before the first Slice is merged to trunk, unless the Person sets an explicit `base:` (the publish step does not set one).
- Code committed on the design branch reaches a later Slice's tickets only through trunk: design branch -> first Slice branch (Branch step) -> trunk (first Slice merge) -> later Slice branch (cut from trunk). Nothing in gx copies the design branch into a later Slice.
- A skeleton committed on the design branch is therefore visible to Slice 2 tickets only after Slice 1 has merged. Slice 1's own tickets see it at once.

## Branch step only touches the first Slice

- `skills/gx-design/slices.md`, "Step 8: create the first Slice branch": "Create only this branch: gx creates a later Slice's branch from trunk when its first ticket starts."
- Same file: the split-Design base is trunk. It merges `<epic>-design` into `<first-branch>` (`git -C <tmp-dir> merge <epic>-design`).
- A later Slice branch is not touched by this step, so it never holds the design merge commit directly.

## Later Slice epic is blocked by the earlier one

- Where it is set: `cmd/ticketspublish/split.go: (*plannedSlice).listAndBlock`. It finds the Slice just before this one in the Design's current Slices list (`now[at-1].Epic`) and adds that epic to this epic's `blocked_by` through `epicwrite.SetEpicBlockers`. Only the immediately previous Slice is written, not every `needs` entry. The chain is still transitive.
- The `needs:` list (`skills/gx-to-tickets/splitting.md`, "Plan keys") goes to `designslices.Entry.Needs` in `cmd/ticketspublish/split.go: needsOf` (a manifest without `needs` means all earlier Slices). `needs` is used for checks and reorder (`tickets/ticketspec/slices.go`). `tickets/ticketspec/sliceorder.go: SliceOrder` says its added edges are "for checks only: never written into a ticket".
- `base:` is not set by the split publish path. `cmd/ticketspublish/split.go` has no `Base`, and `tickets/ticketspec/slices.go` and `draft.go` do not write one. `skills/gx-to-tickets/splitting.md` has no `base:` either (rg for `base` found nothing).
- The block waits for merge, whatever the release policy: `tickets/blockedby.go: (*projectGraph).epicBlockers` says "A Slice of a split waits for every blocker's merge, whatever the release policy". It clears `g.release` when `g.slices.InSplit(e.Name)`.
- With a cleared release policy, `tickets/blockedby_cycles.go: (*projectGraph).blocking` and `EpicRelease.stamped` count the blocker as released only when `MergedAt` is set (`!r.OnDone` branch returns `!e.MergedAt.IsZero()`). `blocking` also stays true while any ticket of the blocker is not terminal.
- The blocked epic's tickets are held: `tickets/status.go` (line ~202) sets `epicHeld := len(e.UnreleasedBlockers) > 0 && t.Type != schema.TypeMerge`. `UnreleasedBlockers` is filled at `tickets/blockedby.go` line ~81.

## Where the later branch is created and from which base

1. Claim: `server/sched/run.go: (*Launcher).claim` calls `l.Host.ResolveBase(...)`. The Scheduler implements it as `server/sched/baseref.go: (*Scheduler).ResolveBase`.
2. `ResolveBase` calls `(*Merger).EpicRefs` (`server/merge/merger.go`), which calls `RootRefs` on the epic's lowest ticket.
3. `server/sched/baseref.go: (*Scheduler).RootRefs`:
   - It reads trunk on every call (`ticketgit.Trunk`).
   - It calls `tickets/basederive.go: DeriveRootBase`.
   - For a Slice of a split, `DeriveRootBase` returns "" when no explicit `base:` is set (`if onMerged || g.slices.InSplit(epic) { return "", nil }`). "" means trunk, so `RootRefs` returns `trunk, trunk` (derived == "").
4. Creation: `ralphloop/feature.go: addFeatureWorktree` calls `d.AddWorktree(o.RepoDir, path, o.Epic, o.RootBase)`. The real one is `ralphloop/deps/deps.go: addWorktree`:
   - If the branch exists locally, it is adopted (`git.AddWorktreeOnBranch`).
   - Otherwise `git.AddWorktree(*repo, branch, path, base)` creates the branch from `base` = trunk. `git/worktree.go: AddWorktree` runs `worktree add -b`.
5. A branch that already exists is adopted and, before the epic's first run, rebased onto the base if it lacks the base's newer commits (`ralphloop/feature.go: addFeatureWorktree` comment and code). `server/sched/baseref.go: ResolveBase` keeps the merge-base as the claim stamp.
6. The base is stamped as `ref@sha` on the claim by `ticketops.ClaimWithBase` (`server/sched/run.go: claim`).

## Can a later Slice start before the first is merged?

- No, by default. The epic is held by `UnreleasedBlockers` until the previous Slice epic has `merged_at`, so no ticket is claimed and no branch is created.
- Exception: an explicit `base:` on the epic or ticket (set by hand, not by publish). `tickets/basederive.go: DeriveRootBase` then returns that epic's feature branch while it is unmerged, and `RootRefs` returns it as the start (`targetsTrunk` branch: `derived, trunk`). That path stacks on the first Slice's branch, and the epic still merges to trunk. Such a Slice would see the first Slice's branch, which includes the design merge. This is a manual override and is outside the gx-design flow.
- Merge ticket types are exempt from the epic hold (`t.Type != schema.TypeMerge` in `tickets/status.go`), which does not matter for code reaching Slice tickets.

## Consequence for a Code skeleton

- A skeleton committed on the design branch reaches Slice 1 tickets at once (merged into `<first-branch>` by Step 8). It reaches Slice 2 and later only after Slice 1 is merged to trunk and Slice 2's first ticket is claimed.
- If the skeleton must be seen by a later Slice before Slice 1 merges, the options are an explicit `base:` stack, or putting the skeleton in Slice 1 and nothing else. Both are decisions for the map. This note does not recommend one.
- Not checked: a PR delivery mode (`Merger.Delivery`, `config.DeliveryPR`). Under it, "merged" means the PR's `merged_at`/`pr_number` path in `EpicRelease.stamped` (`e.PRNumber != 0` returns `!e.MergedAt.IsZero()`). The rule is still merge to trunk.

## Probe commands

No live probe was run. These commands list the sources again.

```sh
REPO=/Users/david/dev/gx/code-skeleton-step-design
rg -n "InSplit" $REPO/tickets/basederive.go $REPO/tickets/blockedby.go
rg -n "func \(p \*plannedSlice\) listAndBlock" $REPO/cmd/ticketspublish/split.go
rg -n "func addWorktree" $REPO/ralphloop/deps/deps.go
rg -n "func \(s \*Scheduler\) (ResolveBase|RootRefs)" $REPO/server/sched/baseref.go
```
