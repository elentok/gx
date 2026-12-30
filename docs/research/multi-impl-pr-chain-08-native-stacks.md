# multi-impl-pr-chain/08: What GitHub's own stacked pull requests need from gx

Probed on 2026-12-30 with `gh` 2.108.0 in the private repo `elentok/gx-pr-chain-probe`. It builds on ticket 01 (branch `research/multi-impl-pr-chain-01-github-stacked-prs`, `docs/research/multi-impl-pr-chain-01-github-stacked-prs.md`) and does not repeat it.

Marks: **[run]** seen in the probe repo, **[doc]** GitHub docs, published API description or `gh stack` source, **[open]** not settled. "My reading" marks an explanation of a run that the run itself does not prove.

The probe repo has no workflows, no branch protection, no rulesets and no merge queue. Nothing here says how those change the results.

## Short answers

1. **Push to the lower branch:** nothing above it moves. [run] The stack stops being linear and a merge through the stack fails. [run] The Stacks REST API has no rebase call. [doc] GraphQL `updatePullRequestBranch(updateMethod: REBASE)` rebases **one** pull request at a time; calling it bottom-up worked in the simple case and failed after a rewrite or with two commits touching one file. [run]
2. **Add later:** yes, on top only. **Stack of one:** cannot be created, but one can be left over. **Take one out:** no; only unstack all unmerged ones. Bases stay as they were. [run]
3. **Lower closed or draft:** the upper ones cannot merge and are left as they are. [run] The bottom one can be merged alone. [run] Squash rebases the next one; a **rebase merge did not** (4 of 4 runs today, against 1 of 1 the other way in ticket 01). [run]
4. **Server rebase:** author, author date, message, body and `Ralph-Loop-Ticket` line are kept; committer changes; **the signature is lost** (tested with a signature GitHub could not verify). [run]
5. **Which repos:** all github.com plans; not yet GitHub Enterprise Server; no setting to turn on; no forks. [doc] The sign of "not available" is a 404 on the Stacks API, which also means "no such repo or no access". [doc, run]
6. **Interfaces:** stable REST, version `2026-03-10` (also answers `2022-11-28`); GraphQL read-only for stacks; `gh stack` not needed. [run, doc]

### Surprises against ticket 01

- **The top pull request of a merged stack keeps `base` = the branch below it.** `#119`: `MERGED`, `baseRefName = n-1`, yet its merge commit is on `main`. [run] Ticket 01's rule "require `baseRefName == trunk`" would call this not landed. Use `stack.baseRefName`, or `MergedEvent.mergeRefName` (both said `main`), or check the merge commit is on trunk.
- **No automatic rebase after a rebase merge**, only the retarget (see 3).
- `gh pr edit --base` works again after unstacking. [run] (Ticket 01 saw it refused while stacked.)

## 1. A new push to the lower branch

Three-PR stacks, one commit per branch unless noted.

| What was pushed to the bottom branch | The pull requests above (watched 130 s) | Merge of the top |
| --- | --- | --- |
| A new commit | head, base and `CLEAN` state unchanged (a short `UNKNOWN`) [run] | failed: `Stack needs to be rebased: PR #60's branch is not a linear descendant of PR #59's branch.` [run] |
| A force-push that rewrites the commit they are built on | head unchanged; the next one turned `CONFLICTING`, and its commit list now showed the old **and** its own commit [run] | failed: `Pull request cannot be merged because it has a merge conflict.` [run] |
| A commit that conflicts with the next one | the next one `CONFLICTING`, the one above unchanged (watched 60 s) [run] | not tried |

