# Lean writer agent type

Answers `gx:optimize-ticket-writing/12`. Written 2026-12-01, source `eeba8386e`, Claude Code 2.1.332
to 2.1.333, codex-cli 0.172.0. No paid runs. Only usage and tool metadata was read from transcripts.

## Short answer

| | Claude | Codex |
| --- | --- | --- |
| Fewer tools | Yes, with a `tools` allowlist | No allowlist; a role switches off a few things |
| First context today | 21.6K | 22.6K to 24.5K |
| Lean (estimates) | about 8K, about 10K with `gx-unslop` | about 14K to 18K |
| Cheap for the benchmark | Yes | Cheap to build, saving unproven |

The Claude saving is small: about $0.07 to $0.09 per writer, 3.9 to 4.6% of writer cost (estimate).
Unproven: a lean Sonnet writer in a gx PTY session, auto-memory and the plugin tool in it,
`gx tickets draft submit` (not built yet), and any Codex role.

## Claude

### Definition and install

- A subagent is a Markdown file with frontmatter (`name`, `description`, `tools`,
  `disallowedTools`, `model`, `skills`, `mcpServers`, `permissionMode`, `omitClaudeMd`). Priority
  from high to low: managed settings, the `--agents` flag, `.claude/agents/`, `~/.claude/agents/`,
  plugins. The two folders are watched, so no restart is needed. `omitClaudeMd` needs 2.1.271 or
  later. Source: https://code.claude.com/docs/en/sub-agents
- gx installs no agent definition today. `gx skills install` writes each bundled file under every
  skill root with the same relative path (`skills/roots.go`, `ownedPaths` in
  `skills/install_plan.go`, the embed list in `skills/bundle.go`).
- Product choice: a second install target `~/.claude/agents/gx-writer.md` with the same manifest
  ownership, or `--agents` on gx-launched sessions (`ptyLaunchArgs` in `nativerunner/pty.go`). The
  first is better, because it also covers sessions gx did not launch.
- Benchmark: no gx code is needed. Write the agent file into the run's temporary home, or pass
  `--agents`.
- The Agent call's `model` overrides the file's `model` (probe: file `sonnet`, call `haiku`, it ran
  Haiku).

### First context

Existing transcripts, first response, input plus cache write plus cache read. Sonnet, gx projects
(the Explore row includes Opus).

| Agent | Count | Median |
| --- | --- | --- |
| `general-purpose` without `Artifact`, 2.1.332+, since Nov 29 12:00 UTC | 328 | 21.6K (p10 17.2K, p90 22.0K) |
| `general-purpose` with `Artifact`, 2.1.332 | 362 | 34.2K |
| `writer N`, Nov 13 to 28, with `Artifact` | 131 | 33K to 35K per day |
| `writer N`, Nov 30 | 17 | 21.6K |
| `Explore`, 2.1.332+ | 11 | 17.6K |

The ticket's "about 32K" is out of date. `Artifact` (38.9K characters of tool definition) left
`general-purpose` on Nov 29. The cause is unknown, so it can come back. An allowlist keeps it out
either way.

An earlier session ran restricted agents on Nov 29 (2.1.332, headless `claude -p`, **Haiku**,
`--agents`, empty folder, no project `CLAUDE.md` or memory). Script and results are in
`/private/tmp/claude-501/-Users-david-dev-gx--bare/f2f2818c-94ca-4891-96f5-66baaa2b367d/scratchpad/measure/`
(temporary).

| Definition | First context |
| --- | --- |
| `general-purpose` | 15.9K |
| `general-purpose` with `Artifact` | 29.0K |
| `Read, Bash` | 5.3K |
| `Read, Bash`, `omitClaudeMd` | 4.6K |
| same, plus `skills: [gx-unslop]` | 6.8K |
| `Read, Bash, Skill`, `omitClaudeMd` (56 skills) | 10.7K |
| `Read, Grep, Glob`, `omitClaudeMd` | 4.5K |
| `Read, Bash`, `omitClaudeMd`, connectors on | 4.6K |

