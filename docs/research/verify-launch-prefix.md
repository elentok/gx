# What a verify session's launch prefix holds, and what a launch can drop

Research for map ticket `gx:usage-cost-watch-verify-cost/06` (Leaner launch prefix). Builds on `docs/research/verify-cost-breakdown.md` (branch `research/usage-cost-watch-verify-cost-01-verify-cost-breakdown`), whose scripts are reused. Code read at `47ffce33f`. Claude Code installed here: 2.1.334. Data read from local files on Dec 8, 2026.

## Summary

- A verify session starts with about 35,000 tokens (median first-turn context 34.5K to 35.1K since Nov 30; 40.9K before). The exact request is in the transcript (`api-request-shape` and `api-request-blob` records), so the parts below are measured in characters. Tokens are exact for two groups (system prompt plus tools: 9,664 cache-read tokens; message part: 25,371 written tokens). The split inside a group is an estimate.
- Breakdown (Dec 8 sample session, first turn 35,037 tokens): system prompt about 3.0K, tool definitions about 6.7K, launch skill text about 10.8K, skill listing about 6.4K, agent listing about 1.7K, memory and instruction files about 1.8K, small items (environment, session context, attribution, deferred tool names, date, model) about 4.1K.
- The skill listing and the agent listing together are about 8.1K tokens, a quarter of the prefix. A verify session uses almost none of it: of 60 listed skills it calls 7 (names are in its own skill text or in `AGENTS.md`), of 8 agent types it calls 1 (`general-purpose`), and it never calls an MCP tool.
- gx already drops claude.ai skills and connectors, the Artifact tools (since Nov 29), and 9 interactive or scheduling tools. It does not shrink the skill listing, the agent listing, memory, or unused tool definitions.
- All ticket kinds share the same launch arguments and the same listings (60 skills, 16,861 characters; agent listing 4,744 characters). They differ only in the launch skill text, one extra hook for implement tickets, and the optional launch note. A cut to the listings belongs to every kind, with a keep-list per kind.
- Saving for verify per 4 weeks: skill listing to names only about $40 (7%), agent listing about $10 (2%, unproven), unused tool definitions about $3. Together $43 to $57 of $587.49 (7% to 10%), central $53. The two listing cuts fall from about $50 to about $38 if ticket 05 moves parts to 5-minute cache writes.
- Correction to ticket 01: its $135.25 for "startup context" includes the Artifact tool schema (about 12.8K tokens, 714 sessions before Nov 29), worth about $21. That part is already gone.
- Needs a real run (not started here, paid): that a tiny `skillListingBudgetFraction` really leaves names only in the request, and that an `Agent(name)` deny rule removes the type from the listing.

## Method

1. Take the Dec 8 part session `46a52440-7be9-4b02-b639-7b1195ab466e` as the current-prefix example. The transcript holds the exact request: `api-request-shape` (system and tools), two `api-request-blob` records (the user message and the system-role environment message) and the `attachment` records before the first turn. `parts.py` and `blob1.py` print their parts and sizes.
2. Check the size model against usage: system plus tools are 37,015 characters and the first turn read 9,664 cached tokens (3.83 characters per token). The two message blobs are 62,976 characters and 25,371 tokens were written (2.48 characters per token).
3. Fit tokens to characters over all 1,058 verify main sessions (`regress.py`, R squared 0.9998): skill listing 0.379 tokens per character, launch skill text 0.355, instruction files 0.516, rest about 4.1K tokens. The agent listing barely varies, so the fit cannot find its ratio; 0.35 is assumed (range 0.30 to 0.38).
4. `scan.py` reads one main session per ticket (the first session id) for verify and, for comparison, implement, code-review, merge and evolve tickets since Dec 1 (30 each at most). It records the first-turn usage, the listing sizes, the request shape and every Skill, Agent, ToolSearch and MCP call. `sum.py`, `bytime.py` and `misc.py` summarize it.
5. `saving.py` prices a prefix token of the message part for every verify session and subagent transcript: one write ($4 per million for a 1-hour write, as 1,058 of 1,058 first turns show) plus $0.10 per million for each later turn.

## The prefix, part by part

Sample session, first turn 35,037 tokens (2 input, 9,664 cache read, 25,371 cache write). Characters are exact. Tokens of the cached group are split by characters at 3.83 per token; message-group tokens use the fitted ratios (the parts add to about 24.8K of 25.4K, so each is good to about 5%).

