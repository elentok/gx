# Does Codex pass custom env vars to its shell commands

Ticket: gx:env-vars/02. Read on 2026-12-06.

Versions: the probes ran on codex-cli 0.172.0 first. The installed codex then updated itself to
0.174.0 during the session (`codex --version` printed 0.172.0, later 0.174.0). Every probe below
names the version it ran on. Source was read at tags `rust-v0.172.0` (commit
`fc3036dba44468096953f0e832f3fecd3adc0228`) and `rust-v0.174.0` (commit
`1aa9d8b4d3737552402b954ea6cd8a83e8307605`) of github.com/openai/codex. The default values are the
same in both.

## Short answers

1. **Default policy.** With no config, Codex drops almost nothing. `inherit` defaults to `all`
   and `ignore_default_excludes` defaults to `true`, so the `*KEY*` / `*SECRET*` / `*TOKEN*`
   excludes are OFF. The "drops KEY, SECRET and TOKEN" reports describe what happens when
   `ignore_default_excludes = false`, which is not the default. Only a fixed list of Codex's own
   launch-context names is always removed (see below).
2. **Does a var set on the codex process reach shell commands?** Yes, for a launch shaped like
   gx's. `FOO_API_KEY`, `PLAIN_VAR`, `MY_SECRET` and `GH_TOKEN` all reached the shell command in
   an interactive codex started with gx's flags (0.172.0 and 0.174.0). It stops working only if
   the Person's own `config.toml` has a restrictive `[shell_environment_policy]`.
3. **Shared background server.** Yes, a plain `codex` launch runs shell commands in a shared
   background server (the daemon) and uses the daemon's env, not the launch's. Probe: the second
   plain launch with a different value still saw the first launch's value. gx's launch does not
   use the daemon, because gx always passes a non-feature `-c` override and
   `--dangerously-bypass-hook-trust`, and Codex then runs embedded. `--no-daemon` is not needed
   for env.
4. **Making every variable reach shell commands.** Pass four `-c` overrides (below). They beat a
   restrictive user `config.toml`, in both the legacy (`exclude`, `include_only`) and the
   `filters` form.

## 1. The default policy (source)

`codex-rs/config/src/shell_environment_policy.rs`, `impl From<ShellEnvironmentPolicyToml> for
ShellEnvironmentPolicy` (both tags):

- `inherit = toml.inherit.unwrap_or(ShellEnvironmentPolicyInherit::All)`
- `ignore_default_excludes = toml.ignore_default_excludes.unwrap_or(true)`
- `exclude`, `include_only`, `filters` default to empty; `use_profile` (`experimental_use_profile`)
  defaults to `false`.

`codex-rs/protocol/src/config_types.rs`, `impl Default for ShellEnvironmentPolicy` agrees:
`inherit: All`, `ignore_default_excludes: true`, empty `exclude`, `set`, `include_only`.

The docs agree. Config reference (https://learn.chatgpt.com/docs/config-file/config-reference,
redirected from developers.openai.com/codex/config-reference): `ignore_default_excludes` is "Keep
variables containing KEY, SECRET, or TOKEN before other filters run (default: true)" and "Set to
false to apply automatic secret-name exclusions."

The build order is in `codex-rs/protocol/src/shell_environment.rs`, `populate_env`:

1. Start from the process env by `inherit`: `all` is everything, `none` is empty, `core` keeps only
   `PATH SHELL TMPDIR TEMP TMP HOME LANG LC_ALL LC_CTYPE LOGNAME USER` (Unix list
   `UNIX_CORE_ENV_VARS`, matched case-insensitively).
2. If `ignore_default_excludes` is false, drop names matching `*KEY*`, `*SECRET*`, `*TOKEN*`
   (case-insensitive).
3. Drop names matching the custom `exclude` patterns.
4. Insert the `set` pairs.
5. If `include_only` is non-empty, keep only matching names (this runs after `set`, so it can
   remove a `set` value; the docs say the same).
6. Add `CODEX_THREAD_ID`.
7. Always remove the names in `NON_INHERITABLE_ENV_VARS`, whatever the policy says:
   `CODEX_EXEC_SERVER_NOISE_AUTH_TOKEN`, `NODE_REPL_AUTH_TOKEN`, `CODEX_GUARDIAN_DECISIONS_API_KEY`,
   `OPENAI_FEDERATION_RULE_ID`, `OPENAI_IDENTITY_TOKEN_FILE`, `OPENAI_IDENTITY_TOKEN_SOURCE`,
   `OPENAI_SPIFFE_AUDIENCE`, `OPENAI_SPIFFE_ID`, `OPENAI_WORKLOAD_IDENTITY_CONTEXT`. The source
   comment says a `set` entry cannot restore them. gx's refused-names list for the setting should
   not need these, but a Person setting one of them gets silently nothing.

Pattern syntax: `exclude` / `include_only` / `filters` keys are case-insensitive globs
(`EnvironmentVariablePattern::new_case_insensitive`, e.g. `"*KEY*"`).

## 2. Real runs (scratch HOME and CODEX_HOME)

