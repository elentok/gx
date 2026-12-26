# Does a faster merge check prove the same branches

Ticket: `gx:cleanup-ui/07`. Measured 2026-12-26 on the real repos, read only, git 2.98.0,
gx code at `b15bdf02e`. The Mac was very busy (load average 17 to 29, other sessions
building and testing), so times are on the high side and counts moved by a few between
runs. Earlier findings: `docs/research/cleanup-ui-01-scan-cost.md` on branch
`research/cleanup-ui-01-scan-cost`.

## Short answer

- **Yes on the real repos.** Every non-trunk branch of the 10 projects with a repo got the
  same verdict **and** delete mode from both checks: 0 differences, 0 errors. In `gx` that
  is 641 branches, 37 of them iteration branches.
- **Not quite on made-up cases.** One kind differs: a branch with an empty commit. Today
  can call it merged, the faster check does not. This is the safe direction. No dangerous
  difference was found.
- **A whole `gx` scan takes 13 to 14 s** the first time and **5 s** with a cache, against
  6 min 47 s today. In the cached run, `git status` is 4 of the 5 seconds.
- **Both checks share a blind spot:** changes that live only inside a merge commit are not
  looked at, so such a branch can be called merged and force-deleted. No real branch is in
  that state today.

## The faster check

Today (`cleanupscan/merged.go:30-71`), for one branch:

1. `git merge-base --is-ancestor <branch> <trunk>` gives `-d`.
2. Else, for each baseline (the epic's branch for an iteration branch, then trunk):
   ancestry, then `git cherry` (`git/history/cherry_pick.go:72`), then a squash patch id
   (`:91`). Any hit gives `-D`.

The throwaway program (full text in `Probe commands`) keeps the same order and the same
rules, but gets the data like this:

| Step | Calls |
| --- | --- |
| tips, dates, worktree paths | one `for-each-ref` |
| merged by ancestry | one `for-each-ref --merged=<trunk>` |
| merge bases | one `merge-base` per unmerged branch and baseline, 8 at a time, plus one `--octopus` |
| commit graph | one `rev-list --parents` of everything above the oldest merge base |
| patch ids | one `log -p` piped into one `patch-id`, for every non-merge commit of that graph |
| squash patch ids | one `diff` and `patch-id` per unmerged branch and baseline, 8 at a time |
| verdicts | in memory |

The ticket asked for one patch-id set for main and one for the unmerged commits. The
program builds both in one call, because they are one graph.

Rules that keep it equal to today's, each needed:

- A commit matches only if it is on the baseline and **not** on the branch (`git cherry`'s
  upstream side). A squash match must be on the baseline and not reachable from the merge
  base.
- The "oldest merge base" must include the epic baselines' merge bases too, or an old epic
  branch loses commits from the graph.
- Merge commits are skipped, as `git cherry` and `log -p` do. A branch whose only commits
  outside the baseline are merges counts as merged, as today
  (`git/history/cherry_pick.go:80-84`).
- `log -p` and `diff` use the same flags (`--full-index --no-renames --no-textconv
  --no-ext-diff`), so both sides of a comparison are the same kind of text.

Neither check writes git objects: `merge-base`, `cherry`, `diff`, `log` and `patch-id`
only read. Today's merge check does not use `commit-tree`.

## Comparison on the real repos

`zzprobe compare`. Both checks judged the same pinned commit ids, so a branch that moved
during the run could not cause a false difference. Today's side is `mergedInto` itself,
called in the same order as `CheckMerged`.

| Project | Branches | Iteration | `-d` | `-D` | Not merged | Differences |
| --- | --- | --- | --- | --- | --- | --- |
| `gx` | 641 | 37 (25 with an epic branch) | 226 | 18 | 397 | 0 |
| `blf` | 7 | 0 | 1 | 0 | 6 | 0 |
| `calendar` | 8 | 0 | 2 | 0 | 6 | 0 |
| `coloring` | 3 | 0 | 1 | 0 | 2 | 0 |
| `dfl` | 1 | 0 | 1 | 0 | 0 | 0 |
| `gx-website` | 8 | 0 | 3 | 0 | 5 | 0 |
| `newsletter` | 3 | 0 | 2 | 0 | 1 | 0 |
| `telegram-downloader` | 7 | 0 | 2 | 0 | 5 | 0 |
| `dotfiles`, `scratchpad` | 0 | 0 | 0 | 0 | 0 | 0 |
| `scratch` | no git repo | | | | | |

The 18 `-D` verdicts in `gx`: 15 "every commit applied" on the epic branch, 2 "already in
the epic branch", 1 "every commit applied" on trunk.

**The real data is a weak test on its own.** Only 18 branches need more than ancestry, and
**none** is proven by the squash check. So two more tests follow.

## Made-up cases

`fixture.sh` builds one repo with the hard cases (23 branches). `fuzz.sh` builds random
repos (commits, cherry-picks, squash merges, merges, rebases, reverts, renames, deletes,
empty commits, iteration branches).

Fixture cases where both checks agreed: cherry-pick, squash, rename (squashed and picked),
binary (picked and different), mode-only change, a patch that landed and was reverted
before the branch existed, unrelated history, two merge bases, iteration branches proven on
the epic branch (picked and squashed) and not proven, an epic branch far behind trunk.

Random repos: **150 repos, 1548 branches, 0 differences** (the run was stopped there; the
script was set for 300). This is also a limited test: 1500 of the branches were "not
merged". The rest were 14 `-d`, 11 already in the epic branch, 11 "every commit applied",
9 squash and 3 "only merge commits".

### The one difference

| Branch | Today | Faster | Why |
| --- | --- | --- | --- |
| only an empty commit, and main has an empty commit too | merged, `-D` | not merged | `git cherry` matches empty commits with each other. `log -p` piped into `patch-id` gives an empty commit no id |

It is the safe direction, and no file content is at stake either way. No real branch hit
it. A branch with a real commit plus an empty one was "not merged" by both.

## What both checks miss

These are facts about **today's** code that the comparison cannot show, because both sides
do the same thing.

**1. Changes inside a merge commit.** `git cherry` skips merge commits. In the fixture,
`evil-merge` (one merge commit that also adds a file) and `picked-evil-merge` (a picked
commit, then such a merge) were both called merged with `-D` by both checks. Deleting them
loses the file. `git log --remerge-diff` shows exactly these changes (`evil.txt` in the
fixture).

In the real `gx` repo, 19 merge commits are on branches and not on `main`. 3 of them carry
their own changes: `b97ad275e` (only on `prototype/multi-repo-settings-secondary-repos`),
`3a0cc8232` (only on `prototype/better-mocks2-review-look`) and `bf2f58745` (only on
`wip/ready-follow-ups-21-web-tests`). None of those three is called merged today.

**2. Whitespace.** `patch-id` ignores whitespace, so a branch whose line differs from main
only in spaces counts as merged. With `patch-id --verbatim` the fixture case becomes "not
merged", and on `gx` the verdicts are **identical** to `--stable` (641 branches, 240
merged at the time of that run).

