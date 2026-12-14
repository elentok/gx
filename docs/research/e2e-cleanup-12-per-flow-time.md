# e2e-cleanup 12: where per-flow time of a full Playwright run comes from

Question (map ticket gx:e2e-cleanup/12): the last cleanup ticket needs the duration of flow 234 ("Judge journey: ready, Backlog and restart") and of the five slowest flows in a full run. The log `~/.local/share/gx/brief/20261213T183309.206172000-playwright.log` prints only `[N/229] title` lines and a total.

## Answer

Use the brief index. No code change and no config change is needed.

- `gx brief -C webui playwright --all` already runs `playwright test --reporter=line,json` with `PLAYWRIGHT_JSON_OUTPUT_NAME=<tmp file>` (`brief/playwright.go:131-138`). The JSON reporter writes to that file, so the `line` output on stdout and in the `.log` stays the same.
- After the run, `Playwright.ReadReport` (`brief/playwright.go:145-154`) reads each test's longest `results[].duration` (ms) and `brief.go:410-419` stores it in the run's index line as `test_durations` (name to ms), then removes the JSON file.
- The index line for the full run holds all 229 flows. Read it with `jq` from `~/.local/share/gx/brief/index/<YYYY-MM-DD>.jsonl` (one file per day, `brief/index.go:20`).
- The same top five also print to the terminal at the end of every Playwright run, under a `slowest tests:` heading (`brief/render.go:393-422`). That text goes to the caller's stdout, not into the `.log`, which is why the log has no times.