Setup: `HOME` and `CODEX_HOME` pointed at a scratch dir; only `auth.json` was copied from the real
`~/.codex`. Env on the codex process: `FOO_API_KEY`, `PLAIN_VAR`, `MY_SECRET`, `GH_TOKEN`. The
model was asked to run `echo "FOO_API_KEY=[$FOO_API_KEY] PLAIN_VAR=[$PLAIN_VAR] MY_SECRET=[$MY_SECRET]
GH_TOKEN=[$GH_TOKEN]"`. Interactive runs were driven through tmux. One run was refused by the model
("could expose secrets"); it was re-run unchanged and ran. That is model behaviour, not a denial.

| # | Version | Launch | Config in scratch CODEX_HOME | Result |
|---|---|---|---|---|
| 1 | 0.172.0 | `codex exec -s workspace-write -c check_for_update_on_startup=false` | empty | `FOO_API_KEY=[x] PLAIN_VAR=[y] MY_SECRET=[s] GH_TOKEN=[t]` (all pass) |
| 2 | 0.172.0 | same plus `-c shell_environment_policy.ignore_default_excludes=false` | empty | `FOO_API_KEY=[] PLAIN_VAR=[y] MY_SECRET=[] GH_TOKEN=[]` (KEY/SECRET/TOKEN dropped) |
| 3 | 0.172.0 | `codex exec` as run 1 | `inherit="core"`, `ignore_default_excludes=false`, `exclude=["PLAIN*"]`, `include_only=["PATH","HOME","FOO*"]` | all four empty |
| 4 | 0.172.0 | `codex exec` plus the four overrides in section 4 | same as run 3 | all four pass |
| 5 | 0.172.0 | `codex exec` plus the four overrides | `inherit="core"`, `ignore_default_excludes=false`, `[shell_environment_policy.filters]` with `"PLAIN*"="exclude"`, `"FOO*"="include"` | all four pass |
| 6 | 0.172.0 | `codex exec` plus only `inherit`, `ignore_default_excludes`, `filters={}` | same as run 5 | `FOO_API_KEY=[x]` only. `filters={}` does not clear file filters, so the file's `filters` table survives. Use the legacy `exclude=[]` / `include_only=[]` overrides instead |
| 7 | 0.172.0 | interactive, gx's flags (below), `FOO_API_KEY=one` | empty | `[one] [y_one] [s] [t]` (all pass) |
| 8 | 0.174.0 | interactive, gx's flags, `FOO_API_KEY=four`, while a daemon with `two` was running | empty | `[four] [y_four] [s] [t]`: the launch's env, not the daemon's |
| 9 | 0.174.0 | interactive, gx's flags | restrictive (as run 3) | `FOO_API_KEY=[] PLAIN_VAR=[] MY_SECRET=[] GH_TOKEN=[]` |
| 10 | 0.174.0 | interactive, gx's flags plus the four overrides, `FOO_API_KEY=ten` | restrictive (as run 3) | `[ten] [y_ten] [s] [t]` (all pass) |

gx's flags in the interactive runs (from `harness/codex.go` `CodexArgs`, lines 352-359; hook `-c`
groups, writable roots and model were left out):
`-c check_for_update_on_startup=false --approve-for-me -c sandbox_workspace_write.network_access=true
-c disable_paste_burst=true --dangerously-bypass-hook-trust`.

Not run: gx's hook `-c` groups, `--no-daemon` with the question-tool flag, `codex resume`, and a
project-level `.codex/config.toml`. gx's own sandbox/`writable_roots` flags were not part of the
probe; the probes used `--approve-for-me` (workspace-write sandbox), which is what gx uses.

## 3. Shared background server (daemon)

Plain launch, no flags, 0.172.0 then 0.174.0 against the same scratch CODEX_HOME:

- First plain launch (`FOO_API_KEY=two`) started a managed daemon under the scratch CODEX_HOME
  (`ps`: `.../scratchpad/home/codex/packages/app-server-daemon/.../codex app-server --listen unix://
  --analytics-default-enabled --managed-daemon`).
- A second plain launch with `FOO_API_KEY=three` printed `FOO_API_KEY=[two] PLAIN_VAR=[y_two]`: the
  daemon's env won.
