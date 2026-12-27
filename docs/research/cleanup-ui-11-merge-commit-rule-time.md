# How long the merge-commit rule adds to a scan

Ticket: `gx:cleanup-ui/11`. Measured 2026-12-27 on the real repos, git 2.98.0, gx code at
`b15bdf02e` (worktree at `a737f0936`, which adds only a findings file). The Mac was busy
and got busier: load average 11 to 27. Earlier findings:
`docs/research/cleanup-ui-07-faster-merge-check.md` on branch
`research/cleanup-ui-07-faster-merge-check`.

## Short answer

- **Yes, claim C6 holds.** With the merge-commit rule and `patch-id --verbatim`, a `gx`
  scan is about **12 to 16 s the first time and 5 s cached**. Without them, the same day:
  13 to 15 s and 5 s. One first run with the rules took 19 s at load 27.
- **The rule costs 13 to 52 ms per scan.** Only **1** merge commit in `gx` needs the check.
- **No real verdict changes** in any project: 0 of 661 `gx` branches, 0 in the others.
- **A merge commit with its own change makes its branch not merged**, alone and after a
  picked commit (fixture).
- **No verdict cache is needed.** Cached patch ids, merge bases and squash ids alone give
  the same 5 s.
- **The rule needs two guards** that the ticket 07 text does not name: treat octopus merges
  as having own changes, and fail closed when `git log` prints no record.

## What was run

The ticket 07 program, extended (full text in `Probe commands`):

- `--verbatim` for every patch id.
- The merge-commit rule, run **only** when a branch would pass as "every commit applied" or
  "only merge commits". All merge commits that need it go into **one** call:
  `git log --no-walk --stdin --diff-merges=remerge --name-only`. Any file listed means the
  merge holds a change of its own.
- A merge with 3 or more parents counts as having its own change, without a git call.
- A blocked branch still gets the squash check, then the next baseline.

One difference from ticket 07's run: its "cached" run also cached **verdicts**. Ticket 07
decided to cache facts only, so both kinds of cached run are timed here.

## Timing

Three rounds, rules off and on in turn. A "scan" is the same as in ticket 07: it has no
Retro check, session list or `du`.

| `gx` scan (661 branches) | Without rules | With rules |
| --- | --- | --- |
| first run | 13.4, 15.0, 15.0 s | 16.0, 12.0, 13.1 s |
| first run, as part of "all" | 13.2, 14.0, 14.1 s | 13.2, 14.0, 19.0 s |
| cached, verdicts cached | 5.2, 5.0, 4.7 s | 4.7, 4.6, 6.3 s |
| cached, facts only | 5.0, 5.0, 4.7 s | 4.8, 5.0, 6.7 s |
| cached, facts only, merge fact recomputed | | 5.3, 4.9, 5.5 s |
| after `main` moved 50 commits, facts only | 9.3 s | 13.9 s (see below) |

| All projects, one after another | Without rules | With rules |
| --- | --- | --- |
| first run | 15.6, 16.1, 16.0 s | 15.8, 16.3, 21.8 s |
| cached, facts only | 6.7, 5.3, 5.4 s | 6.3, 6.5, 6.9 s |

- The differences between the columns are machine load, not the rules. The slow "with
  rules" numbers come from the last round, at load 27. In the slow "moved" run the rule made
  **no** git call; `status`, merge bases and epic loading were all slower.
- Cached `gx` scan, typical: `status` 3.5 to 3.8 s, epics 0.8 to 1.1 s, commit graph
  60 ms, verdicts in memory 20 ms.

### The merge-commit fact alone

| Merge commits (in `gx`) | One call for all | One call each |
| --- | --- | --- |
| 19 on branches and not on `main` | 166 ms | 337 ms |
| all 68 | 79 ms | 1.29 s |

So one batched call stays cheap even if many more merges ever need the check.

### Should the fact be cached

It can be keyed by commit id, but it is not a pure fact of the commit. The re-merge also
depends on the git version, merge settings (`merge.conflictstyle`, renames) and attribute
files. Caching saves about 15 ms. **Do not cache it.**

## Verdict changes

`zzprobe diff` judged the same pinned tips with and without the two rules.

