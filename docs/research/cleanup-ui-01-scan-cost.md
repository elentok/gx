# Cost and failures of a scan over every project

Ticket: `gx:cleanup-ui/01`. Measured 2026-12-26 on the real repos, read only, on a busy
Mac (load average 4 to 6), git 2.98.0, gx code at `b15bdf02e`. Other sessions were
working, so counts moved by a few during the run.

## Short answer

- A scan of `gx` takes **6 min 47 s** once the broken rows are skipped. All 11 registered
  projects together take **6 min 51 s**. The other 9 that scan take under 1 s each.
- **90% of the `gx` time is the patch-id checks** (368 s of 407 s). The main cost is one
  `git log -p <base>..main` per unmerged branch (273 s).
- The same facts can be read once per repo in about **12 to 15 s** cold, and a commit-id
  cache makes a repeat scan far cheaper still.
- One broken worktree fails the whole scan. `scratch` fails because it has no git repo.
- No file watch covers git repos. Events cover sessions, tickets and merges; branch
  changes made outside gx need a stat-based stamp or a slow timer.

## What fails the whole scan

`ScanIn` (`cleanupscan/scan.go:179`) returns the first error it sees. `Report`
(`server/cleanup/cleanup.go:118`) does the same, so `/v1/cleanup` answers 500.

| Call | Where | Fails when |
| --- | --- | --- |
| `worktreeDirty` for a branch, through `isActiveWork` and again directly | `cleanupscan/worktrees.go:241`, `:185`, `:260` | the worktree folder is gone, or has no `.git` |
| `worktreeDirty` for a detached worktree | `cleanupscan/worktrees.go:142` (`classifyDetached`) | same. It has no "branch vanished" tolerance at all |
| `classifyBranches` | `cleanupscan/worktrees.go:160` | any error on a branch that still exists. Only a vanished branch is skipped (`:165`) |
| `openScan` | `cleanupscan/scan.go:135` | the folder is not a git repo, or the trunk cannot be resolved |
| `git.IdentifyDir` | `cleanupscan/scan.go:180` | not a git repo |
| `scanEpic` | `cleanupscan/scan.go:227` | `git branch --all` or the ancestry check errors |
| `ProjectRepoRoot` returns `""` | `server/cleanup/cleanup.go:104-115`, `tickets/ticketgit/trunk.go:133` | the project has no usable repo: "project has no repo" |
| `RetroBlock`, `liveSessionIn` | `server/cleanup/cleanup.go:136`, `:153` | their reads error (not seen) |

The write routes share the fault: `ScanWorktree` (`cleanupscan/scan.go:108`) reaches the
same `worktreeDirty`, so a press on a broken row also answers 500.

### Today, per project

`gx server cleanup --project <p> --json`:

| Project | Result |
| --- | --- |
| `gx` | 500, `git --no-optional-locks status --porcelain=v1 failed (exit 128): fatal: not a git repository (or any of the parent directories): .git` |
| `telegram-downloader` | 500, `status --porcelain=v1: chdir .../scratchpad/proto: no such file or directory` |
| `scratch` | 500, `project "scratch" has no repo` |
| the other 8 | 200 |

`scratch` cause: its `project.json` has `"vcs": "none"` and `repo` is a plain folder.
`ProjectRepoRoot` calls `git.FindRepo`, which fails, so it returns `""`. The all-projects
list must skip `vcs: none` projects (`ticketgit.PlainFolder` tells them apart).

The store also holds 3 folders with no `project.json`
(`orchestrator-daemon-*`). They answer 404 `unknown-project` and are not projects.

### How git reports each state, without `git status`

From `git worktree list --porcelain` in a throwaway repo (`wtstates.sh` below):

| State | Porcelain output | `git status` in the folder |
| --- | --- | --- |
| folder gone | `prunable gitdir file points to non-existent location` | cannot change to the folder |
| folder without `.git` | the same `prunable` line | exit 128, `not a git repository` |
| folder without `.git`, **inside another checkout** | the same `prunable` line | **exit 0: silently reports the parent's status** |
| folder gone, record locked | `locked`, **no** `prunable` line | fails |
| detached HEAD | `detached`, no `branch` line | works if the folder is whole |
| `.git` file points to a wrong place | **no flag at all** | exit 128, `gitfile does not point to a valid repository` |

So a scan needs three rules: skip `status` for `prunable` records; also stat
`<path>/.git` (covers the locked case); and turn any other `status` error into a
per-row "cannot read" state instead of failing the scan.

