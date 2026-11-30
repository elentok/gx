# Frozen spec set

Ticket: `gx:optimize-ticket-writing/04`. No Claude or Codex agent ran for this work.

## The three specs

| | small | medium | large |
|---|---|---|---|
| Spec | `better-code-review` | `back-fwd-nav` | `deliver-primitive` |
| Kind | skills, a little Go | web | Go, a little web |
| Designed | 2026-11-17 | 2026-11-26 | 2026-11-23 |
| Implement tickets, first publish | 6 | 11 | 24 |
| All tickets, first publish | 10 | 22 | 38 |
| User stories, first draft / reviewed | 34 / 34 | 53 / 53 | 58 / 63 |
| Spec-step base commit | `5f8f5ce75` | `fc0977ead` | `8e272ad75` |
| Reviewed spec commit (create-tickets base) | `6a4800fe1` | `030d2c7be` | `08700eb40` |
| Build range on main | `79f57fcf2..3c0de65c7` | `01299c448..29f5dd5c9` | `5e1778f39..709c53422` |
| Build commits / files | 6 / 35 | 14 / 40 | 51 / 161 |
| Fix tickets filed during the build | 0 | 6 | 27 |
| Map at spec step (ticket-store commit) | `f298ddd51` | `14bbbe4e1` | `6c6d9538c` |
| Map at create-tickets | `f4571f22f` | `932d00680` | `fafbdce7b` |
| First publish (ticket-store commit) | `59770df16` | `f3e710125` | `e4c6d5da7` |
| Map had | 3 tickets, a trial findings file | 8 tickets, 1 mock, 1 spec round | 12 tickets, 1 mock, 1 spec round |

"Implement tickets" are the ones writers fill. The medium spec has 11 against a target of about
12. The large one has 24 against about 25.

Use the **reviewed** user story count for the pass rule when both pipelines start from the reviewed
spec. When each pipeline writes its own spec, count the stories of the spec the grader judges.

## Inputs of the spec step

Today's spec step (gx-design step 4) gets the map body, the closed tickets' titles and gists, and
the stored mocks. All three had a map. For each spec the set holds:

- `input/map/`: the whole map folder from the ticket store's git history, as it was when the spec
  subagent ran. It has no review findings.
- `input/spec-prompt.md`: the exact prompt the main session sent to the spec subagent.
- `input/spec-answers-1.md` (medium and large): the answers sent to the same subagent before it
  wrote its first draft.
- `input-tickets/map/`: the map as create-tickets saw it, with the review findings.
- `spec/draft1.md`, `spec/reviewed.md`, `spec/as-built.md`.

The replay base is the parent of the original spec commit. These are the commits from before the
design branch was rebased onto main. The tree each spec step saw is therefore exact.

## Contamination

| Input | State | Handling |
|---|---|---|
| Saved spec on main | Holds review fixes and later publish-time format fixes. | Not used as an input. `reviewed.md` comes from the pre-rebase commit made when create-tickets started. |
| First draft, small and large | The first commit already holds review fixes. | Recovered by replaying the spec subagent's `Write` and `Edit` calls up to the review dispatch. Every edit applied. |
| First draft, medium | Exact. Commit `17863273c` was made before the review. | A transcript replay differs from it by 12 diff lines, because the subagent also edited the file with shell commands. The commit wins. |
| Spec-round answers, medium and large | The first dispatch returned questions. The map input already holds the answers. | A replayed spec step gets them up front. This is the same for every pipeline. |
| Medium mock | Edited during the findings grilling. | `input/` has the earlier version, `input-tickets/` the later one. |
| Map snapshots | The store commits about 60 s after a change. | Snapshots were picked by that delay. None holds review findings or anything from the build. |
| Findings grilling | The person's decisions are in `reviewed.md`. | Cannot be removed. It only matters for runs that start from the reviewed spec. |
| Large map | Ticket 01 and the map name a local transcript and a gx state file. | A run cannot read them. The original spec step could. |
| `reviewed.md` headings | The original run fixed `## Verification` headings for `verify-plan` while publishing. | A replay of create-tickets has to make the same fix. It is part of today's pipeline. |