| Project | Branches | `-d` / `-D` / not merged, both | Changes |
| --- | --- | --- | --- |
| `gx` | 661 | 227 / 19 / 415 | 0 |
| `gx-website` | 8 | 3 / 0 / 5 | 0 |
| `calendar` | 8 | 2 / 0 / 6 | 0 |
| `blf` | 7 | 1 / 0 / 6 | 0 |
| `telegram-downloader` | 7 | 2 / 0 / 5 | 0 |
| `coloring` | 3 | 1 / 0 / 2 | 0 |
| `newsletter` | 3 | 2 / 0 / 1 | 0 |
| `dfl` | 1 | 1 / 0 / 0 | 0 |
| `dotfiles`, `scratchpad` | 0 | | 0 |
| `scratch` | no git repo | | |

`gx` has 3 merge commits with their own change on branches and not on `main` (of 19):
`b97ad275e` (`prototype/multi-repo-settings-secondary-repos`), `3a0cc8232`
(`prototype/better-mocks2-review-look`) and `bf2f58745`
(`wip/ready-follow-ups-21-web-tests`). All three branches are not merged, with and without
the rules.

## Fixture cases

`fixture.sh`, 20 branches. "Merged" means `-D`.

| Case | Without rules | With rules |
| --- | --- | --- |
| merge commit with own change, nothing else ahead | merged | **not merged** |
| picked commit, then a merge with own change | merged | **not merged** |
| the same on an iteration branch (epic baseline) | merged | **not merged** |
| merge that changes only a file mode, or only a space | merged | **not merged** |
| conflict resolved by hand after the commits were picked | merged | **not merged** |
| `-s ours` merge (drops main's change) | merged | **not merged** |
| octopus with own change | merged | **not merged** |
| clean octopus | merged | **not merged** (safe, see below) |
| picked commit, then a clean merge | merged | merged |
| only a clean merge | merged | merged |
| merge with own change, branch then squashed to main | merged (squash) | merged (squash) |
| merge's own change later committed on main too | merged | merged (squash) |
| only the trailing newline, CRLF or indentation differs | merged | **not merged** |

`--verbatim` gives the same patch id from `log -p` (commit match) and from `diff` (squash
match): 0 differences on 3000 `gx` commits.

## Edge cases in the rule

1. **Octopus merges are skipped by `--remerge-diff`.** Git prints "Skipping remerge-diff
   for octopus merges" and no diff (`log-tree.c`, `log_tree_diff`, read at v2.54.0; same
   warning seen on 2.98.0). Count parents and treat 3 or more as "has own changes".
   `gx` has no octopus merge today. Other repos were not counted.
2. **It writes temporary objects**, in `objects/tmp_objdir-remerge-diff-XXXXXX` inside the
   repo, and discards them (`log-tree.c`, `tmp-objdir.c`, v2.54.0). `git prune` cleans a
   folder left by a crash (comment in `tmp-objdir.c`). The probe sent them to a scratch
   folder with `GIT_OBJECT_DIRECTORY`; writing inside the repo was not timed.
3. **It can fail with exit code 0.** With a read-only `objects` folder, git prints
   "unable to create temporary object directory", shows **no commit** and exits 0. Code
   that reads "no files listed" as clean would then force-delete. Require one record per
   commit asked; a missing one means not proven.
4. **It runs custom merge drivers.** A driver named by an attribute file is executed
   during the scan, and its result is what the merge is compared with. A fixture driver
   that only ran `touch` made a hand-resolved merge look clean. No project has a
   `.gitattributes` on trunk, an `info/attributes` file, a user or system attribute file,
   or a merge driver setting today.
5. **Kept-file modify/delete conflicts list no file.** The patch output shows only a
   "remerge CONFLICT" header. The tree equals git's own re-merge, so no content is lost.
6. **A clean octopus is blocked** unless the squash check proves the branch. This is the
   price of guard 1, and the safe direction.
7. **`--verbatim` is stricter.** A pick that was re-indented or changed line endings on
   the way is now "not merged". No real branch is affected.

Not tested: merges of unrelated histories, submodule changes with `ignore` settings,
shallow clones, replace refs.

## Decided by default

- The rule runs only for branches that would pass without it, in one git call per scan.
- The merge fact is not cached.
- No verdict cache.
- Octopus merges count as having own changes; a missing `git log` record means not proven.
- Merge drivers are left as git runs them: no project has one.

## Probe commands

Real repos are only read. `$S` is a scratch folder, `$WT` a throwaway worktree of this repo
on this branch.