gx's parser drops the `prunable` line today: `parseWorktreePorcelain`
(`git/worktree.go:35-73`) reads `locked`, `detached` and `bare` only, and `Worktree`
(`git/worktree.go:15-23`) has no prunable field.

### Deleting a branch held by a broken record

From `wtdelete.sh` below:

- `git branch -d` refuses: `cannot delete branch ... used by worktree at ...`.
- `git worktree remove` works when the folder is gone.
- `git worktree remove` fails when the folder exists without `.git`:
  `validation failed, cannot remove working tree`. Only `git worktree prune` clears it.
  It leaves the folder on disk, and it prunes every prunable record of the repo at once.

In `gx`, 35 of the 37 prunable records hold a branch and 2 are detached.

### State of the real repos

`states.sh` output for the repos that have broken records:

```text
gx: records=199 bare=1 detached=10 locked=0 prunable=37 folder_gone=0 (not_prunable=0) no_dotgit=37 (not_prunable=0) local_branches=634
telegram-downloader: records=2 bare=0 detached=0 locked=0 prunable=1 folder_gone=1 (not_prunable=0) no_dotgit=0 (not_prunable=0) local_branches=8
```

`records` counts porcelain entries (the bare root included for `gx`). The other 8 repos
have no broken record.

## Scan time

Method: `cleanupscan.ScanIn` called from a probe program, with `worktreeDirty` patched to
return clean when `<path>/.git` is missing, and every git child timed. It does not include
the server's extra work (Retro check, session list, `du`).

```text
gx: total=6m47.099s epics=82 rows=642 with_path=196 proven_merged=240
all projects: 6m51.041s
```

Other projects (first full pass):

```text
blf: total=924ms   calendar: total=783ms   coloring: total=380ms   dfl: total=56ms
dotfiles: total=61ms
gx-website: total=667ms   newsletter: total=200ms   scratchpad: total=31ms   telegram-downloader: total=803ms
```

### `gx` split by step

| Step | git calls (count, summed time) | Time |
| --- | --- | --- |
| patch-id checks | `log -p` 399 / 273.2 s, `patch-id` 798 / 65.0 s, `cherry` 415 / 26.1 s, `diff` 399 / 3.8 s | **368 s** |
| ancestry | `merge-base --is-ancestor` 1054 / 9.1 s, `merge-base` 416 / 3.5 s, `rev-list --count` 399 / 3.6 s | 16 s |
| status | `status` 296 / 11.5 s | 12 s |
| tip date | `log -1` 643 / 6.2 s | 6 s |
| branch list | `branch --all` 61 / 1.6 s, `branch --list` 37 / 0.9 s, `worktree list` 1 / 34 ms | 3 s |
| epic load | cold, separate run: 86 active in 285 ms, 648 archived in 317 ms | 0.6 s |

The probe printed `not in git 2.375s`, which holds the epic load and Go work.

The scan is serial: one branch at a time.

### What the server adds on top

- `liveSessionIn` (`server/cleanup/write.go:130`) lists **every session once per row with
  a path** (`cleanup.go:153`): about 196 lists per `gx` scan. One `gx agents list --json`
  takes 35 to 40 ms for 247 sessions (CLI round trip, not the in-process cost, which I
  did not measure).
- `Report` starts one `du` goroutine per uncached worktree with no limit
  (`cleanup.go:167`). Each finished one publishes `cleanup-size-changed`
  (`cleanup.go:248`).
- The page refetches on **every** server event, 500 ms debounced
  (`webui/src/cleanup/cleanup.ts:53-58` through `webui/src/useFetched.ts:104`,
  `webui/src/refetch.ts`). Each refetch is a full scan with no cache and no
  single-flight. For `gx` this would pile up scans. This follows from the code; I could
  not watch it, because the `gx` page does not load.

## Repeated work and caching

Measured in the `gx` repo (`candidates.sh`). The repo had 634 local branches: 222 merged by
ancestry, 412 not, with 1500 unmerged commits and 153 distinct merge bases.