| Part | Characters | Tokens (about) | Where it sits |
| ---- | ---------- | -------------- | ------------- |
| System prompt (3 blocks, includes gx's appended loop prompt) | 11,474 | 3.0K | system, cache read |
| Tool definitions (12 tools) | 25,541 | 6.7K | tools, cache read |
| Launch skill text (`gx-verify-epic`, injected by the launch command) | 30,437 | 10.8K | user message, written |
| Skill listing (60 skills) | 16,928 | 6.4K | environment message, written |
| Agent listing (8 types) | 4,930 | 1.7K | environment message, written |
| Instruction files: user `CLAUDE.md` 30, user `AGENTS.md` 1,265, project `CLAUDE.md` 16, auto memory `MEMORY.md` 2,095 | 4,135 | 1.8K | user message, written |
| Environment 2,296, session context 1,516 (email 347, git status 861), attribution 582, deferred tool names 597, MCP instructions 185, model 130, date 27, launch command 172 | 5,505 | 4.1K | both messages, written |

Tool definitions by size (characters, description plus schema): Agent 4,700, ScheduleWakeup 4,571, Bash 3,956, ReportFindings 2,460, ListAgents 1,932, Read 1,902, Skill 1,762, ToolSearch 1,364, Edit 944, Write 607. Deferred (not in the request until searched): DesignSync, EndConversation, LSP, McpTaskCheck, Monitor, NotebookEdit, PushNotification, SendMessage, SendToProject, SendToProjectContext, TaskStop, WebSearch, `mcp__easel__chart`.

Agent listing by size (characters): web-fetch 2,070, claude-code-guide 1,066, Explore 539, Plan 364, claude 132, gx-writer 153, general-purpose 309, statusline-setup 111.

The cached group (system, tools) is read from a cache that other sessions share (first turn: 9.6K to 9.9K cache read). The message group is never shared: the launch command with the ticket address comes first, so nothing after it can match another session's prefix. Every session writes the whole message group at turn 0 and re-reads it every turn.

Prefix size over time (verify sessions, median first-turn context): 39.6K on Nov 10, 43.8K on Nov 26, then 33.2K from Nov 29 (the Artifact tools left), 34.5K on Dec 2 and 35.1K on Dec 8. Skill listing grew from 12.1K characters on Nov 10 to 16.9K on Nov 26 and stayed there. Sessions before Nov 29 carried an `Artifact` tool definition: tools were 62K to 65K characters against 26K now, and the cache read was 22.7K tokens against 9.9K. gx stopped it in commit `3ba77db34` (Nov 29, `ClaudeDisallowedTools = "Artifact,ArtifactComments,ArtifactData"` in `agentrunner/agentrunner.go`, "adds about 13k to 15k tokens to every request").

## What gx's launch passes today

All Claude loop launches (every ticket kind) build their arguments in `ralphloop/agent/agent.go` `AgentArgs`, called from `server/sched/launch.go` `loopSpec`:

- `--permission-mode auto`
- `--settings` with `syncClaudeAiSkills: false`, `disableClaudeAiConnectors: true`, a PreToolUse guard hook for Bash, `editorMode: normal`, and `permissions.additionalDirectories` for pnpm and project directories. Implement tickets add a PostToolUse context-note hook (`withContextNote`).
- `--disallowedTools AskUserQuestion,EnterPlanMode,ExitPlanMode,CronCreate,CronDelete,CronList,RemoteTrigger,EnterWorktree,ExitWorktree`, plus the Artifact tools added by `agentrunner` (commit `3ba77db34`).
- `--append-system-prompt-file` (the loop prompt, or a per-ticket file with the launch note for verify, trunk-conflict, pr-text and investigate tickets).
- `--model` and `--effort` from the tier.
- The environment is the person's tab environment plus the agent kind. gx sets `CLAUDE_CODE_PROMPT_CACHE_TTL=5m` for Judges only (`JudgeEnv`). The person's config file was not read.

Not passed: any skill listing control, any agent listing control, any memory or CLAUDE.md control, `--tools`, `--strict-mcp-config`, `--disable-slash-commands`. The Judge launch (`JudgeArgs`) uses `--restricted --strict-mcp-config --disable-slash-commands --tools Read,Grep,Glob`, so it shows the lean form for a session that needs nothing.

The runner is Claude Code either interactive in a pty or `claude -p --input-format stream-json` (`nativerunner/headless.go`), so a flag that works only with `-p` cannot be relied on.

## Options per part

Sources: Claude Code docs (`code.claude.com/docs/en/...`) and `claude --help` of 2.1.334.

| Part | How to drop or shrink it | Source | Notes |
| ---- | ------------------------ | ------ | ----- |
| Skill listing | `skillListingBudgetFraction` (a number above 0 up to 1, default 0.01 of the window): when the listing is over the cap, Claude Code "keeps every skill's name but drops the descriptions"; set it very small for names only | settings-reference, `skillListingBudgetFraction`; skills, "Skill descriptions are cut short" | One setting for all kinds, no skill names to list. Not run: needs a real session to see the listing shrink |
| Skill listing | `skillOverrides` map in `--settings`: `"name-only"` (name without description), `"user-invocable-only"` (hidden from Claude, `/name` still works), `"off"` (hidden, `/name` hidden). Applies to user and bundled skills, not plugin skills | settings-reference, `skillOverrides`; skills, "Override skill visibility from settings" | Needs the name of every skill to cut, per kind keep-list |
| Skill listing | `skillListingMaxDescChars` (default 1536 per entry): caps each description | settings-reference | Entries here are 60 to 1,447 characters, so only `dataviz` and a few long ones would shrink |
| Skill listing | `CLAUDE_CODE_DISABLE_BUNDLED_SKILLS=1` removes the bundled skills; skills in `.claude/skills/` and plugins stay | env-vars | About 8.7K of the 16.9K characters look bundled (`loop`, `schedule`, `claude-api`, `dataviz`, `artifact-*`, `simplify`, `ship-local` and similar), but the transcript does not say which entry is bundled |
| Skill listing | `--disable-slash-commands` ("Disable all skills and commands") | `claude --help` | Do not use: the launch is the command `/gx-verify-epic`, and verify calls the Skill tool 372 times |
| Agent listing | `permissions.deny` with `Agent(name)` or `--disallowedTools "Agent(Explore)"`, "works for both built-in and custom subagents" | sub-agents, "Disable specific subagents" | The doc does not say the type leaves the listing, or is only refused when called. Not run |
| Agent listing | `CLAUDE_CODE_DISABLE_EXPLORE_PLAN_AGENTS=1` removes Explore and Plan (v2.1.198 or later) | env-vars, sub-agents | Drops 903 characters |
| Agent listing | `CLAUDE_AGENT_SDK_DISABLE_BUILTIN_AGENTS=1`: all built-in types, non-interactive only | env-vars | Do not use: removes `general-purpose`, which 90 verify parts call, and needs `-p` |
| Agent listing | deny `Agent` entirely | sub-agents | Do not use for verify: 90 parts used a subagent ($30.53 of subagent cost in ticket 01) |
| Tool definitions | `--disallowedTools` names (gx already does this for 9 tools; its comment says banning drops the tool from the deferred-tool list too); `--tools` lists the built-in set to keep | `claude --help`; `agent.go` comment | `ReportFindings` and `ListAgents` are never called by verify sessions |
| Memory and instruction files | `CLAUDE_CODE_DISABLE_AUTO_MEMORY=1` or `autoMemoryEnabled: false`; `claudeMdExcludes`; `CLAUDE_CODE_DISABLE_CLAUDE_MDS=1` (all CLAUDE.md and memory) | env-vars, settings-reference | 4,135 characters in all. `MEMORY.md` holds rules that apply to verify too (gxfixture check-lock flake, gx worktree confusion, run tests capped), and `AGENTS.md` carries the "invoke `gx-unslop`" rule verify follows 117 times. Not recommended |
| Git status and commit rules | `includeGitInstructions: false` or `CLAUDE_CODE_DISABLE_GIT_INSTRUCTIONS=1`: removes the commit and pull request rules in the Bash tool text and the git status snapshot | settings-reference, env-vars | The snapshot is 861 characters; not worth it |
| MCP | `--strict-mcp-config` with no `--mcp-config` | `claude --help` | The sample session has one deferred plugin tool (`mcp__easel__chart`) and 185 characters of instructions. Negligible |
| System prompt | `--system-prompt` replaces the default prompt; `--exclude-dynamic-system-prompt-sections` moves cwd, env and git info to the first user message | `claude --help` | The system prompt is a cache read; dropping all of it saves under $8 per 4 weeks and removes Claude Code's tool guidance. Not recommended |
| Environment, date, attribution | no documented switch found in the pages read (the settings reference was read only in part) | none | 2.3K characters |

## Does verify use what would be dropped

All 1,058 verify main sessions since Nov 10 (881 parts, 172 collects, 5 lone):

- Skill tool calls: parts 260 (`gx-ui-check` 153, `gx-unslop` 82, `gx-follow-up` 12, `gx-only-e2es` 6, `gx-playwright-cli` 6, `gx-go-tests` 1); collects 110 (`gx-follow-up` 69, `gx-unslop` 34, and 1 to 2 each of `gx-ui-check`, `gx-failing-tests`, `gx-to-tickets`, `gx-only-e2es`, `gx-go-tests`); lone 2. That is 8 distinct skills of 60. `gx-verify-epic` itself is `disable-model-invocation: true` and is not in the listing. `skills/gx-verify-epic/SKILL.md` names `gx-ui-check`, `gx-follow-up`, `gx-to-tickets` and `gx-failing-tests`; `gx-unslop` is named in the person's `AGENTS.md`.
- Agent tool: 90 parts, all `general-purpose`; no collect and no lone ticket. No other type is ever called.
- ToolSearch: 99 sessions, all for `Monitor`, `TaskStop` or `SendMessage` (deferred tools, unrelated to the listings). MCP tools: none.
- Tools never called by any verify session: `ReportFindings`, `ListAgents`. `ScheduleWakeup` 2 calls (collect).
- A subagent transcript (checked in 3) carries the same skill listing and instruction files: its first turn is 17.5K tokens, so a listing cut also shrinks the 90 subagent transcripts.

With names only, a verify session still sees all 60 skill names and can call any of them; what it loses is the one-line description that tells Claude when a skill applies. The verify skill text and `AGENTS.md` already name every skill verify used.

## Same prefix for every ticket kind

Launch arguments are one function (`AgentArgs`) for all loop tickets, so the prefix is the same up to these differences:

| Kind (sessions since Dec 1) | Median first-turn context | Skill listing | Agent listing | Tools | Launch skill text |
| --------------------------- | ------------------------- | ------------- | ------------- | ----- | ----------------- |
| verify (since Nov 30: 301 sessions) | 34.5K to 35.1K | 16,861 or 16,845 chars, 60 skills | 4,744 or 4,591 | 13 | `gx-verify-epic` 30.4K chars |
| implement (30) | 37.9K | 16,861 | 4,744 | 12 | `gx-implement` |
| code-review (20) | 31.6K | 16,861 or 16,845 | 4,744 or 4,591 | 13 | `gx-code-review` |
| merge (13) | 29.2K | 16,861 or 16,845 | 4,744 or 4,591 | 13 | `gx-merge` |
| evolve (30) | 29.3K | 16,861 or 16,845 | 4,744 or 4,591 | 13 | `gx-evolve` |

The two listing sizes in a row are two days of skill edits, not a kind difference. Other differences: implement tickets add a PostToolUse hook and the verify, trunk-conflict, pr-text and investigate tickets add a launch note (added tokens only when a note exists). The skills each kind calls differ (implement: `gx-go-tests`, `gx-playwright-tests`, `gx-test-guidelines`, `gx-tdd`, `gx-unslop`; code-review: `gx-follow-up`, `gx-unslop`, `gx-to-tickets`; merge: `gx-resolving-merge-conflicts`, `gx-follow-up`; evolve: `gx-unslop`, `gx-follow-up`), so a keep-list is per kind, but a budget fraction needs none. Code-review, merge and evolve call the Agent tool with `general-purpose` only (144, 8 and 187 calls). Cut at `loopSpec` for all kinds and the saving is about 7.5K tokens per session, $0.04 to $0.06 per session by turn count (median turns: implement 16, evolve 24, code-review 32, merge 43). The total over other kinds was not computed. A verify-only cut can branch on `t.IsVerify()` in `loopSpec`, as `withContextNote` already branches on the type.

## Saving estimate (verify, per 4 weeks)

Method: cost of a prefix token in the message group = $4 per million written once (all 1,058 first turns wrote with the 1-hour lifetime) plus $0.10 per million for each later turn. Over the 1,058 sessions and 90 subagent transcripts, one 1,000-token part costs $7.14 per 4 weeks ($6.76 main, $0.38 subagents).

| Cut | Tokens per session | Per 4 weeks | Share of $587.49 | Confidence |
| --- | ------------------ | ----------- | ---------------- | ---------- |
| Skill listing to names only (60 names, 907 characters left) | 5.6K at window sizes (mean 15,648 chars), 6.1K at today's 16,928 | $39.9 at window sizes, $43.3 at today's | 6.8% to 7.4% | Tokens fitted, not counted; the setting itself not run |
| Agent listing: drop web-fetch, claude-code-guide, Explore, Plan, statusline-setup (4,150 chars) | 1.45K | $10.4 | 1.8% | Ratio assumed; whether a deny rule removes the entry not known |
| Drop `ReportFindings` and `ListAgents` definitions (4,392 chars, cache read only) | 1.1K | about $3 (hand calculation: 1.1K tokens x $0.10 per million x 25 turns x 1,058) | 0.5% | Needs a real run |
| Memory index (not recommended) | 0.76K | $5.4 | 0.9% | Carries useful rules |
| `AGENTS.md` (not recommended) | 0.48K | $3.4 | 0.6% | Carries the `gx-unslop` rule |

Recommended set (listing names only, agent listing, two tools): $43 to $57 (the low end leaves out the unproven agent listing cut), central $53, 7% to 10% of verify spend; in dollars per part $0.05 of $0.55. The $43 splits as $26 for the one write per session and $17 for 27,767 turns of re-reading, so the 1-hour write dominates. If ticket 05 moves parts to 5-minute writes ($2.50 per million), the saving falls by about 24% to about $38 for the two listing cuts. If a session runs longer than 1 hour with no turn (cache expiry) the first-write share would repeat; not measured.

Compared with ticket 01: its candidate cut 2 says $25 to $35 for both listings, unproven; this measures $40 to $54 for both. Its $135.25 "startup context" figure includes the Artifact schema, now gone (about $21: 12.8K fewer cache-read tokens x $0.10 per million x about 23 turns x 714 sessions before Nov 29), and the skill text sits separately at $53.60.

## Not measured, limits

- No real Claude Code session was started. Whether `skillListingBudgetFraction` set very small yields names only in the request, whether `skillOverrides` in `--settings` takes effect in a pty launch, and whether an `Agent(name)` deny rule removes the type from the listing are unverified. One cheap check: launch one verify-shaped session with the setting and read its transcript with `parts.py` and `blob1.py` (listing size, agent listing size).
- Token counts for parts inside a group come from characters and a fit. The agent listing ratio is assumed. The Anthropic token counting endpoint was not used (no API key use).
- Which of the 60 listing entries are bundled (8.7K characters judged by name) cannot be read from the transcript.
- Gx's `tabEnv` (the person's config) was not read, so extra environment variables set there are unknown.
- Savings assume the first write is paid in every session. A session that restarts within an hour of a sibling with an identical launch prefix would read the shared part; the first turns show none (cache read equals the system and tools only).
- Dec 4 has no transcripts (ticket 01).
- Prefix sizes are the Dec 8 session's. Listings change as the person edits `~/.claude/skills`.