## Scan time

`zzprobe scan` does a whole scan: load epics, list branches and worktrees, `git status` 8
at a time (skipping the 37 broken records), and every verdict. It does **not** include what
the server adds on top (Retro check, session list per row, `du`), the same as ticket 01.

| `gx` | Total | Main parts |
| --- | --- | --- |
| first run (3 times) | 12.8, 13.9, 13.1 s | patch ids 4.5 to 5.5 s, status 4.2 s, squash ids 2 s, merge bases 1 s, epics 0.7 s |
| second run (3 times) | 5.3, 5.3, 4.8 s | status 4.1 to 4.5 s, epics 0.5 to 0.7 s |
| after `main` moved by 50 commits | 6.4 s | status 4.0 s, merge bases 1.0 s, squash ids 0.4 s |
| with an empty cache, `main` 50 commits back | 17.2 s | squash ids 5.1 s (load spike) |

All projects in one serial pass: **16.7 s** first, **6.7 s** second. Each of the other
projects takes under 0.7 s. The `gx` cache file is about 1 MB. Git calls for `gx`: 1433
first, 164 second (160 of them `status`).

For scale: today's merge checks alone, run 6 at a time during the comparison, took 4 min
52 s. The faster check alone took 13 s in the same run.

The "`main` moved" run does not include the patch ids of new commits: they were already in
the cache, because other branches reached them. New commits cost about what ticket 01
measured, 2.2 s for 8545 commits.

## The cache key

The verdict of an unmerged branch depends on three commits, so the key must hold all of
them:

- the branch tip,
- the epic branch's tip (or "none"), for an iteration branch,
- the trunk tip.

The cache as a whole must also be dropped when the rule changes: the git version, the diff
flags, the `patch-id` mode, or gx's own rule version.

A key with only the branch tip is **wrong**. The epic branch and trunk move, and can be
rewritten. A merged verdict can even turn back: if trunk later merges part of the branch,
the merge base moves and a squash match can disappear.

Ancestry (`-d`) should not be cached at all. It is one call, and it turns a `-D` into `-d`
when trunk merges the branch.

Better than caching verdicts: **cache only facts that never change**, and work out verdicts
again each time.

| Fact | Key |
| --- | --- |
| patch id of a commit | commit id |
| merge base | the two commit ids |
| squash patch id | merge base and tip |

With these, a moved `main` costs only the new commits' patch ids and the new pairs. The
program caches both these facts and the verdicts; with nothing moved the verdict hits are
418 of 418 unmerged branches.

## Probe commands

All read only on real repos. `$S` is a scratch folder, `$WT` a throwaway worktree of this
repo at `b15bdf02e`.