| Today | Once per repo | Measured |
| --- | --- | --- |
| `log -1` per branch: 643 calls, 6.2 s | one `for-each-ref` with tip, date and `%(worktreepath)` | 87 ms |
| `merge-base --is-ancestor`: 1054 calls, 9.1 s | `for-each-ref --merged=main` | 14 ms |
| `branch --all` per epic without `merged_at` plus two more: 61 calls, 1.6 s (`scan.go:250`) | one branch list, passed down | under 0.1 s |
| `branch --list` for each epic baseline check: 37 calls, 0.9 s (`merged.go:40`) | look up in that list | 0 |
| `status` twice for a worktree that is not recent: 296 calls, 11.5 s (`worktrees.go:180` and `:185`) | once per worktree (159 live) | 6.2 s serial, **3.0 s** 8 at a time |
| `log -p base..main` per unmerged branch: 399 calls, 273 s | patch ids of main since the oldest base, once (8545 commits) | **2.2 s** |
| `cherry` per branch: 415 calls, 26 s | patch ids of all unmerged commits, once | **0.4 s** |
| `diff` + `patch-id` for squash checks, about 69 s with `patch-id` | still one per unmerged branch (merge-base + diff + patch-id) | 6.5 s |
| `merge-base` per branch | still one per unmerged branch | 2.7 s |

The new steps add up to about 12 s serial for the merge checks, plus 3 s for status.

Cautions for the once-per-repo patch-id version:

- A branch may only match commits in **its own** `base..main`, not the whole set. Keep the
  commit id next to each patch id and check the range.
- Epic branches are a second baseline (`merged.go:39-44`), so they need their own set.
- I timed the git commands only. I did **not** check that the new method proves the same
  240 branches as today's. The build needs a test for that.

Cache by commit id:

- A commit's patch id never changes. A branch's squash patch id depends only on
  `(merge base, tip)`.
- A "merged" verdict stays true while the tip is unchanged and trunk only moves forward.
- A "not merged" verdict only needs the new trunk commits checked. At the measured rate
  (8520 ids in 2.2 s) that is well under 1 ms per new commit.
- So a repeat scan with nothing new needs about the `for-each-ref` calls (0.1 s) and
  `status` (3 s). This is an estimate from the rows above, not a measurement.
- `status` cannot be cached by commit id. It reads the working folder.

A menu count of safe items needs no `du` and no size cache.

## Change signals

### Events that exist

All go through `broker.Publish` (`server/broker/broker.go`). Events are not persisted: a
restart starts over, so a cached count must be rebuilt at start.

| Change | Event | Where |
| --- | --- | --- |
| session exits | `session-changed` | `server/sessions/sessionwatch.go:101-112` (`recordExit`) saves through `UpdateSessionMeta`, published at `server/sessions/sessions.go:839` |
| session created, removed | `session-changed` | `server/sessions/sessions.go:201`, `:763` |
| session goes idle or working | `session-changed` | `server/sessions/sessions.go:839`, `server/sessions/sessionwatch.go:285` |
| sessions archived with a workspace or epic | `session-changed`, `workspaces-changed` | `server/archive/archive.go:504`, `:534` |
| ticket done | `ticket-done` | `server/sched/run.go:809`, `server/merge/latefinish.go:273`, `server/merge/mergerecover.go:116`, `server/recovery/verbs.go:271` |
| epic merged | `root-completed` | `server/merge/epicmerge_root.go:297`, `server/merge/handmerged.go:165`, `server/merge/prtrunk.go:87` |
| ticket file changed (also `merged_at` stamps) | `ticket-changed` | `server/index/index.go:221-224` |
| disk size landed | `cleanup-size-changed` | `server/cleanup/cleanup.go:248` |

`root-completed` fires only when `d.completed()` is true
(`epicmerge_root.go:296`). A hand merge of a branch that gx does not track fires nothing.

A cleanup write calls `Invalidate` (`server/cleanup/write.go:86`), which drops sizes only
and publishes nothing.

### File watches

- The ticket store is watched (`server/index/watch.go:50`, FSEvents on macOS,
  `storewatch_darwin.go`), with a 15 s backstop poll. It covers tickets, not repos.
- The other watches cover settings, chat preview logs and migration failures. **None
  watches a git repo, a worktree folder or a ref.**

### Branch changes

- `ticketgit.RefsStamp(repo)` (`tickets/ticketgit/trunk_cache.go:104`) is the ready tool.
  It stats `packed-refs`, `HEAD`, `origin/HEAD` and each folder under `refs/heads` (10 in
  `gx`), with no git process. `server/merge/epicmerge.go:231` already caches on it.
- It catches local branches that are created, moved or deleted.
- It does **not** catch: a worktree added or removed without a branch change, files edited
  in a worktree, or `refs/remotes/origin/*` moving (needed for the "copy on origin"
  check). Those need extra paths in the stamp (`worktrees/`, the origin ref folders) or a
  check at read time.