```bash
S=<scratch folder>
WT=<throwaway worktree of the gx repo>
P=(blf calendar coloring dfl dotfiles gx gx-website newsletter scratch scratchpad telegram-downloader)

# Put main.go in $WT/zzprobe, then:
go -C $WT build -o $S/p ./zzprobe
mkdir $S/objs

# Fixture, both rule sets
bash $S/fixture.sh $S/fx
env PROBE_VERBOSE=1 PROBE_OBJS=$S/objs $S/p repo $S/fx main
git -C $S/fx log --all --merges --remerge-diff --stat --format=COMMIT%x09%s%x09%p

# Patch ids from log -p against diff
$WT/scripts/proc-cap $S/p consist $WT 3000

# Timing
$WT/scripts/proc-cap bash $S/scans.sh $S/p $S/cache $S/objs

# Verdict changes on every real repo, and each repo's merge settings
env PROBE_OBJS=$S/objs $WT/scripts/proc-cap $S/p diff $P

# The merge fact alone
env PROBE_OBJS=$S/objs $WT/scripts/proc-cap $S/p own $WT

# Read-only object folder: error text, no record, exit 0
chmod -R a-w $S/fx/.git/objects
git -C $S/fx log --no-walk --diff-merges=remerge --name-only --format=COMMIT%x09%s conflict-resolved evil-alone; echo exit=$?
chmod -R u+w $S/fx/.git/objects

# Custom merge driver runs during remerge-diff (marker file appears, no file listed).
git -C $S/fx config merge.probe.driver "touch $S/driver-ran"
echo '* merge=probe' >$S/fx/.git/info/attributes   # written with an editor in the run
git -C $S/fx log --no-walk --diff-merges=remerge --name-only --format=COMMIT%x09%s conflict-resolved
```

### zzprobe/main.go