## Claim list

Code claims read at `47ffce33f` of the design worktree, data claims from local files on Dec 8, 2026.

1. gx's loop launch is one function for every kind. Proof: `ralphloop/agent/agent.go:158-185` (`AgentArgs`), `server/sched/launch.go:309-341` (`loopSpec`).
2. The launch already drops claude.ai skills and connectors and 9 tools. Proof: `ralphloop/agent/agent.go:149,153`.
3. Artifact tools are blocked since Nov 29. Proof: commit `3ba77db34`, `agentrunner/agentrunner.go:176-178`; `bytime.py` output: Artifact in tools in every verify session to Nov 28, in none from Nov 30.
4. Implement tickets add the context-note hook; other kinds do not. Proof: `server/sched/contextnote.go:10-21`, `ralphloop/supervise/modelguard.go:82`.
5. A launch note exists for verify tickets. Proof: `server/sched/launch.go:117-133`, `server/sched/launchnote.go:33-56`.
6. Judges launch lean (`--restricted --strict-mcp-config --disable-slash-commands --tools Read,Grep,Glob`) and set the 5-minute lifetime. Proof: `ralphloop/agent/agent.go:205-257`.
7. The runner can be `claude -p` stream-json. Proof: `nativerunner/headless.go:38,314-320`.
8. The request parts and sizes of a session are in its transcript. Proof: `parts.py` and `blob1.py` output on `46a52440-7be9-4b02-b639-7b1195ab466e` (system 11,474, tools 25,541, user blob 37,609, environment blob 25,367 characters; skill listing 16,928, agent listing 4,930, environment 2,296).
9. First-turn usage 2 / 9,664 / 25,371. Proof: `parts.py` output.
10. Fit: skill listing 0.379 tokens per character, skill text 0.355, instruction files 0.516, intercept 4.1K, R squared 0.9998 over 1,058 sessions. Proof: `regress.py` output.
11. Median first-turn context by day (39.6K, 43.8K, 33.2K, 34.5K, 35.1K). Proof: `bytime.py` output.
12. Skills called by verify sessions and counts. Proof: `sum.py verify.json` output (Skill calls per role).
13. Agent calls in verify: 90 parts, all `general-purpose`; collect and lone none. Proof: `sum.py` output.
14. ToolSearch calls are for Monitor, TaskStop, SendMessage; no MCP tool is called. Proof: `sum.py` output.
15. All kinds carry 60 skills, 16,861 (or 16,845) listing characters and a 4,744 (or 4,591) agent listing; first-turn context medians 37.9K, 31.6K, 29.2K, 29.3K. Proof: `sum.py others.json`, `misc.py` output.
16. A subagent transcript carries the listing and instruction files; first turn 17.5K tokens. Proof: `sub.py` output (3 transcripts).
17. All 1,058 verify first turns wrote a 1-hour cache. Proof: `misc.py` output.
18. Cost of 1,000 message-part tokens: $7.14 per 4 weeks; listing to names only $43.3 ($39.9 at window sizes); agent listing $10.4. Proof: `saving.py 2026-11-10` output.
19. `skillOverrides` values and behaviors; `skillListingBudgetFraction` (above 0, at most 1, default 0.01; names always kept); `skillListingMaxDescChars` (default 1536). Proof: https://code.claude.com/docs/en/settings-reference entries, https://code.claude.com/docs/en/skills ("Skill descriptions are cut short", "Override skill visibility from settings"), fetched Dec 8.
20. `CLAUDE_CODE_DISABLE_BUNDLED_SKILLS`, `CLAUDE_CODE_DISABLE_EXPLORE_PLAN_AGENTS`, `CLAUDE_AGENT_SDK_DISABLE_BUILTIN_AGENTS` (non-interactive only), `CLAUDE_CODE_DISABLE_AUTO_MEMORY`, `CLAUDE_CODE_DISABLE_CLAUDE_MDS`, `CLAUDE_CODE_DISABLE_GIT_INSTRUCTIONS`. Proof: https://code.claude.com/docs/en/env-vars (first 100,000 characters read; the rest of the page was not read).
21. `Agent(name)` deny rules and `--disallowedTools "Agent(Explore)"`. Proof: https://code.claude.com/docs/en/sub-agents, "Disable specific subagents".
22. `--disable-slash-commands`, `--tools`, `--strict-mcp-config`, `--disallowedTools`, `--system-prompt`, `--exclude-dynamic-system-prompt-sections`, `--bare`, `--safe-mode` exist. Proof: `claude --help` of 2.1.334.