- After `codex app-server daemon stop` and killing the leftover `pid-update-loop` process, a clean
  re-run: first plain launch `seven` -> `[seven]`; second plain launch with `eight` -> `[seven]`.
  (An earlier re-run right after `daemon stop` showed `[two]` because the long-lived
  `pid-update-loop` process, started by the first launch, respawned the daemon with its old env.
  Note that the daemon's env comes from whichever launch first started it or its update loop.)

Why gx's launch skips the daemon: `codex-rs/tui/src/daemon_startup.rs`, `exclusion` and
`config_exclusion`. A launch does not use or start the daemon when `--no-daemon`, `--oss`,
`--profile`, workload identity or `CODEX_EXEC_SERVER_URL` is set, or when any `-c` override is not a
`features.<name>=bool` (or `tui.fullscreen_transcript`, `suppress_unstable_features_warning`), or
with `--strict-config` or `--dangerously-bypass-hook-trust`. gx always passes
`-c check_for_update_on_startup=false` and `--dangerously-bypass-hook-trust`
(`harness/codex.go:354,358`), so every gx launch built by `CodexArgs` runs embedded. In
`codex-rs/tui/src/startup_orchestration.rs` the excluded launch gets `AppServerTarget::Embedded`
and the notice "Running without the shared background server: <reason> requires embedded mode."
Run 8 above proves it for gx's flags (the launch env won while a daemon with another value ran).

Caveat for the spec: the guarantee comes from those two flags, not from `--no-daemon`. A launch
built without `CodexArgs` (for example a bare `codex resume <id>` with `OwnArgs`, which
`codexCommand` leaves alone) would reach the shared daemon and its env. This was not probed; check
that every gx launch path carries `CodexArgs`, or add `--no-daemon` to be safe.

Terms and non-interactive interfaces: the question is about launch env, not about getting data from
Codex, so no provider-terms check applies.

## 4. How a launcher makes every variable reach shell commands

Default Codex needs nothing. The only risk is a restrictive `[shell_environment_policy]` in the
Person's `config.toml` (or another config layer). Overriding on the command line wins (runs 4, 5,
10). Pass these four, as separate argv entries (Go `exec`, no shell quoting):

```
-c shell_environment_policy.inherit=all
-c shell_environment_policy.ignore_default_excludes=true
-c shell_environment_policy.exclude=[]
-c shell_environment_policy.include_only=[]
```

Notes:

- `-c` values are parsed as TOML (`codex --help`: "The `value` portion is parsed as TOML"), so
  `[]` is an empty array. In an interactive shell, quote `'shell_environment_policy.exclude=[]'`
  (zsh globs `[]`).
- Config merges per key, so all four are needed to cancel a file that sets all four. Runs 4 and 5
  show they also cancel a `filters` table. `shell_environment_policy.filters={}` alone does not
  (run 6).
- The file form is the same keys in `config.toml` under `[shell_environment_policy]`. The `-c`
  form is better for gx because it does not touch the Person's real config.
- Alternative that does not rely on cancelling the policy: put the variables in
  `shell_environment_policy.set` (`-c 'shell_environment_policy.set={FOO_API_KEY="x"}'`). `set`
  runs after the excludes, but `include_only` still filters it, so it needs the `include_only=[]`
  override too. It also puts values on the command line (visible in `ps`), so the process-env route
  is better.
- The variables must be on the codex process env. gx already does that (the ticket's premise).
- Names Codex always removes whatever the policy (section 1, step 7) cannot be restored by any flag.

## Claim list

| Claim | Proof | Read at |
|---|---|---|
| `inherit` defaults to `all`, `ignore_default_excludes` to `true` | `codex-rs/config/src/shell_environment_policy.rs` `From` impl; `protocol/src/config_types.rs` `Default` impl; config reference page | rust-v0.172.0, rust-v0.174.0 |
| Default excludes are `*KEY*`, `*SECRET*`, `*TOKEN*`, case-insensitive, only when `ignore_default_excludes=false` | `protocol/src/shell_environment.rs` `populate_env` step 2 | rust-v0.172.0, rust-v0.174.0 |
| `core` keeps `PATH SHELL TMPDIR TEMP TMP HOME LANG LC_ALL LC_CTYPE LOGNAME USER` on Unix | same file, `UNIX_CORE_ENV_VARS` | rust-v0.172.0 (list line also present in 0.174.0) |
| A fixed list of names is always removed | same file, `NON_INHERITABLE_ENV_VARS` and the final `retain` in `populate_env` | rust-v0.172.0 |
| With default config, all four test vars reach a shell command | runs 1, 7, 8 | 0.172.0, 0.174.0 |
| `ignore_default_excludes=false` drops the KEY/SECRET/TOKEN names | run 2 | 0.172.0 |
| gx's launch uses the launch env, not the daemon env | run 8 (daemon holding `two`, launch got `four`) | 0.174.0 |
| A plain launch uses the shared daemon's env | section 3 runs (`seven` then `eight` -> `seven`) | 0.174.0 (and 0.172.0 first run) |
| A non-feature `-c` or `--dangerously-bypass-hook-trust` forces embedded mode | `tui/src/daemon_startup.rs` `exclusion` / `config_exclusion`; `startup_orchestration.rs` | rust-v0.172.0 |
| The four `-c` overrides beat a restrictive config, both legacy and `filters` forms | runs 4, 5, 10 | 0.172.0, 0.174.0 |
| `filters={}` does not clear file filters | run 6 | 0.172.0 |
| gx passes a non-feature `-c` and `--dangerously-bypass-hook-trust` on every `CodexArgs` launch | `harness/codex.go:354,358` | gx commit 75ac2177f |

Probe scripts and pane captures: scratch folder `/private/tmp/claude-501/s/470761601323/scratchpad`
(`probe-exec.sh`, `probe-tui.sh`, `pane-*.txt`); not committed.