```bash
S=<scratch folder>
WT=<throwaway worktree of the gx repo>
P=(blf calendar coloring dfl dotfiles gx gx-website newsletter scratch scratchpad telegram-downloader)

# Put zz_probe_export.go in $WT/cleanupscan and main.go in $WT/zzprobe, then:
cd $WT && go build -o $S/p ./zzprobe

# Both checks on a fixture repo (also with PROBE_VERBATIM=1, PROBE_RENAMES=1)
bash $S/fixture.sh $S/fx
PROBE_VERBOSE=1 $S/p repo $S/fx main

# Both checks on every real repo (about 5 minutes, almost all of it today's check)
$WT/scripts/proc-cap $S/p compare $P

# Whole-scan timing
$WT/scripts/proc-cap bash $S/scans.sh $S/p $S/cache

# Random repos
mkdir $S/fz
$WT/scripts/proc-cap bash $S/fuzz.sh $S/p $S/fz 1 300

# Exact-whitespace patch ids against the normal ones
mkdir $S/vc $S/sc
PROBE_VERBATIM=1 $S/p scan $S/vc gx
$S/p scan $S/sc gx
diff <(jq -S .Verdicts $S/vc/gx.json) <(jq -S .Verdicts $S/sc/gx.json)

# Merge commits with changes of their own, on branches and not on main.
# The scratch object folder keeps git's temporary merge objects out of the repo.
mkdir $S/objs
GITDIR=$(git -C $WT rev-parse --path-format=absolute --git-common-dir)
env GIT_OBJECT_DIRECTORY=$S/objs GIT_ALTERNATE_OBJECT_DIRECTORIES=$GITDIR/objects \
  git -C $WT log --remerge-diff --merges --stat --format=COMMIT%x09%h%x09%s --branches --not main
git -C $WT branch --contains <each merge commit that shows a change>
```

### zz_probe_export.go

```go
package cleanupscan

// MergedIntoProbe exposes mergedInto to the throwaway probe.
func MergedIntoProbe(dir, branch, baseline string) (bool, error) {
	return mergedInto(dir, branch, baseline)
}
```

### zzprobe/main.go