## Probe commands

Reuses `lib.py` from the Probe commands section of `docs/research/verify-cost-breakdown.md` on branch `research/usage-cost-watch-verify-cost-01-verify-cost-breakdown`. The data is local, so this reruns on this machine only. Write each script to `$SP/<name>` with a file write (not a heredoc).

```bash
SP=/path/to/an/empty/scratch/dir   # holds the scripts and their output
git -C <gx checkout> show research/usage-cost-watch-verify-cost-01-verify-cost-breakdown:docs/research/verify-cost-breakdown.md > "$SP/f01.md"
# copy the code block under "### lib.py" of $SP/f01.md into $SP/lib.py (file write)
cd "$SP"
python3 -I scan.py verify.json 2026-11-10 2000 verify
python3 -I scan.py others.json 2026-12-01 30 implement code-review merge evolve
python3 -I parts.py 46a52440-7be9-4b02-b639-7b1195ab466e
python3 -I blob1.py 46a52440-7be9-4b02-b639-7b1195ab466e
python3 -I instr.py 46a52440-7be9-4b02-b639-7b1195ab466e
python3 -I skills.py 46a52440-7be9-4b02-b639-7b1195ab466e
python3 -I sum.py verify.json
python3 -I sum.py others.json
python3 -I bytime.py
python3 -I misc.py
python3 -I regress.py
python3 -I sub.py
python3 -I saving.py 2026-11-10
python3 -I saving.py 2026-11-30
```