- **`mergeStateStatus` does not show a non-linear stack.** It stayed `CLEAN`. [run] gx would have to check ancestry itself (`git merge-base --is-ancestor`).
- **Stacks REST API:** endpoints are list, get, create, add and unstack. None rebases. [doc: [stacks REST](https://docs.github.com/en/rest/pulls/stacks)] GraphQL has no stack mutations. [run: schema; doc: [stacks APIs](https://docs.github.com/en/pull-requests/reference/stacked-pull-requests-apis-and-webhooks)]
- **The documented cascading rebase** is `gh stack rebase` (local Git, then push) or the web **Rebase stack** button. [doc: [managing stacks](https://docs.github.com/en/pull-requests/how-tos/create-pull-requests/managing-stacked-pull-requests)] No public API for the button was found (REST description, GraphQL mutation list, `gh stack` v0.3.0 source). [run, doc]
- **REST `PUT .../pulls/{n}/update-branch`** on a stacked PR: `403`, `Updating a stacked PR's branch via this endpoint is not supported.` [run]
- **GraphQL `updatePullRequestBranch` with `REBASE` does work** on a stacked PR: [run]
  - It rebases only that pull request onto its base branch. The ones above do not move.
  - The answer returns the **old** head. The new one appears a few seconds later.
  - Calling it bottom-up restored a linear stack when each branch had one commit and the bottom only got a new commit.
  - With two commits on the middle branch, the call for the branch above failed with `PullRequest::RebaseConflictError`. After a rewrite of the bottom commit, the call for the next one failed the same way.
  - A call with nothing to do fails with `There are no new commits on the base branch.`
  - My reading: it replays every commit not in the new base, with no memory of the old fork point. Only commits that become empty drop out.
- **Client-side cascade works.** `git rebase --update-refs --onto <new bottom> <old bottom tip>` plus `git push --atomic --force-with-lease` made the stack linear again, and each pull request showed only its own commits. [run] No stack API call was needed.
- **A moved trunk did not block a merge here.** The second PR of a stack merged while its branch did not contain the trunk's rewritten commits. [run] The docs say a moved trunk needs a rebase first ([reference](https://docs.github.com/en/pull-requests/reference/stacked-pull-requests)). [doc] Branch rules may change this. [open]

## 2. Adding, a stack of one, taking one out

| Call | Result [run] |
| --- | --- |
| create with 1 PR | `422` `2 items required; only 1 was supplied.` |
| create with PRs that skip a layer or are in the wrong order | `422` `Pull requests must form a stack, where each PR's base ref is the previous PR's head ref` |
| create with a PR that is already in a stack | `422` `Pull request #98 is already part of a stack` |
| `add` a PR whose base is the top PR's head | `200` |
| `add` any other PR | the same `422` as for a broken chain |
| `add` after the bottom PR has merged | `200` |
| `add` after **every** PR in the stack has merged | `200`, stack `open` again |
| create a stack whose bottom targets a branch that is not `main` | `201`; that branch is the stack's trunk |
| `DELETE .../stacks/{n}` | `404`; there is no such call |
| `PATCH` the base of a stacked PR | `422` `Cannot change the base branch because the pull request is part of a stack.` |
| `unstack`, nothing merged | `204`; the stack is gone; **every base stays as it was** |
| `unstack`, bottom merged | `200`; stack stays, `open: false`, holding only the merged PR; the others are free, bases unchanged |

- Adding is append-on-top only; 1 to 100 PRs per call. [doc: [stacks REST](https://docs.github.com/en/rest/pulls/stacks)]
- The docs say a finished stack "can't be extended" ([merging](https://docs.github.com/en/pull-requests/how-tos/merge-and-close-pull-requests/merging-stacked-pull-requests)). [doc] The `add` call accepted it. [run] The added PR was based on a merged branch and was not retargeted within a few seconds.
- A stack of one: not by `create` [run]; it happens after `unstack` leaves one merged PR [run]. A 2-PR stack with one merged also has one open PR.
- **Taking one out:** no per-PR call. [doc] `unstack` removes all unmerged ones; queued and merged ones stay. [doc] To drop or reorder, the docs say unstack and create again (`gh stack modify` does that). [doc]

## 3. Closed or draft lower pull request; merging the lower one alone

| Case | Result [run] |
| --- | --- |
| Bottom is draft: merge the bottom | `400` `Pull request is in draft.` |
| Bottom is draft: merge the one above | accepted, then `failed`: `Pull request must be open and not in draft mode in order to be merged.` |
| Top is draft: merge the bottom | merged; the draft was retargeted and rebased, and stays draft |
| Bottom closed | the upper PRs keep base and head; the stack keeps all three (watched 60 s) |
| Bottom closed: merge the one above | `failed`, same message as for draft |
| Bottom reopened | back to normal |
| Bottom closed, then `unstack` | works; the closed one is removed too; `gh pr edit --base main` then works |
| Middle closed: merge the top | `failed`, same message |
| Middle closed: merge the bottom | merged; the closed one and the one above were not retargeted or rebased (watched 40 s) |

- Docs agree: a closed PR in the middle blocks everything above, the stack is kept, and you must unstack to change it ([troubleshooting](https://docs.github.com/en/pull-requests/how-tos/merge-and-close-pull-requests/troubleshooting-stacked-pull-requests)). [doc]
- After `gh pr edit --base main` on the PR above a closed one, its diff would also hold the closed branch's commits. My reading; a rebase is still needed.

**Merging the bottom one alone, per style** (through `PUT .../merge-async`):

| Style | Next PR | Source |
| --- | --- | --- |
| Squash | retargeted **and rebased** | [run] ticket 01 and here |
| Merge commit | retargeted and rebased | [run] ticket 01, not repeated |
| Rebase | ticket 01: rebased (1 run). Here: **retargeted only, not rebased** (4 runs: 2- and 3-PR stacks, 1 and 2 commits). Still not rebased minutes later | [run] |

- After a rebase merge without a rebase, the next PR listed the already merged commits and files again. It stayed `MERGEABLE`, and in one run it then squash merged cleanly. [run] gx cannot rely on GitHub to rebase. The cause of the difference from ticket 01 is unknown. [open]
- **Web page** (not run): the merge box shows the whole stack. Merging a PR also merges every unmerged PR below it, so the bottom one can be merged alone. All three styles are supported. With rule bypass, only the bottom one can merge. [doc: [merging](https://docs.github.com/en/pull-requests/how-tos/merge-and-close-pull-requests/merging-stacked-pull-requests), [reference](https://docs.github.com/en/pull-requests/reference/stacked-pull-requests)]
- "Stack auto-merge" was "rolling out over the next few weeks" at general availability. [doc: [changelog](https://github.blog/changelog/2026-10-06-stacked-pull-requests-generally-available/)]

## 4. What a GitHub rebase keeps

Test commits: another author, an old author date, a body and a `Ralph-Loop-Ticket: probe/...` line; signed with a throwaway SSH key that is on no account.

| | Automatic rebase after a squash merge | GraphQL `REBASE` |
| --- | --- | --- |
| Author and author date | kept [run] | kept [run] |
| Committer and committer date | the account that asked, new date [run] | the same [run] |
| Message, body, trailer line | kept [run] | kept [run] |
| Signature | **removed**; GitHub says `unsigned` [run] | **removed** [run] |

The web **Rebase stack** button was not run.

**Commits landed on `main`** (not a branch rebase, but it matters for trailers):

- Squash: a new commit, signed by GitHub and `verified`, author = the account, committer GitHub. The `Ralph-Loop-Ticket` line is in the body, but GitHub appended `Co-authored-by:` after a blank line, so **Git no longer reads it as a trailer** (`%(trailers:key=Ralph-Loop-Ticket)` is empty). [run] This was with the repo's default squash message and another commit author.
- Rebase merge: author kept, committer the account, unsigned, trailer kept. [run]

**The docs disagree about signing:**

- "Commits created by a server-side rebase are **not** signed" ([managing](https://docs.github.com/en/pull-requests/how-tos/create-pull-requests/managing-stacked-pull-requests)). [doc]
- "Rebasing the stack generates signed commits" ([reference](https://docs.github.com/en/pull-requests/reference/stacked-pull-requests)). [doc]
- GitHub signs "when branch rules require signatures or any original commit was signed" ([changelog](https://github.blog/changelog/2026-10-06-stacked-pull-requests-generally-available/)). [doc]

The run did not match the third one for an unverified signature. A verified original, or a rule that requires signatures, may differ. [open] A local rebase signs as the local Git config says.

## 5. Which repos can use it

- **Plan:** "available on all github.com plans" ([changelog](https://github.blog/changelog/2026-10-06-stacked-pull-requests-generally-available/)). [doc] It works in the private probe repo of a personal account. [run] The account's plan was not checked.
- **GitHub Enterprise Server:** "will be included in an upcoming" release. [doc] The GHES 3.23 REST description has no `stacks` and no `merge-async` path. [doc: [rest-api-description](https://github.com/github/rest-api-description)] The docs feature flag `pr-stacks` lists only `fpt` and `ghec`. [doc]
- **Settings:** "require no setup or enablement" ([roll out](https://docs.github.com/en/pull-requests/tutorials/roll-out-stacked-prs)). [doc] No org or repo switch was found in the docs.
- **Not supported:** stacks across forks; GitHub Desktop. [doc]
- **Token:** classic scope `repo` was enough for every call here. [run] Fine-grained token permissions: Pull requests read (list, get), Pull requests write (create, add, unstack), **Contents write** (`merge-async`, which gx would not call). [doc: [permissions data](https://github.com/github/docs/tree/main/src/github-apps/data/fpt-2026-03-10)] A fine-grained token was not run.

**How gx can find out:**

- `gh stack` treats `404` on `GET /repos/{o}/{r}/stacks` as "Stacked PRs are not enabled for this repository" (its exit code 9). [doc: [github.go and utils.go](https://github.com/github/gh-stack/tree/main)]
- A missing repo also gives `404`. [run] So gx should first check that it can read the repo, then call the list.
- A `200` proves only read access: a public repo of another owner answers `200`. [run]
- No stack field was found on the GraphQL `Repository` type or the REST repo object. [run]
- The exact body for an unsupported repo (GHES, or anything else) could not be produced. [open]

## 6. Interfaces and terms

| Interface | Use | Notes |
| --- | --- | --- |
| REST `GET .../stacks`, `GET .../stacks/{n}` | read; `?pull_request=` filter | [doc, run] |
| REST `POST .../stacks`, `.../{n}/add`, `.../{n}/unstack` | all writes | [doc, run] `add` and `unstack` can answer `409` while the stack is being changed [doc] |
| REST pull request `stack` object | `number`, `size`, `position`, `base.ref`, `base.sha` | [run] With no version header, a PR outside a stack had no `stack` key at all |
| GraphQL `stack`, `stackEntry` | read only | [doc, run] |
| GraphQL `updatePullRequestBranch` | per-PR rebase | [run] Not a stack API |
| Webhooks | `stack` object, `stacked` action | [doc] gx is local and would poll |
| `merge-async` | the only way to merge a stacked PR; result kept 24 h | [doc] gx does not merge |
| `gh stack` | local workflow | **not needed**: it uses the calls above and does its rebases in local Git. MIT, latest release v0.3.0 [doc] |

- **Version and stability:** supported REST versions are `2026-03-10` and `2022-11-28`. [run: `GET /versions`] The stacks list answered `200` with both; with no header GitHub used `2022-11-28`. [run] The docs examples use `2026-03-10`. The feature is generally available, and the published description marks no preview header on these calls. [doc]
- **Rate limits:** the stack calls count in the normal `core` bucket, 5,000 per hour here. [run] Secondary limits: 900 REST points per minute, writes cost 5, and about 80 content-creating requests per minute and 500 per hour ([rate limits](https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api)). [doc] No stack-specific limit was found, apart from 100 PRs per call.
- **Terms:** automated API use falls under [Terms of Service section H](https://docs.github.com/en/site-policy/github-terms/github-terms-of-service#h-api-terms): "Abuse or excessively frequent requests" can suspend API access, and tokens may not be shared to get past limits. The [Acceptable Use Policies](https://docs.github.com/en/site-policy/acceptable-use-policies/github-acceptable-use-policies) forbid excessive automated bulk activity. [doc] No term about stacked pull requests was found (looked in both, and in the Additional Product Terms).

## What gx would need

Facts turned into work. Not a recommendation.

1. **A capability check** per repo, with a plain-chain fallback (GHES, forks, `404`).
2. **Stack calls:** create when the second Slice has a pull request (one PR is not a stack), `add` for each later one, and store the stack number. Handle `422` and `409`.
3. **No `gh pr edit --base` while stacked.** To change the shape: unstack, edit, create again.
4. **Its own cascading rebase** for new commits on a lower branch: local `git rebase --update-refs`, then an atomic `--force-with-lease` push. It needs the stored old tip of the lower branch. GitHub does this only after a squash or merge-commit merge of the bottom, and not on conflict (ticket 01).
5. **A linear check** of its own; GitHub's merge state does not show it.
6. **Accept server force-pushes:** fetch and reset before any push. Expect a new committer and no signature.
7. **A rebase after a rebase merge** of the bottom, since GitHub may only retarget.
8. **A "landed" rule** that does not use `baseRefName`: see Surprises.
9. **Trailer reading on trunk** that survives an added `Co-authored-by` paragraph, if gx reads it there.
10. **A way out for closed or dropped Slices:** unstack and create again without them.
11. **A warning to the Person:** merging a higher pull request lands all below it.

A plain chain needs 4, 5 and 7 too, plus the retarget that a stack does for free (ticket 01). A stack adds 1, 2, 3, 6 and 10, and gives: retarget, rebase after squash and merge-commit merges, CI and branch rules judged against trunk [doc], and a stack view for the reviewer.

## Still open

- **Web "Rebase stack":** how it treats a rewrite or several commits, who is committer, and whether it signs. Not run; no API found.
- Signing when the originals are **verified**, or when a rule requires signatures.
- Why a rebase merge rebased the next PR in ticket 01 and not here.
- Approvals, required checks, `CODEOWNERS`, rulesets and merge queue: docs only. Needs protection rules and a second account.
- The error for a repo that cannot use stacks, and for a fork or a fine-grained token without the permission.
- Whether an added PR on a fully merged stack is ever retargeted.
- What a reviewer's approval does after gx's own force-push of a stacked branch. The docs promise kept approvals only for **Rebase stack** and automatic rebases with an unchanged diff.

## Probe repo end state

- `elentok/gx-pr-chain-probe`: private, auto-delete head branches off, no workflows, no collaborators added. 98 pull requests (38 merged, 52 open, 8 closed), including ticket 01's. Test branches and several stacks are left in place. The Person deletes it.
- Probe commits use the author `probe <probe@example.invalid>` or `other <other@example.invalid>`. GitHub's own rebases and merges put the account as committer, as in any repo.
- The throwaway signing key was only in the scratchpad and in the probe clone's local config. It was not uploaded.

## Probe commands

Setup. `$W/scripts` holds the files below.

```sh
export W=/path/to/an/empty/work/dir
mkdir -p "$W/scripts"
git clone git@github.com:elentok/gx-pr-chain-probe.git "$W/probe"
ssh-keygen -q -t ed25519 -N '' -C probe@example.invalid -f "$W/key"
```

Runs, in this order. PR numbers are those of this run.

```sh
bash $W/scripts/push.sh                 # p: 59-61
bash $W/scripts/rebase-api.sh           # s: 63-65
bash $W/scripts/rebase-api2.sh 65
bash $W/scripts/restack.sh 60 61
bash $W/scripts/force.sh                # f: 67-69, t: 71-73
bash $W/scripts/cascade.sh 68 69
bash -c 'source $W/scripts/lib.sh; linear f 3; amerge 69'
bash $W/scripts/cascade.sh 72 73
bash -c 'source $W/scripts/lib.sh; linear t 3'
bash $W/scripts/auto.sh                 # a: 75-77, u: 79-81
bash $W/scripts/rebm.sh                 # v: 83-85 (cut off by a timeout; checked by hand after)
bash $W/scripts/rebm2.sh                # w: 87-88, x: 90-91 (cut off the same way)
bash $W/scripts/rebm3.sh                # y: 93-94
bash $W/scripts/states.sh               # q: 96-99, d, c, e, m, n: 118-120
```

The first run of `force.sh` had an array index bug: its force-push part (chain `f`) was right, but its `REBASE` and `amerge` calls hit the wrong numbers. The file below is the fixed one and was not rerun as a whole; `cascade.sh` did those calls.

Read-only checks:

```sh
export R=elentok/gx-pr-chain-probe
for v in 2022-11-28 2026-03-10; do gh api -i "repos/$R/stacks?per_page=1" -H "X-GitHub-Api-Version: $v"; done
gh api -i "repos/$R/stacks?per_page=1"
gh api -i 'repos/cli/cli/stacks?per_page=1'                # public, another owner: 200
gh api -i 'repos/elentok/gx-no-such-repo-probe/stacks'     # 404
gh api versions
gh api "repos/$R/pulls/73" -H 'X-GitHub-Api-Version: 2026-03-10' --jq .stack
gh api "repos/$R/pulls/119" -H 'X-GitHub-Api-Version: 2026-03-10' --jq '{base:.base.ref,merged,stack}'
gh api graphql -f query='{repository(owner:"elentok",name:"gx-pr-chain-probe"){pullRequest(number:119){baseRefName state stack{baseRefName} timelineItems(first:10,itemTypes:[MERGED_EVENT]){nodes{... on MergedEvent{mergeRefName}}}}}}'
gh api graphql -f query='{__schema{mutationType{fields{name}}}}'
gh api graphql -f query='{__type(name:"Repository"){fields{name}}}'
```

`lib.sh`:

```bash
# Shared probe helpers. Source this file. Needs: W (work dir).
W=${W:?set W}
PROBE=$W/probe
R=elentok/gx-pr-chain-probe
V=(-H "X-GitHub-Api-Version: 2026-03-10")
g() { git -C "$PROBE" "$@"; }

# identity, and a throwaway SSH signing key, in the probe clone only
g config user.name probe
g config user.email probe@example.invalid
g config gpg.format ssh
g config user.signingkey "$W/key.pub"
g config commit.gpgsign false
g config tag.gpgsign false
printf 'probe@example.invalid %s\n' "$(cat "$W/key.pub")" >"$W/allowed"
g config gpg.ssh.allowedSignersFile "$W/allowed"

# commit <file> <text> [git commit flags]
commit() {
  local f=$1 t=$2
  shift 2
  printf '%s\n' "$t" >>"$PROBE/$f"
  g add "$f"
  g commit -q "$@" -m "add $t" -m "body line of $t" -m "Ralph-Loop-Ticket: probe/$t"
}

newpr() { # head base [--draft]
  gh pr create -R $R --head "$1" --base "$2" --title "$1" --body "$1" ${3:-} 2>/dev/null | grep -o '[0-9]*$'
}

# chain <id> <n> [commit flags]: branches <id>-1..<id>-n, one commit each, one PR each. Sets P[1..n].
chain() {
  local id=$1 n=$2 i base=main
  shift 2
  g fetch -q origin
  g switch -q --detach origin/main
  P=()
  for ((i = 1; i <= n; i++)); do
    g switch -qC "$id-$i"
    commit "$id-$i.txt" "$id-$i" "$@"
    g push -q -f origin "$id-$i" 2>/dev/null
    P[i]=$(newpr "$id-$i" "$base")
    base=$id-$i
  done
  echo "$id: PRs ${P[*]}"
}

nums() { # numbers... -> {"pull_requests":[..]}
  printf '%s\n' "$@" | jq -sc '{pull_requests:.}'
}
api() { # METHOD path [json]  -> prints "HTTP status" and the body
  local out
  if [[ -n ${3:-} ]]; then
    out=$(printf '%s' "$3" | gh api -i -X "$1" "repos/$R/$2" "${V[@]}" --input - 2>/dev/null)
  else
    out=$(gh api -i -X "$1" "repos/$R/$2" "${V[@]}" 2>/dev/null)
  fi
  echo "  $1 $2 ${3:-} -> $(head -1 <<<"$out" | tr -d '\r')"
  echo "  $(sed '1,/^\r*$/d' <<<"$out" | jq -c 'if type=="object" and .pull_requests then {number,open,base:.base.ref,prs:[.pull_requests[]|.number]} else . end' 2>/dev/null | head -c 500)"
}

# one line per PR number
st() {
  local n
  for n in "$@"; do
    gh api graphql -F n="$n" -f query='query($n:Int!){repository(owner:"elentok",name:"gx-pr-chain-probe"){pullRequest(number:$n){number state isDraft baseRefName headRefOid mergeable mergeStateStatus stack{number size} stackEntry{position}}}}' \
      --jq '.data.repository.pullRequest | "#\(.number) \(.state)\(if .isDraft then " draft" else "" end) base=\(.baseRefName) head=\(.headRefOid[0:7]) \(.mergeable)/\(.mergeStateStatus) stack=\(if .stack then "\(.stack.number) pos \(.stackEntry.position)/\(.stack.size)" else "none" end)"'
  done
}

# watch <seconds> <pr...>: print the state each time it changes
watch() {
  local limit=$1 last='' cur start=$SECONDS
  shift
  while ((SECONDS - start < limit)); do
    cur=$(st "$@")
    if [[ $cur != "$last" ]]; then
      echo " +$((SECONDS - start))s"
      echo "$cur"
      last=$cur
    fi
    sleep 5
  done
  echo " watched ${limit}s"
}

# linear <id> <n>: is each remote branch on top of the one below it?
linear() {
  local i below=main
  g fetch -q origin
  for ((i = 1; i <= $2; i++)); do
    if g merge-base --is-ancestor "origin/$below" "origin/$1-$i"; then
      echo "  $1-$i on top of $below: yes"
    else
      echo "  $1-$i on top of $below: NO"
    fi
    below=$1-$i
  done
}

# amerge <pr> [method]: asynchronous merge, then poll
amerge() {
  local out uuid
  out=$(gh api -i -X PUT "repos/$R/pulls/$1/merge-async" "${V[@]}" -f merge_method="${2:-squash}" 2>/dev/null)
  echo "  merge-async #$1 ${2:-squash} -> $(head -1 <<<"$out" | tr -d '\r') $(sed '1,/^\r*$/d' <<<"$out" | head -c 400)"
  uuid=$(sed '1,/^\r*$/d' <<<"$out" | jq -r '.details.uuid // empty' 2>/dev/null)
  [[ -n $uuid ]] || return 0
  sleep 15
  echo "  result: $(gh api "repos/$R/pulls/$1/merge-async/$uuid" "${V[@]}" | head -c 500)"
}

# log <ref> [n]: commits with author, committer, dates, signature and message
log() {
  g log -"${2:-1}" --format='  %h author=%an <%ae> %aI%n    committer=%cn <%ce> %cI%n    signed=%G? message=%s | %(trailers:key=Ralph-Loop-Ticket,separator=%x2C)%n    body=%b' "$1"
}
rawsig() { # ref: is there a gpgsig header, which kind, and GitHub's verdict
  echo "  $(g rev-parse --short "$1") header: $(g cat-file commit "$1" | grep -E '^gpgsig|BEGIN' | tr '\n' ' ')"
  gh api "repos/$R/commits/$(g rev-parse "$1")" --jq '"  github verified=\(.commit.verification.verified) reason=\(.commit.verification.reason)"'
}
```

`push.sh`:

```bash
#!/usr/bin/env bash
# Q1: push and force-push to the bottom branch of a 3-PR stack.
source "$(dirname "$0")/lib.sh"
chain p 3
api POST stacks "$(nums "${P[@]}")"
sleep 5
echo "== before"; st "${P[@]}"
echo "== plain push to p-1"
g switch -q p-1
commit p-1.txt p-1-more
g push -q origin p-1 2>/dev/null
watch 130 "${P[@]}"
linear p 3
echo "== merge top while not linear"
amerge "${P[3]}"
echo "== force-push p-1 (amend)"
g commit -q --amend -m "add p-1-amended"
g push -q -f origin p-1 2>/dev/null
watch 130 "${P[@]}"
linear p 3
amerge "${P[3]}"
st "${P[@]}"
```

(The force-push in `push.sh` only rewrote the newest commit, which the upper branches did not contain. `force.sh` rewrites the one they are built on.)

`rebase-api.sh`:

```bash
#!/usr/bin/env bash
# Q1 and Q4: can the API rebase a stack? Signed commits, other author, old date, trailers.
source "$(dirname "$0")/lib.sh"
who=(-S --author="other <other@example.invalid>" --date="2026-01-02T03:04:05Z")

chain s 3 "${who[@]}"
api POST stacks "$(nums "${P[@]}")"
# a second, signed commit on s-2, so a rebase has two to replay
g switch -q s-2
commit s-2.txt s-2-second "${who[@]}"
g push -q origin s-2 2>/dev/null
g switch -q s-3
g rebase -q -S s-2
g push -q -f origin s-3 2>/dev/null
# make s-2 non-linear: push to the bottom
g switch -q s-1
commit s-1.txt s-1-more "${who[@]}"
g push -q origin s-1 2>/dev/null
sleep 10
st "${P[@]}"
linear s 3
echo "== before"
log origin/s-2 2
rawsig origin/s-2

id=$(gh pr view "${P[2]}" -R $R --json id --jq .id)
echo "== GraphQL updatePullRequestBranch(REBASE) on the middle PR #${P[2]}"
gh api graphql -f id="$id" -f query='mutation($id:ID!){updatePullRequestBranch(input:{pullRequestId:$id,updateMethod:REBASE}){pullRequest{headRefOid}}}' 2>&1 | head -c 600
echo
watch 60 "${P[@]}"
linear s 3
log origin/s-2 2
rawsig origin/s-2

echo "== REST update-branch (merge) on the top PR #${P[3]}"
api PUT "pulls/${P[3]}/update-branch"
watch 60 "${P[@]}"
linear s 3
log origin/s-3 2
echo "signed stack PRs: ${P[*]}"
```

`rebase-api2.sh`:

```bash
#!/usr/bin/env bash
# Q1: does calling the mutation again, bottom up, finish the cascade?
# usage: rebase-api2.sh <top PR number of the signed stack>
source "$(dirname "$0")/lib.sh"
id=$(gh pr view "$1" -R $R --json id --jq .id)
gh api graphql -f id="$id" -f query='mutation($id:ID!){updatePullRequestBranch(input:{pullRequestId:$id,updateMethod:REBASE}){pullRequest{headRefOid}}}' --jq .data 2>/dev/null
sleep 10
st "$1"
linear s 3
g log --format='  %h signed=%G? %s' origin/main..origin/s-3
```

`restack.sh`:

```bash
#!/usr/bin/env bash
# Q1: after push.sh, what p-2 shows, a client-side cascade, and a conflict.
# usage: restack.sh <p-2 PR number> <p-3 PR number>
source "$(dirname "$0")/lib.sh"
g fetch -q origin
gh pr view "$1" -R $R --json commits,files --jq '"  p-2 PR shows commits=\([.commits[].messageHeadline]) files=\([.files[].path])"'
for i in 1 2 3; do g switch -qC "p-$i" "origin/p-$i"; done
# the old p-1 tip under p-2 is the parent of p-2's own commit
old=$(g rev-parse origin/p-2~1)
g switch -q p-3
g rebase -q --update-refs --onto origin/p-1 "$old" p-3
g push -q --atomic --force-with-lease origin p-2 p-3 2>/dev/null && echo "  atomic push ok"
sleep 12
st "$1" "$2"
linear p 3
gh pr view "$1" -R $R --json commits --jq '"  p-2 PR now shows commits=\([.commits[].messageHeadline])"'

echo "== push a change to p-1 that conflicts with p-2"
g switch -q p-1
commit p-2.txt from-p-1
g push -q origin p-1 2>/dev/null
watch 60 "$1" "$2"
```

`force.sh`:

```bash
#!/usr/bin/env bash
# Q1: (f) a force-push that rewrites the very commit the upper PRs are built on;
#     (t) a plain push, then the REBASE mutation bottom up with one commit per branch.
source "$(dirname "$0")/lib.sh"
show() { gh pr view "$1" -R $R --json commits,files --jq '"  #'"$1"' commits=\([.commits[].messageHeadline]) files=\([.files[].path])"'; }
rebase_pr() {
  local id
  id=$(gh pr view "$1" -R $R --json id --jq .id)
  echo "  REBASE #$1: $(gh api graphql -f id="$id" -f query='mutation($id:ID!){updatePullRequestBranch(input:{pullRequestId:$id,updateMethod:REBASE}){pullRequest{headRefOid}}}' 2>/dev/null)"
}

chain f 3
F=(- "${P[@]}") # F[1] is the bottom PR
api POST stacks "$(nums "${P[@]}")"
sleep 5
g switch -q f-1
printf 'rewritten\n' >"$PROBE/f-1.txt"
g add f-1.txt
g commit -q --amend -m "add f-1 rewritten"
g push -q -f origin f-1 2>/dev/null
echo "== force-push that rewrites f-1's only commit"
watch 130 "${F[@]:1}"
linear f 3
show "${F[1]}"
show "${F[2]}"
amerge "${F[3]}"
echo "== REBASE on f-2 after the rewrite"
rebase_pr "${F[2]}"
sleep 8
st "${F[@]:1}"

chain t 3
T=(- "${P[@]}")
api POST stacks "$(nums "${P[@]}")"
sleep 5
g switch -q t-1
commit t-1.txt t-1-more
g push -q origin t-1 2>/dev/null
sleep 10
echo "== one commit per branch: REBASE t-2 then t-3"
rebase_pr "${T[2]}"
sleep 10
rebase_pr "${T[3]}"
sleep 10
st "${T[@]:1}"
linear t 3
show "${T[2]}"
show "${T[3]}"
echo "f: ${F[*]:1}  t: ${T[*]:1}"
```

`cascade.sh`:

```bash
#!/usr/bin/env bash
# Q1: ask for the REBASE mutation on one PR after another, bottom up.
# usage: cascade.sh <PR number>...
source "$(dirname "$0")/lib.sh"
for n in "$@"; do
  id=$(gh pr view "$n" -R $R --json id --jq .id)
  echo "REBASE #$n: $(gh api graphql -f id="$id" -f query='mutation($id:ID!){updatePullRequestBranch(input:{pullRequestId:$id,updateMethod:REBASE}){pullRequest{headRefOid}}}' 2>/dev/null)"
  sleep 12
  st "$n"
  gh pr view "$n" -R $R --json commits --jq '"  commits=\([.commits[].messageHeadline])"'
done
```

`auto.sh`:

```bash
#!/usr/bin/env bash
# Q4: GitHub's automatic rebase after the bottom PR merges.
# (a) signed commits by another author with an old date, squash merge;
# (u) unsigned commits, rebase merge.
source "$(dirname "$0")/lib.sh"
other=(--author="other <other@example.invalid>" --date="2026-01-02T03:04:05Z")

one() { # id method [commit flags]
  local id=$1 method=$2
  shift 2
  chain "$id" 3 "$@"
  api POST stacks "$(nums "${P[@]}")"
  sleep 5
  echo "== before ($id)"
  g fetch -q origin
  log "origin/$id-2"
  rawsig "origin/$id-2"
  amerge "${P[1]}" "$method"
  watch 60 "${P[2]}" "${P[3]}"
  echo "== after ($id)"
  linear "$id" 3
  for b in "$id-2" "$id-3"; do
    log "origin/$b"
    rawsig "origin/$b"
  done
  echo "  -- on main:"
  log origin/main
  rawsig origin/main
}
one a squash -S "${other[@]}"
one u rebase "${other[@]}"
```

`rebm.sh`:

```bash
#!/usr/bin/env bash
# Does the automatic rebase run after a REBASE merge? Repeat it, then merge the next one.
source "$(dirname "$0")/lib.sh"
chain v 3
api POST stacks "$(nums "${P[@]}")"
sleep 5
amerge "${P[1]}" rebase
watch 130 "${P[2]}" "${P[3]}"
linear v 3
gh api "repos/$R/issues/${P[2]}/timeline" --jq '.[]|select(.event!="committed")|"  \(.event) \(.created_at)"' 2>/dev/null
echo "== merge the next one, not rebased"
amerge "${P[2]}" squash
watch 40 "${P[2]}" "${P[3]}"
linear v 3
```

`rebm2.sh`:

```bash
#!/usr/bin/env bash
# Rebase merge again with a 2-PR stack, then a 2-PR squash merge with unsigned commits.
source "$(dirname "$0")/lib.sh"
run() { # id n method
  chain "$1" "$2"
  api POST stacks "$(nums "${P[@]}")"
  sleep 5
  amerge "${P[1]}" "$3"
  watch 60 "${P[2]}"
  linear "$1" "$2"
  gh pr view "${P[2]}" -R $R --json commits,files --jq '"  commits=\([.commits[].messageHeadline]) files=\([.files[].path])"'
  gh api "repos/$R/issues/${P[2]}/timeline" --jq '.[]|select(.event!="committed")|"  \(.event) \(.created_at)"' 2>/dev/null
}
run w 2 rebase
run x 2 squash
```

`rebm3.sh`:

```bash
#!/usr/bin/env bash
# Rebase merge with TWO commits on the bottom branch, as in the ticket 01 run.
source "$(dirname "$0")/lib.sh"
chain y 2
g switch -q y-1
commit y-1.txt y-1-second
g push -q origin y-1 2>/dev/null
g switch -q y-2
g rebase -q y-1
g push -q -f origin y-2 2>/dev/null
sleep 3
api POST stacks "$(nums "${P[@]}")"
sleep 5
amerge "${P[1]}" rebase
watch 90 "${P[2]}"
gh pr view "${P[2]}" -R $R --json commits,files --jq '"  commits=\([.commits[].messageHeadline]) files=\([.files[].path])"'
gh api "repos/$R/issues/${P[2]}/timeline" --jq '.[]|select(.event!="committed")|"  \(.event) \(.created_at)"' 2>/dev/null
```

`states.sh`:

```bash
#!/usr/bin/env bash
# Q2 and Q3: create/add/unstack rules, draft and closed pull requests in a stack.
source "$(dirname "$0")/lib.sh"
gql_edit() { echo "  \$ gh pr edit $1 --base $2: $(gh pr edit "$1" -R $R --base "$2" 2>&1 | grep -v -e '^hint' -e '^ ' | head -3 | tr '\n' ' ')"; }
run() { echo "  \$ $*: $("$@" 2>&1 | grep -v -e '^hint' -e '^ ' | head -3 | tr '\n' ' ')"; }

echo "== create and add rules"
chain q 4
q1=${P[1]} q2=${P[2]} q3=${P[3]} q4=${P[4]}
api POST stacks "$(nums "$q1")"
api POST stacks "$(nums "$q1" "$q3")"
api POST stacks "$(nums "$q2" "$q1")"
api POST stacks "$(nums "$q1" "$q2")"
num=$(gh api "repos/$R/stacks?pull_request=$q1" "${V[@]}" --jq '.[0].number')
api POST "stacks/$num/add" "$(nums "$q4")"
api POST "stacks/$num/add" "$(nums "$q3")"
api POST stacks "$(nums "$q3" "$q4")"
api PATCH "pulls/$q2" '{"base":"main"}'
api DELETE "stacks/$num"
st "$q1" "$q2" "$q3" "$q4"
echo "== unstack"
api POST "stacks/$num/unstack"
st "$q1" "$q2" "$q3" "$q4"
api GET "stacks/$num"
gql_edit "$q3" main
gql_edit "$q3" q-2
echo "== a stack on top of a branch that is not main, then add again"
api POST stacks "$(nums "$q2" "$q3")"
st "$q2" "$q3"

echo "== draft bottom"
chain d 2
d1=${P[1]} d2=${P[2]}
run gh pr ready "$d1" -R $R --undo
api POST stacks "$(nums "$d1" "$d2")"
sleep 4
st "$d1" "$d2"
amerge "$d1"
amerge "$d2"
st "$d1" "$d2"
run gh pr ready "$d1" -R $R
run gh pr ready "$d2" -R $R --undo
echo "== bottom ready, top draft: merge bottom"
st "$d1" "$d2"
amerge "$d1"
watch 40 "$d1" "$d2"

echo "== closed bottom"
chain c 3
c1=${P[1]} c2=${P[2]} c3=${P[3]}
api POST stacks "$(nums "$c1" "$c2" "$c3")"
num=$(gh api "repos/$R/stacks?pull_request=$c1" "${V[@]}" --jq '.[0].number')
run gh pr close "$c1" -R $R
watch 60 "$c1" "$c2" "$c3"
linear c 3
amerge "$c2"
run gh pr reopen "$c1" -R $R
sleep 6
st "$c1" "$c2" "$c3"
run gh pr close "$c1" -R $R
api POST "stacks/$num/unstack"
st "$c1" "$c2" "$c3"
gql_edit "$c2" main
sleep 4
st "$c2"

echo "== closed middle"
chain e 3
e1=${P[1]} e2=${P[2]} e3=${P[3]}
api POST stacks "$(nums "$e1" "$e2" "$e3")"
run gh pr close "$e2" -R $R
sleep 5
amerge "$e3"
amerge "$e1"
watch 40 "$e1" "$e2" "$e3"

echo "== partly merged, then add, unstack, finish"
chain m 4
m1=${P[1]} m2=${P[2]} m3=${P[3]}
api POST stacks "$(nums "$m1" "$m2")"
num=$(gh api "repos/$R/stacks?pull_request=$m1" "${V[@]}" --jq '.[0].number')
amerge "$m1"
watch 30 "$m1" "$m2"
api POST "stacks/$num/add" "$(nums "$m3")"
st "$m1" "$m2" "$m3"
api POST "stacks/$num/unstack"
st "$m1" "$m2" "$m3"
api GET "stacks/$num"

echo "== a fully merged stack"
chain n 3
n1=${P[1]} n2=${P[2]} n3=${P[3]}
api POST stacks "$(nums "$n1" "$n2")"
num=$(gh api "repos/$R/stacks?pull_request=$n1" "${V[@]}" --jq '.[0].number')
amerge "$n2"
watch 30 "$n1" "$n2" "$n3"
api POST "stacks/$num/add" "$(nums "$n3")"
api GET "stacks/$num"
```