```go
// Command zzprobe compares a once-per-repo merge check with today's
// cleanupscan.CheckMerged, and times a whole scan with it. Read only: it runs
// only for-each-ref, rev-parse, rev-list, merge-base, log, diff, cherry,
// patch-id, worktree list and status --no-optional-locks.
//
//	zzprobe compare <project>...     both checks, print differences
//	zzprobe repo <dir> <trunk>       both checks on one folder (fixture)
//	zzprobe scan <cachedir> <project>...   time a whole scan with the fast check
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/elentok/gx/cleanupscan"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketgit"
)

var gitCalls atomic.Int64

// run is one git child. stdin may be nil.
func run(dir string, stdin []byte, args ...string) ([]byte, error) {
	gitCalls.Add(1)
	cmd := exec.Command("git", append([]string{"--no-optional-locks"}, args...)...)
	cmd.Dir = dir
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, errb.String())
	}
	return out.Bytes(), nil
}

func must(dir string, stdin []byte, args ...string) string {
	out, err := run(dir, stdin, args...)
	if err != nil {
		panic(err)
	}
	return strings.TrimRight(string(out), "\n")
}

func lines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func parallel(n, workers int, f func(i int)) {
	var wg sync.WaitGroup
	ch := make(chan int)
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range ch {
				f(i)
			}
		}()
	}
	for i := range n {
		ch <- i
	}
	close(ch)
	wg.Wait()
}

type branch struct {
	name, tip, wtPath string
	date              int64
}

type verdict struct {
	Merged bool
	Mode   string
	// Proof says which rule proved it (fast check only).
	Proof string
}

// item is one branch to judge, with its baselines pinned to commit ids.
type item struct {
	branch
	epicTip string // "" when not an iteration or the epic branch is gone
	iter    bool
}

type cache struct {
	PatchID  map[string]string  // commit -> patch id ("" = empty change)
	Squash   map[string]string  // base tip -> patch id
	Base     map[string]string  // a b -> merge base ("" = none)
	Verdicts map[string]verdict // tip epicTip trunkTip
}

func newCache() *cache {
	return &cache{PatchID: map[string]string{}, Squash: map[string]string{}, Base: map[string]string{}, Verdicts: map[string]verdict{}}
}

var timing = map[string]time.Duration{}

func timed(label string, f func()) {
	s := time.Now()
	f()
	timing[label] += time.Since(s)
}

// diffFlags keeps log -p and diff on one patch text. PROBE_RENAMES=1 leaves
// git's default rename detection on.
func diffFlags() []string {
	f := []string{"--full-index", "--no-textconv", "--no-ext-diff", "--no-color"}
	if os.Getenv("PROBE_RENAMES") == "" {
		f = append(f, "--no-renames")
	}
	return f
}

func patchIDs(dir string, patch []byte) [][2]string {
	var res [][2]string
	mode := "--stable"
	if os.Getenv("PROBE_VERBATIM") != "" {
		mode = "--verbatim"
	}
	for _, l := range lines(must(dir, patch, "patch-id", mode)) {
		if id, commit, ok := strings.Cut(l, " "); ok {
			res = append(res, [2]string{id, commit})
		}
	}
	return res
}

type set []uint64

func (s set) has(i int) bool { return s != nil && s[i/64]&(1<<(i%64)) != 0 }

// graph holds the commits above the oldest merge base.
type graph struct {
	idx     map[string]int
	sha     []string
	parents [][]int
	memo    map[string]set
}

func (g *graph) reach(tip string) set {
	if s, ok := g.memo[tip]; ok {
		return s
	}
	s := make(set, len(g.sha)/64+1)
	if start, ok := g.idx[tip]; ok {
		stack := []int{start}
		s[start/64] |= 1 << (start % 64)
		for len(stack) > 0 {
			n := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for _, p := range g.parents[n] {
				if !s.has(p) {
					s[p/64] |= 1 << (p % 64)
					stack = append(stack, p)
				}
			}
		}
	}
	g.memo[tip] = s
	return s
}

func fillBases(dir string, c *cache, pairs [][2]string) {
	var miss []string
	seen := map[string]bool{}
	for _, p := range pairs {
		k := p[0] + " " + p[1]
		if _, ok := c.Base[k]; !ok && !seen[k] {
			seen[k] = true
			miss = append(miss, k)
		}
	}
	res := make([]string, len(miss))
	parallel(len(miss), 8, func(i int) {
		a, b, _ := strings.Cut(miss[i], " ")
		out, err := run(dir, nil, "merge-base", a, b)
		if err == nil {
			res[i] = strings.TrimSpace(string(out))
		}
	})
	for i, k := range miss {
		c.Base[k] = res[i]
	}
}

// fast judges every item with git calls that run once per repo, plus one
// merge-base and one squash patch id per unmerged branch.
func fast(dir, trunk string, items []item, c *cache) map[string]verdict {
	res := map[string]verdict{}
	merged := map[string]bool{}
	timed("for-each-ref --merged", func() {
		for _, n := range lines(must(dir, nil, "for-each-ref", "--merged="+trunk, "--format=%(refname)", "refs/heads")) {
			merged[strings.TrimPrefix(n, "refs/heads/")] = true
		}
	})
	key := func(it item) string { return it.tip + " " + it.epicTip + " " + trunk }
	var todo []item
	for _, it := range items {
		// Ancestry is read fresh every run: it is one call.
		if merged[it.name] {
			res[it.name] = verdict{true, "-d", "ancestor of trunk"}
		} else if v, ok := c.Verdicts[key(it)]; ok {
			res[it.name] = v
		} else {
			todo = append(todo, it)
		}
	}
	if len(todo) == 0 {
		return res
	}

	var pairs [][2]string
	for _, it := range todo {
		pairs = append(pairs, [2]string{it.tip, trunk})
		if it.epicTip != "" {
			pairs = append(pairs, [2]string{it.tip, it.epicTip})
		}
	}
	timed("merge-base per unmerged branch", func() { fillBases(dir, c, pairs) })

	g := &graph{idx: map[string]int{}, memo: map[string]set{}}
	timed("commit graph above oldest base", func() {
		bases := map[string]bool{}
		for _, p := range pairs {
			if b := c.Base[p[0]+" "+p[1]]; b != "" {
				bases[b] = true
			}
		}
		oldest := ""
		if len(bases) > 0 {
			args := []string{"merge-base", "--octopus"}
			for b := range bases {
				args = append(args, b)
			}
			if out, err := run(dir, nil, args...); err == nil {
				oldest = strings.TrimSpace(string(out))
			}
		}
		var in strings.Builder
		fmt.Fprintln(&in, trunk)
		for _, it := range todo {
			fmt.Fprintln(&in, it.tip)
			if it.epicTip != "" {
				fmt.Fprintln(&in, it.epicTip)
			}
		}
		if oldest != "" {
			fmt.Fprintln(&in, "^"+oldest)
		}
		rows := lines(must(dir, []byte(in.String()), "rev-list", "--parents", "--stdin"))
		for i, r := range rows {
			sha, _, _ := strings.Cut(r, " ")
			g.idx[sha] = i
			g.sha = append(g.sha, sha)
		}
		for _, r := range rows {
			f := strings.Fields(r)
			var ps []int
			for _, p := range f[1:] {
				if j, ok := g.idx[p]; ok {
					ps = append(ps, j)
				}
			}
			// -1 marks a merge commit even when a parent is outside the graph.
			if len(f) > 2 {
				ps = append(ps, -1)
			}
			g.parents = append(g.parents, ps)
		}
	})
	isMerge := make([]bool, len(g.sha))
	for i, ps := range g.parents {
		if n := len(ps); n > 0 && ps[n-1] == -1 {
			isMerge[i] = true
			g.parents[i] = ps[:n-1]
		}
	}

	timed("patch ids of commits (log -p + patch-id)", func() {
		var miss strings.Builder
		var missing []string
		for i, s := range g.sha {
			if _, ok := c.PatchID[s]; !ok && !isMerge[i] {
				fmt.Fprintln(&miss, s)
				missing = append(missing, s)
			}
		}
		if len(missing) == 0 {
			return
		}
		args := append([]string{"log", "-p", "--format=%H", "--no-walk=unsorted", "--stdin"}, diffFlags()...)
		out, err := run(dir, []byte(miss.String()), args...)
		if err != nil {
			panic(err)
		}
		for _, s := range missing {
			c.PatchID[s] = ""
		}
		for _, p := range patchIDs(dir, out) {
			c.PatchID[p[1]] = p[0]
		}
	})
	index := map[string][]int{}
	for i, s := range g.sha {
		if id := c.PatchID[s]; id != "" && !isMerge[i] {
			index[id] = append(index[id], i)
		}
	}

	timed("squash patch id per unmerged branch", func() {
		var miss []string
		seen := map[string]bool{}
		for _, p := range pairs {
			b := c.Base[p[0]+" "+p[1]]
			k := b + " " + p[0]
			if _, ok := c.Squash[k]; b != "" && !ok && !seen[k] {
				seen[k] = true
				miss = append(miss, k)
			}
		}
		out := make([]string, len(miss))
		parallel(len(miss), 8, func(i int) {
			b, tip, _ := strings.Cut(miss[i], " ")
			args := append([]string{"diff"}, diffFlags()...)
			diff, err := run(dir, nil, append(args, b, tip)...)
			if err != nil {
				panic(err)
			}
			if ids := patchIDs(dir, diff); len(ids) == 1 {
				out[i] = ids[0][0]
			}
		})
		for i, k := range miss {
			c.Squash[k] = out[i]
		}
	})

	into := func(tip, baseline string) (bool, string) {
		onBase := g.reach(baseline)
		if i, ok := g.idx[tip]; ok && onBase.has(i) {
			return true, "ancestor"
		}
		base := c.Base[tip+" "+baseline]
		if base == "" {
			return false, ""
		}
		onTip := g.reach(tip)
		total, missing := 0, 0
		for i, s := range g.sha {
			if !onTip.has(i) || onBase.has(i) || isMerge[i] {
				continue
			}
			total++
			found := false
			for _, d := range index[c.PatchID[s]] {
				if onBase.has(d) && !onTip.has(d) {
					found = true
					break
				}
			}
			if !found {
				missing++
			}
		}
		if missing == 0 {
			if total == 0 {
				return true, "only merge commits ahead"
			}
			return true, "every commit applied"
		}
		if want := c.Squash[base+" "+tip]; want != "" {
			before := g.reach(base)
			for _, d := range index[want] {
				if onBase.has(d) && !before.has(d) {
					return true, "squash"
				}
			}
		}
		return false, ""
	}

	timed("in-memory verdicts", func() {
		for _, it := range todo {
			v := verdict{}
			type bl struct{ tip, label string }
			var bls []bl
			if it.epicTip != "" {
				bls = append(bls, bl{it.epicTip, "epic"})
			}
			bls = append(bls, bl{trunk, "trunk"})
			for _, b := range bls {
				if ok, proof := into(it.tip, b.tip); ok {
					v = verdict{true, "-D", proof + " (" + b.label + ")"}
					break
				}
			}
			res[it.name] = v
			c.Verdicts[key(it)] = v
		}
	})
	return res
}

// today is CheckMerged (cleanupscan/merged.go:30-55) on pinned commit ids.
func today(dir, trunk string, it item) (verdict, error) {
	anc, err := git.IsAncestor(dir, it.tip, trunk)
	if err != nil {
		return verdict{}, err
	}
	if anc {
		return verdict{Merged: true, Mode: "-d"}, nil
	}
	var baselines []string
	if it.epicTip != "" {
		baselines = append(baselines, it.epicTip)
	}
	baselines = append(baselines, trunk)
	for _, b := range baselines {
		ok, err := cleanupscan.MergedIntoProbe(dir, it.tip, b)
		if err != nil {
			return verdict{}, err
		}
		if ok {
			return verdict{Merged: true, Mode: "-D"}, nil
		}
	}
	return verdict{}, nil
}

func listBranches(dir string) []branch {
	var res []branch
	out := must(dir, nil, "for-each-ref", "--format=%(refname)%00%(objectname)%00%(committerdate:unix)%00%(worktreepath)", "refs/heads")
	for _, l := range lines(out) {
		f := strings.Split(l, "\x00")
		b := branch{name: strings.TrimPrefix(f[0], "refs/heads/"), tip: f[1], wtPath: f[3]}
		fmt.Sscan(f[2], &b.date)
		res = append(res, b)
	}
	return res
}

func itemsOf(trunkName string, bs []branch) []item {
	tips := map[string]string{}
	for _, b := range bs {
		tips[b.name] = b.tip
	}
	var res []item
	for _, b := range bs {
		if b.name == trunkName {
			continue
		}
		it := item{branch: b}
		if epic, _, ok := ticketgit.ParseIterationBranch(b.name); ok {
			it.iter = true
			it.epicTip = tips[epic]
		}
		res = append(res, it)
	}
	return res
}

func compare(label, dir, trunkName string) {
	bs := listBranches(dir)
	trunk := must(dir, nil, "rev-parse", "--verify", trunkName+"^{commit}")
	items := itemsOf(trunkName, bs)

	timing = map[string]time.Duration{}
	start := time.Now()
	got := fast(dir, trunk, items, newCache())
	fastTime := time.Since(start)

	start = time.Now()
	want := make([]verdict, len(items))
	errs := make([]error, len(items))
	parallel(len(items), 6, func(i int) { want[i], errs[i] = today(dir, trunk, items[i]) })
	todayTime := time.Since(start)

	counts := map[string]int{}
	var diffs []string
	iter, iterEpic, nerr := 0, 0, 0
	for i, it := range items {
		g, w := got[it.name], want[i]
		if it.iter {
			iter++
			if it.epicTip != "" {
				iterEpic++
			}
		}
		if errs[i] != nil {
			nerr++
			diffs = append(diffs, fmt.Sprintf("TODAY ERROR %s: %v", it.name, errs[i]))
			continue
		}
		p := g.Proof
		if !g.Merged {
			p = "not merged"
		}
		counts[fmt.Sprintf("mode=%q %s", g.Mode, p)]++
		if os.Getenv("PROBE_VERBOSE") != "" {
			fmt.Printf("  %-32s today=%v%q fast=%q %s\n", it.name, w.Merged, w.Mode, g.Mode, p)
		}
		if g.Merged != w.Merged || g.Mode != w.Mode {
			kind := "SAFE"
			if g.Merged && (!w.Merged || (g.Mode == "-d" && w.Mode != "-d")) {
				kind = "DANGEROUS"
			}
			diffs = append(diffs, fmt.Sprintf("%s %s %s: today=%v%q fast=%v%q %s", kind, it.name, it.tip[:10], w.Merged, w.Mode, g.Merged, g.Mode, g.Proof))
		}
	}
	fmt.Printf("== %s: trunk=%s %s branches=%d iteration=%d (with epic branch=%d) differences=%d errors=%d fast=%v today(6 workers)=%v\n",
		label, trunkName, trunk[:10], len(items), iter, iterEpic, len(diffs)-nerr, nerr, fastTime.Round(time.Millisecond), todayTime.Round(time.Millisecond))
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("    %-50s %d\n", k, counts[k])
	}
	for _, d := range diffs {
		fmt.Println("    " + d)
	}
}

const store = "/.local/share/gx/tickets"

// scan does what ScanIn does, with the fast check and status 8 at a time.
func scan(cacheDir, project string, label string) {
	st := os.Getenv("HOME") + store
	root := ticketgit.ProjectRepoRoot(st, project)
	if root == "" {
		fmt.Printf("== %s: no repo\n", project)
		return
	}
	timing = map[string]time.Duration{}
	gitCalls.Store(0)
	start := time.Now()
	c := newCache()
	cacheFile := filepath.Join(cacheDir, project+".json")
	timed("read cache file", func() {
		if raw, err := os.ReadFile(cacheFile); err == nil {
			if err := json.Unmarshal(raw, c); err != nil {
				panic(err)
			}
		}
	})
	var repo *git.Repo
	var epics []tickets.Epic
	timed("open repo, load epics", func() {
		var err error
		repo, err = ticketgit.OpenRepoIn(st, root)
		if err != nil {
			panic(err)
		}
		dir, err := tickets.ProjectDirByName(st, project)
		if err != nil {
			panic(err)
		}
		epics, err = tickets.Load(dir)
		if err != nil {
			panic(err)
		}
		archived, err := tickets.LoadArchived(dir)
		if err != nil {
			panic(err)
		}
		epics = append(epics, archived...)
	})
	var bs []branch
	timed("for-each-ref tips", func() { bs = listBranches(repo.Root) })
	var wts []git.Worktree
	timed("worktree list", func() {
		var err error
		wts, err = git.ListWorktrees(*repo)
		if err != nil {
			panic(err)
		}
	})
	var live []string
	broken, unreadable := 0, 0
	for _, w := range wts {
		if w.IsBare {
			continue
		}
		if _, err := os.Stat(filepath.Join(w.Path, ".git")); err != nil {
			broken++
			continue
		}
		live = append(live, w.Path)
	}
	var bad atomic.Int64
	timed("status, 8 at a time", func() {
		parallel(len(live), 8, func(i int) {
			gitCalls.Add(1)
			if _, _, _, err := git.WorktreeStatusSummary(live[i]); err != nil {
				bad.Add(1)
			}
		})
	})
	unreadable = int(bad.Load())
	trunkRev := repo.Trunk
	if v := os.Getenv("TRUNK_REV"); v != "" {
		trunkRev = v
	}
	trunk := must(repo.Root, nil, "rev-parse", "--verify", trunkRev+"^{commit}")
	items := itemsOf(repo.Trunk, bs)
	hits := 0
	for _, it := range items {
		if _, ok := c.Verdicts[it.tip+" "+it.epicTip+" "+trunk]; ok {
			hits++
		}
	}
	before := len(c.PatchID)
	res := fast(repo.Root, trunk, items, c)
	// Epic rows and detached tips need no further git call: merged_at or the
	// merged set answers the first, and a detached tip's date is one batch call.
	var heads strings.Builder
	for _, w := range wts {
		if w.IsDetached && !w.IsBare && w.Head != "" {
			fmt.Fprintln(&heads, w.Head)
		}
	}
	timed("detached tip dates", func() {
		if heads.Len() > 0 {
			must(repo.Root, []byte(heads.String()), "log", "--no-walk", "--stdin", "--format=%H %ct")
		}
	})
	timed("write cache file", func() {
		raw, err := json.Marshal(c)
		if err != nil {
			panic(err)
		}
		if err := os.WriteFile(cacheFile, raw, 0o600); err != nil {
			panic(err)
		}
	})
	total := time.Since(start)
	merged := 0
	for _, v := range res {
		if v.Merged {
			merged++
		}
	}
	info, _ := os.Stat(cacheFile)
	fmt.Printf("== %s [%s]: total=%v epics=%d branches=%d merged=%d worktrees_live=%d broken=%d unreadable=%d verdict_hits=%d new_patch_ids=%d git_calls=%d cache_bytes=%d\n",
		project, label, total.Round(time.Millisecond), len(epics), len(items), merged, len(live), broken, unreadable, hits, len(c.PatchID)-before, gitCalls.Load(), info.Size())
	keys := make([]string, 0, len(timing))
	for k := range timing {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return timing[keys[i]] > timing[keys[j]] })
	for _, k := range keys {
		if timing[k] >= 5*time.Millisecond {
			fmt.Printf("    %-45s %v\n", k, timing[k].Round(time.Millisecond))
		}
	}
}

func main() {
	switch os.Args[1] {
	case "compare":
		st := os.Getenv("HOME") + store
		for _, p := range os.Args[2:] {
			root := ticketgit.ProjectRepoRoot(st, p)
			if root == "" {
				fmt.Printf("== %s: no repo\n", p)
				continue
			}
			repo, err := ticketgit.OpenRepoIn(st, root)
			if err != nil {
				fmt.Printf("== %s: %v\n", p, err)
				continue
			}
			compare(p, repo.Root, repo.Trunk)
		}
	case "repo":
		compare(os.Args[2], os.Args[2], os.Args[3])
	case "scan":
		start := time.Now()
		for _, p := range os.Args[3:] {
			scan(os.Args[2], p, os.Getenv("LABEL"))
		}
		fmt.Printf("all: %v\n", time.Since(start).Round(time.Millisecond))
	}
}
```

