# Trial: is an Agent scan better than script names?

Map ticket `gx:onboarding-agent-checks/02`. Tests Assumption A4. Run on 2026-12-27 in clones of five real
repos, called A to E here.

## Answer

Yes, but only in a narrow part of the config.

- Of 25 cells (5 repos × 5 kinds), the scan was **better in 6, the same in 19, worse in 0**.
- Better in 4 of the 5 repos. Format and guards were never better.
- Compared with detection alone the gap looks bigger: detection offered a command in only 3 of the 25 cells
  (`test` in A, C and E). Most of that gap is already closed by the gx default.
- The gains are all places the gx default cannot see: a file type it ignores, a tool it does not know, a
  language with no default test, or tests that import analysis does not reach.
- **Most gains need a `changed` command.** The Set up checks dialog saves only `full`
  (`configOf` in `webui/src/checks/setup.ts`). With `full` alone, two of the six gains disappear (`test` in
  A and C), and none of the six reaches a changed-files run.
- One of the six (`test` in B) failed when tried. Without it the count is 5.

Suggestion (not a decision): A4 holds well enough to build the scan, if the save can write `changed` and the
skill's usual answer for a kind is "leave it out".

## Trial repos

| Repo | What it is | Check config already in the repo |
| --- | --- | --- |
| A | A TypeScript app with Svelte views, tests in one folder | empty |
| B | A Go server with a TypeScript web folder | empty |
| C | A TypeScript command-line tool with shell scripts and a few Python prototypes | empty |
| D | A Python tool with tests and shell setup scripts | has a test command |
| E | A Go command-line tool with two shell scripts | empty |

The map leaves out a scan button for a project that already has a check config, even an empty one. Four of
these five repos have an empty one, so they would not get the button.

## Results

"Default" means the kind is left out of the config, so gx runs its default (`check/defaults.go`). "None"
means detection offered nothing. "Run" is one try in the clone.

### Repo A

| Kind | Detection | gx default runs | Proposed full / changed | Run | Verdict and reason |
| --- | --- | --- | --- | --- | --- |
| format | none | nothing (no formatter in the repo) | default | not run (nothing to run) | same |
| lint | none | nothing (no eslint) | default | skipped by gx | same |
| typecheck | none | `tsc` on changed JS/TS | build script / build script | pass | **better**: the build compiles the Svelte views |
| guards | none | nothing | none | none | same |
| test | the `test` script | `vitest related` on changed JS/TS | `test` script / `test` script | pass | **better**: fixture-only edits run the tests |

- I broke a Svelte view on purpose. `tsc --noEmit` still passed. The build script failed with the file and line.
- With a change to only a view, or only a test fixture, `gx check` skipped both `typecheck` and `test`.
- The build script writes ignored output files into the checkout.

### Repo B

| Kind | Detection | gx default runs | Proposed full / changed | Run | Verdict and reason |
| --- | --- | --- | --- | --- | --- |
| format | none | gofmt, biome format | default | not run (format) | same |
| lint | none | `go vet`, shellcheck; the web folder is skipped with "no eslint" | `go vet`, shellcheck and the web `lint` script / the same | pass | **better**: the web code gets linted (biome) |
| typecheck | none | `go build`, `tsc` in the web folder | default | pass | same |
| guards | none | nothing | none | none | same |
| test | none | `go test`, `vitest related` | Go, web unit and browser tests / default | **fail** | **better**, with problems: a full run covers 38 browser flows |

- Detection found nothing at all: the only `package.json` is in a subfolder and there is no root workspace.
- The default reports `lint` as pass while the web linter never runs.
- Go tests and web unit tests passed. The browser tests had 35 passes and 3 failures, all in one browser
  engine. The cause was not investigated, and the scratch `HOME` of the trial may play a part.
- The browser tests rebuild the web app and **delete a tracked placeholder file** in the build output folder.

### Repo C

| Kind | Detection | gx default runs | Proposed full / changed | Run | Verdict and reason |
| --- | --- | --- | --- | --- | --- |
| format | none | nothing (no formatter) | default | not run (nothing to run) | same |
| lint | none | shellcheck | default | pass | same |
| typecheck | none | `tsc`, basedpyright and ty | the `check` script / default | pass | same: the default passes too |
| guards | none | nothing | none | none | same |
| test | the `test` script | `vitest related` on changed JS/TS | `test` script / `test` script | **fail** | **better**: command changes run their tests |

- `vitest related` on two of the command source files found **no test file and exited 0**. Those tests start
  the tool as a subprocess, so there is no import to follow.
- 109 tests passed and 2 failed. One failure looks like a fixture date that is now too old (inference, not
  checked). The other was a test timeout.
- A script named like a normal end-to-end test starts a real Agent with an account token. Not proposed, not run.

### Repo D

