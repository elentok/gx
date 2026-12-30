# multi-impl-pr-chain/01: How GitHub treats stacked pull requests

Question: what does GitHub do to PR **B** (base: branch A) when PR **A** (base: `main`) changes?

Probed on 2026-12-30 with `gh` 2.108.0 in the private repo `elentok/gx-pr-chain-probe`. Earlier findings, not repeated here: `research/pr-flow-gh-facts`, `docs/research/pr-flow-04-gh-facts.md`.

Marks: **[run]** seen in the probe repo (or in a local Git repo), **[doc]** stated in GitHub or `gh` docs or source, **[open]** not settled.

## Short answers

**Read this first:** GitHub now has native **stacked pull requests** (generally available since 2026-10-06). [doc] A chain made with `gh pr create --base` is *not* a stack (`stack: null`). It becomes one only through the Stacks REST API, `gh stack` or the web page. [run for `gh pr create` and REST; doc for the others] The two behave very differently, so each answer covers both ("plain" and "stack").

1. **Merge of A.** The merge style does not matter. The branch deletion does. [run]
   - A kept: B is left alone.
   - Repo setting "automatically delete head branches": B is **retargeted** to `main` within 2 to 5 seconds.
   - `gh pr merge --delete-branch` or `git push --delete`: B is **closed** within about 2 seconds. It can be recovered: push branch A again, reopen B, change the base. A force-push of B while it is closed blocks the reopen.
   - Web "Delete branch" button on the merged PR: retargets. [doc]
2. **`gh pr edit B --base main`** works on draft and ready PRs, before or after the force-push. It is refused on a closed PR, and on a PR in a native stack. [run] After a squash merge, the PR is only right when **both** steps are done. Do the base change first, then the push. [run; the CI reason is doc]
3. **`git rebase --onto origin/main <old tip of A> B`** leaves only B's commits, and the PR then shows only B's diff. [run]
4. **Review comments** survive a base change and a force-push. A comment turns "outdated" only when its own line changes. [run] **Approvals**: you cannot approve your own PR [run]; dismissal depends on branch protection. [doc]
5. **CI.** A base change alone does not start a default `pull_request` workflow (it is an `edited` event). A `branches: [main]` workflow does not run on a plain PR into branch A. In a native stack it does. [doc, not run]
6. **B merged while its base is A:** `state` is `MERGED` and `mergeCommit` is set, but the commit is on branch A, **not on `main`**. [run] gx's watcher does not check the base, so it would count this as done.
7. **Detection:** poll `state`, `baseRefName`, `headRefOid` and `stack`, and read the timeline events for the cause. The table is in section 7. [run]

## Merge style and branch deletion

| How branch A is handled after the merge | squash | merge commit | rebase | B's timeline |
| --- | --- | --- | --- | --- |
| Kept | untouched | untouched | untouched | nothing [run] |
| Repo auto-delete setting | retargeted | retargeted | retargeted | `AutomaticBaseChangeSucceededEvent` [run] |
| `gh pr merge --delete-branch` | **closed** | **closed** | **closed** | `BaseRefDeletedEvent`, `ClosedEvent` [run] |
| `git push origin --delete A` | **closed** | **closed** | **closed** | same [run] |
| Web: "Delete branch" on the merged PR page | retargeted | retargeted | retargeted | [doc], not run |
| Web: trash icon on the "View all branches" page | closed | closed | closed | [doc], not run |
| **Native stack** (any deletion setting) | retargeted **and rebased** | same | same | `AutomaticBaseChangeSucceededEvent`, `HeadRefForcePushedEvent` [run] |

What B's diff shows right after a retarget (no rebase yet), B having one commit: [run]