### Time itself

Two rules change with no event: a chat becomes "quiet for 7 days"
(`status_changed_at`, `server/wire/sessiontypes.go:109`), and a branch stops being
"active" 48 hours after its tip (`cleanupscan/worktrees.go:18`). Both can be worked out
at read time from cached timestamps, so the cache holds times, not verdicts.

### Suggested shape (a suggestion, not a finding)

Keep one cached scan per repo on the server. Rebuild it in the background, one at a time,
on `root-completed`, `ticket-done`, a write, or a changed stamp. Check the stamp when the
count is read (menu open or page load), so no short timer is needed. Apply the session
and age rules at read time.

## Probe commands

All read only on real repos. `$S` is a scratch folder, `$WT` a throwaway worktree of this
repo.

```bash
S=<scratch folder>
WT=<throwaway worktree of the gx repo>
P=(blf calendar coloring dfl dotfiles gx gx-website newsletter scratch scratchpad telegram-downloader)  # zsh array

for p in $P; do gx server cleanup --project $p --json; done
bash $S/states.sh
bash $S/wtstates.sh   # with TMPDIR=$S
bash $S/wtdelete.sh   # with TMPDIR=$S
bash $S/candidates.sh
gx agents list --json

# Scan timing: apply the patch and add the files below in $WT, then
cd $WT && go build -o $S/zzprobe.bin ./zzprobe
cd $S && ./zzprobe.bin load $P && ./zzprobe.bin scan $P
```

A second `scan` pass was started and stopped on purpose once it reached `gx`.

### Probe patch

`git/internal/run/trace_probe.go`:

```go
package run

// Trace, when set, is called before each git child; its result runs after it.
var Trace func(args []string) func()
```

`git/trace_probe.go`:

```go
package git

import "github.com/elentok/gx/git/internal/run"

// SetTrace installs the probe's git timer.
func SetTrace(f func(args []string) func()) { run.Trace = f }
```

In `git/internal/run/run.go`, before `return cmd.Run()` in `runCore`:

```go
if Trace != nil {
	defer Trace(args)()
}
```

In `cleanupscan/worktrees.go`, import `os` and add to `worktreeDirty` after the empty-path
check:

```go
if _, err := os.Stat(path + "/.git"); err != nil {
	return false, nil // probe patch: skip broken rows
}
```

### zzprobe/main.go

```go
// Command zzprobe times cleanupscan.ScanIn per git subcommand. Read only.
package main

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/elentok/gx/cleanupscan"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketgit"
)

type stat struct {
	n int
	d time.Duration
}

var (
	mu    sync.Mutex
	stats = map[string]*stat{}
)

func step(args []string) string {
	a := strings.Join(args, " ")
	for _, p := range []string{
		"branch --all", "branch --list", "worktree list", "--no-optional-locks status",
		"merge-base --is-ancestor", "merge-base", "cherry", "patch-id", "log -p", "log -1", "rev-list --count", "diff", "ls-files",
	} {
		if strings.HasPrefix(a, p) {
			return p
		}
	}
	return "other: " + args[0]
}

func main() {
	store := os.Getenv("HOME") + "/.local/share/gx/tickets"
	mode, projects := os.Args[1], os.Args[2:]
	git.SetTrace(func(args []string) func() {
		start := time.Now()
		return func() {
			mu.Lock()
			defer mu.Unlock()
			k := step(args)
			if stats[k] == nil {
				stats[k] = &stat{}
			}
			stats[k].n++
			stats[k].d += time.Since(start)
		}
	})
	all := time.Now()
	for _, p := range projects {
		repo := ticketgit.ProjectRepoRoot(store, p)
		if repo == "" {
			fmt.Printf("%s: no repo\n", p)
			continue
		}
		dir, err := tickets.ProjectDirByName(store, p)
		if err != nil {
			fmt.Printf("%s: %v\n", p, err)
			continue
		}
		stats = map[string]*stat{}
		start := time.Now()
		if mode == "load" {
			active, err := tickets.Load(dir)
			a := time.Since(start)
			archived, err2 := tickets.LoadArchived(dir)
			fmt.Printf("%s: load active=%d in %v, archived=%d in %v (%v %v)\n", p, len(active), a.Round(time.Millisecond), len(archived), (time.Since(start) - a).Round(time.Millisecond), err, err2)
			continue
		}
		res, err := cleanupscan.ScanIn(store, repo)
		total := time.Since(start)
		if err != nil {
			fmt.Printf("%s: FAIL after %v: %v\n", p, total.Round(time.Millisecond), err)
			continue
		}
		withPath, merged := 0, 0
		for _, w := range res.Worktrees {
			if w.Path != "" {
				withPath++
			}
			if w.DeleteMode != "" {
				merged++
			}
		}
		fmt.Printf("%s: total=%v epics=%d rows=%d with_path=%d proven_merged=%d\n", p, total.Round(time.Millisecond), len(res.Epics), len(res.Worktrees), withPath, merged)
		keys := []string{}
		var sum time.Duration
		for k := range stats {
			keys = append(keys, k)
			sum += stats[k].d
		}
		sort.Slice(keys, func(i, j int) bool { return stats[keys[i]].d > stats[keys[j]].d })
		for _, k := range keys {
			fmt.Printf("    %-28s n=%-5d %v\n", k, stats[k].n, stats[k].d.Round(time.Millisecond))
		}
		fmt.Printf("    %-28s %v\n", "not in git", (total - sum).Round(time.Millisecond))
	}
	fmt.Printf("all projects: %v\n", time.Since(all).Round(time.Millisecond))
}
```