| Kind | Detection | gx default runs | Proposed full / changed | Run | Verdict and reason |
| --- | --- | --- | --- | --- | --- |
| format | none | nothing for Python | default | not run (nothing to run) | same |
| lint | none | shellcheck | default | **fail** (a warning in a prototype script) | same |
| typecheck | none | basedpyright and ty | default | **fail** (errors in tests and prototypes) | same |
| guards | none | nothing | none | none | same |
| test | none | **nothing** | `uv run --locked pytest tests` / the same | pass (58 tests) | **better**: there is no Python test default |

- A bare `pytest` fails at collection: it picks up a throwaway prototype whose name ends in `_test.py`.
- The check config already in the repo has a test command of the same substance, for full and changed. It was
  read after the proposal was written.

### Repo E

| Kind | Detection | gx default runs | Proposed full / changed | Run | Verdict and reason |
| --- | --- | --- | --- | --- | --- |
| format | none | gofmt, shfmt | default | not run (format); see below | same |
| lint | none | `go vet`, shellcheck | default | **fail** (one shellcheck warning) | same |
| typecheck | none | `go build` | default | pass | same: CI runs `go build ./...` |
| guards | none | nothing | none | none | same |
| test | `make test` | `go test` on changed packages | `go test ./...` / default | pass | same: all three run the same tests |

I also ran `gofmt -l` and `shfmt -l` here. They only list files and wrote nothing, but they are format tools,
so this went past "never run a format command". `shfmt -l` listed both shell scripts.

## Where the facts were