### scan.py

```python
"""Scan sessions of tickets of one or more types and print, per type: the first-turn context, the prefix parts
(from the request shape and the pre-turn attachments) and what the session used (Skill, Agent, ToolSearch, MCP).
Usage: scan.py <out.json> <since YYYY-MM-DD> <max sessions per type> <type> [<type> ...]
Output JSON holds one record per main session."""
import glob, json, os, re, sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from lib import *

out, since, cap = sys.argv[1], sys.argv[2], int(sys.argv[3])
types = sys.argv[4:]
idx = index_sessions()
recs = []
per = {t: 0 for t in types}
files = glob.glob(os.path.join(TICKETS, "*", "**", "issues", "*.md"), recursive=True, include_hidden=True)
files.sort(reverse=True)
for path in files:
    with open(path, encoding="utf-8", errors="replace") as f:
        head = f.read(2500)
    m = re.search(r"^type: (\S+)$", head, re.M)
    ty = m.group(1) if m else "implement"
    if ty not in types or per[ty] >= cap:
        continue
    t = parse_ticket(path)
    if not t or (t.get("done_at") or "") < since:
        continue
    body = t["body"]
    mr = re.search(r"^Role:\s*(\w+)", body, re.M)
    role = mr.group(1) if mr else ("lone" if ty == "verify" else "")
    for sid in t["session_ids"][:1]:
        p = idx.get(sid, [None])[0]
        if not p:
            continue
        rec = {"type": ty, "role": role, "sid": sid, "ticket": path.split("/issues/")[0].split("/")[-1] + "/" + (t.get("id") or "")}
        shape = None
        att = {}
        used = {"Skill": [], "Agent": [], "ToolSearch": [], "mcp": [], "tools": {}}
        first = None
        turns = 0
        seen = set()
        for raw in open(p, encoding="utf-8", errors="replace"):
            if '"type":"assistant"' in raw:
                d = json.loads(raw)
                if d.get("type") != "assistant":
                    continue
                key = (d["message"].get("id"), d.get("requestId"))
                u = d["message"].get("usage") or {}
                if first is None:
                    first = {k: u.get(k, 0) for k in ("input_tokens", "cache_read_input_tokens", "cache_creation_input_tokens")}
                    first["model"] = d["message"].get("model")
                    first["ts"] = d.get("timestamp")
                    first["version"] = d.get("version")
                    first["cw1h"] = (u.get("cache_creation") or {}).get("ephemeral_1h_input_tokens", 0)
                if key not in seen:
                    seen.add(key)
                    turns += 1
                for b in d["message"].get("content") or []:
                    if b.get("type") == "tool_use":
                        n = b["name"]
                        used["tools"][n] = used["tools"].get(n, 0) + 1
                        i = b.get("input") or {}
                        if n == "Skill":
                            used["Skill"].append(i.get("skill"))
                        elif n == "Agent":
                            used["Agent"].append(i.get("subagent_type") or "general-purpose")
                        elif n == "ToolSearch":
                            used["ToolSearch"].append(i.get("query"))
                        elif n.startswith("mcp__"):
                            used["mcp"].append(n)
                continue
            if first is not None:
                continue
            if raw.startswith('{"parentUuid"') and '"type":"user"' in raw[:400]:
                d = json.loads(raw)
                c = d["message"]["content"]
                if isinstance(c, list):
                    for b in c:
                        if b.get("type") == "text" and b["text"].startswith("Base directory for this skill"):
                            att["skilltext"] = att.get("skilltext", 0) + len(b["text"])
            if '"api-request-shape"' in raw[:60] or raw.startswith('{"type":"api-request-shape"'):
                d = json.loads(raw)
                if shape is None:
                    shape = d["shape"]
            elif '"attachment":{' in raw[:600]:
                d = json.loads(raw)
                a = d["attachment"]
                tp = a.get("type")
                att.setdefault("sizes", {})
                att["sizes"][tp] = att["sizes"].get(tp, 0) + len(raw)
                if tp == "skill_listing":
                    att["skill_listing"] = len(a["content"]); att["skill_count"] = a.get("skillCount")
                elif tp == "agent_listing_delta":
                    att["agent_listing"] = sum(len(x) for x in a["addedLines"]); att["agents"] = a["addedTypes"]
                elif tp == "instructions":
                    att["instructions"] = {f["path"]: len(f["content"]) for f in a["files"]}
                elif tp == "deferred_tools_delta":
                    att["deferred"] = a["addedNames"]
                elif tp == "mcp_instructions_delta":
                    att["mcp_instr"] = a["addedNames"]
                elif tp == "environment":
                    att["env"] = len(json.dumps(a))
        rec["first"] = first
        rec["turns"] = turns
        rec["att"] = att
        rec["used"] = used
        if shape:
            rec["sys_chars"] = len(json.dumps(shape["system"], ensure_ascii=False))
            rec["tools_chars"] = len(json.dumps(shape["tools"], ensure_ascii=False))
            rec["tool_names"] = [x["name"] for x in shape["tools"]]
        recs.append(rec)
        per[ty] += 1
json.dump(recs, open(out, "w"), default=str)
print({k: v for k, v in per.items()})
```