```go
// Command zzprobe times a whole Cleanup scan with a once-per-repo merge check,
// with and without the merge-commit rule and patch-id --verbatim. Read only on
// the scanned repos: git's temporary remerge objects go to PROBE_OBJS.
//
//	zzprobe scan <cachedir> <project>...   time a whole scan
//	zzprobe diff <project>...              both rule sets on pinned tips
//	zzprobe repo <dir> <trunk>             both rule sets on one folder
//	zzprobe own <dir>                      time the merge-commit fact alone
//	zzprobe consist <dir> <count>          patch id from log -p against diff
//
// env: RULES=1 (scan: both new rules), NOVERDICTCACHE=1, NOOWNCACHE=1,
// PROBE_OBJS=<scratch dir>, TRUNK_REV=<rev>, LABEL=<text>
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

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketgit"
)

const store = "/.local/share/gx/tickets"

var gitCalls atomic.Int64

func runEnv(dir string, env []string, stdin []byte, args ...string) ([]byte, error) {
	gitCalls.Add(1)
	cmd := exec.Command("git", append([]string{"--no-optional-locks"}, args...)...)
	cmd.Dir = dir
	if env != nil {
		cmd.Env = append(os.Environ(), env...)
	}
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

func run(dir string, stdin []byte, args ...string) ([]byte, error) {
	return runEnv(dir, nil, stdin, args...)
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

type branch struct{ name, tip, wtPath string }

type verdict struct {
	Merged bool
	Mode   string
	Proof  string
}

type item struct {
	branch
	epicTip string
}

type cache struct {
	PatchID  map[string]string
	Squash   map[string]string
	Base     map[string]string
	Own      map[string]bool // merge commit -> has changes of its own
	Verdicts map[string]verdict
}

func newCache() *cache {
	return &cache{PatchID: map[string]string{}, Squash: map[string]string{}, Base: map[string]string{}, Own: map[string]bool{}, Verdicts: map[string]verdict{}}
}

var timing = map[string]time.Duration{}

func timed(label string, f func()) {
	s := time.Now()
	f()
	timing[label] += time.Since(s)
}

var diffFlags = []string{"--full-index", "--no-textconv", "--no-ext-diff", "--no-color", "--no-renames"}

func patchIDs(dir, mode string, patch []byte) [][2]string {
	var res [][2]string
	for _, l := range lines(must(dir, patch, "patch-id", mode)) {
		if id, commit, ok := strings.Cut(l, " "); ok {
			res = append(res, [2]string{id, commit})
		}
	}
	return res
}

// objEnv keeps remerge-diff's temporary objects out of the scanned repo.
func objEnv(dir string) []string {
	objs := os.Getenv("PROBE_OBJS")
	if objs == "" {
		return nil
	}
	common := must(dir, nil, "rev-parse", "--path-format=absolute", "--git-common-dir")
	return []string{"GIT_OBJECT_DIRECTORY=" + objs, "GIT_ALTERNATE_OBJECT_DIRECTORIES=" + filepath.Join(common, "objects")}
}

// ownChanges asks one git log for every merge commit and returns the changed
// files of each (empty = the merge holds nothing of its own).
func ownChanges(dir string, env []string, shas []string) map[string][]string {
	res := map[string][]string{}
	if len(shas) == 0 {
		return res
	}
	out, err := runEnv(dir, env, []byte(strings.Join(shas, "\n")+"\n"),
		"log", "--no-walk=unsorted", "--stdin", "--diff-merges=remerge", "--name-only",
		"--no-renames", "--ignore-submodules=none", "--no-color", "--format=%x01%H")
	if err != nil {
		panic(err)
	}
	for _, rec := range strings.Split(string(out), "\x01") {
		f := strings.Fields(rec)
		if len(f) > 0 {
			res[f[0]] = f[1:]
		}
	}
	for _, s := range shas {
		if _, ok := res[s]; !ok {
			panic("no remerge record for " + s)
		}
	}
	return res
}

type set []uint64

func (s set) has(i int) bool { return s[i/64]&(1<<(i%64)) != 0 }

type graph struct {
	idx     map[string]int
	sha     []string
	parents [][]int
	nparent []int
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
		if out, err := run(dir, nil, "merge-base", a, b); err == nil {
			res[i] = strings.TrimSpace(string(out))
		}
	})
	for i, k := range miss {
		c.Base[k] = res[i]
	}
}

type stats struct{ verdictHits, newPatchIDs, ownAsked, ownNew, graphSize int }

func fast(dir, trunk string, items []item, c *cache, rules bool, st *stats) map[string]verdict {
	mode := "--stable"
	if rules {
		mode = "--verbatim"
	}
	verdictCache := os.Getenv("NOVERDICTCACHE") == ""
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
		if merged[it.name] {
			res[it.name] = verdict{true, "-d", "ancestor of trunk"}
		} else if v, ok := c.Verdicts[key(it)]; ok && verdictCache {
			res[it.name] = v
			st.verdictHits++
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
			g.parents = append(g.parents, ps)
			g.nparent = append(g.nparent, len(f)-1)
		}
	})
	st.graphSize = len(g.sha)
	isMerge := func(i int) bool { return g.nparent[i] > 1 }

	timed("patch ids of commits (log -p + patch-id)", func() {
		var miss strings.Builder
		var missing []string
		for i, s := range g.sha {
			if _, ok := c.PatchID[s]; !ok && !isMerge(i) {
				fmt.Fprintln(&miss, s)
				missing = append(missing, s)
			}
		}
		st.newPatchIDs += len(missing)
		if len(missing) == 0 {
			return
		}
		args := append([]string{"log", "-p", "--format=%H", "--no-walk=unsorted", "--stdin"}, diffFlags...)
		out, err := run(dir, []byte(miss.String()), args...)
		if err != nil {
			panic(err)
		}
		for _, s := range missing {
			c.PatchID[s] = ""
		}
		for _, p := range patchIDs(dir, mode, out) {
			c.PatchID[p[1]] = p[0]
		}
	})
	index := map[string][]int{}
	for i, s := range g.sha {
		if id := c.PatchID[s]; id != "" && !isMerge(i) {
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
			args := append([]string{"diff"}, diffFlags...)
			diff, err := run(dir, nil, append(args, b, tip)...)
			if err != nil {
				panic(err)
			}
			if ids := patchIDs(dir, mode, diff); len(ids) == 1 {
				out[i] = ids[0][0]
			}
		})
		for i, k := range miss {
			c.Squash[k] = out[i]
		}
	})

	need := map[string]bool{}
	asked := map[string]bool{}
	// hasOwn reports whether an unmerged merge commit holds its own change. An
	// unknown one is queued and the pass is repeated once it is known.
	hasOwn := func(onTip, onBase set) bool {
		own := false
		for i, s := range g.sha {
			if !isMerge(i) || !onTip.has(i) || onBase.has(i) {
				continue
			}
			asked[s] = true
			if g.nparent[i] > 2 { // remerge-diff skips octopus merges
				own = true
				continue
			}
			v, ok := c.Own[s]
			if !ok {
				need[s] = true
				continue
			}
			own = own || v
		}
		return own
	}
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
			if !onTip.has(i) || onBase.has(i) || isMerge(i) {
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
		blocked := false
		if missing == 0 {
			if rules && hasOwn(onTip, onBase) {
				blocked = true
			} else if total == 0 {
				return true, "only merge commits ahead"
			} else {
				return true, "every commit applied"
			}
		}
		if want := c.Squash[base+" "+tip]; want != "" {
			before := g.reach(base)
			for _, d := range index[want] {
				if onBase.has(d) && !before.has(d) {
					return true, "squash"
				}
			}
		}
		if blocked {
			return false, "merge commit with own change"
		}
		return false, ""
	}

	env := objEnv(dir)
	for {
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
					ok, proof := into(it.tip, b.tip)
					if ok {
						v = verdict{true, "-D", proof + " (" + b.label + ")"}
						break
					}
					if proof != "" {
						v.Proof = proof + " (" + b.label + ")"
					}
				}
				res[it.name] = v
				c.Verdicts[key(it)] = v
			}
		})
		if len(need) == 0 {
			break
		}
		var shas []string
		for s := range need {
			shas = append(shas, s)
		}
		sort.Strings(shas)
		st.ownNew += len(shas)
		timed("merge-commit rule (log remerge-diff)", func() {
			for s, files := range ownChanges(dir, env, shas) {
				c.Own[s] = len(files) > 0
			}
		})
		need = map[string]bool{}
	}
	st.ownAsked = len(asked)
	return res
}

func listBranches(dir string) []branch {
	var res []branch
	out := must(dir, nil, "for-each-ref", "--format=%(refname)%00%(objectname)%00%(worktreepath)", "refs/heads")
	for _, l := range lines(out) {
		f := strings.Split(l, "\x00")
		res = append(res, branch{name: strings.TrimPrefix(f[0], "refs/heads/"), tip: f[1], wtPath: f[2]})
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
			it.epicTip = tips[epic]
		}
		res = append(res, it)
	}
	return res
}

// mergeSetup reports what would change how git re-merges in this repo.
func mergeSetup(dir, trunkName string) string {
	cfg, _ := run(dir, nil, "config", "--get-regexp", "^(merge\\.|core\\.attributesfile|diff\\.algorithm)")
	var attrs []string
	for _, f := range lines(must(dir, nil, "ls-tree", "-r", "--name-only", trunkName)) {
		if filepath.Base(f) == ".gitattributes" {
			raw := must(dir, nil, "show", trunkName+":"+f)
			attrs = append(attrs, fmt.Sprintf("%s(merge= lines: %d)", f, strings.Count(raw, "merge=")+strings.Count(raw, "-merge")))
		}
	}
	info := must(dir, nil, "rev-parse", "--path-format=absolute", "--git-common-dir") + "/info/attributes"
	_, err := os.Stat(info)
	return fmt.Sprintf("merge config=%q gitattributes=%v info/attributes=%v", strings.TrimSpace(string(cfg)), attrs, err == nil)
}

func compare(label, dir, trunkName string) {
	fmt.Printf("-- %s: %s\n", label, mergeSetup(dir, trunkName))
	items := itemsOf(trunkName, listBranches(dir))
	trunk := must(dir, nil, "rev-parse", "--verify", trunkName+"^{commit}")
	var st0, st1 stats
	old := fast(dir, trunk, items, newCache(), false, &st0)
	neu := fast(dir, trunk, items, newCache(), true, &st1)
	count := func(m map[string]verdict) (d, D, not int) {
		for _, v := range m {
			switch v.Mode {
			case "-d":
				d++
			case "-D":
				D++
			default:
				not++
			}
		}
		return
	}
	a, b, c := count(old)
	d, e, f := count(neu)
	var changes []string
	for _, it := range items {
		o, n := old[it.name], neu[it.name]
		if os.Getenv("PROBE_VERBOSE") != "" {
			fmt.Printf("  %-36s without=%q %-36q with=%q %q\n", it.name, o.Mode, o.Proof, n.Mode, n.Proof)
		}
		if o.Merged != n.Merged || o.Mode != n.Mode {
			changes = append(changes, fmt.Sprintf("%s %s: without=%q %q with=%q %q", it.name, it.tip[:10], o.Mode, o.Proof, n.Mode, n.Proof))
		}
	}
	fmt.Printf("== %s: trunk=%s branches=%d without(-d/-D/not)=%d/%d/%d with=%d/%d/%d changes=%d merges_asked=%d\n",
		label, trunk[:10], len(items), a, b, c, d, e, f, len(changes), st1.ownAsked)
	for _, s := range changes {
		fmt.Println("    " + s)
	}
}

func scan(cacheDir, project, label string) {
	home := os.Getenv("HOME") + store
	root := ticketgit.ProjectRepoRoot(home, project)
	if root == "" {
		fmt.Printf("== %s: no repo\n", project)
		return
	}
	rules := os.Getenv("RULES") != ""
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
	if os.Getenv("NOOWNCACHE") != "" {
		c.Own = map[string]bool{}
	}
	var repo *git.Repo
	timed("open repo, load epics", func() {
		var err error
		repo, err = ticketgit.OpenRepoIn(home, root)
		if err != nil {
			panic(err)
		}
		dir, err := tickets.ProjectDirByName(home, project)
		if err != nil {
			panic(err)
		}
		if _, err = tickets.Load(dir); err != nil {
			panic(err)
		}
		if _, err = tickets.LoadArchived(dir); err != nil {
			panic(err)
		}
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
	broken := 0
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
	trunkRev := repo.Trunk
	if v := os.Getenv("TRUNK_REV"); v != "" {
		trunkRev = v
	}
	trunk := must(repo.Root, nil, "rev-parse", "--verify", trunkRev+"^{commit}")
	items := itemsOf(repo.Trunk, bs)
	var st stats
	res := fast(repo.Root, trunk, items, c, rules, &st)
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
	fmt.Printf("== %s [%s] rules=%v: total=%v branches=%d merged=%d live=%d broken=%d unreadable=%d verdict_hits=%d graph=%d new_patch_ids=%d merges_asked=%d merges_run=%d git_calls=%d cache_bytes=%d\n",
		project, label, rules, total.Round(time.Millisecond), len(items), merged, len(live), broken, bad.Load(), st.verdictHits, st.graphSize, st.newPatchIDs, st.ownAsked, st.ownNew, gitCalls.Load(), info.Size())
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

// own times the merge-commit fact on three sets of merge commits.
func own(dir string) {
	env := objEnv(dir)
	for _, set := range [][]string{
		{"rev-list", "--merges", "--min-parents=2", "--max-parents=2", "--branches", "--not", "main"},
		{"rev-list", "--min-parents=2", "--max-parents=2", "-200", "--all"},
		{"rev-list", "--min-parents=2", "--max-parents=2", "--all"},
	} {
		shas := lines(must(dir, nil, set...))
		start := time.Now()
		res := ownChanges(dir, env, shas)
		batch := time.Since(start)
		dirty := 0
		for _, f := range res {
			if len(f) > 0 {
				dirty++
			}
		}
		line := fmt.Sprintf("%v: merges=%d with_own_change=%d one_call=%v", set[1:], len(shas), dirty, batch.Round(time.Millisecond))
		if len(shas) <= 200 {
			start = time.Now()
			for _, s := range shas {
				ownChanges(dir, env, []string{s})
			}
			line += fmt.Sprintf(" one_call_each=%v", time.Since(start).Round(time.Millisecond))
		}
		fmt.Println(line)
	}
	fmt.Println("octopus merges:", len(lines(must(dir, nil, "rev-list", "--min-parents=3", "--all"))))
}

// consist checks that a commit gets the same patch id from the log -p stream
// (cherry match) and from diff parent..commit (squash match).
func consist(dir, mode, count string) {
	shas := lines(must(dir, nil, "rev-list", "--no-merges", "--min-parents=1", "-n", count, "main"))
	args := append([]string{"log", "-p", "--format=%H", "--no-walk=unsorted", "--stdin"}, diffFlags...)
	out, err := run(dir, []byte(strings.Join(shas, "\n")+"\n"), args...)
	if err != nil {
		panic(err)
	}
	stream := map[string]string{}
	for _, p := range patchIDs(dir, mode, out) {
		stream[p[1]] = p[0]
	}
	var differ atomic.Int64
	parallel(len(shas), 8, func(i int) {
		a := append([]string{"diff"}, diffFlags...)
		d, err := run(dir, nil, append(a, shas[i]+"^", shas[i])...)
		if err != nil {
			panic(err)
		}
		one := ""
		if ids := patchIDs(dir, mode, d); len(ids) == 1 {
			one = ids[0][0]
		}
		if one != stream[shas[i]] {
			differ.Add(1)
		}
	})
	fmt.Printf("%s: commits=%d differ=%d\n", mode, len(shas), differ.Load())
}

func main() {
	switch os.Args[1] {
	case "consist":
		consist(os.Args[2], "--stable", os.Args[3])
		consist(os.Args[2], "--verbatim", os.Args[3])
	case "diff":
		home := os.Getenv("HOME") + store
		for _, p := range os.Args[2:] {
			root := ticketgit.ProjectRepoRoot(home, p)
			if root == "" {
				fmt.Printf("== %s: no repo\n", p)
				continue
			}
			repo, err := ticketgit.OpenRepoIn(home, root)
			if err != nil {
				fmt.Printf("== %s: %v\n", p, err)
				continue
			}
			compare(p, repo.Root, repo.Trunk)
		}
	case "repo":
		compare(os.Args[2], os.Args[2], os.Args[3])
	case "own":
		own(os.Args[2])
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
# Throwaway repo for the merge-commit rule and --verbatim. Usage: fixture.sh <new dir>
set -eu
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null GIT_EDITOR=true
export GIT_AUTHOR_NAME=p GIT_AUTHOR_EMAIL=p@p GIT_COMMITTER_NAME=p GIT_COMMITTER_EMAIL=p@p
D=$1
git init -q -b main "$D"
cd "$D"

commit() { git add -A && git commit -q --allow-empty -m "$1"; }
main() { git switch -q main; }
start() { git switch -q -c "$1" "${2:-main}"; }
pick() { git cherry-pick "$@" >/dev/null; }
n=0
pad() { main && n=$((n + 1)) && echo p >"pad$n" && commit "pad$n"; }
# merge without committing, so a change can be added to the merge commit
mergeopen() { git merge -q --no-ff --no-commit "$@" >/dev/null 2>&1 || true; }

seq 1 40 >long.txt
printf 'a\nb\n' >nl.txt
echo x >mode.sh
echo gone >md.txt
commit init

# merge commit with its own change, nothing else ahead
pad
start evil-alone main~1
mergeopen main && echo e >evil1 && commit evil-alone

# picked commit, then a merge commit with its own change
start evil-after-pick
echo a >a1 && commit a1
git branch -q t
pad && git switch -q evil-after-pick && mergeopen main && echo e >evil2 && commit evil-after-pick
main && pick t && git branch -q -D t

# picked commit, then a clean merge: must stay merged
start clean-after-pick
echo a >a2 && commit a2
git branch -q t
pad && git switch -q clean-after-pick && mergeopen main && commit clean-after-pick
main && pick t && git branch -q -D t

# clean merge only
pad
start clean-alone main~1
mergeopen main && commit clean-alone

# merge commit that only changes a file mode
pad
start evil-mode main~1
mergeopen main && chmod +x mode.sh && commit evil-mode

# merge commit that only changes whitespace
pad
start evil-space main~1
mergeopen main && sed -i 's/^5$/5 /' long.txt && commit evil-space

# -s ours merge: throws main's change away
pad
start ours-strategy main~1
git merge -q --no-ff -s ours -m ours main

# conflict resolved by taking one side; both sides' commits are on main
start side
echo side >c.txt && commit side-c
main && echo main >c.txt && commit main-c
start conflict-take-side main~1
echo side >c.txt && commit same-as-side
mergeopen main && git checkout -q --ours c.txt && commit resolved-ours
main && git branch -q -D side
pick 'conflict-take-side^1' -X theirs
echo main >c.txt && commit restore-c

# modify/delete conflict resolved by keeping the modified file
start md-del
git rm -q md.txt && commit md-delete
git branch -q t
main && echo changed >md.txt && commit md-modify
git switch -q md-del && mergeopen main && git add md.txt && commit md-keep
main && git rm -q md.txt && commit md-delete-on-main && git branch -q -D t

# octopus with its own change
start o1
echo o1 >o1f && commit o1c
start o2
echo o2 >o2f && commit o2c
pad
start octo-evil main~1
mergeopen o1 o2 && echo e >evil3 && commit octo-evil
pad
# clean octopus: nothing of its own
start octo-clean main~1
git merge -q --no-ff -m octo-clean o1 o2
main && pick o1 o2
git branch -q -D o1 o2

# conflict resolved by taking one side; every commit is on main, no squash match
start other
echo other >c.txt && commit other-c
start conflict-resolved main
echo mine >c.txt && commit mine-c
echo d >d.txt && commit mine-d
git branch -q t1 HEAD~1
git branch -q t2
mergeopen other && git checkout -q --ours c.txt && commit resolved-ours
pad && pick t1 && git revert --no-edit HEAD >/dev/null && pick t2 other
git branch -q -D t1 t2 other

# merge with own change, then the whole branch squashed to main: squash proof
start evil-squashed
echo a >a4 && commit a4
pad && git switch -q evil-squashed && mergeopen main && echo e >evil4 && commit evil-squashed
main && git merge -q --squash evil-squashed >/dev/null && commit squash-evil

# iteration branch picked onto its epic, then a merge with its own change
start epic-a
echo e0 >e0 && commit e0
start ralph-loop/epic-a/iter-01 epic-a
echo i1 >i1 && commit i1
git branch -q t
git switch -q epic-a && echo p >ep && commit ep
git switch -q ralph-loop/epic-a/iter-01 && mergeopen epic-a && echo e >evil5 && commit iter-evil
git switch -q epic-a && pick t
main && git branch -q -D t

# own change in the merge that main later makes too
pad
start evil-also-on-main main~1
mergeopen main && echo same >same.txt && commit evil-also
main && echo same >same.txt && commit same-on-main

# --- patch-id cases ---
# only the trailing newline differs
start newline-differs
printf 'a\nb\nc' >nl.txt && commit nl-branch
main && printf 'a\nb\nc\n' >nl.txt && commit nl-main

# main took the content but not the chmod
start mode-dropped
echo z >>mode.sh
chmod -x mode.sh
printf 'm\n' >m.sh && chmod +x m.sh && commit md-branch
main && echo z >>mode.sh && printf 'm\n' >m.sh && commit md-main

# only CRLF differs
start crlf-differs
printf 'q\r\n' >crlf && commit crlf-branch
main && printf 'q\n' >crlf && commit crlf-main

# only indentation differs
start indent-differs
printf '  q\n' >ind && commit ind-branch
main && printf '    q\n' >ind && commit ind-main
pad
```

