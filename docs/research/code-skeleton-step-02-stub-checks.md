# Which checks stub code passes (gx:code-skeleton-step/02)

Probed at commit da664fc5c (`main`), 2026-12-20, in a throwaway worktree. The stubs were never committed.

## Answer

- Go skeleton (`panic("TODO")`, zero-value return, unused parameters, no caller, unused exported interface and struct): `go-build`, `go-vet`, `--kind guards` and the whole changed-file `gx check` all PASS.
- TypeScript skeleton: `tsc` PASSES with unused parameters and an unused exported type. `biome` FAILS on unused function parameters (`lint/correctness/noUnusedFunctionParameters`). Prefix them with `_` and it passes. An unused exported type is not reported.
- With `_`-prefixed TypeScript parameters, the whole changed-file `gx check` PASSES (format, lint, typecheck, guards, test).
- No step in `gx check` looks for dead code, unused exports or `TODO` text.
- No check runs on a Design branch today: the gx-design skill commits only. CI runs only for pushes and PRs on `main`. The ralph-loop finish guard (`gx check`) runs on implementation ticket branches.

## Go probes

Input: package `skeletonprobe` (full text in Probe commands). It holds an exported interface `Store`, an exported struct `Item`, `Panics` (`panic("TODO")` body, unused `ctx`, `id`, `count`), `Zero` (returns `Item{}, nil`, unused parameters) and a method `Item.Rename` with a `panic("TODO")` body and an unused `name`. Nothing calls any of them.

| Check | Command | Result line |
| --- | --- | --- |
| go-build | `gx brief go-build ./skeletonprobe` | `PASS go-build: no build errors in 1.65s` |
| go-vet | `gx brief go-vet ./skeletonprobe` | `PASS go-vet: no vet findings in 2.61s` |
| guards | `gx check --kind guards` | `pass  guards     24.41s` then `PASS` |

Why they pass: `go vet` has no unused-parameter or unreachable-after-panic check that fires here (a function whose whole body is `panic` is fine), and Go does not report unused parameters, unused exported identifiers or exported functions without callers. A function with a result and a `panic` body compiles because `panic` ends the function.

Guards that ran (`.gx/config.json`, `checks.guards`): sleepguard, spawnguard, envguard, oldwords, sizeguard, setstateguard (the `**/*.go` ones). The oldwords guard bans retired pause-terminology words (`oldwords/oldwords.go`), not `TODO`, so `panic("TODO")` passes. The guards do not check for `TODO`, `FIXME` or `panic`. `rg -c TODO --glob '*.go'` finds existing `TODO` text in the repo (for example `git/history/reword.go`).

## TypeScript probes

Input 1, first version (`webui/src/skeletonProbe.ts`):

```ts
export type SkeletonItem = {
  id: string
  name: string
}

export function loadSkeleton(id: string, count: number): SkeletonItem {
  throw new Error("TODO")
}
```

| Check | Command | Result |
| --- | --- | --- |
| tsc | `gx brief -C webui tsc` | `PASS tsc: no type errors in 3.95s` |
| biome | `gx brief -C webui biome` | `FAIL biome: 1 failed in 2.75s`, then `8:30 lint/correctness/noUnusedFunctionParameters This parameter id is unused.` and `8:42 lint/correctness/noUnusedFunctionParameters This parameter count is unused.` |

Input 2, same file with `_id` and `_count`:

| Check | Command | Result |
| --- | --- | --- |
| biome | `gx brief -C webui biome` | `PASS biome: no findings in 1.26s` |

Notes:

- `webui/tsconfig` has `strict: true` but no `noUnusedParameters`, so `tsc` is silent about unused parameters. The unused exported type is reported by neither `tsc` nor biome (no knip or ts-prune script exists in `webui/package.json`, the Makefile or `scripts/test.sh`).
- `webui/node_modules` was missing in the fresh worktree. `pnpm --dir <dir>/webui install --frozen-lockfile` fixed it (took about 1 s).

## Other steps of changed-file gx check