| Source | What it told the scan |
| --- | --- |
| `package.json` scripts, in every folder | the lint, typecheck and test commands, including names detection misses (`check`, a subfolder's `lint`) |
| Tool configs (biome, vitest, tsconfig, pytest or basedpyright settings) | which tool is in use, and which folders it covers |
| Test files and test helpers | whether tests read fixtures, start subprocesses, use fakes or reach outside |
| Script bodies and header comments | which script is unsafe to run |
| CI workflow (only E has one) | the exact commands the project trusts |
| Makefile | build steps, such as restoring the placeholder file in B |
| `.gitignore` | whether a build writes files that show up in `git status` |

README files gave setup steps and the `test` script. Agent docs (present in E) said nothing about checks.

Time: reading a repo and writing its proposal took under a minute. The tries took seconds, except B (about
3 minutes with install and browser tests) and D (about 2 minutes). All five took about 10 minutes. The scanning
Agent had already read the gx defaults; a fresh session will be slower.

## Mistakes a scan can make

Seen or nearly made in this trial:

- **Running a command that changes tracked files** (B). The skill runs in the main checkout, so this leaves the
  Person's checkout with a deleted file.
- **Running a script by its name** (C). The end-to-end script uses a real account and links the Person's agent
  settings folder.
- **Using a bare test runner** (D). It collected a prototype.
- **Trusting a pass** (B lint, C changed tests). A kind can pass while a whole part was skipped.
- **Replacing a mixed-language default with one command.** A kind's command replaces the default for every
  language, so B's `lint` must repeat `go vet` and shellcheck.
- **Proposing a tool from the machine.** A Python linter was installed globally but not declared by D.
- **Running a format tool in list mode** (made here, in E).

My other mistake: I passed `--kind` twice to `gx check`. Only the last value counts; it takes a comma list.

## Lessons for the skill

1. Start from the gx default. Add a kind only when you can say what the Person gains. Otherwise leave it out.
2. First work out what the default runs here: each language, each folder. Look for files it ignores (view files,
   fixtures, data), tools it does not know (biome lint) and languages with no default (Python tests).
3. A command replaces the whole default of its kind. Include every language the default covered.
4. Propose `changed` when the gain should apply to changed files. `full` alone keeps the default there.
5. When tests start subprocesses or read data files, do not rely on `vitest related`; run the whole suite if it
   is fast.
6. Read a script before you run it. Skip anything that uses an account, sends, deploys or writes outside the repo.
7. Compare `git status` before and after each command, and report what changed. Do not put a file back without
   being sure the command changed it.
8. Call a test runner on the test folder, not bare.
9. Use only tools the repo declares.
10. A failing command is a normal result. Report it with its first error. Do not weaken the command to get a pass.
11. Never run a format tool, also not in check or list mode.
12. Note what a fresh worktree needs (installed packages, a virtual environment). The `setup` key can hold it.

## Limits of this trial

- One Agent, one pass, five small repos with similar habits. It says little about large repos or monorepos.
- The verdicts are my judgement. The Agent that proposed also judged.
- Commands ran with a scratch `HOME`, so tool caches were cold and user settings were absent.
- Not run: every format command; C's end-to-end script (real Agent and account token); E's container-based
  bootstrap test (needs an image build, not proposed).

## Probe commands

Setup. `$SCRATCH` is an empty scratch folder, `$SRC` a trial repo's checkout, `$GX` a gx worktree.

```bash
git clone -q "$SRC" "$SCRATCH/trial/<name>"
# JavaScript packages, in the folder that holds the lock file:
pnpm install --frozen-lockfile --ignore-scripts
# Python (repo D):
uv sync --locked --no-install-project
```

Detection. Save as `$GX/zz_detect_probe/main.go`, run, then delete the folder.

```go
// Command zz_detect_probe prints what check.Detect offers for each folder given.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/elentok/gx/check"
)

func main() {
	for _, root := range os.Args[1:] {
		out, err := json.MarshalIndent(check.Detect(root), "", "  ")
		if err != nil {
			panic(err)
		}
		fmt.Printf("== %s\n%s\n", root, out)
	}
}
```

```bash
go -C "$GX" run ./zz_detect_probe "$SCRATCH"/trial/*
```

The runner, saved as `$SCRATCH/probe/run.sh`:

```bash
#!/usr/bin/env bash
# Usage: run.sh <clone-dir> <command...>
# Runs one command in the clone with a throwaway HOME and a 5 minute limit.
set -uo pipefail
dir=$1
shift
scratch=$(dirname "$(dirname "$(realpath "$0")")")
export GOCACHE GOMODCACHE
PW_BROWSERS=${PLAYWRIGHT_BROWSERS_PATH:-$HOME/Library/Caches/ms-playwright}
GOCACHE=$(go env GOCACHE)
GOMODCACHE=$(go env GOMODCACHE)
mkdir -p "$scratch/home"
cd "$dir" || exit 2
start=$(date +%s)
log=$(mktemp "$scratch/probe/log.XXXXXX")
env -i PATH="$PATH" HOME="$scratch/home" TMPDIR="${TMPDIR:-$scratch}" LANG=en_US.UTF-8 CI=1 \
  GOCACHE="$GOCACHE" GOMODCACHE="$GOMODCACHE" GOFLAGS=-mod=readonly \
  PLAYWRIGHT_BROWSERS_PATH="$PW_BROWSERS" \
  timeout 300 sh -c "$*" >"$log" 2>&1
code=$?
echo "exit=$code secs=$(($(date +%s) - start)) log=$log"
tail -n 15 "$log"
```

The tries. `$A` to `$E` are the clones, `R="bash $SCRATCH/probe/run.sh"`, `$WEB` is B's web folder. `$SH`, `$PY`
stand for the repo's tracked shell and Python files, `$CMD_SRC` for one of C's command source files and
`$VIEW` for one of A's Svelte files.

```bash
# A
$R $A 'pnpm exec tsc --noEmit'
$R $A 'pnpm run build'
$R $A 'pnpm run test'
# break a template block in $VIEW with an editor, run the first two again, then:
git -C $A restore "$VIEW"

# B
$R $B 'go vet ./...'
$R $B 'shellcheck $SH'
$R $B "pnpm --dir $WEB run lint"
$R $B 'go build -o /dev/null ./...'
$R $B "pnpm --dir $WEB run tsc"
$R $B 'go test ./...'
$R $B "pnpm --dir $WEB run test"
$R $B "pnpm --dir $WEB run e2e"

# C
$R $C 'pnpm run check'
$R $C 'pnpm run test'
$R $C "pnpm exec vitest related $CMD_SRC --run"
$R $C 'shellcheck $SH'
$R $C 'basedpyright --level error $PY; ty check $PY'

# D
$R $D 'uv run --locked pytest tests'
$R $D 'uv run --locked pytest'
$R $D 'basedpyright --level error $PY'
$R $D 'ty check $PY'
$R $D 'shellcheck $SH'

# E
$R $E 'go vet ./...'
$R $E 'shellcheck $SH'
$R $E 'go build -o /dev/null ./...'
$R $E 'go test ./...'
$R $E 'gofmt -l .; shfmt -l $SH'

# the gx default, run in each of the five clones (--kind takes a comma list)
$R $A 'gx check --full --kind lint'
$R $A 'gx check --full --kind typecheck'
```

What the default runs when no default fits the changed file. D's clone needs its check config moved aside.

```bash
#!/usr/bin/env bash
# Usage: gaps.sh <clone-A> <clone-D>
set -uo pipefail
here=$(dirname "$(realpath "$0")")
a=$1
d=$2
fixture=$(git -C "$a" ls-files 'fixtures/*.md' | head -n 1)
view=$(git -C "$a" ls-files '*.svelte' | head -n 1)

echo "== A: only a test fixture changed"
printf '\n' >>"$a/$fixture"
bash "$here/run.sh" "$a" 'gx check --kind typecheck,test'
git -C "$a" restore "$fixture"

echo "== A: only a Svelte view changed"
printf '\n' >>"$a/$view"
bash "$here/run.sh" "$a" 'gx check --kind typecheck,test'
git -C "$a" restore "$view"

echo "== D: full test run with no check config"
mv "$d/.gx/checks.json" "$here/D-checks.json"
bash "$here/run.sh" "$d" 'gx check --full --kind test'
git -C "$d" restore .gx/checks.json
```