### states.sh

```bash
#!/usr/bin/env bash
# Read only: classify every worktree record and count branches per repo.
store=$HOME/.local/share/gx/tickets
for f in "$store"/*/project.json; do
  p=$(basename "$(dirname "$f")")
  repo=$(jq -r .repo "$f")
  if ! git -C "$repo" rev-parse --git-dir >/dev/null 2>&1; then
    echo "$p: not a git repo"
    continue
  fi
  total=0 bare=0 det=0 prunable=0 gone=0 nogit=0 locked=0 gone_np=0 nogit_np=0
  path="" isbare=0 isdet=0 isprun=0 islock=0
  while IFS= read -r line; do
    case "$line" in
      "worktree "*) path=${line#worktree } ;;
      bare) isbare=1 ;;
      detached) isdet=1 ;;
      prunable*) isprun=1 ;;
      locked*) islock=1 ;;
      "")
        [[ -z $path ]] && continue
        total=$((total + 1))
        bare=$((bare + isbare))
        det=$((det + isdet))
        prunable=$((prunable + isprun))
        locked=$((locked + islock))
        if ((!isbare)); then
          if [[ ! -e $path ]]; then
            gone=$((gone + 1))
            ((isprun)) || gone_np=$((gone_np + 1))
          elif [[ ! -e $path/.git ]]; then
            nogit=$((nogit + 1))
            ((isprun)) || nogit_np=$((nogit_np + 1))
          fi
        fi
        isbare=0 isdet=0 isprun=0 islock=0 path=""
        ;;
    esac
  done < <(
    git -C "$repo" worktree list --porcelain
    echo
  )
  local_b=$(git -C "$repo" for-each-ref --format='x' refs/heads | wc -l)
  echo "$p: records=$total bare=$bare detached=$det locked=$locked prunable=$prunable folder_gone=$gone (not_prunable=$gone_np) no_dotgit=$nogit (not_prunable=$nogit_np) local_branches=$local_b"
done
```

### wtstates.sh

```bash
#!/usr/bin/env bash
# Throwaway repo: how `git worktree list` reports each broken state.
set -u
D=$(mktemp -d)
git init -q -b main "$D/repo"
cd "$D/repo" || exit 1
git -c user.name=p -c user.email=p@p -c commit.gpgsign=false commit -q --allow-empty -m init
for n in gone nodotgit locked-gone detached badgitfile nested; do
  if [[ $n == detached ]]; then
    git worktree add -q --detach "$D/$n"
  elif [[ $n == nested ]]; then
    git worktree add -q -b "$n" "$D/repo/inner/$n"
  else
    git worktree add -q -b "$n" "$D/$n"
  fi
done
git worktree lock "$D/locked-gone"
rm -rf "$D/gone" "$D/locked-gone"
rm "$D/nodotgit/.git" "$D/repo/inner/nested/.git"
echo "gitdir: /nowhere" >"$D/badgitfile/.git"
git worktree list --porcelain | sed "s|$D|\$D|g; s|/private\$D|\$D|g"
for n in "$D/nodotgit" "$D/badgitfile" "$D/repo/inner/nested" "$D/gone"; do
  echo "== status in ${n#"$D"/}"
  git -C "$n" --no-optional-locks status --porcelain=v1 2>&1 | head -3
  echo "exit ${PIPESTATUS[0]}"
done
rm -rf "$D"
```