## Answer key

Under `<spec>/answer-key/`:

- `final.diff`, `diffstat.txt`, `commits.txt`: the build range on main. Every commit in the range
  belongs to the epic.
- `impl-epic/`: the final `<epic>-impl` folder with ticket bodies, iteration summaries and the run
  log.
- `problems.md`: a digest of "Went wrong" lines, spec deviations, code-review and verify results,
  fix, conflict and investigate tickets, and run-log pauses.
- `follow-ups/`: follow-up tickets whose text names the epic. A mention does not prove the build
  caused the problem.

Trunk moved between each design and its build (113 to 426 files differ between the reviewed commit
and the build base). The grader must check code claims against the run's clone. The diff is a hint
only, as the grading ticket already says.

`<spec>/reference/` holds the final map, the first review prompt and the tickets of the first
publish. Do not give any of `reference/` or `answer-key/` to a pipeline.

## Storage

`~/.local/share/gx-bench/optimize-ticket-writing/frozen-v1/` (69 MB, mode 0700, this machine only).

- `repo.git`: a bare repo with branches `<spec>/spec-base`, `reviewed`, `build-base`, `build-tip`,
  plus the medium spec's research branch. The medium spec also has `draft-commit`.
- `MANIFEST.json`: full commit ids, counts and a SHA-256 for every file outside `repo.git`.
  Its own SHA-256 is `6da1dd0801ccef01d19f400e7095940bfd4271e2502cab95cdc9c1f7987d4863`.

The set holds transcript extracts and ticket text, so it stays local and is not pushed.

Check it, or rebuild it from a gx checkout on this branch:

```sh
D=docs/research/optimize-ticket-writing-04
python3 -I $D/build_set.py --repo . --out <new folder>
cd ~/.local/share/gx-bench/optimize-ticket-writing/frozen-v1
jq -r '.sha256|to_entries[]|"\(.value)  \(.key)"' MANIFEST.json | shasum -a 256 -c --quiet
```

A rebuild on 2026-11-30 gave an identical manifest. A later rebuild can fail or differ, because
four sources are temporary:

- The spec-step and reviewed commits are unreachable after the rebase. `git gc` may delete them.
- `gx/.archive/` in the ticket store is local only.
- Claude Code deletes old transcripts. No `cleanupPeriodDays` is set here, and the default is
  30 days as far as I know (not verified). The small spec's transcript is from 2026-11-17.
- New follow-ups that name an epic change `follow-ups/`.

## Isolation recipe

How gx finds its data:

- The ticket store path is `ticket-store.path` in `~/.config/gx/config.json`, else
  `$XDG_DATA_HOME/gx/tickets`, else `~/.local/share/gx/tickets` (`config/dirs.go`,
  `config/ticket_store.go`).
- The config path is always `$HOME/.config`. `XDG_CONFIG_HOME` is ignored (`config/dirs.go`).
- A repo maps to a project through `repo` in `<store>/<project>/project.json` (`tickets/store.go`).
- Codex reads `$CODEX_HOME`, else `~/.codex` (`config/dirs.go`). Its user skills come from
  `$HOME/.agents/skills` (`skills/roots.go`), so `CODEX_HOME` alone is not enough.
- Claude reads `$CLAUDE_CONFIG_DIR`, else `~/.claude` (`harness/claudepid.go`).

A temporary `HOME` redirects all of these. It does not stop an agent from reading an absolute path
such as the live archive, which holds the answers. So the run also needs the macOS sandbox.

```sh
D=docs/research/optimize-ticket-writing-04
python3 -I $D/new_run.py --spec back-fwd-nav --stage spec --run /private/tmp/otw-<name>
/private/tmp/otw-<name>/run.sh <command>
```

`new_run.py` creates:

- `clone/`: only the chosen commit and its ancestors, on branch `<spec>-design`, with no remote.
- `store/`: one project `gx` with only that spec's map. Live store, design worktree and skill paths
  in the inputs are rewritten to the run folder. For `--stage tickets` the mock paths in the spec
  are rewritten and committed in the clone.