### scans.sh

```bash
#!/usr/bin/env bash
# Time whole scans with and without the new rules, interleaved.
# Usage: scans.sh <probe binary> <new cache dir> <scratch object dir>
set -eu
P=$1
C=$2
export PROBE_OBJS=$3
all=(blf calendar coloring dfl dotfiles gx gx-website newsletter scratch scratchpad telegram-downloader)
for i in 1 2 3; do
  for r in off on; do
    R=
    [[ $r == on ]] && R=1
    d=$C/$r-$i
    mkdir -p "$d/gx" "$d/all"
    uptime
    env RULES="$R" LABEL="first $i" "$P" scan "$d/gx" gx
    env RULES="$R" LABEL="second $i, verdicts cached" "$P" scan "$d/gx" gx
    env RULES="$R" NOVERDICTCACHE=1 LABEL="second $i, facts cached" "$P" scan "$d/gx" gx
    [[ $r == on ]] && env RULES=1 NOVERDICTCACHE=1 NOOWNCACHE=1 LABEL="second $i, merge fact not cached" "$P" scan "$d/gx" gx
    env RULES="$R" LABEL="all first $i" "$P" scan "$d/all" "${all[@]}"
    env RULES="$R" NOVERDICTCACHE=1 LABEL="all second $i, facts cached" "$P" scan "$d/all" "${all[@]}"
  done
done
for r in off on; do
  R=
  [[ $r == on ]] && R=1
  d=$C/$r-moved
  mkdir -p "$d"
  env RULES="$R" TRUNK_REV=main~50 LABEL="filled at main~50" "$P" scan "$d" gx
  env RULES="$R" NOVERDICTCACHE=1 LABEL="after main moved 50, facts cached" "$P" scan "$d" gx
done
```

## Sources

- `man git-log` (git 2.98.0), `--diff-merges=remerge`: re-merges two-parent merges into a
  temporary tree and shows the diff against the real merge commit.
- `man git-patch-id` (git 2.98.0): `--verbatim` strips no whitespace and implies `--stable`.
- git source at v2.54.0: `log-tree.c`, `tmp-objdir.c`, `builtin/patch-id.c`.