### parts.py

```python
"""Break the prefix of one session into parts, from its api-request-shape and api-request-blob records
(exact request bytes). Usage: parts.py <session-id>"""
import glob, json, os, sys

sid = sys.argv[1]
f = glob.glob(os.path.expanduser(f"~/.claude/projects/*/{sid}.jsonl"))[0]
shape = None
blobs = []
first = None
for line in open(f, encoding="utf-8"):
    d = json.loads(line)
    t = d.get("type")
    if t == "api-request-shape" and shape is None:
        shape = d["shape"]
    elif t == "api-request-blob":
        blobs.append(d)
    elif t == "assistant":
        first = d["message"]["usage"]
        break


def n(o):
    return len(json.dumps(o, ensure_ascii=False))


print("first usage", {k: first.get(k) for k in ("input_tokens", "cache_read_input_tokens", "cache_creation_input_tokens")})
sysb = shape["system"]
print("SYSTEM blocks:", len(sysb), "total chars", n(sysb))
for b in sysb:
    print("  ", len(b.get("text", "")), repr(b.get("text", "")[:90]))
print("TOOLS:", len(shape["tools"]), "total chars", n(shape["tools"]))
for t in shape["tools"]:
    print("  %-14s desc %5d schema %5d" % (t["name"], len(t.get("description", "")), n(t.get("input_schema", {}))))
for i, b in enumerate(blobs):
    m = b["message"]
    print("BLOB", i, m["role"], "total chars", n(m["content"]))
    for c in m["content"]:
        txt = c.get("text", "") if isinstance(c, dict) else str(c)
        print("   ", c.get("type") if isinstance(c, dict) else "?", len(txt), repr(txt[:100]))
```

### blob1.py

```python
"""Split the system-role blob (the second api-request-blob) of a session into sections."""
import glob, json, os, re, sys

sid = sys.argv[1]
f = glob.glob(os.path.expanduser(f"~/.claude/projects/*/{sid}.jsonl"))[0]
blobs = []
for line in open(f, encoding="utf-8"):
    d = json.loads(line)
    if d.get("type") == "api-request-blob":
        blobs.append(d)
    elif d.get("type") == "assistant":
        break
txt = blobs[1]["message"]["content"][0]["text"]
print("total", len(txt))
marks = [(m.start(), m.group(0)[:70]) for m in re.finditer(r"(?m)^(# [^\n]+|The following skills are available[^\n]*|Available agent types[^\n]*|The following deferred tools[^\n]*|The following tools[^\n]*|<functions>|Some tools are deferred[^\n]*|Today's date[^\n]*|You are powered[^\n]*|The following MCP[^\n]*|## [^\n]+|- Primary working[^\n]*)", txt)]
marks.append((len(txt), "END"))
for (a, na), (b, _) in zip(marks, marks[1:]):
    print("%6d %6d  %s" % (a, b - a, na.replace("\n", " ")))
```

### instr.py

```python
"""Sizes of the memory/instruction files and the session context of a session's pre-turn attachments."""
import glob, json, os, sys
sid = sys.argv[1]
f = glob.glob(os.path.expanduser(f"~/.claude/projects/*/{sid}.jsonl"))[0]
for line in open(f, encoding="utf-8"):
    d = json.loads(line)
    if d.get("type") == "assistant":
        break
    a = d.get("attachment")
    if not isinstance(a, dict):
        continue
    if a["type"] == "instructions":
        for x in a["files"]:
            print("instr", x["type"], x["path"], len(x["content"]))
    if a["type"] == "session_context":
        for k, v in a["context"].items():
            print("session_context", k, len(v) if isinstance(v, str) else v)
```

### skills.py

