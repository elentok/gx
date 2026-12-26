# Proof that a branch is on origin

Research for map ticket `gx:cleanup-ui/02`. Code at `main` `b15bdf02e`, git 2.98.0, measured
2026-12-26 on the `gx` bare repo (634 local branches, 206 branches on origin).

## Answer

Ask origin at press time, with one `git ls-remote --heads origin` for all branches. Offer the
delete only when all of these hold for branch `b` with tip `T`:

1. `ls-remote` exited 0. Any error or timeout means "not proven" for every branch.
2. Origin has `refs/heads/b` (the same name), and its sha is `T`, or it is a local object and `T` is
   its ancestor (checked with `git --no-replace-objects`). A missing object means fetch and check
   again, or keep the branch.
3. `b` is not the trunk, not under `ralph-loop/attic/`, and no worktree record holds it, prunable
   records included.

Then delete with `git branch -D b` and keep the old sha in the result.

Do not use `git branch -d` or the last fetched refs as the proof. Both say "yes" for a branch that
was already deleted on origin.

The proof is true at the moment of the check only. Someone can delete or force push the origin
branch later, and then nothing local holds the commits once git's cleanup removes them.

## Compare the three ways

| Way | What it proves | Time (600+ branches) | How it can be wrong |
| --- | --- | --- | --- |
| `ls-remote --heads origin` | What origin's branches point at now | 1.86 to 2.00 s for all heads, one call. Local check 0.02 s | Sha not local: ancestry cannot be checked. Origin changes after the check. |
| `fetch --prune`, then `refs/remotes/origin/*` | The same, as long as the refspec covers all heads and prune is on | 1.91 to 2.20 s for a no-op fetch. Local check 0.02 s | No prune, or a narrow refspec, keeps deleted branches. Writes refs and objects. |
| Last fetched refs alone | That the ref once held this sha, or that some local tool wrote it | 0.02 s with one call; 4.7 to 5.5 s with one `--contains` call per branch | Branch deleted on origin, force push, URL change, hand-written ref. |

Measured output:

```
time ls-remote --heads origin                                   1.960s
time one for-each-ref --merged <every live tip>                 0.017s
time for-each-ref --contains, one call per local branch         5.472s
git -C $P/gxcopy.git fetch -q --prune origin  ... 1.909 total
```

Throwaway repo results (script `proof.sh` below; "last-fetched" is
`for-each-ref --contains <tip> refs/remotes/origin`):

| Case | Last fetched says | `ls-remote` says |
| --- | --- | --- |
| Deleted on origin, no new fetch | on origin (wrong) | absent |
| Deleted on origin, `git fetch` without prune | on origin (wrong) | absent |
| Deleted on origin, `git fetch --prune` | absent | absent |
| Force pushed on origin, no new fetch | on origin (wrong) | other sha |
| `update-ref refs/remotes/origin/x` by hand | on origin (wrong) | absent |
| `origin` URL changed, no fetch | on origin (wrong) | absent |
| Narrow refspec, deleted on origin, `fetch --prune` | on origin (wrong) | absent |

Other ways to be wrong:

- **`git replace`**: `merge-base --is-ancestor` exits 0 for an unpushed commit through a replace ref,
  and 1 with `--no-replace-objects`.
- **Sha not local**: when origin moved ahead, `merge-base --is-ancestor b <live sha>` fails with
  `fatal: Not a valid commit name` (exit 128) until a fetch.
- **Absent is exit 0**: `ls-remote --heads origin refs/heads/nope` prints nothing and exits 0. An
  unreachable remote exits 128. Never read an error as "absent" or as "present".
- **Contained elsewhere**: ancestry against *any* live head also proves the commits are there now,
  but that branch can be merged and deleted, and reads by name stop working. In gx it adds 1 branch
  (198 against 197), so the same-name rule costs almost nothing.
- **Origin is a local folder**: then the "copy" is on the same disk. The rule does not know.

`git for-each-ref` with several `--merged` flags shows refs reachable from *any* of them
(git-for-each-ref manual, NOTES), so one command checks every branch against every head.

`fetch.prune` is `true` in the gx repo today, and its 206 tracking refs matched the 206 live heads
exactly (0 stale). That is a fact about today, not a guarantee: gx's `git.Fetch` passes no `--prune`
(`git/remote.go:67-70`).

## Today's numbers in gx