Estimate for a real writer (`Bash, Read, Edit, Write`, Sonnet, gx worktree): about 8K, about 10K
with `gx-unslop`. It is 5.3K measured, plus 0.6K for `Edit` and `Write`, 0.7K of project
instructions and memory, and 1K of prompt (median 2,853 characters over 157 writers). Subtracting
the removed parts from 21.6K agrees. No Sonnet transcript of such an agent exists. `Explore` is no
candidate: it has no `Edit` or `Write` and no `CLAUDE.md`, and it still lists skills.

### What it still loads

| Part | `general-purpose` | Lean allowlist | Proof |
| --- | --- | --- | --- |
| Tools | `Agent, Bash, Edit, Read, Skill, ToolSearch, Write, Yield, SubagentHandback` | listed ones plus `SubagentHandback` | probe |
| `CLAUDE.md` with includes | yes | yes, unless `omitClaudeMd` | probe |
| `MEMORY.md` | yes (151 of 157 writers) | expected yes | not measured |
| Git status | yes | yes | probe |
| Skill list (73 skills, 26.4K characters) | yes | no without `Skill` | probe |
| Deferred and MCP tools (24 names) | yes | no without `ToolSearch` or an `mcp__` entry | headless probe |
| Agent list | yes | no without `Agent` | probe |
| Plugin tool `mcp__easel__chart` | deferred | expected no | not measured interactively |

### Tools needed

157 past writers used `Bash` (157 writers), `Read` (148), `Edit` (125), `Write` (109), `Skill`
(37), `TaskStop` (8) and `ToolSearch` (4, to load `TaskStop`). No `LSP`, `Agent` or MCP call.
`Bash, Read, Edit, Write` is enough if writers start no background commands.

### Global rules

- Keep `omitClaudeMd` unset. The user and project `CLAUDE.md` load with their includes. Leaving them
  out saves only about 0.7K (probe), about 1.5K at most in gx.
- Permission deny rules (`npx`, `bunx`, `pnpm dlx`) are session settings, so they should apply. Not
  tested for this agent.
- "Invoke `gx-unslop`" needs one of these:

| Option | Added context |
| --- | --- |
| `skills: [gx-unslop]` preload (recommended) | 2.2K (Haiku probe) |
| `Skill` tool, which brings the skill list | 6.1K with 56 skills, about 10K today |
| `writer.md` says to `Read` the skill file | one extra call |
| Copy the needed rules into `writer.md` | under 2K, a second copy |

- Compliance today is partial: 33 of 157 writers loaded `gx-unslop`, 13 of 26 from Nov 29.
- Writers also loaded `gx-only-e2es` (4) and test skills. A lean writer must `Read` those by path.

### `gx tickets draft submit`

- Not built yet (`gx tickets draft` has no subcommand at `eeba8386e`).
- A restricted agent with `Bash` ran shell commands in auto mode (probe).
- Past writers' `gx` commands: 336 results without an error, 28 with one, no permission denial
  matched.
- Ticket 11 found that a writer can write into the Design's ticket-store folder.
- The allowlist does not limit what `Bash` runs.

### Cost (estimate)

157 past Sonnet writers at $2 input, $2.50 5-minute write, $0.10 read and $10 output per million,
once per message id: total $327, median $1.82, median 49 responses. Removing 11.5K to 13.6K per
call saves a median of $0.07 to $0.09 per writer, 3.9 to 4.6%. The share should be higher with at
most 3 tickets per writer. The effect on call count and quality needs the benchmark.

## Codex

Source: `openai/codex` tag `rust-v0.172.0` (the installed version), under `codex-rs/`.

### Custom role: yes

- A TOML file in `~/.codex/agents/` or `.codex/agents/` with `name`, `description` and
  `developer_instructions`, or `[agents.<name>]` with `config_file`
  (`agent-roles/src/loader.rs`, `agent_role_config.rs`).
- `spawn_agent` shows `agent_type` only when a user role exists (`core/src/tools/spec_plan.rs`).
  The Nov 30 rollout checked has only `task_name, message, fork_turns, model, reasoning_effort`.
- The tool text says "Omit unless explicitly asked" (`multi_agents_spec.rs`), so the skill must name
  the role.