### fixture.sh

```bash
#!/usr/bin/env bash
# Throwaway repo with the hard cases of the merge check. Usage: fixture.sh <new dir>
set -eu
D=$1
git init -q -b main "$D"
cd "$D"
git config user.name p
git config user.email p@p
git config commit.gpgsign false
git config core.hooksPath /dev/null

commit() { git add -A && git commit -q --allow-empty -m "$1"; }
pick() { git cherry-pick "$@" >/dev/null; }
start() { git switch -q -c "$1" "${2:-main}"; }
main() { git switch -q main; }
seq 1 40 >long.txt
seq 1 40 >other.txt
printf 'a\0b\n' >bin.dat
commit init

# cherry-picked
start cherry
sed -i 's/^5$/five/' long.txt && commit c1
main && echo pad >pad1 && commit pad1 && pick cherry

# squash of two commits
start squash
echo s1 >s1 && commit s1
echo s2 >s2 && commit s2
main && git merge -q --squash squash >/dev/null && commit squashed

# only an empty commit
start empty-only
commit nothing

# empty commit here and on main
start empty-both
commit nothing-branch
main && commit nothing-main

# real commit plus empty commit, real one picked
start real-plus-empty
echo rpe >rpe && commit rpe
git branch -q tmp-rpe
commit nothing-after
main && pick tmp-rpe && git branch -q -D tmp-rpe

# only a merge commit ahead, and it carries its own change
main && echo pad >pad2 && commit pad2
start evil-merge main~1
git merge -q --no-ff --no-commit main >/dev/null
echo only-in-merge >evil.txt && commit evil
main

# rename, squashed
start rename
git mv other.txt renamed.txt && sed -i 's/^7$/seven/' renamed.txt && commit r1
echo more >more && commit r2
main && git merge -q --squash rename >/dev/null && commit rename-squashed

# rename, cherry-picked
start rename-pick
git mv renamed.txt renamed2.txt && commit r3
main && echo pad >pad3 && commit pad3 && pick rename-pick

# binary: main got a different content
start binary-differs
printf 'a\0branch\n' >bin.dat && commit bin-branch
main && printf 'a\0main\n' >bin.dat && commit bin-main

# binary: picked
start binary-picked
printf 'a\0picked\n' >bin.dat && commit bin-pick
main && echo pad >pad4 && commit pad4 && pick binary-picked

# whitespace only differs
start whitespace
echo 'x  =  1' >ws && commit ws-branch
main && echo 'x = 1' >ws && commit ws-main

# mode change only, not merged
start mode-only
chmod +x long.txt && commit mode
main

# same patch landed and reverted BEFORE the branch: outside the range
echo again >again && commit add-again
git rm -q again && commit revert-again
start before-base
echo again >again && commit re-add
main

# unrelated history
git switch -q --orphan orphan
echo o >o && commit orphan
main

# iteration branches: epic baseline
start epic-a
echo e0 >e0 && commit e0
start ralph-loop/epic-a/iter-01 epic-a
echo i1 >i1 && commit i1
git switch -q epic-a && echo pad >pad5 && commit pad5 && pick ralph-loop/epic-a/iter-01
start ralph-loop/epic-a/iter-02 epic-a
echo i2a >i2a && commit i2a
echo i2b >i2b && commit i2b
git switch -q epic-a && git merge -q --squash ralph-loop/epic-a/iter-02 >/dev/null && commit squash-iter-02
start ralph-loop/epic-a/iter-03 epic-a
echo i3 >i3 && commit i3-unmerged
main

# epic branch far behind the oldest trunk base: its iteration is main based
git branch -q epic-stale "$(git rev-list --max-parents=0 main)"
start ralph-loop/epic-stale/iter-01
echo st >st && commit stale-iter
main

# two merge bases (criss-cross)
start cross-a
echo ca >ca && commit ca
start cross-b main
echo cb >cb && commit cb
git branch -q cross-a0 cross-a
git switch -q cross-a && git merge -q --no-ff -m ab cross-b
git switch -q cross-b && git merge -q --no-ff -m ba cross-a0
git branch -q -D cross-a0
main && pick 'cross-a^{/^ca}' && pick 'cross-b^{/^cb}'

# an applied commit, then a merge commit with its own change
start picked-evil-merge
echo pe >pe && commit pe
git branch -q tmp-pe
main && echo pad >pad7 && commit pad7
git switch -q picked-evil-merge
git merge -q --no-ff --no-commit main >/dev/null
echo only-in-merge-2 >evil2.txt && commit evil2
main && pick tmp-pe && git branch -q -D tmp-pe

# last trunk commit
main
echo pad >pad6 && commit pad6
```