```
local branches                                                  634  (research 256, prototype 50)
merged into local main by ancestry                              223  (research 4, prototype 0)
not in main                                                     410  (research 252, prototype 50)
candidates (not in main, same name and tip on origin)           197  (research 196, prototype 0)
  of those, held by a worktree record                            34  (research 33, prototype 0)
  of those, held by a prunable record                            23  (research 23, prototype 0)
  of those, upstream is origin/<same name>                       64  (research 63, prototype 0)
prunable worktree records: 37
```

- No `prototype/*` branch (0 of 50) is on origin. The prototype skill commits to a throwaway branch
  and names no push (`skills/gx-prototype/SKILL.md:29`), so none of them qualifies.
- 34 of the 197 cannot be deleted until their worktree record goes (23 of them only need a prune).

## What gx already has

- **Live remote check**: `git.RemoteBranchTip` runs `ls-remote --heads <remote> refs/heads/<b>` and
  returns "" when absent (`git/remote.go:164-175`). Callers: `server/merge/rebaselist/rebaselist.go:82-89`
  (`onOrigin`, which first checks that `origin` exists), `server/merge/rebaseevents.go:195`,
  `server/merge/rebaseaction.go:306`. It asks one branch per call, so 200 branches would cost about
  200 x 1.9 s. Cleanup needs a new all-heads read.
- **Fetch**: `git.Fetch` (`git/remote.go:67`), `FixFetchConfig` (`git/remote.go:58`), `UpdateRemotes`
  (`git/remote.go:88`), `PruneAllRemotes` (`git/remote.go:199`). Server fetches are on demand only:
  `server/merge/prtrunk.go:147`, `server/merge/stashmerge.go:86`, `server/merge/rebaseevents.go:170`.
- **Fetch schedule**: none found. Searched every caller of `git.Fetch` and every `"fetch"` argument
  in `server`, `schedules`, `ralphloop`, `tickets`, `config`, `git` and `cmd`.
- **Push state**: `UpstreamBranch` (`git/branch.go:72`) and `WorktreeSyncStatus`
  (`git/status.go:64`) compare with local refs only, so they are "last fetched". The TUI shows it
  (`ui/worktrees/model_commands.go:29`). The Cleanup scan has no remote field.
- **Fetch config check**: `CheckFetchConfig` (`git/remote.go:27`) catches a wrong refspec, run by the
  TUI (`cmd/tui/ui.go:44`).
- **Delete**: `git.DeleteLocalBranch` (`git/branch.go:95-102`). The Cleanup write re-scans the row and
  deletes under the worktree lock (`server/cleanup/write.go:79-92`, `:146-184`). The merge check is
  local only (`cleanupscan/merged.go:30-71`). The new rule fits as a second proof next to
  `CheckMerged`, with `-D`.

## No remote, no network, password

Probe `net.py` (no controlling terminal unless stated):

| Case | Result |
| --- | --- |
| No remote named `origin` (`ls-remote`, `fetch`) | exit 128 in 0.02 s, `'origin' does not appear to be a git repository` |
| Name does not resolve (https, ssh), port closed | exit 128 in 0.05 s or less |
| Server accepts and never answers (http, ssh) | still running after 20 s, killed |
| Password asked, `GIT_TERMINAL_PROMPT=0` | exit 128, `terminal prompts disabled` |
| Same, with `GIT_ASKPASS` or `SSH_ASKPASS` set | **the askpass program is run** |
| Same, `GIT_ASKPASS=""` with `SSH_ASKPASS` and `core.askPass` set | no program run, exit 128 |
| Same, a credential helper configured | **the helper is run** |
| No `GIT_TERMINAL_PROMPT`, with a terminal | **waits for input** |

How gx handles it today:

- `git/internal/run/run.go:146-153` sets `GIT_TERMINAL_PROMPT=0`, and
  `GIT_SSH_COMMAND=ssh -o BatchMode=yes` when the variable is unset. `server/prflow/open.go:185-195`
  does the same for its push.
- **Gap**: `RemoteBranchTip` calls `Run(repo, nil, ...)` (`git/remote.go:167`). A nil env means the
  process env (`git/internal/run/run.go:67-70`), so neither setting applies. Do not reuse it as is.
- **Gap**: no gx git call has a timeout: `runCore` uses `exec.Command` with no context
  (`git/internal/run/run.go:68`). The press needs one.
- **Gap**: no call clears the askpass variables. Set `GIT_ASKPASS=""` for the check.
- Setting `GIT_SSH_COMMAND` overrides a repo's `core.sshCommand` (git-config manual). A repo that
  picks its key that way would fail the check, which is the safe direction.
- The TUI is the exception on purpose: it reads prompts from a PTY and asks the person
  (`ui/components/runner.go:271-297`).