Exact command (the run's log path is the key; swap in the log name of the run you mean):

```sh
jq -c 'select(.log|endswith("20261213T183309.206172000-playwright.log"))
  | .test_durations | to_entries | sort_by(-.value)
  | (.[0:5][], (.[] | select(.key|test("234\\. Judge journey: ready"))))' \
  ~/.local/share/gx/brief/index/2026-12-13.jsonl
```

Sample output for that run (index line: `tool=playwright`, `args=["--all"]`, `dir=/Users/david/dev/gx/env-vars-impl-item-30/webui`, `exit=1`, `units=6`, `duration_ms=1139536`, 229 entries in `test_durations`):

```
5 slowest (ms):
68389  chat-draft.e2e.ts.209. Chat draft page
62291  jump.e2e.ts.22. Back link count, then the phone layout
47218  diff-page.e2e.ts.Diff page
45067  chords.e2e.ts.Chords
44465  agents-permission.e2e.ts.158. Allow once and Deny, readable Claude prompt; refused; Ignored Allow key; Codex screen

flow 234:
14525  judge.e2e.ts.234. Judge journey: ready, Backlog and restart
21158  judge.e2e.ts.234. Judge journey: closes
```

Caveats:

- Two flows carry the number 234 (`judge.e2e.ts`: "closes" and "ready, Backlog and restart"). Match on the full title, not the number.
- The run exited 1 (6 failures). Failed tests still have a duration.
- A key has the form `<file base name>.<describe title ›> <test title>`. A test title with its own number prefix keeps it.
- The value is the longest single result of that test (`max` over repeats and retries; retries are off in `webui/e2e/playwright.config.ts`).
- `workers: 3` and `fullyParallel: true` run flows side by side, so a time includes load from the other flows. The full run took 1139 s.
- The index has one file per UTC day, and "old lines go away by deleting files" (`brief/index.go:17-20`). So read the numbers soon, or copy them into the ticket's own notes. I did not find the age after which a day file is deleted.

## Candidate sources compared

| Source | Gives per-flow time for the full run? | Needs a change? |
| --- | --- | --- |
| Brief index `test_durations` (recommended) | Yes, all 229 flows, already recorded | No |
| `gx brief` stdout `slowest tests:` block | Top 5 only, printed live, not saved in the log | No (copy it at run time) |
| `gx check` line `slow test ... took Ns, over the 45s limit` | Only flows over the limit, only inside a `gx check` run; it is appended to the check kind's log, not the brief log | No, but wrong shape: no flow 234 unless it is slow, and it needs a full `gx check` |
| JSON reporter added to `webui/e2e/playwright.config.ts` | Yes, but brief already adds it on the command line | Yes, and redundant |
| `GX_BRIEF_KEEP_REPORT=1` | Keeps the raw JSON next to the log as `<log>.json`, but only when the run exits non-zero (`brief/brief.go:416`) | No |

Details on the `gx check` line: `check/run.go:394-444` (`enforceSlow`) reads the same index `test_durations` for the lines of one check run and prints `slow test <name> took %.2fs, over the <limit> limit` for each test above the kind's limit. The Playwright limit is `45s` in `.gx/config.json:45` (`"slow": { "go": "20s", "vitest": "20s", "playwright": "45s" }`). `brief/checklog.go:12` parses these lines back out of a log. So the check lines are a filtered view of the same data; reading the index is the full view.

## How gx brief builds the command

Source: `brief/playwright.go`, `Playwright.Plan`.

- A run must name a `*.e2e.ts` file or pass `--all` (or `--list`). `--all` is removed before the command is built, so it runs the whole suite.
- From the repo root it redirects the run to `webui/` when `e2e/playwright.config.ts` is only there.
- Any `--reporter` the caller passes is stripped and replaced (note `brief: --reporter replaced with line`). So `gx brief ... --reporter=list` does not work; the reporter list is fixed to `line,json`.
- Command line: `playwright test --reporter=line,json -c e2e/playwright.config.ts <rest of the caller's args>`. Other `playwright test` flags (`-g`, `--workers`, `--repeat-each`, ...) pass through.
- Env for the child: the caller's env plus `PLAYWRIGHT_JSON_OUTPUT_NAME=/tmp/gx-brief-playwright-run-<pid>-<nanos>.json` (`reportPath`, `Invocation.Env`). The caller cannot set a different JSON path through brief; it would be overwritten.
- Flow numbers (`disk.e2e.ts 76`) first run `playwright test --list --reporter=json` with its own temp report to turn the numbers into one `-g` pattern.
- After the run, the temp JSON is parsed and deleted, unless `GX_BRIEF_KEEP_REPORT=1` and the run failed, when it is renamed to `<log basename>.json` (`brief/brief.go:410-420`).

## Playwright's other non-interactive interfaces

Playwright version: `@playwright/test` 1.64.1 (`webui/node_modules/.pnpm/@playwright+test@1.64.1`), runner source `playwright@1.64.1/node_modules/playwright/lib/runner/index.js`.

- Built-in reporters: `list`, `line`, `dot`, `json`, `junit`, `null`, `github`, `html`, `blob`, `perfetto`, `coverage` (`lib/common/index.js:693`).
- `--reporter <a,b>` on the CLI (`lib/program.js:119`), and `--add-reporter` (`lib/program.js:189`) to add one on top of the configured ones.
- Output location is resolved by `resolveOutputFile` (`lib/runner/index.js:1536-1555`), same rules for each reporter, with `<NAME>` = `JSON`, `JUNIT`, `BLOB`:
  - `PLAYWRIGHT_<NAME>_OUTPUT_FILE` wins, then the reporter option `outputFile`.
  - Else a directory (`PLAYWRIGHT_<NAME>_OUTPUT_DIR`, option `outputDir`, default dir, or the config dir) plus the name from `PLAYWRIGHT_<NAME>_OUTPUT_NAME`, option `fileName`, or default.
  - JSON with no file prints to stdout (`printsToStdio`), which would mix with the line report; brief avoids that by always setting `OUTPUT_NAME`.
  - Blob defaults to the `blob-report` directory, which it empties first unless `PWTEST_BLOB_DO_NOT_REMOVE` is set (`runner/index.js:3138-3149`). A blob zip is meant for `playwright merge-reports`, so it is not the simplest way to read times.
  - HTML uses `PLAYWRIGHT_HTML_OUTPUT_DIR` / `PLAYWRIGHT_HTML_REPORT` (`runner/index.js:3684`).
- The `json` reporter writes `result.duration` per result under `suites[].specs[].tests[].results[]` (`runner/index.js:4268`); the `junit` reporter has per-testcase `time` in seconds (`result.duration / 1e3`, `runner/index.js:4486`). Both are per test, in the same units brief already reads.
- `line` reporter: prints `[N/total] title` only, no time. That is why the log lacks it. The `list` reporter prints ` (<duration>)` after each finished test (`runner/index.js:5019`), but brief replaces `--reporter`, so it is not reachable through brief; running `playwright` directly would work but would skip the brief log and index.
- `reportSlowTests` config option: it is per FILE, summed over a file's tests that ran on one worker, then filtered by a threshold (`runner/index.js:1189-1197`). It is not per flow, so it cannot answer flow 234. The repo's config does not set it.
- `test-results` (`outputDir` in `webui/e2e/playwright.config.ts:11`, `../test-results/<runDirName()>`): holds per-test artifact folders. With `trace: "retain-on-failure"` a trace (with step timings) and `error-context.md` exist only for failed tests. It has no per-flow time for passing flows.
- Trace and attachments: traces are only kept on failure here; they hold action timings, not a flow total. `ReadContexts` uses the `error-context` attachment from the JSON report.

Where I looked and found nothing: no `PLAYWRIGHT_*` env use in `webui/e2e/` beyond `playwright.config.ts`, and no terms-of-service question applies, because the data is local output of a locally run open-source test runner.

## Recommendation for the last cleanup ticket

- Read `test_durations` from the index line of the full run with the `jq` above. No code change.
- Run the full suite once with `gx brief -C webui playwright --all` at the start of the ticket, and read the line for that run right after (its `log` field is printed by brief, and is the `jq` select key). Do not mix numbers from different runs: three parallel workers add load to every flow, so a lone run of one flow can be faster (not measured here).
- For flow 234 alone, a lone run is a cheap check: `gx brief -C webui playwright judge.e2e.ts 234` prints `slowest tests:` and the index records its duration. Note `234` matches two flows in `judge.e2e.ts`, so both run.

## Probe commands

No flow was run. I read the existing index line of the earlier full run and the Playwright source. Commands, in order:

```sh
# the earlier run's index line (one line of ~/.local/share/gx/brief/index/2026-12-13.jsonl)
jq -c 'select(.log|endswith("20261213T183309.206172000-playwright.log"))
  | {tool,args,dir,exit,units,duration_ms,
     n:(.test_durations|length),
     top:(.test_durations|to_entries|sort_by(-.value)|.[0:5]),
     j234:(.test_durations|to_entries|map(select(.key|test("234\\. "))))}' \
  ~/.local/share/gx/brief/index/2026-12-13.jsonl

# Playwright source facts (run from any worktree that has webui/node_modules installed)
PW=webui/node_modules/.pnpm/playwright@1.64.1/node_modules/playwright
rg -n "builtInReporters =" $PW/lib/common/index.js
rg -n "OUTPUT_|outputFile" $PW/lib/runner/index.js
rg -n "getSlowTests" -A8 $PW/lib/runner/index.js
rg -n "\"version\"" webui/node_modules/@playwright/test/package.json
```