```python
"""List the skills in a session's skill_listing attachment with the size of each entry,
and the agent types in agent_listing_delta."""
import glob, json, os, sys

sid = sys.argv[1]
f = glob.glob(os.path.expanduser(f"~/.claude/projects/*/{sid}.jsonl"))[0]
for line in open(f, encoding="utf-8"):
    d = json.loads(line)
    if d.get("type") == "assistant":
        break
    a = d.get("attachment")
    if not isinstance(a, dict):
        continue
    if a.get("type") == "skill_listing":
        print("skillCount", a.get("skillCount"), "content chars", len(a["content"]), "isInitial", a.get("isInitial"))
        for ln in a["content"].split("\n"):
            print("%5d %s" % (len(ln), ln[:60]))
    if a.get("type") == "agent_listing_delta":
        print("agents", a["addedTypes"], "builtIn", a.get("builtInTypes"))
        for ln in a["addedLines"]:
            print("%5d %s" % (len(ln), ln[:50].replace("\n", " ")))
    if a.get("type") == "deferred_tools_delta":
        print("deferred", a["addedNames"])
```

### sum.py

```python
"""Summarize scan output: first-turn context and prefix parts by type, plus usage of skills, agents, ToolSearch, MCP."""
import json, statistics as st, sys
from collections import Counter, defaultdict

for fn in sys.argv[1:]:
    R = json.load(open(fn))
    by = defaultdict(list)
    for r in R:
        by[(r["type"], r["role"] if r["type"] == "verify" else "")].append(r)
    for k, rs in sorted(by.items()):
        ok = [r for r in rs if r["first"]]
        def med(f):
            v = [f(r) for r in ok if f(r) is not None]
            return round(st.median(v)) if v else None
        print("==", k, "n", len(rs), "with turn", len(ok))
        print("  first ctx med", med(lambda r: sum(r["first"][x] for x in ("input_tokens", "cache_read_input_tokens", "cache_creation_input_tokens"))),
              "cr", med(lambda r: r["first"]["cache_read_input_tokens"]), "cw", med(lambda r: r["first"]["cache_creation_input_tokens"]),
              "turns med", med(lambda r: r["turns"]))
        print("  sys_chars", med(lambda r: r.get("sys_chars")), "tools_chars", med(lambda r: r.get("tools_chars")), "ntools", med(lambda r: len(r.get("tool_names", [])) or None),
              "skill_listing", med(lambda r: r["att"].get("skill_listing")), "skills", med(lambda r: r["att"].get("skill_count")),
              "agent_listing", med(lambda r: r["att"].get("agent_listing")), "env", med(lambda r: r["att"].get("env")))
        sk, ag, ts, mc = Counter(), Counter(), Counter(), Counter()
        ns, na, nt, nm = 0, 0, 0, 0
        for r in ok:
            u = r["used"]
            if u["Skill"]: ns += 1
            if u["Agent"]: na += 1
            if u["ToolSearch"]: nt += 1
            if u["mcp"]: nm += 1
            sk.update(u["Skill"]); ag.update(u["Agent"]); mc.update(u["mcp"])
            ts.update([q for q in u["ToolSearch"]])
        print("  sessions using Skill", ns, "Agent", na, "ToolSearch", nt, "mcp", nm)
        print("  Skill calls", dict(sk.most_common(12)))
        print("  Agent types", dict(ag.most_common(8)))
        print("  ToolSearch queries", dict(ts.most_common(8)))
        print("  mcp", dict(mc.most_common(5)))
        tl = Counter()
        for r in ok:
            tl.update(r["used"]["tools"])
        print("  tools used", dict(tl.most_common(25)))
```

### bytime.py

```python
"""Verify sessions by start day: Artifact tool present, first-turn context, cache read, listing sizes."""
import json, statistics as st
from collections import defaultdict
R = json.load(open("verify.json"))
by = defaultdict(list)
for r in R:
    f = r["first"]
    if not f:
        continue
    by[f["ts"][:10]].append(r)
for day, rs in sorted(by.items()):
    art = sum(1 for r in rs if "Artifact" in r.get("tool_names", []))
    ctx = [sum(r["first"][k] for k in ("input_tokens", "cache_read_input_tokens", "cache_creation_input_tokens")) for r in rs]
    cr = [r["first"]["cache_read_input_tokens"] for r in rs]
    vers = sorted({r["first"].get("version") or "" for r in rs})
    print(day, "n", len(rs), "Artifact", art, "med ctx", round(st.median(ctx)), "med cr", round(st.median(cr)),
          "med skill_listing", st.median([r["att"].get("skill_listing", 0) for r in rs]), "med agent_listing", st.median([r["att"].get("agent_listing", 0) for r in rs]), vers[:3])
```

### misc.py

```python
"""Share of first turns with a 1-hour write per type; mean skill listing chars; distinct listing sizes since Dec 2."""
import json
from collections import Counter, defaultdict
for fn in ("verify.json", "others.json"):
    R = json.load(open(fn))
    by = defaultdict(list)
    for r in R:
        by[r["type"]].append(r)
    for ty, rs in by.items():
        ok = [r for r in rs if r["first"]]
        h = sum(1 for r in ok if r["first"]["cw1h"] > 0)
        lst = Counter(r["att"].get("skill_listing") for r in ok if r["first"]["ts"] >= "2026-12-02")
        ag = Counter(r["att"].get("agent_listing") for r in ok if r["first"]["ts"] >= "2026-12-02")
        mean_l = sum(r["att"].get("skill_listing", 0) for r in ok) / max(len(ok), 1)
        print(ty, "n", len(ok), "1h first write", h, "mean listing chars", round(mean_l), "distinct listing (since Dec 2)", dict(lst.most_common(3)), "agent", dict(ag.most_common(3)))
```

### regress.py