- Not tested: an ssh agent that asks for approval in its own window, which `BatchMode` may not stop.

With no remote, no network or a refused login, show the branches as "cannot check origin" and offer
no delete.

## Delete flag and the way back

The flag is `-D`.

- `-d` checks the upstream, or `HEAD` when there is none (git-branch manual). Without an upstream it
  refused a pushed branch: `error: the branch 'd-noup' is not fully merged`. Only 64 of the 197
  candidates have the upstream set.
- `-d` is **not** a safety check: with a stale upstream ref it deleted a branch that origin no longer
  had (`Deleted branch d-stale (was c86b724)`, exit 0). By the same manual rule, an upstream that is
  a local branch would satisfy it with nothing on origin (not probed).
- `-D` refuses a branch that a worktree holds: live, folder gone (prunable), folder
  without `.git`, or mid-rebase with a detached HEAD
  (`error: cannot delete branch 'held' used by worktree at ...`).
- `git update-ref -d refs/heads/b <old sha>` refuses a branch that moved, but **has no worktree
  guard**: it deleted a checked-out branch and left that worktree without commits. It also leaves the
  `branch.<name>` config. Prefer `-D`. It prints `(was <sha>)`, so gx can compare with `T` and
  recreate the branch if they differ. `DeleteLocalBranch` drops that output today.

Way back after the delete:

- **The branch reflog is deleted with the branch** (git-branch manual; `logs/refs/heads/lost` was
  gone, and `git reflog show lost` failed).
- In a bare repo `core.logAllRefUpdates` defaults to false (git-config manual). A branch created from
  the bare root had no reflog; one created from a linked worktree had one. It does not matter after a
  delete, for the reason above.
- A `HEAD` reflog of a surviving worktree still names the commit, only if that worktree had it
  checked out. A removed worktree takes its `HEAD` reflog with it.
- After that the commit is unreachable. `git gc --prune=now` removed it in the probe. By default git
  keeps unreachable objects for 2 weeks (`gc.pruneExpire`, git-gc manual), which is a grace period,
  not a promise.
- The real way back is `git branch b origin/b`, plus the sha gx recorded while the object lasts.

## Readers of research and prototype branches

**No Go or `webui/src` code reads a local `research/*` or `prototype/*` branch.** `rg` for both
prefixes, outside tests, finds only comments and unrelated paths; `/prototype/<name>` in the skills
is a web route.

The readers are agents following skill text:

| Reader | Command or use | With only `origin/<branch>` |
| --- | --- | --- |
| `skills/gx-design/spec.md:45` | `git show <branch>:<path>` | fails |
| `skills/gx-design/ticket.md:16-17` | `git show <branch>:<path>` | fails |
| `skills/gx-research/SKILL.md:87` | `git show <branch>:<path>` | fails |
| `skills/gx-wayfinder/SKILL.md:137` | `git show <branch>:<path>` | fails |
| `skills/gx-to-tickets/mock-parts.md:18-25`, `writer.md:219` | prototype branch and commit for styling | the commit sha works; the bare branch name does not |
| `skills/gx-prototype/UI.md:141`, `skills/gx-design/SKILL.md:89` | bring the prototype branch up to date | `git worktree add <path> <branch>` recreates it |

Probe (`reads.sh`): `show research/x:f.md`, `rev-parse research/x` and `log research/x` all fail
(exit 128). `show origin/research/x:f.md` works. `git worktree add <path> research/x` recreates the
local branch and tracks origin.

The ticket store holds 69 `git show ...research|prototype/...` mentions and 68 distinct backticked
`research/` names, in old tickets that will not be rewritten. So the fix belongs in the reader rule:
"when `<branch>` does not resolve, use `origin/<branch>`" in the four skill files. Tests pin the
phrase `git show <branch>:<path> > <scratchpad file>` (`skills/skilltext/check_rules_test.go:390-397`,
`skills/skilltext/gx_design_rules_test.go:781`), so keep it and add the fallback beside it.

`origin/<branch>` exists only if a fetch wrote the tracking ref. It does for all 196 today.

## Recommendation for the design

- **Page list and menu count**: use the last fetched refs as a hint. They are instant and write
  nothing. Label them as not yet checked.
- **Press**: one `ls-remote` for all ticked branches, with `GIT_TERMINAL_PROMPT=0`,
  `GIT_ASKPASS=""`, ssh `BatchMode` and a timeout (10 s is plenty against 2 s measured). Then per
  branch: check the rule, `-D`, compare the printed sha.