### wtdelete.sh

```bash
#!/usr/bin/env bash
# Throwaway repo: what git allows on a branch held by a broken worktree record.
D=$(mktemp -d)
git init -q -b main "$D/repo"
cd "$D/repo" || exit 1
git -c user.name=p -c user.email=p@p -c commit.gpgsign=false commit -q --allow-empty -m init
for n in gone nodotgit; do git worktree add -q -b "$n" "$D/$n"; done
rm -rf "$D/gone"
rm "$D/nodotgit/.git"
for n in gone nodotgit; do
  echo "== branch -d $n"
  git branch -d "$n" 2>&1
  echo "== worktree remove $n"
  git worktree remove "$D/$n" 2>&1
  echo "exit $?"
done
echo "== after"
git worktree list --porcelain | rg -c '^worktree '
echo "nodotgit folder still there: $([[ -d $D/nodotgit ]] && echo yes || echo no)"
git worktree prune -v 2>&1
git branch -d gone nodotgit 2>&1
rm -rf "$D"
```

### candidates.sh

The `squash` loop printed one `ambiguous argument ''` error: one branch has no merge base.

```bash
#!/usr/bin/env bash
# Read only: time once-per-repo replacements for the per-branch git calls in gx.
set -u
G=<the gx bare repo>
W=$(mktemp -d)
trap 'rm -rf "$W"' EXIT
g() { git -C "$G" --no-optional-locks "$@"; }
t() { # label, command...
  local label=$1 s e
  shift
  s=$(gdate +%s%N)
  "$@"
  e=$(gdate +%s%N)
  echo "$label: $(((e - s) / 1000000)) ms"
}

tips() { g for-each-ref --format='%(refname:short) %(objectname) %(committerdate:iso8601) %(worktreepath)' refs/heads >"$W/tips"; }
t "for-each-ref tips+dates+worktreepath" tips
merged() { g for-each-ref --merged=main --format='%(refname:short)' refs/heads >"$W/merged"; }
t "for-each-ref --merged=main" merged
g for-each-ref --no-merged=main --format='%(refname:short)' refs/heads >"$W/unmerged"
echo "branches=$(wc -l <"$W/tips") merged=$(wc -l <"$W/merged") unmerged=$(wc -l <"$W/unmerged")"

bases() { while read -r b; do g merge-base "$b" main; done <"$W/unmerged" >"$W/bases"; }
t "merge-base per unmerged branch" bases
sort -u "$W/bases" >"$W/ubases"
echo "distinct merge bases=$(wc -l <"$W/ubases")"
oldest=$(g merge-base --octopus $(cat "$W/ubases"))
echo "commits from oldest base to main=$(g rev-list --count "$oldest"..main)"

mainids() { g log -p --format=%H "$oldest"..main | g patch-id --stable >"$W/mainids"; }
t "patch ids of main since oldest base, once" mainids
echo "main patch ids=$(wc -l <"$W/mainids")"
branchids() { g log -p --format=%H --branches --not main | g patch-id --stable >"$W/branchids"; }
t "patch ids of every unmerged commit, once" branchids
echo "unmerged commits=$(g rev-list --count --branches --not main) patch ids=$(wc -l <"$W/branchids")"
squash() { while read -r b; do g diff "$(g merge-base "$b" main)" "$b" | g patch-id --stable; done <"$W/unmerged" >"$W/squash"; }
t "squash patch id per unmerged branch (merge-base+diff+patch-id)" squash

deep() { while read -r base; do g rev-list --count "$base"..main; done <"$W/ubases" | sort -n | awk '{a[NR]=$1} END {print "commits base..main: median="a[int(NR/2)]" max="a[NR]}'; }
deep

awk 'NF>=5 {print $5}' "$W/tips" >"$W/paths"
g worktree list --porcelain | awk '/^worktree /{print $2}' >"$W/allwt"
while read -r p; do [[ -e $p/.git ]] && echo "$p"; done <"$W/allwt" >"$W/live"
echo "worktrees with .git=$(wc -l <"$W/live")"
serial() { while read -r p; do git -C "$p" --no-optional-locks status --porcelain=v1 >/dev/null; done <"$W/live"; }
par() { xargs -P8 -I{} git -C {} --no-optional-locks status --porcelain=v1 <"$W/live" >/dev/null; }
t "status once per worktree, serial" serial
t "status once per worktree, 8 at a time" par
```
