# Affected Go packages for epic verify (map ticket gx:scheduled-full-test-runs/01)

Question: how should gx pick the affected Go packages for epic verify, and how much does it save?

## Summary

- One `go list -json` call gives the whole import graph in about 0.8 to 1.1 s on the gx repo (468 packages, warm build cache).
- Reverse dependents are a small graph walk over `Imports` (follow it all the way), plus a single hop over `TestImports` and `XTestImports`.
- On the 20 most recent merged epics the affected set is 0 to 357 packages (median about 337) of 468 when only changed `.go` files count. That is about 70 to 75 percent of all packages for most epics. Only 5 of 20 epics pick under half.
- 18 of 20 epics touch a full-suite fallback file. 17 of those do so only through `testutil/`. The other 3 touch `go.mod` and `go.sum`, `.gx/config.json` or `scripts/test.sh`.
- Today's `goDirs` picks only the changed directories (0 to 77 packages) with no dependents. The import graph picks far more of them, because a few hub packages are imported by almost everything.
- The graph misses: files read outside the package (testdata of another package, `skills/`, `docs/`, `scripts/`, `tygo.yaml`), `webui/dist` and other embeds, tests that build or run the gx binary and fakes, and generated outputs (tygo; there is no `go:generate` in the repo).

## 1. Computing reverse dependents

Command (source: `go help list`, fields `Imports`, `TestImports`, `XTestImports`, `EmbedFiles`, `TestEmbedFiles`, `XTestEmbedFiles`):

```
go list -json=ImportPath,Dir,Imports,TestImports,XTestImports,EmbedFiles,TestEmbedFiles,XTestEmbedFiles ./...
```

Run time on gx at `dd3649e74`: 1.10 s wall (0.41 s user) and 0.79 s wall on a second run, 468 packages, warm Go build cache. I did not measure a cold cache.

Rules the probe used:

1. `Imports` is the list of direct non-test imports. `-deps` is not needed: walking the reverse edges of `Imports` to a fixed point gives the transitive dependents.
2. Walk from the changed packages through reverse `Imports` edges to get set S.
3. Add every package that lists a member of S in `TestImports` or `XTestImports`. This is one hop only. A package whose test imports X is affected when X changes, but a package that imports that package is not (the test code is not compiled into the importer). So test edges must not be walked transitively.
4. A changed package is always in the set. Map a changed file to a package by walking up its directories to the first directory that `go list` knows.
5. `go list ./...` skips `testdata`, `_*` and `.*` directories, as `goDirs` does.

Caveat: the probe treats a changed `_test.go` file like any other changed file, so it over-counts when only test files changed (then only that package needs to run). A real implementation can add that rule: a package with only `_test.go` changes runs alone.

## 2. The 20 most recent merged epics

How epics were found. `git log --merges --first-parent main` does not list epics here: the 20 newest merges are mostly `Merge branch '<epic>-design' into '<epic>-impl'` design merges that change 0 to 24 files (for example `0ef516f52`, `b00ac8bcd`, `d11d286fe`). Epics land on trunk as squashed commits or as per-ticket commits whose subject starts with `<epic>-impl[-N]/` or `<epic>-impl[-N]:` (see `docs/adr/0055-epic-merges-squash.md`). So an epic is a group of first-parent commits on `main` with that prefix, and its diff is the union of the files those commits touch (for a squashed epic this equals `commit^..commit`). The 20 newest groups were taken, newest first.

The graph is the one at HEAD (`dd3649e74`), not the graph at each epic's merge commit. Files deleted or renamed since then have no package and are dropped. Counts are therefore approximate (a few packages either way).