```python
"""Least squares of the first-turn context (tokens) on the character counts of the prefix parts, over verify sessions."""
import json, sys

R = json.load(open("verify.json"))
rows = []
for r in R:
    f, a = r["first"], r["att"]
    if not f or "skill_listing" not in a or "skilltext" not in a or "sys_chars" not in r:
        continue
    y = sum(f[k] for k in ("input_tokens", "cache_read_input_tokens", "cache_creation_input_tokens"))
    ins = sum((a.get("instructions") or {}).values())
    x = [r["sys_chars"] + r["tools_chars"], a["skill_listing"], a.get("agent_listing", 0), a["skilltext"], ins, 1.0]
    rows.append((x, y))
names = ["sys+tools chars", "skill listing chars", "agent listing chars", "skill text chars", "instruction chars", "intercept"]
n = len(names)
A = [[sum(x[i] * x[j] for x, _ in rows) for j in range(n)] for i in range(n)]
b = [sum(x[i] * y for x, y in rows) for i in range(n)]
for i in range(n):
    p = max(range(i, n), key=lambda k: abs(A[k][i]))
    A[i], A[p], b[i], b[p] = A[p], A[i], b[p], b[i]
    for k in range(i + 1, n):
        f = A[k][i] / A[i][i]
        for j in range(i, n):
            A[k][j] -= f * A[i][j]
        b[k] -= f * b[i]
coef = [0.0] * n
for i in reversed(range(n)):
    coef[i] = (b[i] - sum(A[i][j] * coef[j] for j in range(i + 1, n))) / A[i][i]
print("rows", len(rows))
for nm, c in zip(names, coef):
    print("%-22s %.4f tokens/char  (%.2f chars/token)" % (nm, c, 1 / c if c else 0))
ss = sum((y - sum(c * v for c, v in zip(coef, x))) ** 2 for x, y in rows)
mean = sum(y for _, y in rows) / len(rows)
tot = sum((y - mean) ** 2 for _, y in rows)
print("R2", 1 - ss / tot)
```

### sub.py

```python
"""Inspect the first records of a verify part's subagent transcript: what prefix does a subagent carry?"""
import json, os, sys
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from lib import *

R = json.load(open("verify.json"))
idx = index_sessions()
n = 0
for r in R:
    if r["used"]["Agent"] and r["first"] and r["first"]["ts"] > "2026-12-02":
        p = idx[r["sid"]][0]
        d = p[:-6] + "/subagents"
        if not os.path.isdir(d):
            continue
        for fn in sorted(os.listdir(d))[:1]:
            if not fn.endswith(".jsonl"):
                continue
            print(p, fn)
            sizes = {}
            first = None
            for line in open(os.path.join(d, fn), encoding="utf-8"):
                x = json.loads(line)
                if x.get("type") == "assistant":
                    u = x["message"]["usage"]
                    first = {k: u.get(k) for k in ("input_tokens", "cache_read_input_tokens", "cache_creation_input_tokens")}
                    break
                a = x.get("attachment")
                if isinstance(a, dict):
                    sizes[a.get("type")] = sizes.get(a.get("type"), 0) + len(line)
                else:
                    sizes[x.get("type")] = sizes.get(x.get("type"), 0) + len(line)
            print(" first usage", first)
            print(" pre-turn sizes", sizes)
        n += 1
        if n >= 3:
            break
```

### saving.py

```python
"""Saving model. For every verify main session (and every subagent transcript of it), cost of L message-part
prefix tokens = L * (write rate + 0.10 * (N - 1)) / 1e6, N = turns, write rate $4/M (1-hour write) or $2.50/M.
Usage: saving.py <since YYYY-MM-DD>"""
import glob, json, os, sys
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from lib import *

since = sys.argv[1]
R = json.load(open("verify.json"))
idx = index_sessions()

LISTING_CHARS = 16928          # skill listing in the sample session's request
AGENT_DROP = 1066 + 539 + 364 + 111 + 2070   # claude-code-guide, Explore, Plan, statusline-setup, web-fetch
R_MSG = 0.379                   # tokens per char in the message part (regress.py: skill listing coefficient)
R_AGENT = 0.35                  # assumed; range 0.30 to 0.38

names = None
for line in open(glob.glob(os.path.expanduser("~/.claude/projects/*/46a52440-7be9-4b02-b639-7b1195ab466e.jsonl"))[0], encoding="utf-8"):
    if '"skill_listing"' in line[:400]:
        names = json.loads(line)["attachment"]["names"]
        break
LISTING_NAME_ONLY = sum(len(n) + 3 for n in names)   # "- name\n" per skill
print("skills", len(names), "names-only chars", LISTING_NAME_ONLY, "of", LISTING_CHARS)

tot = {"main": 0.0, "sub": 0.0}
nsess = nsub = 0
for r in R:
    f = r["first"]
    if not f or f["ts"][:10] < since:
        continue
    p = idx[r["sid"]][0]
    turns = read_turns(p)
    n = len(turns)
    first = turns[0] if turns else None
    wr = 4.0 if first and first["cw1h"] > 0 else 2.5
    tot["main"] += wr + 0.10 * max(n - 1, 0)
    nsess += 1
    for sf in sorted(glob.glob(os.path.join(p[:-6], "subagents", "*.jsonl"))):
        st = read_turns(sf)
        if not st:
            continue
        w2 = 4.0 if st[0]["cw1h"] > 0 else 2.5
        tot["sub"] += w2 + 0.10 * max(len(st) - 1, 0)
        nsub += 1
print("sessions", nsess, "subagent transcripts", nsub)
print("sum of (write rate + 0.10*(N-1)) in $/M-token over main sessions %.1f, subagents %.1f" % (tot["main"], tot["sub"]))
per_k = (tot["main"] + tot["sub"]) / 1000
print("=> $ per 1,000 tokens of message-part prefix: main %.2f, subagents %.2f, together %.2f" % (tot["main"] / 1000, tot["sub"] / 1000, per_k))


def show(label, chars, ratio):
    tk = chars * ratio
    print("%-52s %6d chars %5.0f tokens  $%.1f (%d sessions + subagents)" % (label, chars, tk, tk / 1000 * per_k, nsess))


show("skill listing -> names only (all 60)", LISTING_CHARS - LISTING_NAME_ONLY, R_MSG)
show("skill listing, window mean size 15648 chars", 15648 - LISTING_NAME_ONLY, R_MSG)
show("agent listing: drop 5 unused types", AGENT_DROP, R_AGENT)
show("MEMORY.md index (~2.0K chars)", 2000, R_MSG)
show("user AGENTS.md (1.3K chars)", 1265, R_MSG)
```