- `fork_turns` defaults to `all`. A writer needs `none`
  (`handlers/multi_agents_v2/spawn.rs`, `fork_mode`).

### What a role can reduce

From `core/src/agent/role.rs`. Other keys are dropped.

| Can | Cannot |
| --- | --- |
| set model, effort, summary, verbosity, personality, service tier | set a tool allowlist |
| replace `developer_instructions` | set `mcp_servers` |
| turn off `shell_tool`, `apps`, `plugins`, memories, `request_permissions_tool` | turn off `multi_agent`, goals, image generation, computer use, browser, web search |
| turn off the skill list, bundled skills or single skills | limit the project doc |

- A writer needs the shell.
- Official docs agree that a role cannot override MCP servers:
  https://learn.chatgpt.com/docs/agent-configuration/subagents.md
- Replacing `developer_instructions` drops gx's note (about 2.0K characters).
- No key above removes the collaboration tools (6.4K characters) or the `exec` text (27.7K
  characters, 10.7K of it `web__run`).

### First context

| Fresh subagent, all `agent_role: null` | First context |
| --- | --- |
| Nov 28, gx `main`, 0.171.0, `gpt-6.2-sol` | 22.6K |
| Nov 29, gx bare folder, 0.172.0, `sol` and `gpt-6.1-terra` | 24.5K, 24.3K |
| Nov 30, startup benchmark snapshot, 6 workers, `sol` | 23.2K |

Other spawned rollouts started at 31.6K to 128K, which fits forked history (not checked).

No rollout uses a custom role. The startup benchmark
(`docs/research/optimize-triage-03-startup-cost.md`, branch
`prototype/optimize-triage-startup-cost`) measured a **main session**: no skill list saved 5.0K;
no MCP, plugins and apps saved 4.0K; all lean flags gave 15.7K from 23.1K. The 4.0K also covers
config MCP servers and features that a role cannot touch.

Estimate for a writer role: 23.2K minus 5.0K, about 18K, and up to 4.0K less for plugins and apps,
about 14K. Unmeasured. By the code, `plugins = false` should drop plugin MCP servers such as
`cua_repl` (`core/src/mcp.rs`); no run shows it.

### Global rules

`~/.codex/AGENTS.md` holds one rule and `@~/.dotfiles/core/ai/AGENTS.md`. Codex does not expand the
include. In 215 of 215 November and December rollouts with an `AGENTS.md` message before the first
response, the literal include line was there and the included text ("ALWAYS PREFER") was not. So a
Codex writer starts without the `gx-unslop`, `pnpm` and GNU rules unless it reads the file. With
skill instructions off it also gets no skill list.

## Smallest paid probes (need approval)

1. Claude: one session in a disposable home and store, in a gx PTY, with `gx-writer`
   (`tools: Bash, Read, Edit, Write`, `skills: [gx-unslop]`, `model: sonnet`). Start one lean and one
   `general-purpose` subagent, each editing a scratch file and running a `gx` command that writes to
   the store. Record first context, tools and attachments. Under $0.30 at list price (estimate).
2. Codex: one parent in a temporary `CODEX_HOME` with the role (apps, plugins and skill instructions
   off). Start default and writer subagents with `fork_turns: none` and the same task. Record the
   first token count, tool names and whether the shell and `gx` work. Estimate under 1% of the weekly
   limit (18 benchmark workers used about 4%).

## Cheap enough for the benchmark?

- Claude: yes. One agent file and a `subagent_type` line in the variant skill. The product also needs
  the install change.
- Codex: one TOML file and an `agent_type` line. Run probe 2 first, and keep the normal subagent if
  the context does not drop or `gx` stops working.

## Open questions

1. How does a writer get `gx-unslop` without the `Skill` tool? Recommended: preload it with
   `skills:`.
2. `gx skills install` cannot install agent files. Recommended: add a target for `~/.claude/agents`
   (and `~/.codex/agents`).
3. Codex never expands the `@` include in `~/.codex/AGENTS.md`, so global rules are missing today.
4. A Codex role's `developer_instructions` replaces gx's developer note.
5. The profile baseline is old: writers now start at 21.6K, not 34K. The repriced profile and the
   targets may need this.
