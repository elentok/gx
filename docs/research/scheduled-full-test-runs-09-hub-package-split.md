# Hub package split to shrink the affected test set (map ticket gx:scheduled-full-test-runs/09)

Question: which hub packages should be split, and along which lines, to shrink the affected test set the most?

All numbers are measured on the gx repo at commit `dd3649e74` (468 packages, `go list ./...`), on the same 20 epics as `docs/research/scheduled-full-test-runs-01-affected-go-packages.md` (branch `research/scheduled-full-test-runs-affected-go-packages`). The baseline reproduces: median 336.5 of 468 packages (71.9 percent), mean 282.

## Summary

- The five named hubs are the wrong target. Splitting each one perfectly (the finest split its dependents allow) moves the median share from 71.9 percent to: `brief` 71.9, `check` 71.5, `sound` 71.9, `skills` 71.9, `server/wire` 69.7. All five together: 69.2 percent.
- Why: `brief` has only 15 direct importers, `check` 15, `sound` 6, `skills` 8 (only `server/wire` has 118). Their reverse closures (303, 158, 134, 131) are big because a few direct importers (`server`, `server/projects`, ...) are themselves in a 249-package "tail" (every `cmd/*`, `server/*`, `ui/*`, `ralphloop/*`, `testutil/gxfixture/*` package) that any of 42 low-level packages reaches. `brief` is also changed in only 1 of the 20 epics, `sound` in 0, `check` in 0.
- The real hubs are different. Ranked by a greedy search (finest split per hub, best next hub each round): `ui` (64.6 percent), `server/wire` (62.4), `nativerunner` (58.2), `ralphloop/agent` (56.4), `tickets` (55.8), `tickets/ticketgit` (54.3), `testutil/agentfake`, `harness`, `selfbuild`, `tickets/schema` (52.0), ... 16 hubs reach 50.3 percent. A perfect split of every package reaches 46.6 percent (median 218), so this is the floor.
- Cheapest big win: `ui` imports only 3 module packages, and one symbol, `ui.Settings` (`ui/settings.go`, 75 lines), carries the imports of `config` (reverse closure 285) and `ralphloop/agent` (248). Moving that one type to its own package cuts the median from 71.9 to 64.6 percent (-7.3 points) and is as good as a full 94-group split of `ui`.
- Two more cheap quarantines (move only the symbols that import heavy packages): `ralphloop/agent` (10 of 43 symbols) and `tickets/mockcheck` (2 of 19 symbols) leave the median unchanged but cut the mean (258 to 253) and single epics (review-merge-cost-impl-3: 282 to 208). `nativerunner` (50 of 95 symbols, 3152 of 3331 lines) takes the median to 60.1 percent but is a real redesign.
- Test-only imports inflate the sets: dropping the one-hop test edges takes the median from 336.5 to 297.5 (-8.3 points). But those edges are real (a test that imports a changed package must run). `testutil` seeds are not the problem (dropping them: 335.0). Instead 46 of the 77 `testutil/*` packages are in a typical affected set.
- Recommendation: ship the affected-package selection first (the split only improves its percentage), and do the splits as a separate follow-up Slice, "dependency diet", starting with the `ui.Settings` extraction. Do not split `brief`, `check`, `sound` or `skills` for this goal. `server/wire` gives 2.2 points for roughly 900 edited files: not now.

## Method