### fuzz.sh

```bash
#!/usr/bin/env bash
# Random throwaway repos, both merge checks on each.
# Usage: fuzz.sh <probe binary> <new dir> <first seed> <last seed>
set -u
P=$1
ROOT=$2
export GIT_AUTHOR_NAME=p GIT_AUTHOR_EMAIL=p@p GIT_COMMITTER_NAME=p GIT_COMMITTER_EMAIL=p@p
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null
export GIT_EDITOR=true

pickb() { echo "${B[RANDOM % ${#B[@]}]}"; }
quiet() { "$@" >/dev/null 2>&1; }
edit() {
  case $((RANDOM % 10)) in
    0) echo "n$RANDOM" >"new$((RANDOM % 4))" ;;
    1) quiet git mv "f$((RANDOM % 3))" "f$((RANDOM % 3))" || echo x >>f0 ;;
    2) rm -f "f$((RANDOM % 3))" ;;
    *)
      f="f$((RANDOM % 3))"
      [[ -f $f ]] || seq 1 30 >"$f"
      sed -i "$((RANDOM % 30 + 1))s/\$/ $((RANDOM % 5))/" "$f"
      ;;
  esac
  git add -A
}

repo() {
  local d=$ROOT/r$1
  RANDOM=$1
  git init -q -b main "$d"
  cd "$d" || exit 1
  for i in 0 1 2; do seq 1 30 | sed "s/^/$i-/" >"f$i"; done
  git add -A && git commit -q -m init
  B=(main)
  local n=0
  for _ in $(seq 1 60); do
    local from to name
    from=$(pickb) to=$(pickb)
    quiet git switch -f "$to"
    case $((RANDOM % 12)) in
      0 | 1)
        n=$((n + 1))
        case $((RANDOM % 3)) in
          0) name=epic$n ;;
          1)
            local e
            e=$(printf '%s\n' "${B[@]}" | rg '^epic[0-9]+$' | head -1)
            name=ralph-loop/${e:-epicnone}/iter-$n
            [[ -n $e ]] && quiet git switch -f "$e"
            ;;
          *) name=b$n ;;
        esac
        quiet git switch -c "$name" && B+=("$name")
        edit && quiet git commit -m "start $name"
        ;;
      2 | 3 | 4) edit && quiet git commit -m "c$RANDOM" ;;
      5) quiet git cherry-pick "$from" || quiet git cherry-pick --abort ;;
      6) quiet git cherry-pick "main..$from" || quiet git cherry-pick --abort ;;
      7)
        if quiet git merge --squash "$from"; then
          quiet git commit -m "squash $from"
        fi
        quiet git reset --hard
        ;;
      8) quiet git merge --no-ff -m "merge $from" "$from" || quiet git merge --abort ;;
      9) [[ $to != main ]] && { quiet git rebase "$from" || quiet git rebase --abort; } ;;
      10) quiet git revert --no-edit HEAD || quiet git revert --abort ;;
      11)
        if ((RANDOM % 4 == 0)); then
          quiet git commit --allow-empty -m empty
        else
          edit && quiet git commit -m "d$RANDOM"
        fi
        ;;
    esac
  done
  quiet git switch -f main
}

for seed in $(seq "$3" "$4"); do
  (repo "$seed")
  "$P" repo "$ROOT/r$seed" main
done
```

### scans.sh

```bash
#!/usr/bin/env bash
# Time whole scans with the fast check. Usage: scans.sh <probe binary> <new cache dir>
set -eu
P=$1
C=$2
all=(blf calendar coloring dfl dotfiles gx gx-website newsletter scratch scratchpad telegram-downloader)
mkdir -p "$C/cold" "$C/moved" "$C/all"
for i in 1 2 3; do
  rm -f "$C/cold/gx.json"
  LABEL="first $i" "$P" scan "$C/cold" gx
  LABEL="second $i" "$P" scan "$C/cold" gx
done
# Trunk moved: fill the cache at an older main, then scan at today's main.
LABEL="filled at main~50" TRUNK_REV=main~50 "$P" scan "$C/moved" gx
LABEL="after main moved 50" "$P" scan "$C/moved" gx
LABEL="all first" "$P" scan "$C/all" "${all[@]}"
LABEL="all second" "$P" scan "$C/all" "${all[@]}"
```