- `ls-remote` over `fetch`: same network cost, writes nothing, and does not depend on the refspec or
  prune setting. Fetch only when a same-name head's sha is not local.
- Credential helpers still run. That is what makes private https remotes work, so keep them and let
  the timeout cover a helper that opens a window.

## Probe commands

`$P` is an empty scratch folder and `$REPO` the bare repo to measure. The four scripts go in `$P`.

```bash
bash $P/proof.sh $P/work
python3 -I $P/net.py $P/net
python3 -I $P/measure.py $REPO
bash $P/reads.sh $P/reads

# timing on the real repo (read only)
cd $REPO
time git ls-remote --heads origin >/dev/null        # run 3 times
time git ls-remote --heads origin refs/heads/main >/dev/null

# fetch timing in a throwaway copy
git clone -q --bare --no-hardlinks $REPO $P/gxcopy.git
git -C $P/gxcopy.git remote set-url origin <origin url of $REPO>
git -C $P/gxcopy.git config remote.origin.fetch '+refs/heads/*:refs/remotes/origin/*'
time git -C $P/gxcopy.git fetch -q --prune origin   # run 3 times

# ticket store mentions ($STORE = the gx ticket store)
cd $STORE
rg -o --no-filename 'git show [^ `]*(research|prototype)/[^ `]+' . | wc -l
rg -o --no-filename '`(research/[a-z0-9._/-]+)`' -r '$1' . | sort -u | wc -l
```

`proof.sh`:

```bash
#!/bin/bash
# Throwaway probe: how each "is it on origin" method can be wrong, and what
# `git branch -d/-D` and reflogs do in a bare repo with worktrees.
# Usage: proof.sh <empty work dir>
set -u
W="$1"
rm -rf "$W"
mkdir -p "$W"
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME=p GIT_AUTHOR_EMAIL=p@x GIT_COMMITTER_NAME=p GIT_COMMITTER_EMAIL=p@x
export GIT_TERMINAL_PROMPT=0

say() { printf '\n== %s\n' "$*"; }
run() {
  printf '$ %s\n' "$*"
  "$@" 2>&1
  printf '  [exit %s]\n' "$?"
}

git init -q --bare -b main "$W/origin.git"
git init -q -b main "$W/seed"
git -C "$W/seed" commit -q --allow-empty -m init
git -C "$W/seed" push -q "$W/origin.git" main
git clone -q --bare "$W/origin.git" "$W/local.git"
L="$W/local.git"
g() { git -C "$L" "$@"; }
g config remote.origin.fetch '+refs/heads/*:refs/remotes/origin/*'
g fetch -q origin
g worktree add -q "$W/wt-main" main
M="$W/wt-main"

# mk <branch> : a branch one commit past main, pushed to origin, no upstream.
mk() {
  git -C "$M" switch -q -c "$1" main
  git -C "$M" commit -q --allow-empty -m "$1"
  git -C "$M" push -q origin "$1"
  git -C "$M" switch -q main
}
# the three methods, for branch $1
methods() {
  local tip
  tip=$(g rev-parse "refs/heads/$1")
  printf '  last-fetched: contains=[%s]\n' "$(g for-each-ref --contains "$tip" --format='%(refname:short)' refs/remotes/origin | tr '\n' ' ')"
  printf '  ls-remote same name: [%s] local=%s\n' "$(g ls-remote --heads origin "refs/heads/$1" | cut -c1-8)" "${tip:0:8}"
}

say "1 branch deleted on origin, tracking ref left behind"
mk gone
git -C "$W/origin.git" update-ref -d refs/heads/gone
methods gone
say "1b plain fetch with fetch.prune unset keeps the stale ref"
run g fetch -q origin
methods gone
say "1c fetch --prune removes it"
run g fetch -q --prune origin
methods gone

say "2 force push on origin"
mk forced
git -C "$W/origin.git" update-ref refs/heads/forced refs/heads/main
methods forced
say "2b after a plain fetch (+ refspec)"
run g fetch -q origin
methods forced

say "3 remote-tracking ref written by hand (any local tool can do this)"
git -C "$M" switch -q -c fake main
git -C "$M" commit -q --allow-empty -m fake
git -C "$M" switch -q main
g update-ref refs/remotes/origin/fake refs/heads/fake
methods fake

say "4 origin URL changed, refs of the old server remain"
mk moved
git init -q --bare -b main "$W/other.git"
g remote set-url origin "$W/other.git"
methods moved
say "4b fetch --prune against the new URL"
run g fetch -q --prune origin
methods moved
g remote set-url origin "$W/origin.git"
g fetch -q --prune origin

say "5 refspec narrower than refs/heads/*: fetch --prune does not prune outside it"
mk narrow
git -C "$W/origin.git" update-ref -d refs/heads/narrow
g config remote.origin.fetch '+refs/heads/main:refs/remotes/origin/main'
run g fetch -q --prune origin
methods narrow
g config remote.origin.fetch '+refs/heads/*:refs/remotes/origin/*'
g fetch -q --prune origin

say "6 git replace can make an unpushed commit look contained"
mk rep
git -C "$M" switch -q rep
git -C "$M" commit -q --allow-empty -m "unpushed"
git -C "$M" switch -q main
onorigin=$(g rev-parse refs/remotes/origin/rep)
unpushed=$(g rev-parse refs/heads/rep)
fake_tip=$(g commit-tree -p "$unpushed" -m fake-descendant "$(g rev-parse "$unpushed^{tree}")")
g replace "$onorigin" "$fake_tip"
run g merge-base --is-ancestor "$unpushed" "$onorigin"
run g --no-replace-objects merge-base --is-ancestor "$unpushed" "$onorigin"
g replace -d "$onorigin"

say "7 live head whose object is not local (origin moved ahead)"
mk ahead
git clone -q "$W/origin.git" "$W/other-clone"
git -C "$W/other-clone" switch -q ahead
git -C "$W/other-clone" commit -q --allow-empty -m remote-only
git -C "$W/other-clone" push -q origin ahead
methods ahead
live=$(g ls-remote --heads origin refs/heads/ahead | cut -f1)
run g merge-base --is-ancestor refs/heads/ahead "$live"
say "7b after fetch"
g fetch -q origin
run g merge-base --is-ancestor refs/heads/ahead "$live"

say "8 ls-remote exit codes"
run g ls-remote --heads origin refs/heads/nope
run g ls-remote --exit-code --heads origin refs/heads/nope
run git -C "$L" ls-remote --heads "$W/does-not-exist.git"

say "8b many --merged flags are ORed: one command classifies all branches"
run git -C "$L" for-each-ref --merged "$(g rev-parse refs/remotes/origin/ahead)" --merged "$(g rev-parse refs/remotes/origin/rep)" --format='%(refname:short)' refs/heads

say "9 git branch -d / -D"
mk d-noup
run g branch -d d-noup
say "9b -d with upstream set, pushed, not in main"
mk d-up
g branch -q --set-upstream-to=origin/d-up d-up
run g branch -d d-up
say "9c -d with a STALE upstream ref: origin branch already deleted"
mk d-stale
g branch -q --set-upstream-to=origin/d-stale d-stale
git -C "$W/origin.git" update-ref -d refs/heads/d-stale
run g branch -d d-stale
run git -C "$W/origin.git" rev-parse --verify -q refs/heads/d-stale
say "9d checked out in a live worktree"
mk held
g worktree add -q "$W/wt-held" held
run g branch -D held
say "9e worktree folder gone (prunable record)"
rm -rf "$W/wt-held"
run g worktree list
run g branch -D held
run git -C "$W/wt-held" status
run g update-ref -d refs/heads/held "$(g rev-parse refs/heads/held)"
run g worktree list --porcelain
say "9f worktree folder exists but lost .git"
mk lostgit
g worktree add -q "$W/wt-lost" lostgit
rm "$W/wt-lost/.git"
run g branch -D lostgit
run g worktree list
say "9g detached by rebase in progress"
mk reb
g worktree add -q "$W/wt-reb" reb
GIT_SEQUENCE_EDITOR='sed -i.bak "1s/^pick/edit/"' git -C "$W/wt-reb" rebase -q -i --keep-empty main --force-rebase >/dev/null 2>&1
run git -C "$W/wt-reb" status -sb
run g branch -D reb
say "9h compare-and-delete: branch moved after the check"
mk cas
old=$(g rev-parse refs/heads/cas)
git -C "$M" switch -q cas
git -C "$M" commit -q --allow-empty -m new-work
git -C "$M" switch -q main
run g update-ref -d refs/heads/cas "$old"
run g rev-parse --verify refs/heads/cas
say "9i update-ref -d has no checked-out guard"
mk cas2
g worktree add -q "$W/wt-cas2" cas2
run g update-ref -d refs/heads/cas2 "$(g rev-parse refs/heads/cas2)"
run git -C "$W/wt-cas2" log -1
say "9j branch.<name> config after update-ref -d vs branch -D"
mk cfg1
mk cfg2
g branch -q --set-upstream-to=origin/cfg1 cfg1
g branch -q --set-upstream-to=origin/cfg2 cfg2
g update-ref -d refs/heads/cfg1 "$(g rev-parse refs/heads/cfg1)"
g branch -q -D cfg2
run g config --get-regexp '^branch\.cfg'

say "10 reflog"
run g config --get core.logallrefupdates
g branch nolog main
run ls "$L/logs/refs/heads/nolog"
git -C "$M" branch haslog main
run ls "$L/logs/refs/heads/haslog"
git -C "$M" switch -q -c lost main
git -C "$M" commit -q --allow-empty -m lost-work
git -C "$M" switch -q main
tip=$(g rev-parse refs/heads/lost)
run ls "$L/logs/refs/heads/lost"
run git -C "$M" branch -D lost
run ls "$L/logs/refs/heads/lost"
run g reflog show lost
printf 'HEAD reflog of the worktree still names it:\n'
git -C "$M" reflog | grep -m2 lost
run g cat-file -t "$tip"
say "10b a commit only a removed worktree touched"
g worktree add -q -b solo "$W/wt-solo" main
git -C "$W/wt-solo" commit -q --allow-empty -m solo-work
tip=$(g rev-parse refs/heads/solo)
g worktree remove "$W/wt-solo"
run g branch -D solo
printf 'fsck default:\n'
g fsck --unreachable 2>/dev/null | grep -c "$tip"
printf 'reflogs naming it:\n'
grep -rl "$tip" "$L/logs" "$L/worktrees" 2>/dev/null | wc -l
run g -c gc.pruneExpire=now gc -q
run g cat-file -t "$tip"
```

`net.py`:

```python
"""Throwaway probe: how git remote reads fail with no remote, no network, a
server that never answers and a server that asks for a password.
Usage: python3 -I net.py <empty work dir>
"""

import http.server
import os
import pty
import select
import shutil
import signal
import socket
import subprocess
import sys
import threading
import time

WORK = sys.argv[1]
LIMIT = 20


class Ask(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(401)
        self.send_header("WWW-Authenticate", 'Basic realm="p"')
        self.send_header("Content-Length", "0")
        self.end_headers()

    def log_message(self, *a):
        pass


def env(**extra):
    e = {
        "PATH": os.environ["PATH"],
        "HOME": WORK,
        "GIT_CONFIG_GLOBAL": "/dev/null",
        "GIT_CONFIG_NOSYSTEM": "1",
    }
    e.update(extra)
    return e


def run(label, args, e):
    start = time.monotonic()
    p = subprocess.Popen(
        ["git", "-C", WORK + "/r.git", *args],
        env=e,
        stdin=subprocess.DEVNULL,
        stdout=subprocess.PIPE,
        stderr=subprocess.STDOUT,
        start_new_session=True,  # no controlling terminal, as under a daemon
    )
    try:
        out, _ = p.communicate(timeout=LIMIT)
        code = p.returncode
    except subprocess.TimeoutExpired:
        os.killpg(p.pid, signal.SIGKILL)  # only the group this probe started
        out, _ = p.communicate()
        code = "still running after %ss, killed" % LIMIT
    last = " | ".join(out.decode(errors="replace").strip().splitlines()[:3])
    print("== %s\n   exit=%s time=%.2fs\n   %s" % (label, code, time.monotonic() - start, last))


def run_tty(label, args, e):
    """The same call with a controlling terminal, as under a server started from a shell."""
    start = time.monotonic()
    pid, fd = pty.fork()
    if pid == 0:
        os.execvpe("git", ["git", "-C", WORK + "/r.git", *args], e)
    out = b""
    while time.monotonic() - start < 8:
        if select.select([fd], [], [], 0.2)[0]:
            try:
                chunk = os.read(fd, 1024)
            except OSError:
                break
            if not chunk:
                break
            out += chunk
    done, status = os.waitpid(pid, os.WNOHANG)
    if not done:
        time.sleep(0.2)
        done, status = os.waitpid(pid, os.WNOHANG)
    if not done:
        os.kill(pid, signal.SIGKILL)
        os.waitpid(pid, 0)
        code = "waiting for input after 8s, killed"
    else:
        code = os.waitstatus_to_exitcode(status)
    print("== %s\n   exit=%s\n   %s" % (label, code, out.decode(errors="replace").strip().replace("\r\n", " | ")))


shutil.rmtree(WORK, ignore_errors=True)
os.makedirs(WORK)
subprocess.run(["git", "init", "-q", "--bare", WORK + "/r.git"], env=env(), check=True)

askpass = WORK + "/askpass.sh"
with open(askpass, "w") as f:
    f.write('#!/bin/sh\necho "askpass called: $1" >>"%s/askpass.log"\necho x\n' % WORK)
os.chmod(askpass, 0o755)

httpd = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Ask)
threading.Thread(target=httpd.serve_forever, daemon=True).start()
ask_url = "http://127.0.0.1:%d/x.git" % httpd.server_port

mute = socket.socket()
mute.bind(("127.0.0.1", 0))
mute.listen(16)  # accepted by the kernel, never answered
mute_port = mute.getsockname()[1]

quiet = env(GIT_TERMINAL_PROMPT="0", GIT_SSH_COMMAND="ssh -F /dev/null -o BatchMode=yes")
ls = ["ls-remote", "--heads"]

run("no remote named origin: ls-remote", [*ls, "origin"], quiet)
run("no remote named origin: fetch", ["fetch", "origin"], quiet)
run("no network, https name does not resolve", [*ls, "https://host.invalid/x.git"], quiet)
run("no network, ssh name does not resolve", [*ls, "git@host.invalid:x.git"], quiet)
run("ssh port closed", [*ls, "ssh://git@127.0.0.1:1/x.git"], quiet)
run("http server accepts, never answers", [*ls, "http://127.0.0.1:%d/x.git" % mute_port], quiet)
run("ssh server accepts, never answers", [*ls, "ssh://git@127.0.0.1:%d/x.git" % mute_port], quiet)
run("password asked, GIT_TERMINAL_PROMPT=0", [*ls, ask_url], quiet)
run("password asked, GIT_TERMINAL_PROMPT=0, GIT_ASKPASS set", [*ls, ask_url], dict(quiet, GIT_ASKPASS=askpass))
run("password asked, GIT_TERMINAL_PROMPT=0, SSH_ASKPASS set", [*ls, ask_url], dict(quiet, SSH_ASKPASS=askpass))
run(
    "password asked, GIT_ASKPASS empty, SSH_ASKPASS and core.askPass set",
    ["-c", "core.askPass=" + askpass, *ls, ask_url],
    dict(quiet, GIT_ASKPASS="", SSH_ASKPASS=askpass),
)
run(
    "password asked, GIT_TERMINAL_PROMPT=0, credential helper configured",
    ["-c", "credential.helper=!f() { echo helper called >>'%s/helper.log'; }; f" % WORK, *ls, ask_url],
    quiet,
)
run_tty("password asked, env without GIT_TERMINAL_PROMPT, with a terminal", [*ls, ask_url], env())
run_tty("password asked, GIT_TERMINAL_PROMPT=0, with a terminal", [*ls, ask_url], env(GIT_TERMINAL_PROMPT="0"))

for name in ("askpass.log", "helper.log"):
    path = WORK + "/" + name
    text = open(path).read().strip() if os.path.exists(path) else "(never written)"
    print("== %s\n   %s" % (name, text.replace("\n", " | ")))

httpd.shutdown()
mute.close()
```

`measure.py`:

```python
"""Read-only measurement of the three "on origin" methods on a real bare repo.
Runs only ls-remote, for-each-ref, cat-file, rev-list and worktree list.
Usage: python3 -I measure.py <bare repo>
"""

import subprocess
import sys
import time

REPO = sys.argv[1]


def git(*args, stdin=None):
    return subprocess.run(
        ["git", "--no-replace-objects", "-C", REPO, *args],
        input=stdin,
        capture_output=True,
        text=True,
        check=True,
    ).stdout


def timed(label, fn):
    start = time.monotonic()
    out = fn()
    print("time %-58s %.3fs" % (label, time.monotonic() - start))
    return out


def refs(prefix):
    out = git("for-each-ref", "--format=%(refname) %(objectname) %(symref)", prefix)
    pairs = (line.split(" ") for line in out.splitlines())
    return {name[len(prefix) :]: sha for name, sha, sym in pairs if not sym}


local = refs("refs/heads/")
tracking = refs("refs/remotes/origin/")
ls = timed("ls-remote --heads origin", lambda: git("ls-remote", "--heads", "origin"))
live = {name[len("refs/heads/") :]: sha for sha, name in (l.split("\t") for l in ls.splitlines())}

check = timed(
    "cat-file --batch-check of live tips",
    lambda: git("cat-file", "--batch-check", stdin="\n".join(live.values()) + "\n"),
)
missing = {l.split()[0] for l in check.splitlines() if l.endswith("missing")}


def merged_into(shas):
    args = ["for-each-ref", "--format=%(refname:short)"]
    for sha in sorted(set(shas)):
        args += ["--merged", sha]
    return set(git(*args, "refs/heads/").splitlines())


by_live = timed("one for-each-ref --merged <every live tip>", lambda: merged_into(set(live.values()) - missing))
by_tracking = timed("one for-each-ref --merged <every tracking tip>", lambda: merged_into(tracking.values()))
in_main = merged_into([local["main"]])
timed(
    "for-each-ref --contains, one call per local branch",
    lambda: [git("for-each-ref", "--count=1", "--contains", sha, "refs/remotes/origin/") for sha in local.values()],
)

exact = {b for b, sha in local.items() if live.get(b) == sha}
checked_out = {
    l[len("branch refs/heads/") :]
    for l in git("worktree", "list", "--porcelain").splitlines()
    if l.startswith("branch refs/heads/")
}


def show(label, names):
    research = sum(n.startswith("research/") for n in names)
    proto = sum(n.startswith("prototype/") for n in names)
    print("%-62s %4d  (research %d, prototype %d)" % (label, len(names), research, proto))


print()
show("local branches", set(local))
show("checked out in a worktree record", checked_out)
show("merged into local main by ancestry", in_main - {"main"})
show("not in main", set(local) - in_main)
show("not in main: same name on origin with same tip (live)", exact - in_main)
show("not in main: same name on origin (live), other tip", {b for b in set(local) - in_main if b in live and b not in exact})
show("not in main: contained in some live origin head", by_live - in_main)
show("not in main: contained in some tracking ref (last fetched)", by_tracking - in_main)
show("not in main: tracking says yes, live says no", by_tracking - by_live - in_main)
show("not in main: live says yes, tracking says no", by_live - by_tracking - in_main)
show("not in main: contained live, but same-name head is not equal", by_live - exact - in_main)
candidates = exact - in_main
records = []
for block in git("worktree", "list", "--porcelain").split("\n\n"):
    fields = dict((line.split(" ", 1) + [""])[:2] for line in block.splitlines())
    records.append(fields)
prunable = {f["branch"][len("refs/heads/") :] for f in records if "branch" in f and "prunable" in f}
upstream = dict(
    line.split(" ", 1)
    for line in git("for-each-ref", "--format=%(refname:lstrip=2) %(upstream:short)", "refs/heads/").splitlines()
)
show("candidates (not in main, same name and tip on origin)", candidates)
show("  of those, held by a worktree record", candidates & checked_out)
show("  of those, held by a prunable record", candidates & prunable)
show("  of those, upstream is origin/<same name>", {b for b in candidates if upstream[b] == "origin/" + b})
print("prunable worktree records:", sum("prunable" in f for f in records))
print("worktree records, the bare entry included:", sum("worktree" in f for f in records))

print()
print("live heads on origin:", len(live))
print("tracking refs under origin/ (HEAD left out):", len(tracking))
print("tracking refs with no live head:", len(set(tracking) - set(live)))
print("tracking refs whose sha differs from the live head:", sum(live.get(b, s) != s for b, s in tracking.items()))
print("live heads with no tracking ref:", len(set(live) - set(tracking)))
print("live tips whose object is not local:", len(missing))
```

`reads.sh`:

```bash
#!/bin/bash
# Throwaway probe: which reads of a branch name still work when only
# origin/<branch> is left. Usage: reads.sh <empty work dir>
set -u
W="$1"
rm -rf "$W"
mkdir -p "$W"
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME=p GIT_AUTHOR_EMAIL=p@x GIT_COMMITTER_NAME=p GIT_COMMITTER_EMAIL=p@x
run() {
  printf '$ %s\n' "$*"
  "$@" 2>&1
  printf '  [exit %s]\n' "$?"
}
git init -q -b main "$W/seed"
echo hi >"$W/seed/f.md"
git -C "$W/seed" add f.md
git -C "$W/seed" commit -qm init
git -C "$W/seed" branch research/x
git clone -q --bare "$W/seed" "$W/local.git"
g() { git -C "$W/local.git" "$@"; }
g config remote.origin.fetch '+refs/heads/*:refs/remotes/origin/*'
g fetch -q origin
g branch -q -D research/x
run git -C "$W/local.git" show research/x:f.md
run git -C "$W/local.git" rev-parse --verify research/x
run git -C "$W/local.git" log -1 --format=%s research/x
run git -C "$W/local.git" show origin/research/x:f.md
run git -C "$W/local.git" worktree add "$W/wt" research/x
run git -C "$W/local.git" branch --list 'research/*'
```