1. `go list -json=...,GoFiles,TestGoFiles,XTestGoFiles ./...` gives the import graph (Probe commands, step 2).
2. `symuse.go` (stdlib `go/parser` only, no type checking) parses one hub package and all its direct importers. It records: every top-level symbol with its file and line count; symbol-to-symbol dependencies inside the hub (identifier match, methods are attached to their receiver type, `init` functions are their own symbols); which module packages each symbol imports; and which hub symbols each importer file uses (prod files and test files apart, with use counts).
3. `sim.py` rewrites the import graph for a split and recomputes the affected set of each epic, with the same rules as the earlier probe (reverse `Imports` closure, plus one hop over `TestImports`/`XTestImports`; epic seeds are the packages of changed `.go` files). A split package is a set of new packages: each importer edge goes only to the new packages whose symbols it uses; each new package imports only what its symbols import, plus the other new packages it depends on; the old package stays as a test-only node that imports all new packages (it holds the hub's own tests). A changed hub file seeds only the new packages that hold its symbols. A changed file that is no longer in the hub at HEAD seeds all new packages (conservative). Affected counts map new packages back to the old package, so shares stay comparable to 468.
4. Three split modes. `need` (finest split induced by the dependents): a symbol is needed by an importer if the importer uses it or anything it reaches inside the hub; symbols with the same set of needing importers form one new package. This is acyclic by construction (checked) and is the best any split can do for these dependents. `file`: one new package per source file (files that depend on each other in a cycle are merged). `cut` ("quarantine"): two new packages. `iso` holds every symbol that imports a chosen heavy package, directly or through a hub dependency, and imports `core`; `core` keeps the rest and keeps the old import path.
5. Greedy search: each round adds the hub whose split lowers the mean affected count of the 20 epics the most. `greedy.py` uses `need` splits on all 415 packages that have importers; `greedy2.py` uses `cut` splits whose heavy set is every import with a reverse closure of 200 or more.

## Direct use of the five named hubs

Direct importers come from the graph (`hubinfo.py`); used symbols come from `symuse.go`.

| hub | files | symbols | direct prod importers | test-only importers | closure | module imports |
|---|---|---|---|---|---|---|
| `brief` | 16 | 286 | 15 | 2 | 303 | 6 |
| `server/wire` | 39 | 747 | 118 | 28 | 176 | 14 |
| `check` | 17 | 177 | 15 | 2 | 158 | 8 |
| `sound` | 1 | 14 | 6 | 2 | 134 | 1 |
| `skills` | 18 | 114 | 8 | 7 | 131 | 0 |

Findings per hub:

- `brief`. Seven direct importers use almost nothing: `server`, `server/devbuild`, `server/harness`, `server/limits`, `server/projects` and `commandlist` call only `brief.LookPath` (`brief/env.go:38`); `selfbuild` uses `LookPath` and `LostCache`; `server/servertest` uses the constant `EnvArtifactPrefix`. Example sites: `server/rootroutes.go:121`, `server/devbuild/devbuild.go:275`, `server/harness/harnesspath.go:14`, `commandlist/claude.go:127`, `selfbuild/selfbuild.go:105,156`, `server/projects/codexgocache.go:25`. Three more importers (`brief/cleancache`, `brief/conflicts`, `brief/loggrep`) use exit codes and `CantRun`/`Unit`. The index reader (`IndexEntry`, `ScanIndex`, `ReadIndex`, `MarkIndex`) serves `cmd/evolve`, `suitehealth`, `cmd/check`, `check`, `cmd/brief`. Only `check` and `cmd/brief` use the tool runners (`GoTest`, `GoBuild`, `Vitest`, `Tsc`, `Biome`, `Playwright`). The 14 files `args, baseprep, brief, checklog, failures, gobuild, gotest, index, indexfields, node, playwright, render, sweep, webbuild` form one dependency cycle (`brief.go` holds the tool registry and the shared types), so a file split is impossible; only a symbol split works. Best split (`need`): 13 packages. Disjoint groups: `LookPath` alone (needed by 15 importers), exit codes, the index reader, the 227-symbol core (`Run`, tools, render), `check`-only and `cmd/brief`-only parts.
- `server/wire`. 118 importers, 747 symbols in 39 files (38 hold symbols) that are almost all independent (36 dependency components; only `sessions.go`+`sessiontypes.go` and `epicdetail.go`+`epiclist.go` depend on each other in a cycle). The importers use disjoint domains: for example `server/epics*` use epic detail/list types, `cmd/limits` uses limits types, `server/stats` the stats types. The repo already splits this package by domain: `server/wire/statsspend`, `checkstatus`, `claudeusage`, `initiative`, `epicslice`, `diffwire`, `ops`, `spendlimit`, `ticketwriting`, `judges`, `prompttext`, `reqorigin` exist. The finest `need` split makes 396 groups; a per-file split makes 36 packages.
- `check`. Importers use disjoint slices: `cmd/check`/`cmd/tickets`/`cmd/evolve`/`suitehealth` use the run records (`Record`, `ReadRecords`, `Status*`, `Kind*`); `server/projects`, `server/settingsapi`, `cmd/project`, `ralphloop/deps` use project config (`ParseConfig`, `LoadConfig`, `RepoChecks`, `MainConfigPath`, `LoadSetup`); `tickets/ticketspec` and `sizeguard` use size limits (`SizeLimits*`, `MatchGlob`); `server/sched` and `testutil/gxfixture` use `ReadWaiting`/`Waiting`; `cmd/check` alone uses `Run`, `Preflight`, `SweepOrphansNow`. Best split: 24 groups. A file split gives 10 packages.
- `sound`. One file, 14 symbols, 6 importers. `ralphloop/notify` and `server/servertest` use only `Name`; `server` alone uses `NewSystemPlayer`/`Player`. Best split: 5 packages of 1 to 10 symbols. Pointless: nothing else is gained.
- `skills`. 8 prod importers, 13 groups in the best split. `cmd/skills` uses 50 symbols (install, uninstall, bundle, manifest); the other importers use 1 to 3 each: `rootgroup`/`migrations`/`testutil/gxfixture/limitseed` use `JudgeSignature`, `server/sched` uses `JudgePrompt`, `server/judges` uses `PersonNoteStartFormat`/`PersonNoteEndFormat`, `cmd/ticketsreview` uses `ClaudeSkillsRoot`/`CodexSkillsRoot`, `server` uses `ReadProblem`/`StatusPath`. The package has no module imports, so a change in `skills` reaches its 8 importers' closure only; the 131 comes from `server` and `cmd/skills`.

## Simulated splits on the 20 epics

Median affected packages of 468 (median share). Epics in table order of the earlier research (newest first). `need` = finest split per hub. Mean is the mean over the 20 epics.

| option | packages split | median | share | mean | change in median |
|---|---|---|---|---|---|
| baseline | none | 336.5 | 71.9 % | 282 | 0 |
| `brief` | 13 new packages | 336.5 | 71.9 % | 282 | 0.0 |
| `check` | 24 | 334.5 | 71.5 % | 281 | -0.4 |
| `sound` | 5 | 336.5 | 71.9 % | 282 | 0.0 |
| `skills` | 13 | 336.5 | 71.9 % | 282 | 0.0 |
| `server/wire` (`need`) | 396 | 326.0 | 69.7 % | 274 | -2.2 |
| `server/wire` (per file) | 36 | 329.0 | 70.3 % | 277 | -1.6 |
| `brief` + `server/wire` (`need`) | 13 + 396 | 326.0 | 69.7 % | 274 | -2.2 |
| all five (`need`) | 13+396+24+5+13 | 324.0 | 69.2 % | 273 | -2.7 |
| all five (wire/check/skills per file) | 13+36+10+5+9 | 329.0 | 70.3 % | 277 | -1.6 |
| every package, `need` (floor) | all 415 with importers | 218.0 | 46.6 % | 188 | -25.3 |

Per epic result of the best five-hub option and of the floor are in the Probe commands output (`per epic:` line). With all five hubs split (`need`) the epics move by 5 to 23 packages each (largest: better-charts-impl 210 to 187, optimize-ticket-writing-impl and verify-cost 350 to 333/340); the epics that change `server/wire` gain most.

Why nothing moves: each epic changes several packages with a reverse closure of 270 to 340 (`tickets`, `tickets/schema`, `transcript`, `codexsession`, `config`, `fsutil`, `git`, ...). The common tail of all packages with a closure of 250 or more is 249 packages (53 percent of 468): all `cmd/*`, `server/*`, `ui/*`, `ralphloop/*`, `testutil/gxfixture/*`. A split of `brief` removes edges only from those packages that do not use the part that changed, and almost every epic changes some other low-level package that reaches the same tail.

## Which hubs matter

Greedy `need` splits (each row adds one hub to the rows above; median of the 20 epics):

| round | hub added | median | share | mean |
|---|---|---|---|---|
| 0 | none | 336.5 | 71.9 % | 282.4 |
| 1 | `ui` | 302.5 | 64.6 % | 257.6 |
| 2 | `server/wire` | 292.0 | 62.4 % | 249.6 |
| 3 | `nativerunner` | 272.5 | 58.2 % | 241.7 |
| 4 | `ralphloop/agent` | 264.0 | 56.4 % | 236.3 |
| 5 | `tickets` | 261.0 | 55.8 % | 232.1 |
| 6 | `tickets/ticketgit` | 254.0 | 54.3 % | 229.4 |
| 7 | `testutil/agentfake` | 250.0 | 53.4 % | 226.9 |
| 8 | `harness` | 249.0 | 53.2 % | 224.9 |
| 9 | `selfbuild` | 249.0 | 53.2 % | 223.3 |
| 10 | `tickets/schema` | 243.5 | 52.0 % | 222.0 |
| 14 | `ralphloop/metrics` (after `ralphloop/merge`, `git`, `check`) | 240.5 | 51.4 % | 216.8 |
| 16 | `testutil/gxfixture/spec` (after `tickets/ticketlog`) | 235.5 | 50.3 % | 214.9 |
| 20 | `agentrunner/claudeui` | 234.5 | 50.1 % | 211.1 |

Rounds 11 to 13 (`ralphloop/merge`, `git`, `check`) did not change the median (243.5); round 15 (`tickets/ticketlog`) took it to 236.5. All round lines are printed by `greedy.py`. The hubs the earlier research named (`brief`, `check`, `sound`, `skills`) are not in the first 20 rounds except `check` at round 13 (-1.1 mean). `server/wire` is the only named hub that matters.

A hub is valuable when it is a bridge: a package that imports a low-level package that reaches the tail (`config`, `ralphloop/agent`, `tickets`, `tickets/schema`, `transcript`, `agentrunner`) and is imported by many packages that do not need that import. `ui` is the clearest case: 59 importers, closure only 67, 3 module imports.

## Cheap alternative: quarantine the symbols that carry the heavy import

Instead of a full split, move only the symbols that import a heavy package (directly or through their own hub dependencies) to a new package that imports the old one. The old package keeps its path and loses the heavy import, so its importers stop depending on the heavy package. Greedy over these two-way splits (`greedy2.py`, heavy = reverse closure of 200 or more, 261 candidate hubs):

| round | hub | heavy imports cut | symbols moved / total | lines moved | importer files edited | call sites rewritten | median | share | mean |
|---|---|---|---|---|---|---|---|---|---|
| 1 | `ui` | `config`, `ralphloop/agent` | 1 / 138 | 75 | 93 | 278 | 302.5 | 64.6 % | 257.6 |
| 2 | `nativerunner` | 14 packages (`agentrunner*`, `transcript`, `codexsession`, `claudeauth`, `harness`, ...) | 50 / 95 | 3152 of 3331 | 43 | 111 | 284.0 | 60.7 % | 249.9 |
| 3 | `ralphloop/agent` | `agentrunner`, `config`, `harness`, `server/wire/judges`, `tickets`, `tickets/schema` | 10 / 43 | 131 | 20 | 30 | 282.0 | 60.3 % | 244.8 |
| 4 | `tickets/mockcheck` | `config`, `tickets/schema` | 2 / 19 | 43 | 4 | 4 | 281.5 | 60.1 % | 241.1 |
| 5 | `server/wire` | `ralphloop/agent`, `ralphloop/runlog`, `tickets/schema`, `tickets/ticketlog` | 8 / 747 | 347 | 488 | 2528 | 281.5 | 60.1 % | 239.9 |
| 6 | `check` | `brief`, `brief/machine`, `config`, `git`, `git/history`, `syshealth`, `tickets` | 45 / 177 | 1378 | 21 | 97 | 279.5 | 59.7 % | 238.9 |
| 10 | `ralphloop/metrics` (after `ralphloop/merge`, `selfbuild`, `tickets/ticketmove`) | `codexsession`, `ralphloop/agent`, `tickets`, `tickets/schema`, `transcript` | 40 / 70 | 704 | 27 | 58 | 278.5 | 59.5 % | 236.8 |

The quarantines saturate at about 59.5 percent; only full `need` splits go on to 50 percent. A combination that does not include `nativerunner` (`ui` + `ralphloop/agent` + `tickets/mockcheck`) gives median 302.5 (64.6 percent), mean 253. With `nativerunner` it gives 281.5 (60.1 percent), mean 241. The five named hubs (`need` splits) plus those three quarantines give 290.0 (62.0 percent), mean 244, so the five named hubs are worth 2.6 more points on top of the cheap trio (64.6 percent), at a cost of about 1200 edited importer files (almost all for `server/wire`).

What the cheap moves are:

- `ui` (`ui/settings.go:9-46`): the struct `Settings` holds `config.*` fields (`ui/settings.go:12,34-41`) and its methods call `agent.AgentKind`/`config.Default*` (`ui/settings.go:53-119`; imports at lines 4-5). 14 of the 59 importer packages need it (`cmd/tui`, `ui/app`, `ui/agents*`, `ui/tickets*`, `ui/log`, `ui/status`, `ui/commit`, `ui/prs`, `ui/stashlist`, `ui/worktrees`, `ui/tickets/rowactions`). The other 45 stop depending on `config` and `ralphloop/agent`. Result: median 336.5 to 302.5.
- `ralphloop/agent` (`agent.go`): `AgentArgs`, `CodexJudgeArgs`, `JudgeArgs`, `LaunchSkill`, `ResolveJudge`, `ResolveTier`, `SkillPrompt`, `claudeGuardSettings`, `judgeTools`, `loopDisallowedTools` (10 symbols) import the heavy packages. 11 importers need them (`cmd/agent`, `nativerunner`, `ralphloop`, `server/harness`, `server/projects`, `server/recovery`, `server/sched`, `server/sched/judgetest`, `server/sessions`, `server/ticketwrite`, `testutil/agentfake/tuiclaude`); the other 24 of its 35 prod importers do not need them. By itself this does not move the median (336.5) but cuts the mean to 275 and four epics by about 38 packages.
- `tickets/mockcheck`: `Misses` and `mockPath` (2 symbols, `mockcheck.go`) import `config` and `tickets/schema`; the other 17 symbols are leaf. Used by `cmd/tickets`, `tickets`, `tickets/ticketspec`. One epic (review-merge-cost-impl-3) drops from 282 to 208.

## Cost of each split

Counted by `cost.py` for the `need` splits of the five named hubs, from the same parse: moved = symbols that leave the package that keeps the old import path (the largest group); "to export" = unexported symbols that other new packages use; call sites = occurrences of a moved symbol in importer files; new import lines = one per (importer file, new package).

| split | new packages | symbols moved | lines moved | files holding moved symbols | to export | importer files edited | call sites | new import lines |
|---|---|---|---|---|---|---|---|---|
| `brief` `need` | 13 | 59 of 286 | 632 of 3584 | 8 of 16 | 28 | 31 | 102 | 48 |
| `check` `need` | 24 | 106 of 177 | 1180 of 2576 | 13 of 17 | 19 | 31 | 125 | 54 |
| `sound` `need` | 5 | 4 of 14 | 6 of 95 | 1 of 1 | 0 | 17 | 47 | 26 |
| `skills` `need` | 13 | 31 of 114 | 263 of 1609 | 8 of 18 | 5 | 26 | 81 | 40 |
| `server/wire` `need` | 396 | 723 of 747 | 2789 of 2965 | 38 of 38 | 0 | 1163 | 12539 | 4610 |
| `server/wire` per file | 36 | 610 of 747 | 2272 of 2965 | 36 of 38 | 0 | 927 | 8242 | 1536 |
| `ui` quarantine | 2 | 1 of 138 | 75 of 1228 | 1 of 24 | 0 | 93 | 278 | 93 |

Costs of the other quarantines are in the table above. Estimates are mechanical edits (`import` line and `pkg.` prefix). All counts are from the same parse and assume no behavior changes; none of the splits was compiled.

The `brief` split needs real design: 14 of its 16 files are one dependency cycle, so the new packages are symbol groups, not file groups, and 28 unexported helpers must be exported.

## Test-only imports and `testutil`

Measured on the baseline graph at `dd3649e74` (`inflate.py`):

| rule | median | share |
|---|---|---|
| current rule (reverse `Imports` closure, plus one hop of test imports) | 336.5 | 71.9 % |
| `Imports` closure only (drop the one-hop test edges) | 297.5 | 63.6 % |
| drop changed `testutil/*` seeds | 335.0 | 71.6 % |
| packages with only changed `_test.go` files run alone | 336.5 | 71.9 % |

- The test hop adds about 39 packages (8.3 points) to a typical epic. The edges are real (a package whose test imports a changed package must run), so this is not a bug to remove, but it is where cheap wins may hide. Test-only reached packages, summed over the 20 epics, by area: `server` 314, `testutil/gxfixture` 127, `nativerunner` 76, `ralphloop` 46, `ui` 30, `agentrunner` 20, `skills` 17, `sizeguard` 15, `tickets` 15, `selfbuild` 14.
- `testutil` changes do not inflate the set: dropping every `testutil/*` seed leaves 335.0. The `testutil` packages are 77 of the 468; a typical affected set holds 46 of them (median over 20 epics, range 0 to 52). So about 14 percent of the set is fixture packages.
- A "test-only changed packages run alone" rule changes the median not at all (one epic, review-merge-cost-impl-3, drops from 320 to 206).
- `testutil/agentfake` has 13 prod importers and 45 test-only importers. A `need` split of it was chosen at round 7 of the greedy search (median 254.0 to 250.0, mean 229.4 to 226.9) because it bridges `server/servertest` and `testutil/gxfixture/*` to their test importers. This is the only `testutil` package that the greedy search picked before round 16 (`testutil/gxfixture/spec`).

## Recommendation

1. Ship the affected-package selection (map tickets 01 to 08) first. The split only changes its percentage, and the split is useful only with the selection in place.
2. Make the splits their own Slice ("dependency diet", after the selection), because they are refactors with import-path churn across 20 to 100 files each, independent of how the schedule runs.
3. Order inside that Slice:
   1. Extract `ui.Settings` into its own package (1 symbol, 75 lines, 93 importer files). Gain: -7.3 points (71.9 to 64.6 percent). Highest value per cost by far.
   2. Quarantine `tickets/mockcheck.Misses` (2 symbols, 4 files) and the 10 heavy symbols of `ralphloop/agent` (20 files, 30 call sites). Median unchanged, mean 258 to 253, single epics -75 packages.
   3. Re-run the greedy search after each step (`greedy2.py`, a few minutes) before choosing the next; the next candidates are `nativerunner` (50 of 95 symbols, 3152 of 3331 lines: a real redesign, 4.5 more points on top of the cheap trio) and `server/wire` (round 2 of the `need` search: 2.2 points alone, but 900+ importer files if split per file, so only as part of making the repo's existing per-domain sub-packages the rule).
4. Do not split `brief`, `check`, `sound` or `skills` for this goal. If the cheap hygiene is wanted anyway, `brief.LookPath` plus `LostCache` (`brief/env.go`, 7 importers use only these) is the one worthwhile extraction: 18 lines, 16 importer files, but 0 points of median gain.
5. Realistic target: 64 percent after step 1, about 60 percent with `nativerunner`, about 50 percent after 16 hubs, 46.6 percent if everything were split perfectly. The saving over a full run stays modest (28 percent now, 40 percent after step 1 and `nativerunner`). Splitting does not change that selection still needs the fallback rules and the "outside the package" edges listed in the earlier research.
6. Cheaper alternatives not measured here: run the full affected set only when an epic merges and a smaller set (changed packages plus direct dependents) per ticket. Not simulated; no number.

## Limits of this analysis

- 20 epics only; the median is flat over many splits (the epics change different hubs), so the mean is shown next to it. Epics that change a non-test `.go` file directly in the hub: `brief` 1, `sound` 0, `check` 0, `skills` 3 (5 with test files), `server/wire` 10, `ui` 0.
- The graph is the one at HEAD (`dd3649e74`). A changed file that has no symbols at HEAD (renamed or deleted) seeds all new packages of a split hub, which over-counts.
- Symbol dependencies are an identifier match without type checking. A local variable that shadows a package-level name adds a false dependency (more conservative). A call through an interface value or a method of a type returned by a function in another new package is not tracked; cross-group references of that kind would be found by the compiler. No split was compiled.
- Imports of a new package are those of its symbols (selector on an import alias, module-internal imports only). A new package keeps every hub test in the old, test-only node.
- Build tags (`gxfixture`) hide files from `go list` as in the earlier research.
- The `need` splits are the best possible for the dependents as they are; they are not a design. A real split would merge the one-symbol packages.

## Claims

All claims were read at commit `dd3649e74` of `scheduled-full-test-runs-design` (same tree as `main` at the time of the earlier research) and recomputed by the scripts in Probe commands. Proof is in the Probe commands output of that run.

1. Direct importers: `brief` 15 (+2 test-only), `server/wire` 118 (+28), `check` 15 (+2), `sound` 6 (+2), `skills` 8 (+7); closures 303, 176, 158, 134, 131. Proof: `hubinfo.py`, `direct importers` list.
2. Seven packages use only `brief.LookPath`/`LostCache` (`server/rootroutes.go:121`, `server/devbuild/devbuild.go:275`, `server/harness/harnesspath.go:14`, `commandlist/claude.go:127`, `selfbuild/selfbuild.go:105,156`, `server/projects/codexgocache.go:25`, `server/limits/limits.go:108`); `rg "brief\.LookPath|brief\.LostCache|brief\.EnvArtifactPrefix"`.
3. Baseline reproduces the earlier numbers: median 336.5 of 468 (71.9 percent), mean 282. Proof: `sim.py` `BASE` line.
4. Single-hub finest splits give median 336.5 (`brief`), 326.0 (`server/wire`), 334.5 (`check`), 336.5 (`sound`), 336.5 (`skills`); all five 324.0 (69.2 percent). Proof: `sim.py ... scenarios.json` output.
5. A perfect split of every package reaches median 218 (46.6 percent). Proof: scenario `ALL`.
6. A common tail of 249 packages is reached from each of the 42 packages with a closure of 250 or more. Proof: `funnel.py`.
7. `ui` imports `config` and `ralphloop/agent` only through `Settings` (`ui/settings.go:4-5,9-46,101-119`), and moving only that symbol gives median 302.5 (64.6 percent). Proof: `iso.py ... ui config ralphloop/agent` (the moved symbol), `sim.py ... scenarios3.json` (`q1-ui`) and `cost.py ... ui cut`.
8. Greedy `need` splits reach 64.6, 62.4, 58.2, 56.4, 55.8 percent after 1 to 5 hubs and 50.3 percent after 16. Proof: `greedy.py` output.
9. Test hop costs 39 packages (8.3 points); `testutil` seeds cost 1.5 packages. Proof: `inflate.py`.

## Probe commands

Setup and run, in order. `SCRATCH` is any empty directory for scratch files; `REPO` is a gx checkout; the research ran on commit `dd3649e74`.

```
SCRATCH=<scratchpad dir>
REPO=<path of a gx checkout>
git -C $REPO worktree add --detach $SCRATCH/wt dd3649e74
WT=$SCRATCH/wt
# 1. save the scripts below into $SCRATCH (names in the headings), then:
go -C $WT list -json=ImportPath,Dir,Imports,TestImports,XTestImports,EmbedFiles,TestEmbedFiles,XTestEmbedFiles,GoFiles,TestGoFiles,XTestGoFiles ./... > $SCRATCH/pkgs.json
python3 -I $SCRATCH/epics.py $REPO $SCRATCH/epics.json dd3649e74
python3 -I $SCRATCH/hublist.py $SCRATCH/pkgs.json $SCRATCH > $SCRATCH/hublist.txt
go build -o $SCRATCH/symuse $SCRATCH/symuse.go
mkdir -p $SCRATCH/useall
cd $SCRATCH && while read h; do ./symuse wt pkgs.json $h > useall/use_$(echo $h | tr / _).json; done < hublist.txt
python3 -I $SCRATCH/hubinfo.py $SCRATCH ui nativerunner ralphloop/agent tickets harness server/wire brief check sound skills server config git
python3 -I $SCRATCH/funnel.py $SCRATCH/pkgs.json $SCRATCH
python3 -I $SCRATCH/seedfreq.py $SCRATCH $WT
python3 -I $SCRATCH/inflate.py $SCRATCH $WT
python3 -I $SCRATCH/sim.py $SCRATCH $WT $SCRATCH/scenarios.json
python3 -I $SCRATCH/sim.py $SCRATCH $WT $SCRATCH/scenarios3.json
python3 -I $SCRATCH/cost.py $SCRATCH $WT brief need
python3 -I $SCRATCH/cost.py $SCRATCH $WT server/wire file
python3 -I $SCRATCH/cost.py $SCRATCH $WT ui cut config ralphloop/agent
python3 -I $SCRATCH/iso.py $SCRATCH $WT ui config ralphloop/agent
python3 -I $SCRATCH/iso.py $SCRATCH $WT ralphloop/agent agentrunner config harness server/wire/judges tickets tickets/schema
cd $SCRATCH && python3 -I greedy.py $SCRATCH wt scenarios.json 20 > greedy.out
cd $SCRATCH && python3 -I greedy2.py $SCRATCH wt 200 15 > greedy2_200.out
```

`greedy.py` and `greedy2.py` each take 20 to 30 minutes; run them in the background. The worktree is removed with `git worktree remove --force $SCRATCH/wt`.

`$SCRATCH/load.py`:

```python
import json, os
M = "github.com/elentok/gx/"


def load(path):
    raw = open(path).read()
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
    return pkgs


def graphs(pkgs):
    rev, trev = {}, {}
    for p in pkgs:
        for d in p.get("Imports") or []:
            rev.setdefault(d, set()).add(p["ImportPath"])
        for d in (p.get("TestImports") or []) + (p.get("XTestImports") or []):
            trev.setdefault(d, set()).add(p["ImportPath"])
    return rev, trev


def closure(rev, c):
    seen = {c}
    st = [c]
    while st:
        x = st.pop()
        for r in rev.get(x, ()):
            if r not in seen:
                seen.add(r)
                st.append(r)
    return seen
```

`$SCRATCH/epics.py` (the 20 epics as groups of first-parent commits with an `<epic>-impl[-N]/` or `:` subject prefix; the ref cuts the log at the commit the earlier research used):

```python
# dump the 20 epics' changed files: python3 -I epics.py <repo> <out.json> <ref, e.g. dd3649e74>
import subprocess, sys, re, json
WT, OUT = sys.argv[1], sys.argv[2]
out = subprocess.check_output(
    ["git", "-C", WT, "log", "--first-parent", sys.argv[3], "-n", "4000", "--name-only", "--format=@@%h\t%s"], text=True)
epics, order = {}, []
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
        epics[n] = set()
        order.append(n)
    epics[n].update(files)
json.dump({n: sorted(epics[n]) for n in order}, open(OUT, "w"))
print(len(order), "epics")
```

`$SCRATCH/hublist.py`:

```python
import sys
sys.path.insert(0, sys.argv[2])
from load import *
pkgs = load(sys.argv[1])
rev, trev = graphs(pkgs)
for p in pkgs:
    ip = p["ImportPath"]
    if (rev.get(ip) or trev.get(ip)) and ip.startswith(M) and p.get("GoFiles"):
        print(ip.replace(M, ""))
```

`$SCRATCH/symuse.go` (build it as shown above; stdlib only):

```go
// symuse: for one hub package, print (JSON) its top-level symbols per file,
// file-to-file internal dependencies, and the exported symbols each direct
// importer uses (split by prod files and test files).
// usage: symuse <repo root> <pkgs.json> <hub rel path, e.g. brief>
package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const mod = "github.com/elentok/gx/"

type pkg struct {
	ImportPath, Dir                    string
	Imports, TestImports, XTestImports []string
	GoFiles, TestGoFiles, XTestGoFiles []string
}

type use struct {
	Prod map[string]bool `json:"prod"`
	Test map[string]bool `json:"test"`
	// per file (test files prefixed "T:"): symbol -> number of uses
	Files map[string]map[string]int `json:"files"`
}

func main() {
	root, pj, hubRel := os.Args[1], os.Args[2], os.Args[3]
	hub := mod + hubRel
	f, _ := os.Open(pj)
	dec := json.NewDecoder(f)
	var pkgs []pkg
	for {
		var p pkg
		if err := dec.Decode(&p); err == io.EOF {
			break
		} else if err != nil {
			panic(err)
		}
		pkgs = append(pkgs, p)
	}
	fset := token.NewFileSet()
	// 1. hub symbols per file
	symFile := map[string]string{} // symbol (incl. unexported) -> file
	fileSyms := map[string][]string{}
	fileImports := map[string][]string{}
	var hubDir string
	var hubFiles []string
	for _, p := range pkgs {
		if p.ImportPath == hub {
			hubDir = p.Dir
			hubFiles = p.GoFiles
		}
	}
	files := map[string]*ast.File{}
	for _, fn := range hubFiles {
		af, err := parser.ParseFile(fset, filepath.Join(hubDir, fn), nil, 0)
		if err != nil {
			panic(err)
		}
		files[fn] = af
		for _, im := range af.Imports {
			ip := strings.Trim(im.Path.Value, "\"")
			fileImports[fn] = append(fileImports[fn], ip)
		}
		for _, d := range af.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil {
					symFile[d.Name.Name] = fn
					fileSyms[fn] = append(fileSyms[fn], d.Name.Name)
				}
			case *ast.GenDecl:
				for _, s := range d.Specs {
					switch s := s.(type) {
					case *ast.TypeSpec:
						symFile[s.Name.Name] = fn
						fileSyms[fn] = append(fileSyms[fn], s.Name.Name)
					case *ast.ValueSpec:
						for _, n := range s.Names {
							if n.Name != "_" {
								symFile[n.Name] = fn
								fileSyms[fn] = append(fileSyms[fn], n.Name)
							}
						}
					}
				}
			}
		}
	}
	// 2. internal file deps; methods tie a file to the file of its receiver type
	deps := map[string]map[string]bool{}
	add := func(a, b string) {
		if a == b {
			return
		}
		if deps[a] == nil {
			deps[a] = map[string]bool{}
		}
		deps[a][b] = true
	}
	for fn, af := range files {
		for _, d := range af.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv != nil && len(fd.Recv.List) > 0 {
				t := fd.Recv.List[0].Type
				if st, ok := t.(*ast.StarExpr); ok {
					t = st.X
				}
				if ix, ok := t.(*ast.IndexExpr); ok {
					t = ix.X
				}
				if id, ok := t.(*ast.Ident); ok {
					if tf, ok := symFile[id.Name]; ok {
						add(fn, tf)
						add(tf, fn) // method file and type file must stay together
					}
				}
			}
		}
		skip := map[*ast.Ident]bool{}
		ast.Inspect(af, func(n ast.Node) bool {
			if se, ok := n.(*ast.SelectorExpr); ok {
				skip[se.Sel] = true
			}
			if id, ok := n.(*ast.Ident); ok && !skip[id] {
				if tf, ok := symFile[id.Name]; ok {
					add(fn, tf)
				}
			}
			return true
		})
	}
	// 2b. symbol-level deps and sizes
	symDeps := map[string]map[string]bool{}
	symLines := map[string]int{}
	addSD := func(a, b string) {
		if a == b {
			return
		}
		if symDeps[a] == nil {
			symDeps[a] = map[string]bool{}
		}
		symDeps[a][b] = true
	}
	symImp := map[string]map[string]bool{}
	aliasOf := map[string]map[string]string{}
	for fn, af := range files {
		aliasOf[fn] = map[string]string{}
		for _, im := range af.Imports {
			ip := strings.Trim(im.Path.Value, "\"")
			if !strings.HasPrefix(ip, mod) {
				continue
			}
			nm := ip[strings.LastIndex(ip, "/")+1:]
			if im.Name != nil {
				nm = im.Name.Name
			}
			aliasOf[fn][nm] = ip
		}
	}
	curFile := ""
	fileOwn := map[string][]string{}
	walkDeps := func(owner string, n ast.Node) {
		skip := map[*ast.Ident]bool{}
		ast.Inspect(n, func(x ast.Node) bool {
			if se, ok := x.(*ast.SelectorExpr); ok {
				skip[se.Sel] = true
				if id, ok := se.X.(*ast.Ident); ok {
					if ip, ok := aliasOf[curFile][id.Name]; ok {
						if symImp[owner] == nil {
							symImp[owner] = map[string]bool{}
						}
						symImp[owner][ip] = true
					}
				}
			}
			if id, ok := x.(*ast.Ident); ok && !skip[id] {
				if _, ok := symFile[id.Name]; ok {
					addSD(owner, id.Name)
				}
			}
			return true
		})
	}
	nlines := func(n ast.Node) int { return fset.Position(n.End()).Line - fset.Position(n.Pos()).Line + 1 }
	for fn, af := range files {
		curFile = fn
		for _, d := range af.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				owner := d.Name.Name
				if d.Recv != nil && len(d.Recv.List) > 0 {
					t := d.Recv.List[0].Type
					if st, ok := t.(*ast.StarExpr); ok {
						t = st.X
					}
					if ix, ok := t.(*ast.IndexExpr); ok {
						t = ix.X
					}
					if id, ok := t.(*ast.Ident); ok {
						owner = id.Name
					}
				} else if owner == "init" {
					owner = "init@" + fn
					symFile[owner] = fn
				}
				walkDeps(owner, d)
				symLines[owner] += nlines(d)
				fileOwn[fn] = append(fileOwn[fn], owner)
			case *ast.GenDecl:
				prev := ""
				for _, s := range d.Specs {
					switch s := s.(type) {
					case *ast.TypeSpec:
						walkDeps(s.Name.Name, s)
						symLines[s.Name.Name] += nlines(s)
						fileOwn[fn] = append(fileOwn[fn], s.Name.Name)
					case *ast.ValueSpec:
						for _, n := range s.Names {
							if n.Name == "_" {
								continue
							}
							walkDeps(n.Name, s)
							symLines[n.Name] += nlines(s)
							fileOwn[fn] = append(fileOwn[fn], n.Name)
							if len(s.Values) == 0 && s.Type == nil && prev != "" {
								addSD(n.Name, prev) // implicit iota repetition
							}
							prev = n.Name
						}
					}
				}
			}
		}
	}
	// 3. importers
	uses := map[string]*use{}
	for _, p := range pkgs {
		var prodF, testF []string
		has := func(l []string) bool {
			for _, x := range l {
				if x == hub {
					return true
				}
			}
			return false
		}
		if has(p.Imports) {
			prodF = p.GoFiles
		}
		if has(p.TestImports) || has(p.XTestImports) {
			testF = append(append([]string{}, p.TestGoFiles...), p.XTestGoFiles...)
		}
		if p.ImportPath == hub {
			continue
		}
		scan := func(list []string, isTest bool) {
			for _, fn := range list {
				af, err := parser.ParseFile(fset, filepath.Join(p.Dir, fn), nil, 0)
				if err != nil {
					continue
				}
				alias := ""
				for _, im := range af.Imports {
					if strings.Trim(im.Path.Value, "\"") == hub {
						alias = hubRel[strings.LastIndex(hubRel, "/")+1:]
						if im.Name != nil {
							alias = im.Name.Name
						}
					}
				}
				if alias == "" {
					continue
				}
				u := uses[p.ImportPath]
				if u == nil {
					u = &use{map[string]bool{}, map[string]bool{}, map[string]map[string]int{}}
					uses[p.ImportPath] = u
				}
				key := fn
				if isTest {
					key = "T:" + fn
				}
				u.Files[key] = map[string]int{}
				ast.Inspect(af, func(n ast.Node) bool {
					if se, ok := n.(*ast.SelectorExpr); ok {
						if id, ok := se.X.(*ast.Ident); ok && id.Name == alias && id.Obj == nil {
							u.Files[key][se.Sel.Name]++
							if isTest {
								u.Test[se.Sel.Name] = true
							} else {
								u.Prod[se.Sel.Name] = true
							}
						}
					}
					return true
				})
			}
		}
		scan(prodF, false)
		scan(testF, true)
	}
	out := map[string]any{"fileSyms": fileSyms, "symFile": symFile, "deps": deps, "uses": uses, "fileImports": fileImports, "symDeps": symDeps, "symLines": symLines, "symImports": symImp, "fileOwn": fileOwn}
	b, _ := json.Marshal(out)
	_ = fmt.Sprint
	_ = sort.Strings
	_ = root
	os.Stdout.Write(b)
}
```

`$SCRATCH/hubinfo.py` (direct importers, test-only importers, closure):

```python
import sys, json
S = sys.argv[1]
sys.path.insert(0, S)
from load import *
pkgs = load(S + "/pkgs.json")
rev, trev = graphs(pkgs)
by = {p["ImportPath"]: p for p in pkgs}
print("pkg | prod files | prod importers | test-only importers | module imports (prod) | reverse closure | symbols | lines")
for h in sys.argv[2:]:
    ip = M + h
    p = by[ip]
    try:
        d = json.load(open(S + "/useall/use_" + h.replace("/", "_") + ".json"))
        ns, nl = len(d["symFile"]), sum(d["symLines"].values())
    except Exception:
        ns = nl = -1
    print(h, len(p.get("GoFiles") or []), len(rev.get(ip, ())), len(trev.get(ip, set()) - rev.get(ip, set())), len([i for i in p.get("Imports") or [] if i in by]), len(closure(rev, ip)), ns, nl)
```

`$SCRATCH/funnel.py` (the common tail of the packages with a closure of 250 or more):

```python
import sys
sys.path.insert(0, sys.argv[2])
from load import *
pkgs = load(sys.argv[1])
rev, trev = graphs(pkgs)
big = [p["ImportPath"] for p in pkgs if len(closure(rev, p["ImportPath"])) >= 250]
print("pkgs with closure>=250:", len(big))
T = None
for b in big:
    c = closure(rev, b)
    T = c if T is None else T & c
print("common tail size:", len(T))
print(sorted(x.replace(M, "") for x in T))
sizes = sorted(((len(closure(rev, t)), t.replace(M, "")) for t in T), reverse=True)
print(sizes[:25])
import collections
print(collections.Counter(b.replace(M, "").split("/")[0] for b in big).most_common(30))
```

`$SCRATCH/seedfreq.py` (how many epics change each package, with its closure):

```python
import sys, json, os, collections
S, WT = sys.argv[1], sys.argv[2]
sys.path.insert(0, S)
from load import *
pkgs = load(S + "/pkgs.json")
rev, trev = graphs(pkgs)
epics = json.load(open(S + "/epics.json"))
bydir = {os.path.relpath(p["Dir"], WT): p["ImportPath"] for p in pkgs}


def owner(f):
    d = os.path.dirname(f) or "."
    while True:
        if d in bydir:
            return bydir[d] if (d != "." or f.endswith(".go")) else None
        if d in (".", ""):
            return None
        d = os.path.dirname(d) or "."


cnt = collections.Counter()
for n, fs in epics.items():
    seeds = {owner(f) for f in fs if f.endswith(".go") and "testdata" not in f.split("/")} - {None}
    for s in seeds:
        cnt[s] += 1
rows = sorted(((cnt[s], len(closure(rev, s)), s.replace(M, "")) for s in cnt), key=lambda r: (-r[1] * min(r[0], 99), r))
print("epics-changing, closure, pkg   (sorted by epics*closure)")
for r in rows[:40]:
    print(r)
tc = collections.Counter()
for n, fs in epics.items():
    seeds = {owner(f) for f in fs if f.endswith(".go") and "testdata" not in f.split("/")} - {None}
    seen = set(seeds); st = list(seeds)
    while st:
        c = st.pop()
        for r in rev.get(c, ()):
            if r not in seen:
                seen.add(r); st.append(r)
    extra = set()
    for c in seen:
        extra |= trev.get(c, set())
    for e in extra - seen:
        tc[e.replace(M, "").split("/")[0] + ("/" + e.replace(M, "").split("/")[1] if e.replace(M, "").startswith("testutil/") and "/" in e.replace(M, "") else "")] += 1
print("test-only-reached by area (sum over epics):", tc.most_common(15))
```

`$SCRATCH/inflate.py` (test hop, `testutil` seeds, test-only-package rule):

```python
import sys, json, os, statistics, collections
S, WT = sys.argv[1], sys.argv[2]
sys.path.insert(0, S)
from load import *
pkgs = load(S + "/pkgs.json")
rev, trev = graphs(pkgs)
epics = json.load(open(S + "/epics.json"))
bydir = {os.path.relpath(p["Dir"], WT): p["ImportPath"] for p in pkgs}
T = M + "testutil"


def owner(f):
    d = os.path.dirname(f) or "."
    while True:
        if d in bydir:
            return bydir[d] if (d != "." or f.endswith(".go")) else None
        if d in (".", ""):
            return None
        d = os.path.dirname(d) or "."


def aff(seeds, tests=True):
    seen = set(seeds); st = list(seeds)
    while st:
        c = st.pop()
        for r in rev.get(c, ()):
            if r not in seen:
                seen.add(r); st.append(r)
    out = set(seen)
    if tests:
        for c in seen:
            out |= trev.get(c, set())
    return out


def istu(p):
    return p == T or p.startswith(T + "/")


rows = []
for n, fs in epics.items():
    gof = [f for f in fs if f.endswith(".go") and "testdata" not in f.split("/")]
    seeds = {owner(f) for f in gof} - {None}
    full = aff(seeds)
    prodonly = aff(seeds, tests=False)
    notu = aff({s for s in seeds if not istu(s)})
    byp = collections.defaultdict(list)
    for f in gof:
        o = owner(f)
        if o: byp[o].append(f)
    testonly = {p for p, l in byp.items() if all(f.endswith("_test.go") for f in l)}
    rest = seeds - testonly
    ruleE = aff(rest) | testonly
    rows.append((n, len(full), len(prodonly), len(notu), len(ruleE), len([p for p in full if istu(p)]), len(seeds & {s for s in seeds if istu(s)}), len(testonly)))
print("epic | full | prod-edges-only | drop testutil seeds | test-only-pkg rule | testutil pkgs in set | testutil seeds | test-only changed pkgs")
for r in rows:
    print(*r)
for i, name in enumerate(["full", "prod-only", "no testutil seeds", "test-only rule"], start=1):
    v = [r[i] for r in rows]
    print(name, "median", statistics.median(v), "%.1f%%" % (100 * statistics.median(v) / len(pkgs)))
print("testutil pkgs total:", len([p for p in pkgs if istu(p["ImportPath"])]))
```

`$SCRATCH/sim.py` (the split simulator):

```python
# usage: python3 -I sim.py <scratch> <repo wt> <scenarios.json> [scenario names...]
# Simulates splitting hub packages. A split is induced by dependents' needs: every symbol gets the set of
# importer clusters that need it (their used symbols + everything those reach inside the hub); symbols
# with the same need-set form one new package. Importers are rewired to only the new packages they use.
import sys, json, os, statistics, collections
S, WT, SC = sys.argv[1], sys.argv[2], sys.argv[3]
sys.path.insert(0, S)
from load import *

pkgs = load(S + "/pkgs.json")
byip = {p["ImportPath"]: p for p in pkgs}
epics = json.load(open(S + "/epics.json"))
bydir = {os.path.relpath(p["Dir"], WT): p["ImportPath"] for p in pkgs}
TOTAL = len(pkgs)


def owner(f):
    d = os.path.dirname(f) or "."
    while True:
        if d in bydir:
            return bydir[d] if (d != "." or f.endswith(".go")) else None
        if d in (".", ""):
            return None
        d = os.path.dirname(d) or "."


def in_mod(x):
    return x in byip


def hubdata(h):
    return json.load(open(S + "/useall/use_" + h.replace("/", "_") + ".json"))


def closure_syms(deps, roots):
    seen = set(roots)
    st = list(roots)
    while st:
        x = st.pop()
        for y in deps.get(x, ()):
            if y not in seen:
                seen.add(y)
                st.append(y)
    return seen


class Split:
    def __init__(self, hub, clusters=None, mode="need", cut=None):
        self.hub = hub
        self.ip = M + hub
        d = self.d = hubdata(hub)
        self.symFile = d["symFile"]
        deps = d["symDeps"]
        clusters = clusters or {}
        cl = lambda imp: clusters.get(imp.replace(M, ""), imp.replace(M, ""))
        need = collections.defaultdict(set)
        self.unknown = collections.Counter()
        for imp, u in d["uses"].items():
            syms = set()
            for s in list(u["prod"]) + list(u["test"]):
                if s in self.symFile:
                    syms.add(s)
                else:
                    self.unknown[s] += 1
            for s in closure_syms(deps, syms):
                need[s].add(cl(imp))
        # init functions: needed wherever any of their direct deps is needed
        for s in list(self.symFile):
            if s.startswith("init@"):
                n = set()
                for dd in deps.get(s, ()):
                    n |= need.get(dd, set())
                for c in n:
                    for t in closure_syms(deps, {s}):
                        need[t].add(c)
        self.group = {}
        for s in self.symFile:
            sig = tuple(sorted(need.get(s, ())))
            self.group[s] = "_internal" if not sig else "g" + str(abs(hash(sig)) % 10**6)
        # readable names: largest-need group is "core"
        sigs = collections.defaultdict(list)
        for s in self.symFile:
            sig = tuple(sorted(need.get(s, ())))
            sigs[sig].append(s)
        self.sig = {}
        order = sorted(sigs, key=lambda k: (-len(k), k))
        for i, sg in enumerate(order):
            name = "_internal" if not sg else "G%02d" % i
            self.sig[name] = sg
            for s in sigs[sg]:
                self.group[s] = name
        if mode == "file":
            # one package per source file, files that depend on each other in a cycle are merged
            fgroup = {s: self.symFile[s] for s in self.symFile}
            fdeps = collections.defaultdict(set)
            for s, ds in deps.items():
                for t in ds:
                    if s in fgroup and t in fgroup and fgroup[s] != fgroup[t]:
                        fdeps[fgroup[s]].add(fgroup[t])
            # tarjan over files
            idx, low, on, st, comps, c = {}, {}, set(), [], [], [0]

            def sc(v):
                idx[v] = low[v] = c[0]; c[0] += 1; st.append(v); on.add(v)
                for w in fdeps.get(v, ()):
                    if w not in idx:
                        sc(w); low[v] = min(low[v], low[w])
                    elif w in on:
                        low[v] = min(low[v], idx[w])
                if low[v] == idx[v]:
                    comp = []
                    while True:
                        w = st.pop(); on.discard(w); comp.append(w)
                        if w == v: break
                    comps.append(sorted(comp))

            sys.setrecursionlimit(10000)
            for f in sorted(set(fgroup.values())):
                if f not in idx:
                    sc(f)
            fname = {}
            for comp in comps:
                nm = comp[0].replace(".go", "") + ("+%d" % (len(comp) - 1) if len(comp) > 1 else "")
                for f in comp:
                    fname[f] = nm
            sigs2 = collections.defaultdict(set)
            for s in self.symFile:
                self.group[s] = fname[fgroup[s]]
                sigs2[self.group[s]] |= set(need.get(s, ()))
            self.sig = {g: tuple(sorted(v)) for g, v in sigs2.items()}
        if mode == "cut":
            # two-way split: "iso" = symbols that import (directly or through their hub deps) any package in cut;
            # "core" = everything else. iso moves to a new package that imports core.
            cutset = {M + c for c in (cut or [])}
            iso = {s for s, ims in d["symImports"].items() if s in self.symFile and set(ims) & cutset}
            ch = True
            while ch:
                ch = False
                for s, ds in deps.items():
                    if s in self.symFile and s not in iso and any(t in iso for t in ds):
                        iso.add(s)
                        ch = True
            sigs2 = collections.defaultdict(set)
            for s in self.symFile:
                self.group[s] = "iso" if s in iso else "core"
                sigs2[self.group[s]] |= set(need.get(s, ()))
            self.sig = {g: tuple(sorted(v)) for g, v in sigs2.items()}
        self.members = collections.defaultdict(list)
        for s, g in self.group.items():
            self.members[g].append(s)
        self.groups = sorted(self.members)
        # group-level deps and acyclicity check
        self.gdeps = collections.defaultdict(set)
        for s, ds in deps.items():
            for t in ds:
                if self.group.get(s) and self.group.get(t) and self.group[s] != self.group[t]:
                    self.gdeps[self.group[s]].add(self.group[t])
        self.cyclic = self._cyclic()
        self.gimports = collections.defaultdict(set)
        for s, ims in d["symImports"].items():
            if s in self.group:
                self.gimports[self.group[s]] |= set(ims)
        self.nodes = {g: self.ip + "#" + g for g in self.groups}
        self.resid = self.ip

    def _cyclic(self):
        color = {}

        def dfs(v):
            color[v] = 1
            for w in self.gdeps.get(v, ()):
                if color.get(w) == 1:
                    return True
                if w not in color and dfs(w):
                    return True
            color[v] = 2
            return False

        return any(dfs(g) for g in self.groups if g not in color)

    def groups_for(self, importer, kind):
        u = self.d["uses"].get(importer)
        gs = set()
        if u:
            for s in u[kind]:
                if s in self.group:
                    gs.add(self.group[s])
        if not gs:  # nothing recognised: all groups an importer cluster needs, else all
            gs = {g for g in self.groups if g != "_internal"}
        return {self.nodes[g] for g in gs}

    def file_groups(self, f):
        owners = self.d["fileOwn"].get(f)
        if owners is None:
            return None
        return {self.nodes[self.group[s]] for s in owners if s in self.group}

    def stats(self):
        lines = self.d["symLines"]
        rows = []
        for g in self.groups:
            ms = self.members[g]
            rows.append((g, len(self.sig[g]), len(ms), sum(lines.get(s, 0) for s in ms),
                         len({self.symFile[s] for s in ms if s in self.symFile})))
        return rows


class Graph:
    def __init__(self, splits):
        self.splits = {s.ip: s for s in splits}
        self.prod = collections.defaultdict(set)  # node -> imports (non-test edges)
        self.test = collections.defaultdict(set)  # node -> test-only imports
        self.orig = {}  # node -> original package
        for p in pkgs:
            ip = p["ImportPath"]
            if ip in self.splits:
                continue
            self.orig[ip] = ip
            for q in p.get("Imports") or []:
                if in_mod(q):
                    self.prod[ip] |= self.dest(ip, q, "prod")
            for q in (p.get("TestImports") or []) + (p.get("XTestImports") or []):
                if in_mod(q):
                    self.test[ip] |= self.dest(ip, q, "test")
        for ip, sp in self.splits.items():
            self.orig[ip] = ip
            for g, n in sp.nodes.items():
                self.orig[n] = ip
            p = byip[ip]
            # groups import what their symbols use (+ other groups of the same hub)
            for g, n in sp.nodes.items():
                for q in sp.gimports.get(g, ()):
                    if in_mod(q):
                        self.prod[n] |= self.dest(ip, q, "prod")
                for g2 in sp.gdeps.get(g, ()):
                    self.prod[n].add(sp.nodes[g2])
            # residual node holds the hub's own tests
            for n in sp.nodes.values():
                self.test[ip].add(n)
            for q in (p.get("TestImports") or []) + (p.get("XTestImports") or []):
                if in_mod(q) and q != ip:
                    self.test[ip] |= self.dest(ip, q, "test")
        self.rev = collections.defaultdict(set)
        self.trev = collections.defaultdict(set)
        for a, bs in self.prod.items():
            for b in bs:
                self.rev[b].add(a)
        for a, bs in self.test.items():
            for b in bs:
                self.trev[b].add(a)

    def dest(self, p, q, kind):
        if q in self.splits:
            return self.splits[q].groups_for(p, kind)
        return {q}

    def affected(self, seeds):
        seen = set(seeds)
        st = list(seeds)
        while st:
            c = st.pop()
            for r in self.rev.get(c, ()):
                if r not in seen:
                    seen.add(r)
                    st.append(r)
        out = set(seen)
        for c in seen:
            out |= self.trev.get(c, set())
        return {self.orig[x] for x in out if x in self.orig}

    def seeds(self, files, goonly=True):
        out = set()
        for f in files:
            if goonly and (not f.endswith(".go") or "testdata" in f.split("/")):
                continue
            o = owner(f)
            if o is None:
                continue
            if o in self.splits:
                sp = self.splits[o]
                fn = os.path.basename(f)
                if f.endswith(".go") and not f.endswith("_test.go") and os.path.dirname(f) == sp.hub:
                    g = sp.file_groups(fn)
                    out |= g if g is not None else set(sp.nodes.values())
                else:
                    out.add(o)
            else:
                out.add(o)
        return out


def run(graph, goonly=True, skip=None):
    res = {}
    for n, fs in epics.items():
        if skip:
            fs = [f for f in fs if not f.startswith(skip)]
        res[n] = len(graph.affected(graph.seeds(fs, goonly)))
    return res


def med(res):
    v = sorted(res.values())
    return statistics.median(v)


if __name__ == "__main__":
    scen = json.load(open(SC))
    names = sys.argv[4:] or list(scen)
    base = Graph([])
    b = run(base)
    print("BASE median", med(b), "%.1f%%" % (100 * med(b) / TOTAL), "mean %.0f" % statistics.mean(b.values()), "total", TOTAL)
    brm = {}
    for name in names:
        hubs = scen[name]["hubs"]
        if hubs == "ALL":
            hubs = {l.strip(): {} for l in open(S + "/hublist.txt")}
        sp = [Split(h, (c or {}).get("clusters"), (c or {}).get("mode", "need"), (c or {}).get("cut")) for h, c in hubs.items()]
        g = Graph(sp)
        r = run(g)
        ra = run(g, goonly=False)
        print("== %s: median %s (%.1f%%) mean %.0f  | any-file median %s (%.1f%%)" % (
            name, med(r), 100 * med(r) / TOTAL, statistics.mean(r.values()), med(ra), 100 * med(ra) / TOTAL))
        if "-v" in sys.argv or True:
            print("   per epic:", [r[k] for k in epics])
        for s in (sp if len(sp) <= 8 else []):
            print("   hub", s.hub, "groups", len(s.groups), "cyclic", s.cyclic, "unknown syms", dict(s.unknown))
            for row in s.stats():
                print("     ", row, "needed by", list(s.sig[row[0]])[:8] if len(s.sig[row[0]]) <= 8 else str(len(s.sig[row[0]])) + " importers")
```

`$SCRATCH/scenarios.json`:

```json
{
  "brief": {"hubs": {"brief": {}}},
  "wire": {"hubs": {"server/wire": {}}},
  "wire-file": {"hubs": {"server/wire": {"mode": "file"}}},
  "check": {"hubs": {"check": {}}},
  "check-file": {"hubs": {"check": {"mode": "file"}}},
  "sound": {"hubs": {"sound": {}}},
  "skills": {"hubs": {"skills": {}}},
  "skills-file": {"hubs": {"skills": {"mode": "file"}}},
  "brief+wire": {"hubs": {"brief": {}, "server/wire": {}}},
  "brief+wire-file": {"hubs": {"brief": {}, "server/wire": {"mode": "file"}}},
  "all5": {"hubs": {"brief": {}, "server/wire": {}, "check": {}, "sound": {}, "skills": {}}},
  "all5-file": {"hubs": {"brief": {}, "server/wire": {"mode": "file"}, "check": {"mode": "file"}, "sound": {}, "skills": {"mode": "file"}}},
  "ALL": {"hubs": "ALL"}
}
```

`$SCRATCH/scenarios3.json`:

```json
{
  "q1-ui": {"hubs": {"ui": {"mode": "cut", "cut": ["config", "ralphloop/agent"]}}},
  "q2-ui+agent": {"hubs": {"ui": {"mode": "cut", "cut": ["config", "ralphloop/agent"]},
    "ralphloop/agent": {"mode": "cut", "cut": ["agentrunner", "config", "harness", "server/wire/judges", "tickets", "tickets/schema"]}}},
  "q3-ui+agent+mockcheck": {"hubs": {"ui": {"mode": "cut", "cut": ["config", "ralphloop/agent"]},
    "ralphloop/agent": {"mode": "cut", "cut": ["agentrunner", "config", "harness", "server/wire/judges", "tickets", "tickets/schema"]},
    "tickets/mockcheck": {"mode": "cut", "cut": ["config", "tickets/schema"]}}},
  "q4-+nativerunner": {"hubs": {"ui": {"mode": "cut", "cut": ["config", "ralphloop/agent"]},
    "ralphloop/agent": {"mode": "cut", "cut": ["agentrunner", "config", "harness", "server/wire/judges", "tickets", "tickets/schema"]},
    "tickets/mockcheck": {"mode": "cut", "cut": ["config", "tickets/schema"]},
    "nativerunner": {"mode": "cut", "cut": ["agentrunner", "agentrunner/claudeui", "agentrunner/codexui", "agentrunner/deliver", "claudeauth", "codexsession", "harness", "nativerunner/holder", "nativerunner/proctable", "nativerunner/turnerror", "nativerunner/typedprompt", "proccap", "syshealth", "transcript"]}}},
  "nativerunner-only": {"hubs": {"nativerunner": {"mode": "cut", "cut": ["agentrunner", "agentrunner/claudeui", "agentrunner/codexui", "agentrunner/deliver", "claudeauth", "codexsession", "harness", "nativerunner/holder", "nativerunner/proctable", "nativerunner/turnerror", "nativerunner/typedprompt", "proccap", "syshealth", "transcript"]}}},
  "agent-only": {"hubs": {"ralphloop/agent": {"mode": "cut", "cut": ["agentrunner", "config", "harness", "server/wire/judges", "tickets", "tickets/schema"]}}},
  "named5+q3": {"hubs": {"brief": {}, "server/wire": {}, "check": {}, "sound": {}, "skills": {},
    "ui": {"mode": "cut", "cut": ["config", "ralphloop/agent"]},
    "ralphloop/agent": {"mode": "cut", "cut": ["agentrunner", "config", "harness", "server/wire/judges", "tickets", "tickets/schema"]},
    "tickets/mockcheck": {"mode": "cut", "cut": ["config", "tickets/schema"]}}}
}
```

`$SCRATCH/cost.py` (cost of a split; args: hub, mode, optional cut packages):

```python
# usage: python3 -I cost.py <scratch> <wt> <hub> <mode need|file|cut> [cut pkgs...]
import sys, collections
S = sys.argv[1]
sys.path.insert(0, S)
sys.argv = [sys.argv[0], S, sys.argv[2], "x"] + sys.argv[3:]
import sim

hub, mode = sys.argv[4], sys.argv[5]
sp = sim.Split(hub, None, mode, sys.argv[6:] or None)
d = sp.d
lines = d["symLines"]
tot_sym = len(sp.symFile)
tot_lines = sum(lines.values())
# group that keeps the old package name = the one with most lines
stay = max(sp.groups, key=lambda g: sum(lines.get(s, 0) for s in sp.members[g]))
mv = [s for s in sp.symFile if sp.group[s] != stay]
mv_lines = sum(lines.get(s, 0) for s in mv)
files_touched = {sp.symFile[s] for s in mv}
# unexported symbols referenced across groups -> need exporting
unexp = set()
for s, ds in d["symDeps"].items():
    for t in ds:
        if s in sp.group and t in sp.group and sp.group[s] != sp.group[t] and t[:1].islower() and not t.startswith("init@"):
            unexp.add(t)
sites = 0
files_chg = 0
newimps = 0
for imp, u in d["uses"].items():
    for fn, occ in u["files"].items():
        gs = {sp.group[s] for s in occ if s in sp.group}
        moved = {s: n for s, n in occ.items() if s in sp.group and sp.group[s] != stay}
        if moved or len(gs - {stay}) > 0:
            files_chg += 1
            sites += sum(moved.values())
            newimps += len(gs - {stay})
print("hub", hub, "mode", mode, "groups", len(sp.groups), "stay", stay)
print("symbols total", tot_sym, "moved", len(mv), "lines total", tot_lines, "moved", mv_lines, "files holding moved symbols", len(files_touched), "of", len(d["fileSyms"]))
print("unexported symbols to export", len(unexp), sorted(unexp)[:12])
print("importer packages", len(d["uses"]), "importer files to edit", files_chg, "call sites rewritten", sites, "new import lines", newimps)
print("groups:", [(g, len(sp.members[g]), sum(lines.get(s, 0) for s in sp.members[g]), len(sp.sig.get(g, ()))) for g in sp.groups][:40])
```

`$SCRATCH/iso.py` (which symbols a quarantine moves):

```python
import sys
S = sys.argv[1]
sys.path.insert(0, S)
hub = sys.argv[3]
cut = sys.argv[4:]
sys.argv = [sys.argv[0], S, sys.argv[2], "x"]
import sim
sp = sim.Split(hub, None, "cut", cut)
iso = sorted(s for s in sp.symFile if sp.group[s] == "iso")
print(hub, "iso symbols", len(iso), "of", len(sp.symFile))
print(iso[:40])
print("files:", sorted({sp.symFile[s] for s in iso}))
print("importers of iso (pkgs):", len(sp.sig.get("iso", ())), sorted(sp.sig.get("iso", ()))[:25])
```

`$SCRATCH/greedy.py` (greedy over `need` splits):

```python
# usage: python3 -I greedy.py <scratch> <wt> <scenarios.json (unused)> <rounds>
import sys, statistics
S = sys.argv[1]
sys.path.insert(0, S)
import sim
cands = [l.strip() for l in open(S + "/hublist.txt")]
cache = {}


def sp(h):
    if h not in cache:
        cache[h] = sim.Split(h)
    return cache[h]


def score(hs):
    g = sim.Graph([sp(h) for h in hs])
    r = sim.run(g)
    v = list(r.values())
    return statistics.mean(v), statistics.median(v)


chosen = []
cur = score([])
print("start mean %.1f median %s" % cur)
for rnd in range(int(sys.argv[4])):
    best = None
    for h in cands:
        if h in chosen:
            continue
        s = score(chosen + [h])
        if best is None or s < best[0]:
            best = (s, h)
    if best is None or best[0][0] > cur[0] - 0.5:
        break
    chosen.append(best[1])
    cur = best[0]
    print("round %d add %-35s mean %.1f median %s (%.1f%%)" % (rnd + 1, best[1], cur[0], cur[1], 100 * cur[1] / sim.TOTAL), flush=True)
```

`$SCRATCH/greedy2.py` (greedy over quarantine splits, with their cost):

```python
# usage: python3 -I greedy2.py <scratch> <wt> <closure threshold> <rounds>
# Greedy over two-way "quarantine" splits: for a hub, move the symbols that (directly or through hub-internal
# deps) import a heavy package (reverse closure >= threshold) into a new package.
import sys, statistics
S = sys.argv[1]
sys.path.insert(0, S)
TH = int(sys.argv[3])
rounds = int(sys.argv[4])
sys.argv = [sys.argv[0], S, sys.argv[2], "x"]
import sim
from load import closure, graphs, load

pk = load(S + "/pkgs.json")
rev0, _ = graphs(pk)
heavy = {p["ImportPath"] for p in pk if len(closure(rev0, p["ImportPath"])) >= TH}
cands = {}
for l in open(S + "/hublist.txt"):
    h = l.strip()
    ip = sim.M + h
    cut = sorted(i.replace(sim.M, "") for i in sim.byip[ip].get("Imports", []) if i in heavy)
    if cut:
        cands[h] = cut
cache = {}


def sp(h):
    if h not in cache:
        cache[h] = sim.Split(h, None, "cut", cands[h])
    return cache[h]


def score(hs):
    g = sim.Graph([sp(h) for h in hs])
    v = list(sim.run(g).values())
    return statistics.mean(v), statistics.median(v)


def cost(h):
    s = sp(h)
    d = s.d
    lines = d["symLines"]
    iso = [x for x in s.symFile if s.group[x] == "iso"]
    files = 0
    sites = 0
    for imp, u in d["uses"].items():
        for fn, occ in u["files"].items():
            m = sum(n for x, n in occ.items() if s.group.get(x) == "iso")
            if m:
                files += 1
                sites += m
    return len(iso), sum(lines.get(x, 0) for x in iso), len(s.symFile), files, sites


print("candidates", len(cands), "threshold", TH)
chosen = []
cur = score([])
print("start mean %.1f median %s" % cur)
for rnd in range(rounds):
    best = None
    for h in cands:
        if h in chosen:
            continue
        sc = score(chosen + [h])
        if best is None or sc < best[0]:
            best = (sc, h)
    if best is None or best[0][0] > cur[0] - 0.3:
        break
    chosen.append(best[1])
    cur = best[0]
    print("round %d add %-28s cut %s | mean %.1f median %s (%.1f%%) | moved syms/lines/total syms/importer files/sites %s" % (
        rnd + 1, best[1], cands[best[1]], cur[0], cur[1], 100 * cur[1] / sim.TOTAL, cost(best[1])), flush=True)
```