- `home/`: a new `HOME` and `CODEX_HOME`, the global rules file, a gx config with the live `agents`
  and `skills` keys, no push remote, and the skill bundle installed by the pinned binary.
- `bin/gx`: a copy of the `gx` under test (`--gx`), v0.54.1-1-geeba8386e today. Its embedded skill
  bundle is the pipeline version, so each variant needs its own binary.
- `run.sh`: `sandbox-exec` plus `env -i`, which drops `GX_*`, `XDG_*` and `CLAUDE_*`.

The sandbox denies reading file contents and writing under the real home and `/private/tmp`, and
connecting to unix sockets there. It allows the run folder, tool binaries and Go caches. The Go
caches are shared with the live machine.

### Verified with `smoke.py`

All 32 checks passed on the `tickets` stage of all three specs:

- `gx tickets root`, `epics` and `show` read the run store. `epics` lists only the frozen map.
- `gx tickets draft`, `publish --dry-run`, `publish` and `lint-claims` worked, and the ticket file
  landed in the run store.
- `gx agent model` returned `claude-sonnet-5-5` and `claude-opus-5-5`. `gx agent step` reported
  that it is not in a gx session.
- Reading the live store, its archive, the answer key, real transcripts, skills, Codex auth, gx
  config and the trunk checkout failed with "Operation not permitted". So did listing and writing
  the live store. A connect to the live gx server socket failed.
- The build tip is not in the clone, and the clone has no remote.
- `go build` and `gopls symbols` worked. `claude --version` and `codex --version` ran.
- `codex debug prompt-input` (offline) named the run home and no real skill folder.

The `spec` stage folders were also checked: the spec file and build tip are absent.

Without the unix-socket rule, the live gx server answered from inside the sandbox. Keep that rule.

### For a paid run (not verified)

- **Claude sign-in.** A new `HOME` has no credentials, and the macOS keychain is found through
  `HOME`. A token from `claude setup-token`, passed as `CLAUDE_CODE_OAUTH_TOKEN`, should work.
- **Codex sign-in.** Run `codex login` with the run's `HOME` and `CODEX_HOME`. Copying
  `auth.json` could break the live login if the refresh token rotates.
- **Claude flags.** Add `--strict-mcp-config` to drop the account's connectors, and
  `--disallowedTools WebFetch WebSearch`. Whether Claude Code works fully under this sandbox is
  untested, as is the permission mode it needs. Its transcripts should land in
  `<run>/home/.claude/projects`; keep the run folder until they are measured.
- **Codex sandbox.** A second `sandbox-exec` inside the first is refused (verified). Codex's own
  sandbox uses it, so run Codex with `--dangerously-bypass-approvals-and-sandbox` inside `run.sh`.
- **Network** stays open. An agent could look up the public project and see the built code.
- **Plugins and MCP.** The run home has no Claude `gopls-lsp` plugin and no Codex `gopls-mcp`
  server. The live machine has both.
- **Other readable paths.** `/private/var/folders` and paths outside the home and `/private/tmp`
  stay readable.
- `/private/tmp` does not survive a reboot. Copy results out of the run folder.

## Open risks

- The clone holds the repo's own `skills/` folder as it was then. An agent that explores the repo
  can read old skill text. The small spec edits skills, so this is most likely there.
- Today's skills and `gx` run against code that is up to two weeks older. Draft, publish and
  lint-claims worked; `verify-plan` was not run.
- The set exists on one disk.

## Why these three

- Each was built by gx, has the full pipeline (spec subagent, review, 3 writers or a small batch)
  in local transcripts, and covers a different kind of work.
- `go-test-flakes` is newer than the small pick but has only 2 implement tickets.
- `better-mocks` (8 implement tickets, skills) changed its map between two reviews, so its input is
  harder to freeze.
- `build-from-webui` is newer than the large pick but has 20 implement tickets, and
  `one-offs-page` has 30.