`gx check` runs these kinds (`check/config.go` `Kinds`, `check/defaults.go`). The probe ran the whole thing with the Go stub and the `_`-prefixed TypeScript stub, both untracked:

```
pass  format     0.09s
pass  lint       5.00s
pass  typecheck  2.96s
pass  guards     11.39s
pass  test       7.30s

PASS
```

What each kind runs on the changed files (source: `check/defaults.go`, `.gx/config.json`):

- format: `gofmt -w`, `biome format --write`. It rewrites files, so stub code must be formatted or it is changed in place.
- lint: `go vet` per changed package, plus `gx brief -C webui biome` (repo override). This is the only kind that failed on a stub (biome, unused TypeScript parameters).
- typecheck: `go build` per changed package, `tsc --noEmit` in `webui`.
- guards: the list above, plus `scripts/webtypes-check.sh` only when `server/wire/**` or the generated types change.
- test: affected Go packages (`go test`, a new package with no tests passes) and `vitest related` for changed web files. A skeleton with its failing tests in the same commit would FAIL here. That was not probed.
- built-in `filesize`: only fails on files over 1,000,000 bytes.
- There is no deadcode, staticcheck, golangci-lint or knip step.

## Where checks run on a Design branch

- gx-design skill (`skills/gx-design/SKILL.md`, "After every run"): it runs `git add -A` and commits on `<epic>-design`. It runs no `gx check` and no `gx brief` tool. Checked with `rg "gx check|go-vet|go-build" skills/gx-design`, which finds nothing in the commit step.
- CI (`.github/workflows/ci.yml`): `on: push: branches: [main]` and `pull_request: branches: [main]`. A design branch with no open PR to `main` is not built. With a PR it runs web types, `make web-build`, `make web-lint` (biome), `make test`, `go build ./...` and `make web-e2e`, so the unused-parameter biome failure would show there.
- ralph-loop: the finish guard runs `gx check` for a ticket agent that reports `--iteration-status finished` (`skills/gx-research/SKILL.md` step 4, `ralphloop/supervise/contextcap.go`). It applies to implementation tickets on their branches, not to the Design session's own commits. The default (changed) mode skips `test` when guards fail (`cmd/check/check.go` help text).
- So a skeleton committed on a Design branch is checked when an implementation ticket touching it finishes (`gx check`), or when CI runs on a PR to `main`. Nothing checks it at Design time.

## Probe commands

```sh
SCRATCH=/private/tmp/claude-501/s/957107028974/scratchpad
git -C <repo> worktree add --detach "$SCRATCH/probe" main
cd "$SCRATCH/probe"
mkdir skeletonprobe
# write skeletonprobe/skeleton.go and webui/src/skeletonProbe.ts (text below), do not commit
gx brief go-build ./skeletonprobe
gx brief go-vet ./skeletonprobe
gx check --kind guards
pnpm --dir webui install --frozen-lockfile
gx brief -C webui tsc
gx brief -C webui biome          # FAIL with the first TS version
# change the TS parameters to _id and _count, then:
gx brief -C webui biome          # PASS
gx check                         # whole changed-file run, all five kinds PASS
cd - && git -C <repo> worktree remove --force "$SCRATCH/probe"
```

`skeletonprobe/skeleton.go`:

```go
// Package skeletonprobe is a throwaway Code skeleton probe.
package skeletonprobe

import "context"

// Store is an exported interface with no users.
type Store interface {
	Load(ctx context.Context, id string) (Item, error)
	Save(ctx context.Context, item Item) error
}

// Item is an exported struct with no users.
type Item struct {
	ID   string
	Name string
}

// Panics has a panic("TODO") body, unused parameters and no caller.
func Panics(ctx context.Context, id string, count int) (Item, error) {
	panic("TODO")
}

// Zero returns zero values, with unused parameters and no caller.
func Zero(ctx context.Context, id string, count int) (Item, error) {
	return Item{}, nil
}

// Method is an exported method on an exported type.
func (i Item) Rename(name string) Item {
	panic("TODO")
}
```

`webui/src/skeletonProbe.ts` is the TypeScript block under "TypeScript probes", input 1; the second run changes the parameters to `_id` and `_count`.
