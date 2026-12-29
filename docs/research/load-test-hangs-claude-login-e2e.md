# claude-login Playwright flows with fast pacing (gx:load-test-hangs/15)

Run and read at commit 6088dd98b, on 2026-12-29, on macOS. The 1-minute load was
about 11 to 13, from other work on the machine and from the runs.

## Short answer

- **Yes, all flows pass with `FastPacing: true`.** Nothing failed, so no flow
  and no fixture needs a second fix.
- Unchanged file, unchanged fixture: 3 of 3 passed.
- With the line: 3 of 3 passed (1 worker), then 9 of 9 passed
  (`--repeat-each 3`, default workers).
- Flow 245 got faster, about 25 s to 16 s. The other two flows did not change in
  a way these runs can show.
- Ticket 10's fix can go in as written. The Playwright file needs no edit.

## Results

Times are what `gx brief playwright` prints under "slowest tests".

| Run | Result | 245 | 246 | Locked keychain | Brief log |
| --- | --- | --- | --- | --- | --- |
| unchanged, 1 worker | 3/3 | 25.5 s | 29.8 s | 23.6 s | `20261229T175508.867653000-playwright.log` |
| `FastPacing`, 1 worker | 3/3 | 16.1 s | 29.4 s | 24.9 s | `20261229T175713.095351000-playwright.log` |
| `FastPacing`, repeat 3, max | 9/9 | 16.9 s | 32.9 s | 28.0 s | `20261229T175845.356160000-playwright.log` |

The logs are in `~/.local/share/gx/brief/`.

## Limits

- There is one unchanged run, so the times compare single runs under load.
- There is no run of the whole e2e suite and no `gx check --full` run.
- 9 passes do not rule out a rare flake.

## Claims

All read at commit 6088dd98b.

- `ClaudeLoginScenario` does not set `FastPacing`:
  `testutil/gxfixture/spec/claudelogin.go`.
- `FastPacing` sets `GX_FAST_PACING=1`: `testutil/gxfixture/startup.go`.
- With it, each ralphloop pacing wait is capped at 100 ms and the index and
  claim poll is 100 ms: `cmd/serverctl/fixture_hooks_fixture.go` (`fastSleep`,
  `fastPollInterval`), passed to the server in `cmd/serverctl/server.go`.
- The e2e setup builds `gx` with `-tags gxfixture`, and `gxfixture` from the
  same checkout, so the flows run the changed scenario and read the variable:
  `webui/e2e/global-setup.ts`.
- `claude-login.e2e.ts` holds three flows: 245, 246 and "Claude locked keychain
  and early warning". No other file in `webui/e2e` starts `claude-login`:
  search for the scenario name.
- All three pass with and without the line: the three brief logs above.

## Probe commands

Set this first. `WT` is a checkout of 6088dd98b that may be changed.

```sh
WT=/path/to/checkout
pnpm --dir "$WT/webui" install --frozen-lockfile
```

Unchanged:

```sh
gx brief -C "$WT/webui" playwright claude-login.e2e.ts --workers 1
```

Then add the line `FastPacing: true,` to the `sc := Scenario{...}` literal in
`$WT/testutil/gxfixture/spec/claudelogin.go` and run:

```sh
gx brief -C "$WT/webui" playwright claude-login.e2e.ts --workers 1
gx brief -C "$WT/webui" playwright claude-login.e2e.ts --repeat-each 3
```