Columns: commits, files in diff, `goDirs` = directories of changed `.go` files (today's default, no dependents), graph = packages picked from changed `.go` files, graph+files = also counts changed non-`.go` files in a package directory (needs the `EmbedFiles` or directory rule), fallback = files that match a full-suite fallback path.

| epic | commits | files | goDirs | graph (.go) | graph + other files | of 468 | fallback files (kinds) |
|---|---|---|---|---|---|---|---|
| spend-stats-hourly-spend-impl-2 | 1 | 37 | 5 | 147 | 150 | 468 | 2 (testutil/) |
| spend-stats-hourly-spend-impl-1 | 1 | 85 | 29 | 344 | 345 | 468 | 21 (go.mod, go.sum, testutil/) |
| usage-cost-watch-usage-by-group-impl | 1 | 59 | 20 | 345 | 346 | 468 | 10 (testutil/) |
| usage-cost-watch-changed-file-check-cost-impl | 1 | 2 | 0 | 0 | 178 | 468 | 0 |
| usage-cost-watch-verify-cost-impl | 1 | 94 | 20 | 350 | 350 | 468 | 9 (.gx/config.json, testutil/) |
| chat-question-tab-impl | 1 | 54 | 7 | 339 | 340 | 468 | 7 (testutil/) |
| multi-impl-slice-pages-impl-1 | 1 | 91 | 26 | 320 | 323 | 468 | 16 (testutil/) |
| usage-cost-watch-review-merge-cost-impl-3 | 1 | 44 | 9 | 320 | 321 | 468 | 2 (testutil/) |
| usage-cost-watch-review-merge-cost-impl-2 | 16 | 92 | 31 | 352 | 354 | 468 | 8 (testutil/) |
| usage-cost-watch-review-merge-cost-impl-1 | 4 | 18 | 7 | 190 | 192 | 468 | 2 (testutil/) |
| multi-impl-slices-impl | 33 | 158 | 40 | 323 | 324 | 468 | 9 (testutil/) |
| usage-cost-watch-evolve-cost-impl | 6 | 21 | 9 | 342 | 343 | 468 | 0 |
| multi-impl-slice-list-impl | 31 | 172 | 43 | 319 | 322 | 468 | 19 (testutil/) |
| sidebar-project-name-impl | 11 | 22 | 6 | 24 | 137 | 468 | 9 (testutil/) |
| usage-non-subscription-impl | 29 | 134 | 33 | 334 | 335 | 468 | 23 (testutil/) |
| design-to-initiative-impl | 30 | 120 | 31 | 341 | 343 | 468 | 6 (testutil/) |
| pace-judges-impl | 17 | 108 | 30 | 342 | 344 | 468 | 20 (testutil/) |
| logout-impl | 142 | 410 | 77 | 357 | 360 | 468 | 58 (scripts/test.sh, testutil/) |
| better-charts-impl | 28 | 100 | 18 | 210 | 218 | 468 | 15 (testutil/) |
| optimize-ticket-writing-impl | 89 | 301 | 62 | 350 | 351 | 468 | 27 (testutil/) |

(The `goDirs` column counts changed packages before expansion; the graph columns count packages after reverse-dependent expansion. The "of 468" column is the total at HEAD.)

Readings:

- Graph (.go) picks 0 to 357 of 468, median about 337 (72 percent). Five epics pick under half: sidebar-project-name-impl (24), spend-stats-hourly-spend-impl-2 (147), usage-cost-watch-review-merge-cost-impl-1 (190), better-charts-impl (210) and the docs-and-skills epic (0, or 178 once embeds count). So the saving over a full run is about 28 percent for a typical epic, large only for small or UI-only epics.
- Hub packages explain it. Packages reached through `Imports` from one package: `brief` 303, `server/wire` 176, `check` 158, `sound` 134, `skills` 131, `webui` 74, `testutil/agentfake` 34. A change to any of the big ones pulls in most of the repo.
- Fallback: 18 of 20 epics touch a fallback path. 17 of them touch `testutil/` (almost always `testutil/gxfixture/...` or `testutil/agentfake/...`). Three also touch another one: `go.mod` and `go.sum` (spend-stats-hourly-spend-impl-1), `.gx/config.json` (usage-cost-watch-verify-cost-impl), `scripts/test.sh` (logout-impl). Only 2 of 20 epics (the docs-and-skills epic and usage-cost-watch-evolve-cost-impl) touch no fallback path. If `testutil/` is made a graph input instead of a fallback (it is ordinary Go packages: 41 other packages depend on `testutil`, and none depend on `testutil/gxfixture`, which is a `main` package), only 3 of 20 epics need the full suite.
- `usage-cost-watch-changed-file-check-cost-impl` changed only a doc and `skills/gx-implement/SKILL.md`. The `.go` graph picks 0 packages, but the skill file is embedded in package `skills`, so a graph that knows `EmbedFiles` picks 178 packages (131 that import `skills`, plus their tests).

## 3. Cases the import graph misses

Each example is a real file in the gx repo at `dd3649e74`.

### 3.1 Tests that read files outside their own package

`go list` cannot see `os.ReadFile` paths. A change to the file does not change any Go package, so it picks nothing even though a test reads it.

- Other package's testdata: `cmd/serverapi/server_agents_test.go:35` reads `../../agentlog/testdata/out.jsonl` and `out.golden`. A change to `agentlog/testdata/` picks `agentlog` only (and `goDirs` skips `testdata` entirely), but `cmd/serverapi` fails.
- Skills text: `config/skills_test.go:20` reads `skills/gx-code-review/SKILL.md`; `testutil/mocklint/mocklint_test.go:94` reads `../../skills/gx-prototype/switcher-snippet.html`.
- Docs and schemas: `config/registry/schema_test.go:64` reads `docs/config-schema.json` and `docs/project-schema.json`; `server/web/web_tls_test.go:89` reads `docs/config-schema.json`; `testutil/agentfake/codex/codex_test.go:25` reads `docs/specs/codex-support-fixtures/rollouts/plain-turn.jsonl`.
- Scripts: `cmd/schedules/aftership_test.go:13` reads `scripts/after-ship-watch.prompt.md`; `ralphloop/metrics/pricing_parity_test.go:23` reads `scripts/authoring-cost.py`.
- Source and config of other packages: `server/wire/tygo_test.go:47` reads `tygo.yaml` and `ralphloop/agent/agent.go`; `ui/tickets/queue/header/summary_test.go:61` parses `server/wire/epiclist.go`; `ralphloop/ticketops/pauseticket_guard_test.go:28` walks the whole repo root.

### 3.2 Embedded files, `skills/` and `webui/dist`

`go list` reports `EmbedFiles`, so these are solvable if the tool reads them. Packages with embeds today: `claudedoctor`, `codexdoctor`, `mockcapture`, `skills`, `sound`, `testutil/gxfixture`, `testutil/gxfixture/spec/splitdesign`, `webui`.

- `skills/bundle.go:19` embeds roughly 60 skill directories. `skills/bundle_test.go:227` checks the embed against the directories on disk. A change to a `SKILL.md` has no `.go` file, so the file-to-package step must use `EmbedFiles` (and also pick tests that parse skill text, such as `skills/skilltext/check_rules_test.go`). 131 packages import `skills`.
- `webui/webui.go:15` embeds `all:dist` (only `dist/.gitkeep` is committed). A change under `webui/dist` or `webui/src/pwa/devWorker.js` (embedded at line 20) affects `webui` and the 74 packages that import it. Tests can behave differently when `dist/index.html` exists (`brief/playwright_test.go:910`, `cmd/check/check_record_test.go:430`, `cmd/brief/brief_base_node_test.go:54`). A built `dist` is a build output, not a source file, so a diff never contains it.
- Embedded testdata: `claudedoctor/fixtures.go:21` embeds `testdata/*.jsonl` and `codexdoctor/fixtures.go:20` embeds `testdata/rollouts/*.jsonl` and `testdata/streams/*.jsonl`. `goDirs` skips every `testdata` path, so a change there is lost, while `EmbedFiles` covers it.

### 3.3 Tests that build or run the gx binary or fakes

The test depends on another package's `main` as a binary, not as an import. No import edge exists.

- `claudedoctor/doctor_test.go:452`: `go build -o <dir>/gx github.com/elentok/gx`. It depends on every package the binary links (the whole repo) with no import edge to most of them.
- `server/sessions/askflows/askhook_test.go:35`: same, builds `github.com/elentok/gx`.
- `testutil/agentfake/codex/codexhooks_test.go:140`: `go build -o <gx> ../../..`.
- `scripts/soak_test.go:48`: `go build -o <dir>/gx .`.
- Fakes built by path: `testutil/ghfake/build.go:40` (`testutil/ghfake/cmd/gh`), `testutil/claudefake/build.go:42`, `testutil/vitefake/vitefake_test.go:28`, `nativerunner/builtfakes_test.go:75`, `nativerunner/ptycodex/support_test.go:69`.
- Fixture server: `testutil/gxfixture/fakebin/fakebin.go:17` and `testutil/gxfixture/fixturetest/fixturetest.go:116` run `go build -tags gxfixture`; `testutil/spendspeed/fixture.go:90` runs `go run <fixturePkg>`. Note the build tag `gxfixture`: `go list` without `-tags gxfixture` hides files that carry the tag, so those imports are invisible unless the same tags are passed.

Safe rule: a package that builds the root binary (`github.com/elentok/gx` or `.`) is a dependent of every package; treat a change to any non-test Go package as affecting it. Those four root-binary tests are known by name, so a list works.

### 3.4 `go:generate` and generated outputs

- There is no `//go:generate` line in the repo (searched with `rg "go:generate" -t go`: no hit).
- Generated output exists anyway. `Makefile:41` runs `go run github.com/gzuidhof/tygo@v0.2.21 generate` to write `webui/src/generated/server.ts` and `ops.ts` from the server wire types. `server/wire/tygo_test.go:249` and `:278` read those outputs and fail when they are stale. A change to a wire type picks `server/wire` through the graph, but a change to `tygo.yaml` or to a generated TypeScript file is outside the Go graph.
- The config schemas `docs/config-schema.json` and `docs/project-schema.json` are generated from `config/registry` (`config/registry/schema_test.go:64`), and `server/web/web_tls_test.go:89` reads one. A registry change picks `config/registry` but not `server/web` through an import edge from the schema file.
- `go.mod` and `go.sum` change every package's build; this is the one real full-suite fallback the graph cannot express.

## 4. Recommendation

- Use `go list -json=...` as above. Add `EmbedFiles` handling so `skills/**`, `webui/**` and testdata embeds map to their package.
- Keep a short list of "reads outside the package" and "builds the binary" edges as a data file, not as guesses: the examples above are about 20 tests. Better: add the owner package to each of them as an explicit dependency the checker knows.
- Do not make `testutil/` a fallback by name. It is ordinary Go packages in the graph. Keep `go.mod`, `go.sum`, `.gx/config.json`, `scripts/test.sh` and `Makefile` as fallback. That would send 3 of the last 20 epics to the full suite.
- Be honest about the saving: about 25 to 30 percent fewer packages for a typical epic, bigger for UI-only epics, because `brief`, `server/wire`, `check`, `sound` and `skills` are hubs. A cheaper win may be to split those hubs or to scope by test files that actually changed.

## Probe commands

```
SCRATCH=<scratchpad dir>
WT=<path of a gx checkout at dd3649e74 or later>
cd $WT
time go list -json=ImportPath,Dir,Imports,TestImports,XTestImports,EmbedFiles,TestEmbedFiles,XTestEmbedFiles ./... > $SCRATCH/pkgs.json
python3 -I $SCRATCH/affected.py $WT $SCRATCH/pkgs.json
python3 -I $SCRATCH/hubs.py $SCRATCH/pkgs.json
rg -n "go:embed|go:generate" $WT -t go
rg -n "\"go\", \"(build|run|install)\"" $WT -t go -g "*_test.go" -g "testutil/**"
rg -n "\"\.\./\.\./|webui/dist|\"skills\"" $WT -t go -g "*_test.go"
```

`$SCRATCH/affected.py` (epic groups from first-parent commits on `main`):

```python
import json, subprocess, sys, re, os

WT = sys.argv[1]
PKGS = sys.argv[2]
raw = open(PKGS).read()
dec = json.JSONDecoder()
pkgs = []
i = 0
while i < len(raw):
    while i < len(raw) and raw[i].isspace():
        i += 1
    if i >= len(raw):
        break
    o, i = dec.raw_decode(raw, i)
    pkgs.append(o)
bydir = {os.path.relpath(p["Dir"], WT): p["ImportPath"] for p in pkgs}
rev = {}
trev = {}
for p in pkgs:
    for d in p.get("Imports", []) or []:
        rev.setdefault(d, set()).add(p["ImportPath"])
    for d in (p.get("TestImports") or []) + (p.get("XTestImports") or []):
        trev.setdefault(d, set()).add(p["ImportPath"])

FULL = re.compile(r"^(go\.mod|go\.sum|\.gx/config\.json|scripts/test\.sh|Makefile|testutil/)")


def affected(changed):
    seen = set(changed)
    stack = list(changed)
    while stack:
        c = stack.pop()
        for r in rev.get(c, ()):
            if r not in seen:
                seen.add(r)
                stack.append(r)
    out = set(seen)
    for c in seen:
        out |= trev.get(c, set())
    return out


def owner(f):
    d = os.path.dirname(f) or "."
    while True:
        if d in bydir:
            return bydir[d] if (d != "." or f.endswith(".go")) else None
        if d in (".", ""):
            return None
        d = os.path.dirname(d) or "."


out = subprocess.check_output(
    ["git", "-C", WT, "log", "--first-parent", "main", "-n", "4000", "--name-only", "--format=@@%h\t%s"], text=True
)
epics = {}
order = []
for chunk in out.split("@@")[1:]:
    ls = chunk.split("\n")
    sha, subj = ls[0].split("\t", 1)
    files = [x for x in ls[1:] if x.strip()]
    m = re.match(r"^([a-z0-9-]+-impl(?:-\d+)?)(?:/|:)", subj)
    if not m:
        continue
    n = m.group(1)
    if n not in epics:
        if len(epics) == 20:
            continue
        epics[n] = [0, set(), sha]
        order.append(n)
    epics[n][0] += 1
    epics[n][1].update(files)
print("total packages:", len(pkgs))
print("epic | head sha | commits | files | goDirs dirs | changed any-file pkgs | affected(go) | affected(all) | full-fallback")
for name in order:
    nc, fs, sha = epics[name]
    files = sorted(fs)
    full = [f for f in files if FULL.match(f)]
    gofiles = [f for f in files if f.endswith(".go")]
    cg = {owner(f) for f in gofiles if "testdata" not in f.split("/")} - {None}
    ca = cg | ({owner(f) for f in files if not f.endswith(".go") and "/" in f} - {None})
    print(name, sha, nc, len(files), len(cg), len(ca), len(affected(cg)), len(affected(ca)), len(full),
          sorted({("testutil/" if f.startswith("testutil/") else f) for f in full}) or "-")
```

`$SCRATCH/hubs.py` (reverse-import closure size of a few hub packages):

```python
import json, sys
raw = open(sys.argv[1]).read().rstrip()
dec = json.JSONDecoder()
pkgs = []
i = 0
while i < len(raw):
    while raw[i].isspace():
        i += 1
    o, i = dec.raw_decode(raw, i)
    pkgs.append(o)
rev = {}
for p in pkgs:
    for d in p.get("Imports") or []:
        rev.setdefault(d, set()).add(p["ImportPath"])


def closure(c):
    seen = {c}
    st = [c]
    while st:
        x = st.pop()
        for r in rev.get(x, ()):
            if r not in seen:
                seen.add(r)
                st.append(r)
    return seen


M = "github.com/elentok/gx/"
for n in ["skills", "webui", "testutil", "testutil/gxfixture", "testutil/agentfake", "server/wire", "check", "mockcapture", "sound", "brief"]:
    print(n, len(closure(M + n)))
print("pkgs with embed files:", [p["ImportPath"].replace(M, "") for p in pkgs if p.get("EmbedFiles")])
print("total", len(pkgs))
```

Notes on the probe: the closure sizes from `hubs.py` include the package itself. No test suite was run.