| A merged with | commits on B | files on B |
| --- | --- | --- |
| squash | 3 (A's two come along) | 2 |
| merge commit | 1 | 1 (already right) |
| rebase | 3 | 2 |

So after squash and rebase merges, gx must rebase and force-push B. After a merge commit, the retarget is enough.

## 1. Merging A

### Plain chain [run]

- Twelve runs: 3 merge styles x 4 branch treatments.
- Retarget (auto-delete): first seen 2 to 3 s after the merge command returned. `base` changes first with `mergeable: UNKNOWN`; 1 to 2 s later `mergeable` is settled.
- Close (deletion): B shows `mergeable: CONFLICTING` / `DIRTY` for about 2 s while still `OPEN`, then `CLOSED`. A poll in that window must not read this as a real conflict.
- Deleting the branch 14 s after the merge (the `git push --delete` runs) still closed B. The delay does not save it.
- `gh pr merge --delete-branch` deletes the ref through the API and does not touch child PRs. [doc: [merge.go v2.108.0](https://github.com/cli/cli/blob/v2.108.0/pkg/cmd/pr/merge/merge.go)]

GitHub's docs say that deleting the head branch of a merged PR moves child PRs to the merged PR's base, and also that the "View all branches" delete closes open PRs ([managing branches](https://docs.github.com/en/pull-requests/how-tos/commit-changes/managing-branches-within-your-repository)). [doc] The docs do not say that an API delete or `git push --delete` closes instead. The runs show it does.

### Recovering a closed B [run]

| Attempt | Result |
| --- | --- |
| `gh pr reopen B` while branch A is gone | `Could not open the pull request.` |
| `gh pr edit B --base main` while B is closed (A gone or restored) | `Cannot change the base branch of a closed pull request.` |
| Push branch A again, `gh pr reopen B`, `gh pr edit B --base main`, delete branch A | works; B stays open |
| Same, but B's branch was force-pushed while closed | `Could not open the pull request.` |
| Then push B's old head back and reopen | works |

- The old tip of a deleted branch A stays fetchable as `refs/pull/<A>/head`, and `gh pr view A --json headRefOid` returns it. [run]
- **Rule for gx:** never force-push a branch whose PR is closed.

### Native stack [run]

- Create: `POST /repos/{o}/{r}/stacks` with `{"pull_requests":[A,B]}` and `X-GitHub-Api-Version: 2026-03-10`. [doc: [stacks REST](https://docs.github.com/en/rest/pulls/stacks)]
- `gh pr merge A` is refused: `This pull request is part of a stack and must be merged using the asynchronous merge REST API.` The API is `PUT .../pulls/{n}/merge-async`, then `GET .../merge-async/{uuid}`. [doc: [pulls REST](https://docs.github.com/en/rest/pulls/pulls)] gx never merges, so this only matters for tests.
- After A merges, GitHub retargets B to `main`, **rebases B on the server and force-pushes it**. Seen for squash, merge commit and rebase. B's diff then holds only B's file.
- Order and delay: base changes about 4 to 6 s after the merge request, the head is rewritten about 3 s later, `mergeable` settles about 9 s after the request. In between, B briefly shows A's commits.
- With the auto-delete setting on, branch A was deleted and B stayed open.
- **Conflict case:** `main` got a change that conflicts with B before A was merged. A merged. B was retargeted to `main`, **not** rebased (head unchanged), and shows `CONFLICTING`. No `AutomaticBaseChangeFailedEvent` appeared. gx still needs its own rebase path.
- **Deleting branch A while A is open** (`git push --delete`) closes both A and B.
- Merging the **top** PR merges the whole stack: merging B also merged A, both into `main`.
- "When the bottom pull request is merged, a rebase happens automatically" ([stacked PRs reference](https://docs.github.com/en/pull-requests/reference/stacked-pull-requests)). [doc]

## 2. `gh pr edit <B> --base main`

| B | Plain chain | Native stack |
| --- | --- | --- |
| ready | works [run] | refused: `Cannot change the base branch because the pull request is part of a stack.` [run] |
| draft | works, stays draft [run] | [open] not run |
| closed | refused [run] | [open] not run |

Order test: A squash merged with its branch kept, and B editing a file that A created (so an unrebased B conflicts). Same result for draft and ready. [run]

| Order | After step 1 | After step 2 |
| --- | --- | --- |
| base change, then force-push | 4 commits, `CONFLICTING` | 2 commits (B's own), `MERGEABLE`, right diff |
| force-push, then base change | 3 commits (squash commit included), `CONFLICTING` | 2 commits, `MERGEABLE`, right diff |

- Both orders end right. Neither is right in the middle.
- `commits`, `mergeable` and the diff settle 2 to 4 s after each step. `UNKNOWN` comes first.
- **Base change first is better.** The push is then a `synchronize` event on a PR into `main`, so `branches: [main]` CI runs on the final head. With the push first, CI is filtered out (base is still A), and the later base change is only `edited`. [doc, see 5]
- When GitHub has already retargeted B (auto-delete), only the rebase and push are left.

## 3. `git rebase --onto`

- After a squash merge: `git rebase --onto origin/main <old tip of A> B` left only B's two commits, and `gh pr diff` showed only B's lines. [run, 4 PRs]
- After a merge commit and a rebase merge: the same command left only B's commit (local rebase, not pushed). [run]
- Local repo test, for a squash merge followed by another commit on `main`: it replayed only B's commit in all cases below. [run]

| A after B branched | upstream = fork point | upstream = A's final tip |
| --- | --- | --- |
| unchanged | only B | only B |
| one more commit | only B | only B |
| last commit's message amended | only B | only B |

In the amended case the old commit's change was already on `main`, so Git dropped it. A rewrite that changes content was not tested, and A's final tip cannot be trusted there. **Store the SHA of A's tip that B was last built on** and pass it as `<old tip>`. It is always correct.

In a native stack GitHub does this itself. gx's local B then diverges from the remote: fetch and reset to the remote before any push. [run: head rewritten]

## 4. Review comments and approvals

Two self-authored line comments on B (one in a file A created, one in B's own file). [run]

| Event | Result |
| --- | --- |
| A squash merged, B's base changed to `main` | both threads stay, not outdated |
| Rebase and force-push, commented lines unchanged | both stay; the comment's `commit` moves to the new head |
| Force-push that changes one commented line | that thread: `isOutdated: true`, `line: null`, `originalLine` kept. The other is unchanged |

- The review object keeps the old commit SHA. [run]
- GitHub warns that after a base change some commits may leave the timeline and comments may become outdated ([changing the base](https://docs.github.com/en/pull-requests/collaborating-with-pull-requests/proposing-changes-to-your-work-with-pull-requests/changing-the-base-branch-of-a-pull-request)). [doc]
- Approving your own PR fails. [run] So approvals are documentation only.

Approvals, **all depend on branch protection or rulesets** of the current base ([protected branches](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-protected-branches/about-protected-branches)): [doc, not run]

- With "dismiss stale approvals": an approval is dismissed when a push changes the diff, or when the merge base brings in new changes.
- "Require approval of the most recent push" is a separate setting.
- Without these settings, approvals are not dismissed by a push.
- Native stack: rules are checked against the stack's trunk, and a stack rebase with an unchanged diff keeps approvals ([stacked PRs reference](https://docs.github.com/en/pull-requests/reference/stacked-pull-requests)).
- [open] Whether a plain retarget plus rebase with an identical diff dismisses an approval. It needs a second account and a protected branch. A squash merge of A moves the merge base, so assume it can.

## 5. CI events

**Nothing here was run.** The probe repo has no workflows.

- Default `pull_request` types are `opened`, `synchronize`, `reopened` ([events](https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows)). [doc]
- A base change is the `edited` action: "The title or body of a pull request was edited, or the base branch of a pull request was changed" ([webhooks](https://docs.github.com/en/webhooks/webhook-events-and-payloads#pull_request)). [doc] So it starts no checks unless the workflow lists `edited`.
- `branches:` under `pull_request` limits runs to PRs that **target** those branches ([workflow syntax](https://docs.github.com/en/actions/reference/workflows-and-actions/workflow-syntax)). [doc] So `branches: [main]` does not run on a plain PR into branch A. A stacked Slice gets no such checks until it is retargeted **and** pushed again.
- No workflow runs for `pull_request` while the PR has a merge conflict. [doc]
- Native stack: "GitHub Actions workflows trigger as if each pull request in the stack targets the base of the stack." [doc]
- [open] Whether GitHub's automatic retarget fires `edited`. After a squash merge gx pushes anyway, which fires `synchronize`. After a merge commit there may be no new run; then the checks of the old head stay.

## 6. B merged while its base is A

[run]

| Case | B | `main` |
| --- | --- | --- |
| A still open | `MERGED`, `mergeCommit` = a commit on branch A, `base` = A | unchanged; A's PR now also holds B's changes |
| A already squash merged, branch A kept | `MERGED`, `mergeCommit` on branch A, `base` = A | **never gets B's changes** |
| Native stack, B merged with A open | A and B both `MERGED` into `main` | gets both |

- Nothing stops the plain merge. B's timeline shows `MergedEvent` (its `mergeRefName` names the base) and `ClosedEvent`.
- **gx gap:** `server/prflow/merged.go` acts on `state == "MERGED"` without looking at the base. gx must require `baseRefName == trunk`, or it marks a Slice as landed when it is not on trunk.

## 7. Detecting each case

One GraphQL query gives all of it [run]; see `detect.graphql` below. `gh pr view --json` has `state`, `baseRefName`, `headRefOid` and `mergeCommit`, but no `stack` and no timeline. [run]

| Case | Current fields | Timeline event |
| --- | --- | --- |
| A merged | A: `state=MERGED`, `baseRefName=main` | A: `MergedEvent` |
| B retargeted by GitHub | B: `baseRefName=main`, `OPEN` | `AutomaticBaseChangeSucceededEvent {oldBase,newBase}` |
| B retargeted by gx or a person | same | `BaseRefChangedEvent {previousRefName,currentRefName}` |
| B closed because A's branch was deleted | B: `CLOSED`, `baseRef: null`, `baseRefName` still A | `BaseRefDeletedEvent`, then `ClosedEvent` |
| B closed by a person | B: `CLOSED` | `ClosedEvent` only |
| B rebased by GitHub (stack) | `headRefOid` differs from what gx pushed | `HeadRefForcePushedEvent {beforeCommit,afterCommit}` |
| B merged into A | `MERGED`, `baseRefName != main` | `MergedEvent {mergeRefName}` |
| B is in a native stack | `stack {number,size,baseRefName}`, `stackEntry {position}` | `AddedToStackEvent` / `RemovedFromStackEvent` |

- `BaseRefDeletedEvent` stays in the timeline after a reopen. Decide from current `state` and `baseRefName`; use events only to explain the cause.
- The closed-B fields were read on a still closed PR (#8): `{"state":"CLOSED","baseRefName":"s4-a","baseRef":null}`.
- `AutomaticBaseChangeFailedEvent` exists in the schema. No run produced it. [open]
- Wait for `mergeable != UNKNOWN`, and see the same state on two polls, before acting.
- `gh` 2.108.0 also has `gh event listen` (events for one PR: state change, head change, merge conflict, review, check suite). It lists no base change event, and it creates a subscription on the account that expires after 24 hours. [doc: `gh event listen --help`] Not run. Polling covers every case above.

## What this means for the design

A recommendation, not a decision.

- **Plain chain** works with `gh` alone. gx must: keep branch A until B is retargeted (or recover a closed B), change the base, rebase `--onto`, push with `--force-with-lease`. gx cannot stop a person or a repo setting from deleting A, so the recovery path is needed. The Person's repo setting "auto-delete head branches" removes most of the risk.
- **Native stack** gives retarget, rebase and CI-as-`main` for free. The price: gx must create the stack through a new REST API (not in `gh` core), cannot use `gh pr edit --base`, must accept server-side force-pushes, still needs its own path for conflicts, and merging the top PR merges everything below. Not on GitHub Enterprise Server yet. [doc: [GA changelog](https://github.blog/changelog/2026-10-06-stacked-pull-requests-generally-available/)]
- Open for a stack, not probed: a new push to the lower branch (the docs say a cascading rebase is needed, by `gh stack rebase` or the web page), unstacking, and terms or plan limits beyond the docs' "all github.com plans".

## Probe repo end state

- `elentok/gx-pr-chain-probe`: private, auto-delete head branches **off**, 52 PRs (26 merged, 20 open, 6 closed), test branches left in place, no workflows, no collaborators added. The Person deletes it.
- Commits in it use the author `probe <probe@example.invalid>`.

## Probe commands

Set these first. `$W/scripts` holds the files below, `$PROBE` is a clone of the probe repo.

```sh
export W=/path/to/an/empty/work/dir
export PROBE=$W/pr-chain-probe
gh repo create elentok/gx-pr-chain-probe --private
git clone git@github.com:elentok/gx-pr-chain-probe.git "$PROBE"
bash $W/scripts/setup.sh
```

Runs, in this order:

```sh
for s in squash:s merge:m rebase:r; do
  bash $W/scripts/matrix.sh ${s#*:}1 ${s%:*} kept
  bash $W/scripts/matrix.sh ${s#*:}2 ${s%:*} ghd
  bash $W/scripts/matrix.sh ${s#*:}3 ${s%:*} auto
  bash $W/scripts/matrix.sh ${s#*:}4 ${s%:*} push
done
bash $W/scripts/reopen.sh s2 4          # 4 = the number of s2's B
gh api graphql -F n=4 -F query=@$W/scripts/detect.graphql
git -C "$PROBE" ls-remote origin refs/pull/3/head refs/pull/5/head refs/heads/s2-a
bash $W/scripts/order.sh o1 ready edit-first
bash $W/scripts/order.sh o2 ready push-first
bash $W/scripts/order.sh o3 draft edit-first
bash $W/scripts/order.sh o4 draft push-first
bash $W/scripts/review.sh v2
bash $W/scripts/closed-push.sh m2 12    # 12 = the number of m2's B
bash $W/scripts/merge-into-a.sh b1 a-open squash
bash $W/scripts/merge-into-a.sh b2 a-merged merge
bash $W/scripts/stack.sh n1
bash $W/scripts/stack-merge.sh 41 42 squash
bash $W/scripts/stack.sh n2
bash $W/scripts/stack.sh n3
gh pr edit 45 -R elentok/gx-pr-chain-probe --base main
gh api -X PATCH repos/elentok/gx-pr-chain-probe -F delete_branch_on_merge=true
bash $W/scripts/stack-merge.sh 44 45 merge
gh api -X PATCH repos/elentok/gx-pr-chain-probe -F delete_branch_on_merge=false
bash $W/scripts/stack-merge.sh 47 48 rebase
bash $W/scripts/stack-hazards.sh n4 conflict
bash $W/scripts/stack-hazards.sh n5 delete
bash $W/scripts/onto.sh $W/onto
bash $W/scripts/onto-real.sh
bash $W/scripts/stack-top.sh n6
```

PR numbers are those of this run. A first `review.sh v1` run failed on a badly built API request and left PRs 33 and 34 open.

`lib.sh`:

```bash
# Shared probe helpers. Source this file.
set -euo pipefail
PROBE=${PROBE:?set PROBE to the clone of the probe repo}
R=elentok/gx-pr-chain-probe
g() { git -C "$PROBE" "$@"; }

commit_file() { # file text
  printf '%s\n' "$2" >>"$PROBE/$1"
  g add "$1"
  g commit -qm "add $2"
}

# mk <id> [--draft]: branch <id>-a off main (2 commits), <id>-b off <id>-a (1 commit), PR for each.
mk() {
  local id=$1
  g fetch -q origin
  g switch -qC "$id-a" origin/main
  commit_file "$id-a.txt" one
  commit_file "$id-a.txt" two
  g push -q origin "$id-a"
  g switch -qC "$id-b" "$id-a"
  commit_file "$id-b.txt" three
  g push -q origin "$id-b"
  PA=$(gh pr create -R $R --head "$id-a" --base main --title "$id a" --body a 2>/dev/null | grep -o '[0-9]*$')
  PB=$(gh pr create -R $R --head "$id-b" --base "$id-a" --title "$id b" --body b ${2:-} 2>/dev/null | grep -o '[0-9]*$')
  echo "$id: A=#$PA B=#$PB"
}

show() { # pr number
  gh pr view "$1" -R $R --json number,state,isDraft,baseRefName,mergeable,mergeStateStatus,changedFiles,commits,mergeCommit \
    --jq '{n:.number,state,draft:.isDraft,base:.baseRefName,mergeable,mss:.mergeStateStatus,files:.changedFiles,commits:(.commits|length),mc:.mergeCommit.oid}' 2>/dev/null | tr -d '\n'
  echo
}

# watch <pr> <samples>: print the PR every ~1s when it differs from the last print.
watch() {
  local last= cur start=$SECONDS i
  for ((i = 0; i < $2; i++)); do
    cur=$(show "$1")
    if [[ $cur != "$last" ]]; then
      echo "  +$((SECONDS - start))s $cur"
      last=$cur
    fi
    sleep 1
  done
}

events() { # pr number
  gh api "repos/$R/issues/$1/timeline" --paginate \
    --jq '.[] | select(.event!="committed") | "  event \(.event) \(.created_at // "")"'
}
```

`setup.sh`:

```bash
#!/usr/bin/env bash
# first commit on main, neutral identity for the probe clone only
source "$(dirname "$0")/lib.sh"
g config user.name probe
g config user.email probe@example.invalid
g config commit.gpgsign false
g switch -qc main 2>/dev/null || g switch -q main
commit_file base.txt base
g push -q origin main
g log --format='%h %an <%ae> %s'
```

`matrix.sh`:

```bash
#!/usr/bin/env bash
# usage: matrix.sh <id> <squash|merge|rebase> <kept|ghd|auto|push>
source "$(dirname "$0")/lib.sh"
id=$1 style=$2 mode=$3

auto=false
[[ $mode == auto ]] && auto=true
gh api -X PATCH "repos/$R" -F delete_branch_on_merge=$auto --jq '"delete_branch_on_merge=\(.delete_branch_on_merge)"'

mk "$id"
sleep 5
echo "before:"
show "$PB"

flags=(--"$style")
[[ $mode == ghd ]] && flags+=(--delete-branch)
date -u +"merge at %T"
gh pr merge "$PA" -R $R "${flags[@]}"
echo "B after merge ($style, $mode):"
watch "$PB" 6

if [[ $mode == push ]]; then
  date -u +"git push --delete at %T"
  g push -q origin --delete "$id-a"
  watch "$PB" 6
fi
echo "A branch on remote: $(g ls-remote --heads origin "$id-a" | wc -l)"
echo "B timeline:"
events "$PB"
```

`reopen.sh`:

```bash
#!/usr/bin/env bash
# Recover a PR that was closed because its base branch was deleted.
# usage: reopen.sh <id> <B number>   (uses the local <id>-a and <id>-b branches)
source "$(dirname "$0")/lib.sh"
set +e
id=$1 pr=$2
try() { echo "\$ $*"; "$@" 2>&1 | grep -v -e '^hint' -e '^ ' ; echo "  exit=${PIPESTATUS[0]}"; }

show "$pr"
try gh pr reopen "$pr" -R $R
try gh pr edit "$pr" -R $R --base main
echo "restore the base branch"
g push -q origin "$id-a:refs/heads/$id-a" 2>/dev/null
sleep 3
show "$pr"
echo "edit base while still closed:"
try gh pr edit "$pr" -R $R --base main
try gh pr reopen "$pr" -R $R
watch "$pr" 3
try gh pr edit "$pr" -R $R --base main
watch "$pr" 4
g push -q origin --delete "$id-a"
sleep 4
echo "after deleting the base branch again:"
show "$pr"
events "$pr"
```

`closed-push.sh`:

```bash
#!/usr/bin/env bash
# B was closed by a base deletion. Does a force-push while closed block the reopen?
# usage: closed-push.sh <id> <B number>
source "$(dirname "$0")/lib.sh"
set +e
id=$1 pr=$2
try() { echo "\$ $*"; "$@" 2>&1 | grep -v -e '^hint' -e '^ '; echo "  exit=${PIPESTATUS[0]}"; }

g fetch -q origin
oldB=$(g rev-parse "$id-b")
g switch -q "$id-b"
g rebase -q --onto origin/main "$id-a" "$id-b"
g push -q --force origin "$id-b" 2>/dev/null
g push -q origin "$id-a" 2>/dev/null
sleep 5
echo "after force-push while closed, base restored:"
show "$pr"
echo "  PR headRefOid=$(gh pr view "$pr" -R $R --json headRefOid --jq .headRefOid) branch=$(g rev-parse "$id-b") old=$oldB"
try gh pr reopen "$pr" -R $R
echo "push the old head back"
g push -q --force origin "$oldB:refs/heads/$id-b" 2>/dev/null
sleep 5
try gh pr reopen "$pr" -R $R
watch "$pr" 3
```

`order.sh`:

```bash
#!/usr/bin/env bash
# Squash-merge A (branch kept), then move B to main in two orders.
# B edits A's file, so an unrebased B conflicts with the squash commit.
# usage: order.sh <id> <draft|ready> <edit-first|push-first>
source "$(dirname "$0")/lib.sh"
id=$1 kind=$2 order=$3
gh api -X PATCH "repos/$R" -F delete_branch_on_merge=false --jq '"delete_branch_on_merge=\(.delete_branch_on_merge)"'

g fetch -q origin
g switch -qC "$id-a" origin/main
commit_file "$id-a.txt" one
commit_file "$id-a.txt" two
g push -q origin "$id-a" 2>/dev/null
g switch -qC "$id-b" "$id-a"
commit_file "$id-a.txt" three
commit_file "$id-b.txt" four
g push -q origin "$id-b" 2>/dev/null
draft=
[[ $kind == draft ]] && draft=--draft
PA=$(gh pr create -R $R --head "$id-a" --base main --title "$id a" --body a 2>/dev/null | grep -o '[0-9]*$')
PB=$(gh pr create -R $R --head "$id-b" --base "$id-a" --title "$id b" --body b $draft 2>/dev/null | grep -o '[0-9]*$')
echo "$id: A=#$PA B=#$PB ($kind, $order)"
oldA=$(g rev-parse "$id-a")
sleep 5
gh pr merge "$PA" -R $R --squash
sleep 3
g fetch -q origin
echo "after merge of A:"
show "$PB"

files() { gh pr diff "$PB" -R $R --name-only 2>/dev/null | tr '\n' ' '; echo; }
rebase_push() {
  g switch -q "$id-b"
  g rebase -q --onto origin/main "$oldA" "$id-b"
  echo "  commits in origin/main..B after rebase: $(g log --format=%s origin/main.."$id-b" | tr '\n' ',')"
  g push -q --force-with-lease origin "$id-b" 2>/dev/null
}
edit_base() { gh pr edit "$PB" -R $R --base main >/dev/null 2>&1 && echo "  edit ok" || echo "  edit FAILED"; }

if [[ $order == edit-first ]]; then
  echo "step 1: edit base"; edit_base; watch "$PB" 6; echo "  diff files: $(files)"
  echo "step 2: rebase and force-push"; rebase_push; watch "$PB" 6
else
  echo "step 1: rebase and force-push"; rebase_push; watch "$PB" 6; echo "  diff files: $(files)"
  echo "step 2: edit base"; edit_base; watch "$PB" 6
fi
echo "  diff files: $(files)"
echo "  diff added lines: $(gh pr diff "$PB" -R $R 2>/dev/null | grep -E '^\+[^+]' | tr '\n' ' ')"
events "$PB"
```

`review.sh`:

```bash
#!/usr/bin/env bash
# Self-authored line comments on B, then a base change and two force-pushes.
# usage: review.sh <id>
source "$(dirname "$0")/lib.sh"
id=$1
here=$(dirname "$0")
gh api -X PATCH "repos/$R" -F delete_branch_on_merge=false --jq '"delete_branch_on_merge=\(.delete_branch_on_merge)"'

g fetch -q origin
g switch -qC "$id-a" origin/main
commit_file "$id-a.txt" one
commit_file "$id-a.txt" two
g push -q origin "$id-a" 2>/dev/null
g switch -qC "$id-b" "$id-a"
commit_file "$id-a.txt" three
commit_file "$id-b.txt" four
g push -q origin "$id-b" 2>/dev/null
PA=$(gh pr create -R $R --head "$id-a" --base main --title "$id a" --body a 2>/dev/null | grep -o '[0-9]*$')
PB=$(gh pr create -R $R --head "$id-b" --base "$id-a" --title "$id b" --body b 2>/dev/null | grep -o '[0-9]*$')
echo "$id: A=#$PA B=#$PB"
oldA=$(g rev-parse "$id-a")
sleep 4

threads() {
  gh api graphql -F n="$PB" -F query=@"$here/threads.graphql" --jq '.data.repository.pullRequest
    | "  base=\(.baseRefName) decision=\(.reviewDecision) reviews=\([.reviews.nodes[] | .state + "@" + .commit.oid[0:7]] | join(","))",
      (.reviewThreads.nodes[] | "  [\(.comments.nodes[0].body)] \(.path) outdated=\(.isOutdated) line=\(.line) originalLine=\(.originalLine) commit=\(.comments.nodes[0].commit.oid[0:7])")'
}

jq -n --arg sha "$(g rev-parse "$id-b")" --arg a "$id-a.txt" --arg b "$id-b.txt" \
  '{event:"COMMENT",body:"review",commit_id:$sha,comments:[{path:$a,line:3,body:"on-a-file"},{path:$b,line:1,body:"on-b-file"}]}' |
  gh api -X POST "repos/$R/pulls/$PB/reviews" --input - --jq '"review \(.state)"'
echo "approve own PR:"
gh pr review "$PB" -R $R --approve 2>&1 | grep -i -e fail -e error -e graphql || true
echo "before:"
threads

gh pr merge "$PA" -R $R --squash 2>/dev/null
sleep 3
g fetch -q origin
gh pr edit "$PB" -R $R --base main >/dev/null 2>&1
sleep 6
echo "after base change to main:"
threads

g switch -q "$id-b"
g rebase -q --onto origin/main "$oldA" "$id-b"
g push -q --force-with-lease origin "$id-b" 2>/dev/null
sleep 6
echo "after rebase --onto and force-push (commented lines unchanged):"
threads

printf 'changed\n' >"$PROBE/$id-b.txt"
g add "$id-b.txt"
g commit -q --amend -m "add four changed"
g push -q --force-with-lease origin "$id-b" 2>/dev/null
sleep 6
echo "after a second force-push that changes the commented line of the b file:"
threads
events "$PB"
```

`threads.graphql`:

```graphql
query($n: Int!) {
  repository(owner: "elentok", name: "gx-pr-chain-probe") {
    pullRequest(number: $n) {
      baseRefName
      reviewDecision
      reviews(first: 10) { nodes { state commit { oid } } }
      reviewThreads(first: 10) {
        nodes {
          path
          isOutdated
          isResolved
          line
          originalLine
          comments(first: 1) { nodes { body outdated commit { oid } originalCommit { oid } } }
        }
      }
    }
  }
}
```

`detect.graphql`:

```graphql
query($n: Int!) {
  repository(owner: "elentok", name: "gx-pr-chain-probe") {
    pullRequest(number: $n) {
      number
      state
      baseRefName
      baseRefOid
      headRefOid
      mergedAt
      mergeCommit { oid }
      stack { id number size baseRefName }
      stackEntry { position }
      baseRef { name }
      timelineItems(first: 50, itemTypes: [
        BASE_REF_CHANGED_EVENT, BASE_REF_DELETED_EVENT, BASE_REF_FORCE_PUSHED_EVENT,
        AUTOMATIC_BASE_CHANGE_SUCCEEDED_EVENT, AUTOMATIC_BASE_CHANGE_FAILED_EVENT,
        CLOSED_EVENT, REOPENED_EVENT, MERGED_EVENT, HEAD_REF_FORCE_PUSHED_EVENT,
        HEAD_REF_DELETED_EVENT
      ]) {
        nodes {
          __typename
          ... on BaseRefChangedEvent { createdAt previousRefName currentRefName actor { __typename } }
          ... on BaseRefDeletedEvent { createdAt baseRefName }
          ... on AutomaticBaseChangeSucceededEvent { createdAt oldBase newBase }
          ... on AutomaticBaseChangeFailedEvent { createdAt oldBase newBase }
          ... on HeadRefForcePushedEvent { createdAt beforeCommit { oid } afterCommit { oid } }
          ... on MergedEvent { createdAt mergeRefName commit { oid } }
          ... on ClosedEvent { createdAt }
          ... on ReopenedEvent { createdAt }
        }
      }
    }
  }
}
```

`merge-into-a.sh`:

```bash
#!/usr/bin/env bash
# Merge B while its base is still A.
# usage: merge-into-a.sh <id> <a-open|a-merged> <squash|merge|rebase>
source "$(dirname "$0")/lib.sh"
id=$1 when=$2 style=$3
gh api -X PATCH "repos/$R" -F delete_branch_on_merge=false --jq '"delete_branch_on_merge=\(.delete_branch_on_merge)"'
mk "$id"
sleep 4
if [[ $when == a-merged ]]; then
  gh pr merge "$PA" -R $R --squash 2>/dev/null
  sleep 3
fi
gh pr merge "$PB" -R $R --"$style" 2>/dev/null
sleep 5
g fetch -q origin
echo "A:"; show "$PA"
echo "B:"; show "$PB"
mc=$(gh pr view "$PB" -R $R --json mergeCommit --jq .mergeCommit.oid)
on() { g merge-base --is-ancestor "$mc" "$1" && echo yes || echo no; }
echo "  B mergeCommit on origin/$id-a: $(on "origin/$id-a")  on origin/main: $(on origin/main)"
echo "  $id-b.txt on main: $(g cat-file -e "origin/main:$id-b.txt" 2>/dev/null && echo yes || echo no)"
events "$PB"
```

`onto.sh` (local only):

```bash
#!/usr/bin/env bash
# usage: onto.sh <new empty dir>   Local only, no GitHub.
# Which commits does `git rebase --onto main <X> B` replay after a squash of A, for several X?
set -euo pipefail
d=$1
git init -qb main "$d"
g() { git -C "$d" "$@"; }
g config user.name probe
g config user.email probe@example.invalid
g config commit.gpgsign false
c() { printf '%s\n' "$2" >>"$d/$1"; g add "$1"; g commit -qm "$2"; }
c base.txt base

run() { # label, A-change after B branched: none|append|rewrite
  g switch -q main
  g switch -qc "a-$1"
  c "a-$1.txt" a1
  c "a-$1.txt" a2
  g switch -qc "b-$1"
  c "b-$1.txt" b1
  fork=$(g rev-parse "a-$1")
  g switch -q "a-$1"
  if [[ $2 == append ]]; then c "a-$1.txt" a3; fi
  if [[ $2 == rewrite ]]; then g commit -q --amend -m a2-amended; fi
  g switch -q main
  g merge -q --squash "a-$1" >/dev/null
  g commit -qm "squash-$1"
  c "other-$1.txt" "other-$1"
  for x in fork final; do
    upstream=$fork
    if [[ $x == final ]]; then upstream=a-$1; fi
    g switch -qC try "b-$1"
    if g rebase -q --onto main "$upstream" try >/dev/null 2>&1; then
      echo "A $2, upstream=$x tip of A: replayed $(g log --reverse --format=%s main..try | tr '\n' ' ')"
    else
      echo "A $2, upstream=$x tip of A: CONFLICT at $(g log -1 --format=%s REBASE_HEAD)"
      g rebase --abort
    fi
    g switch -q main
  done
}
run one none
run two append
run three rewrite
```

`onto-real.sh`:

```bash
#!/usr/bin/env bash
# Local rebase (no push) of B after a merge-commit and a rebase merge of A, branch A kept.
source "$(dirname "$0")/lib.sh"
g fetch -q origin
for id in m1 r1; do
  g switch -qC try "origin/$id-b"
  g rebase -q --onto origin/main "origin/$id-a" try
  echo "$id: origin/main..B = $(g log --format=%s origin/main..try | tr '\n' ',') files: $(g diff --name-only origin/main...try | tr '\n' ' ')"
done
g switch -q main
```

`stack.sh`:

```bash
#!/usr/bin/env bash
# Make A and B a native GitHub stack with the REST Stacks API.
# usage: stack.sh <id>
source "$(dirname "$0")/lib.sh"
set +e
id=$1
here=$(dirname "$0")
api=(-H "X-GitHub-Api-Version: 2026-03-10")
gh api -X PATCH "repos/$R" -F delete_branch_on_merge=false --jq '"delete_branch_on_merge=\(.delete_branch_on_merge)"'
mk "$id"
sleep 4
jq -n --argjson a "$PA" --argjson b "$PB" '{pull_requests:[$a,$b]}' |
  gh api -X POST "repos/$R/stacks" "${api[@]}" --input - | head -c 600
echo
gh api graphql -F n="$PB" -F query=@"$here/detect.graphql" \
  --jq '.data.repository.pullRequest | "B stack=\(.stack|tojson) entry=\(.stackEntry|tojson)"'
show "$PB"
```

`stack-merge.sh`:

```bash
#!/usr/bin/env bash
# Merge the bottom PR of a native stack and watch the PR above it.
# usage: stack-merge.sh <A number> <B number> <squash|merge|rebase> [delete]
source "$(dirname "$0")/lib.sh"
set +e
PA=$1 PB=$2 style=$3 delete=${4:-}
here=$(dirname "$0")
head_of() { gh pr view "$1" -R $R --json headRefOid --jq '.headRefOid[0:7]' 2>/dev/null; }
echo "B head before: $(head_of "$PB")"
flags=(--"$style")
[[ $delete == delete ]] && flags+=(--delete-branch)
echo "\$ gh pr merge $PA ${flags[*]}"
gh pr merge "$PA" -R $R "${flags[@]}" 2>&1 | grep -v -e '^hint' -e '^ '
echo "  exit=${PIPESTATUS[0]}"
if [[ $(gh pr view "$PA" -R $R --json state --jq .state 2>/dev/null) != MERGED ]]; then
  echo "async merge:"
  gh api -X PUT "repos/$R/pulls/$PA/merge-async" -H "X-GitHub-Api-Version: 2026-03-10" -f merge_method="$style" 2>/dev/null
  echo
fi
watch "$PB" 10
echo "A: $(show "$PA")"
echo "B head after: $(head_of "$PB")"
gh api graphql -F n="$PB" -F query=@"$here/detect.graphql" --jq '.data.repository.pullRequest
  | "B stack=\(.stack|tojson) entry=\(.stackEntry|tojson)", (.timelineItems.nodes[] | "  " + tojson)'
echo "diff files of B: $(gh pr diff "$PB" -R $R --name-only 2>/dev/null | tr '\n' ' ')"
g fetch -q --prune origin
g ls-remote --heads origin | grep -c .
```

`stack-hazards.sh`:

```bash
#!/usr/bin/env bash
# Native stack: (1) a conflict that appears on main before A is merged, (2) deleting A's branch.
# usage: stack-hazards.sh <id> <conflict|delete>
source "$(dirname "$0")/lib.sh"
set +e
id=$1 what=$2
here=$(dirname "$0")
api=(-H "X-GitHub-Api-Version: 2026-03-10")
gh api -X PATCH "repos/$R" -F delete_branch_on_merge=false --jq '"delete_branch_on_merge=\(.delete_branch_on_merge)"'
mk "$id"
sleep 4
jq -n --argjson a "$PA" --argjson b "$PB" '{pull_requests:[$a,$b]}' |
  gh api -X POST "repos/$R/stacks" "${api[@]}" --input - --jq '"stack #\(.number)"'

if [[ $what == delete ]]; then
  g push -q origin --delete "$id-a" 2>&1 | grep -v '^hint'
  watch "$PB" 6
  echo "A: $(show "$PA")"
  events "$PB"
  exit
fi

# main gets the file that B adds, with other content: B now conflicts with main, A does not.
g switch -qC main origin/main
commit_file "$id-b.txt" from-main
g push -q origin main
sleep 4
echo "B before:"
show "$PB"
old=$(gh pr view "$PB" -R $R --json headRefOid --jq .headRefOid)
uuid=$(gh api -X PUT "repos/$R/pulls/$PA/merge-async" "${api[@]}" -f merge_method=squash --jq .details.uuid)
sleep 10
echo "async merge of A: $(gh api "repos/$R/pulls/$PA/merge-async/$uuid" "${api[@]}")"
echo "A: $(show "$PA")"
watch "$PB" 6
[[ $old == $(gh pr view "$PB" -R $R --json headRefOid --jq .headRefOid) ]] && echo "B head unchanged" || echo "B head rewritten"
gh api graphql -F n="$PB" -F query=@"$here/detect.graphql" --jq '.data.repository.pullRequest
  | "B stack=\(.stack|tojson)", (.timelineItems.nodes[] | "  " + tojson)'
```

`stack-top.sh`:

```bash
#!/usr/bin/env bash
# Native stack: merge the TOP pull request while A is open.
# usage: stack-top.sh <id>
source "$(dirname "$0")/lib.sh"
set +e
id=$1
api=(-H "X-GitHub-Api-Version: 2026-03-10")
gh api -X PATCH "repos/$R" -F delete_branch_on_merge=false --jq '"delete_branch_on_merge=\(.delete_branch_on_merge)"'
mk "$id"
sleep 4
jq -n --argjson a "$PA" --argjson b "$PB" '{pull_requests:[$a,$b]}' |
  gh api -X POST "repos/$R/stacks" "${api[@]}" --input - --jq '"stack #\(.number)"'
sleep 3
gh api -X PUT "repos/$R/pulls/$PB/merge-async" "${api[@]}" -f merge_method=squash --jq .status
sleep 12
echo "A: $(show "$PA")"
echo "B: $(show "$PB")"
g fetch -q origin
g log -3 --format='  main: %s' origin/main
```
