# Listing cut launch probe

Question: do the documented settings that trim the skill listing and the agent listing take effect in a gx-style launch? Builds on `docs/research/verify-launch-prefix.md` (branch `research/usage-cost-watch-verify-cost-06-leaner-launch-prefix`).

Claude Code 2.1.334, model `sonnet` (claude-sonnet-5-5), run on Dec 8, 2026. Code claims read at `47ffce33f`.

## Summary

All four settings take effect at launch. Each was a real, short `claude -p` launch with the `AgentArgs` settings and flags plus the setting under test.

| Setting | Takes effect | First-request change (cache-write tokens) | Catch |
| --- | --- | --- | --- |
| `skillListingBudgetFraction` 0.0001 | Yes: 45 of 54 skills drop to names only | 10,162 (est.) to 7,652: about -2,510 (-25% of the message part) | 9 bundled skills (`dataviz`, `update-config`, `keybindings-help`, `simplify`, `fewer-permission-prompts`, `loop`, `schedule`, `claude-api`, `workflow-authoring`) keep their full descriptions. `dataviz` alone is about 2K characters. |
| `skillOverrides` through `--settings` | Yes: `name-only`, `user-invocable-only` and `off` all applied at launch | 10,162 (est.) to 9,544 for the 7 test entries: about -620 | `off` also blocks the skill by name: `gx-unslop` set to `off` gave a tool error when called. `user-invocable-only` removes the skill from the listing. |
| `--disallowedTools "Agent(Explore)"` | Yes: the type leaves the agent listing | agent listing 3,678 to 3,139 chars: about -170 tokens | Same effect through `permissions.deny` in `--settings` (tested with `Agent(Plan)`, `Agent(statusline-setup)`). Not only refused when called. |
| `CLAUDE_CODE_DISABLE_EXPLORE_PLAN_AGENTS=1` | Yes: Explore and Plan leave the listing | agent listing 3,678 to 2,775 chars: about -275 tokens | |

The 8 verify skills still load by name under the tiny budget: 7 of 8 loaded, `gx-failing-tests` failed with `Unknown skill`. That failure does not come from the setting: the file is `~/.claude/skills/gx-failing-tests.md` (a loose file, not a skill directory), and it is absent from the listing in every run, base run included.

The unbudgeted baseline with the project skill was not launched (8-launch cap). Its first-request figure, 10,162 cache-write tokens, is the measured base run (10,084, no project skill) plus the listing line of `gx-only-e2es` (206 characters, about 78 tokens at 0.379 tokens per character from the 06 fit). Treat it as good to about 50 tokens. Deltas between two cut runs are exact.

## Method

- One launch per setting, in its own empty scratch directory outside the repo (`$SP/work/<name>`), with `.claude/skills/gx-only-e2es` copied in, because verify uses that project skill. The base run lacks it.
- Flags copied from `AgentArgs` (`ralphloop/agent/agent.go`): `--permission-mode auto`, `--settings` with `syncClaudeAiSkills:false` and `disableClaudeAiConnectors:true`, and `--disallowedTools` with the same 9 tools plus the 4 Artifact tools. Left out: the Bash guard hook, `--append-system-prompt-file` (the launch text), so the prefix here is the lean one (about 20K, not verify's 35K). `-p --output-format json`, `--model sonnet --effort low`, so the runner is the `claude -p` kind.
- Trivial prompt: `Reply with the single word OK.` (1 turn). For the budget and overrides runs the prompt asks for the 8 verify skills by name (`prompt8.txt`, 1 launch turn plus one tool turn, 16 messages).
- Measure: the first assistant message's usage (`cache_read` 9,885 in every run, the system prompt and tools; `cache_creation` is the message part) and the `skill_listing` and `agent_listing_delta` records the transcript holds for the first request. `parts.py` and `blob1.py` from the 06 findings were run on the base, budget and env sessions and show the same listing sizes (blob 1 sections: skills 14,250 to 6,822 characters; agent types 3,863 to 2,958).
- Reused launches: an earlier attempt of this ticket left 3 transcripts today (base, budget, overrides). The overrides one hit the 5-hour limit before any request (0 tokens), so it was rerun after the reset. The earlier budget run did not record its value, so it was rerun with 0.0001 and gave the same first-turn numbers.

## Results per setting

All numbers are first-request tokens (`cache_creation_input_tokens`, with `cache_read` 9,885 in every run) unless noted. The skill listing is `skill_listing`, the agent listing is `agent_listing_delta`.

| Run | Session id | Cache write | Skills (count, chars) | Agent types | Cost USD |
| --- | --- | --- | --- | --- | --- |
| base (no project skill) | `489d88bd-9470-4920-a8c4-b543bc1a7e41` | 10,084 | 53, 14,183 | 7 (3,678 chars) | 0.0414 |
| budget 0.0001 (first run, value not recorded) | `1eccbf05-ca5d-42d1-a2a9-d5fa97fd3c82` | 7,652 | 54, 6,755 | 7 | 0.1507 |
| budget 0.0001 (rerun) | `89bf8b8a-15bc-4482-8ac1-a57a9ecc1a31` | 7,652 | 54, 6,755 | 7 | 0.1509 |
| skillOverrides, rate-limited | `f385eb17-314b-4221-b1ce-466ddf404698` | 0 (429) | 50, 12,125 | 7 | 0 |
| skillOverrides (rerun) | `5f7cd27b-3658-43f9-acf6-934d1f6b3fb9` | 9,544 | 50, 12,125 | 7 | 0.1511 |
| `Agent(Explore)` in `--disallowedTools` | `54b948a7-813c-40e3-b67f-776d3ec1a0c0` | 9,993 | 54, 14,389 | 6 (3,139 chars) | 0.0410 |
| `CLAUDE_CODE_DISABLE_EXPLORE_PLAN_AGENTS=1` | `165cefbc-cc05-49b7-9b12-39802dde63f4` | 9,888 | 54, 14,389 | 5 (2,775 chars) | 0.0406 |
| `permissions.deny` `Agent(Plan)`, `Agent(statusline-setup)` | `21760078-7bde-4d99-8b58-7048fa89773f` | 10,008 | 54, 14,389 | 5 (3,203 chars) | 0.0411 |

The deny-rule and env runs differ from the Explore run only in the agent listing, so against the project-skill baseline (10,162 est.): `Agent(Explore)` -170, env var -275, deny rule (Plan and statusline-setup) -155 tokens. About 0.3 tokens per listing character.

### skillListingBudgetFraction

- Setting: `"skillListingBudgetFraction":0.0001` in `--settings`. The context window is 1,000,000, so the budget is about 100 tokens, far under the 54 names.
- Effect: 45 of 54 listing entries became names only (`- bash (Bash)`, `- chakra`, ...). 9 bundled skills kept their descriptions: `dataviz`, `update-config`, `keybindings-help`, `simplify`, `fewer-permission-prompts`, `loop`, `schedule`, `claude-api`, `workflow-authoring`. The listing went from 14,183 to 6,755 characters (-52%). Whether a budget fraction between 0.0001 and the default drops those bundled descriptions too was not tested.
- The 8 verify skills: loaded by name in both budget launches: `gx-ui-check`, `gx-unslop`, `gx-follow-up`, `gx-only-e2es`, `gx-playwright-cli`, `gx-go-tests`, `gx-to-tickets`. `gx-failing-tests` gave `<tool_use_error>Unknown skill: gx-failing-tests</tool_use_error>` (not a setting effect, see Summary). Without a description the model still called each skill by the name in the prompt; a session that must choose a skill from the listing alone loses its one-line description.

### skillOverrides

- Setting: `"skillOverrides":{"bash":"name-only","chakra":"user-invocable-only","changelog":"off","gx-ui-check":"name-only","gx-unslop":"off","dataviz":"name-only","simplify":"off"}` in the `--settings` JSON.
- Effect at launch: the listing had 50 skills (54 minus `chakra`, `changelog`, `gx-unslop`, `simplify`). `bash` showed as `- bash` (name only), and the first request is about 620 tokens under the estimated baseline. The three removed ones are gone from the listing, and `off` also refused the call: `Skill gx-unslop is disabled for model invocation in skillOverrides settings`. `gx-ui-check` (name-only) still loaded by name.
- Consequence for verify: never set `off` on `gx-unslop`, `gx-follow-up`, `gx-ui-check`, `gx-only-e2es`, `gx-playwright-cli`, `gx-go-tests`, `gx-to-tickets`. A per-skill list that sets 40 other skills to `name-only` or `off` would give about the same cut as the budget setting, with the bundled skills included, but needs a skill-name list that goes stale.
- Per-entry cost not isolated: the 620 tokens come from 7 mixed entries.

### Agent(name) deny

- `--disallowedTools "...,Agent(Explore)"`: Explore left the listing (7 types to 6, 539 characters). The `permissions.deny` form through `--settings` also removed `Plan` and `statusline-setup` (475 characters). So the type is removed from the listing, not only refused when called. Calling a denied type was not tested.
- The `Agent` tool definition did not change (tools chars 26,270 in every run).
- Dropping all five unused types (Explore, Plan, statusline-setup, plus `claude` and `web-fetch`) was not run together. `gx-writer` is a user type. Only `general-purpose` is used by verify.

### CLAUDE_CODE_DISABLE_EXPLORE_PLAN_AGENTS

- With `=1`, the agent listing has 5 types, with Explore and Plan gone (903 characters, about -275 tokens).

## Not measured, limits

- No baseline with the project skill: its first-request figure is estimated from the base run (see Summary).
- One request per launch: the listing is sent in the first request only in these transcripts, so later turns repeat it from cache (re-read every turn at the cache-read price, as 06 found).
- The launches did not include the Bash guard hook, `--append-system-prompt-file` or the verify skill text, so the absolute prefix is 20K rather than 35K. The cuts are additive to those and do not depend on them.
- Dollar saving per verify session is not recomputed here: 06 estimated $40 to $43 per 4 weeks for the skill listing and about $10 for the agent listing. The measured skill cut (-2,510 tokens for a 7,428-character cut, 0.34 tokens per character) is in line with 06's 0.379 tokens per character, a bit lower because names tokenize denser.
- Not tested: a budget fraction between 0.0001 and the default, whether bundled skills can be silenced (`skillOverrides` accepts them; `dataviz` was set to `name-only` in the overrides launch and showed as a name there), `CLAUDE_CODE_DISABLE_BUNDLED_SKILLS=1`, pty (non `-p`) launches.
- `AgentArgs` also sets the model, effort and `--append-system-prompt-file`; none of these change the listings.

## Claim list

Data claims from local transcripts on Dec 8, 2026 (Claude Code 2.1.334); code claims read at `47ffce33f`.

1. A budget of 0.0001 turns 45 of 54 skill entries into names only and keeps 9 bundled skills with descriptions: 14,183 to 6,755 characters, cache write 7,652 vs an estimated 10,162. Proof: `measure.py` and `lst.py` on sessions `1eccbf05-ca5d-42d1-a2a9-d5fa97fd3c82` and `89bf8b8a-15bc-4482-8ac1-a57a9ecc1a31` (Dec 8).
2. Under that budget, 7 of the 8 verify skills load by name; `gx-failing-tests` is `Unknown skill` because it is the loose file `~/.claude/skills/gx-failing-tests.md`, in every run. Proof: `calls.py` on `89bf8b8a-...` (budget) and on `5f7cd27b-...` (overrides run, same error for that name) (Dec 8).
3. `skillOverrides` in `--settings` applies at launch: 54 to 50 listed skills, `off` blocks the call by name with an explicit error. Proof: `measure.py`, `calls.py` on `5f7cd27b-3658-43f9-acf6-934d1f6b3fb9` (Dec 8).
4. `--disallowedTools "Agent(Explore)"` removes Explore from the agent listing. Proof: `measure.py` on `54b948a7-813c-40e3-b67f-776d3ec1a0c0` (Dec 8).
5. `permissions.deny` `Agent(Plan)` and `Agent(statusline-setup)` in `--settings` removes both from the listing. Proof: `measure.py` on `21760078-7bde-4d99-8b58-7048fa89773f` (Dec 8).
6. `CLAUDE_CODE_DISABLE_EXPLORE_PLAN_AGENTS=1` removes Explore and Plan from the listing. Proof: `measure.py` on `165cefbc-cc05-49b7-9b12-39802dde63f4` (Dec 8).
7. The launch flags match `AgentArgs`: `--permission-mode auto`, `--settings` with `syncClaudeAiSkills:false` and `disableClaudeAiConnectors:true`, `--disallowedTools` with 9 tools plus the Artifact tools. Proof: `ralphloop/agent/agent.go` (read at `47ffce33f`; not re-read in this run beyond 06's claim 2) and `run.sh` below.
8. Total cost of the 8 launches: $0.6168 ($0.1921 for the 3 reused, $0.4247 for the 5 new). Proof: `total_cost_usd` in each `work/*.out`.

## Probe commands

The data is local and the launches use the signed-in Claude Code account of this machine. Write each script to `$SP/<name>` with a file write (not a heredoc). `parts.py` and `blob1.py` come from the Probe commands section of `docs/research/verify-launch-prefix.md` on branch `research/usage-cost-watch-verify-cost-06-leaner-launch-prefix`.

```bash
SP=/path/to/an/empty/scratch/dir   # holds the scripts and work/
GX=<gx checkout>
cd "$SP"
git -C "$GX" show research/usage-cost-watch-verify-cost-06-leaner-launch-prefix:docs/research/verify-launch-prefix.md > "$SP/f06.md"
# copy the code blocks under "### parts.py" and "### blob1.py" of $SP/f06.md into $SP/parts.py and $SP/blob1.py (file write)
# write run.sh, prompt8.txt, measure.py, lst.py, calls.py below into $SP (file write)
# the project skill the verify launch needs; point it at a checkout of the gx repo
export COPY_PROJECT_SKILL=1
```

One launch each (about 5 s, 1 to 16 messages):

```bash
bash run.sh budget '"skillListingBudgetFraction":0.0001' "" "$(cat prompt8.txt)"
bash run.sh overrides '"skillOverrides":{"bash":"name-only","chakra":"user-invocable-only","changelog":"off","gx-ui-check":"name-only","gx-unslop":"off","dataviz":"name-only","simplify":"off"}' "" "$(cat prompt8.txt)"
bash run.sh denyexplore "" "Agent(Explore)" "Reply with the single word OK."
bash run.sh env "" "" "Reply with the single word OK." CLAUDE_CODE_DISABLE_EXPLORE_PLAN_AGENTS=1
bash run.sh denyrule '"permissions":{"deny":["Agent(Plan)","Agent(statusline-setup)"]}' "" "Reply with the single word OK."
# baseline without the project skill (what the earlier attempt ran): unset COPY_PROJECT_SKILL first
env -u COPY_PROJECT_SKILL bash run.sh base "" "" "Reply with the single word OK."
```

Measure (the session id is in `work/<name>.out` as `session_id`):

```bash
python3 -I measure.py <session-id> [<session-id> ...]
python3 -I lst.py <session-id>
python3 -I calls.py <session-id>
python3 -I parts.py <session-id>
python3 -I blob1.py <session-id>
```

The actual full commands the launches ran (from `run.sh`, with Claude Code 2.1.334):

```bash
claude -p --output-format json --permission-mode auto \
  --settings '{"syncClaudeAiSkills":false,"disableClaudeAiConnectors":true,"skillListingBudgetFraction":0.0001}' \
  --disallowedTools "AskUserQuestion,EnterPlanMode,ExitPlanMode,CronCreate,CronDelete,CronList,RemoteTrigger,EnterWorktree,ExitWorktree,Artifact,ArtifactComments,ArtifactData,ArtifactCheck" \
  --model sonnet --effort low "<prompt>"
```

### run.sh

```bash
#!/bin/bash
# usage: run.sh <name> <settings-extra-json-or-empty> <extra-disallowed-or-empty> <prompt> [ENV=val ...]
SP=/path/to/an/empty/scratch/dir
GX=<gx checkout>
name=$1; extra=$2; dis=$3; prompt=$4; shift 4
mkdir -p "$SP/work/$name"
cd "$SP/work/$name" || exit 1
if [ -n "$COPY_PROJECT_SKILL" ]; then mkdir -p .claude/skills && cp -r "$GX/.claude/skills/gx-only-e2es" .claude/skills/; fi
base='"syncClaudeAiSkills":false,"disableClaudeAiConnectors":true'
if [ -n "$extra" ]; then settings="{$base,$extra}"; else settings="{$base}"; fi
tools="AskUserQuestion,EnterPlanMode,ExitPlanMode,CronCreate,CronDelete,CronList,RemoteTrigger,EnterWorktree,ExitWorktree,Artifact,ArtifactComments,ArtifactData,ArtifactCheck"
[ -n "$dis" ] && tools="$tools,$dis"
echo "settings=$settings"
echo "disallowed=$tools"
env "$@" claude -p --output-format json --permission-mode auto --settings "$settings" --disallowedTools "$tools" --model sonnet --effort low "$prompt" > "$SP/work/$name.out" 2>&1
echo "exit $?"
```

### prompt8.txt

```text
Call the Skill tool once for each of these 8 skills, all in a single message, by name with no args: gx-ui-check, gx-unslop, gx-follow-up, gx-only-e2es, gx-playwright-cli, gx-go-tests, gx-failing-tests, gx-to-tickets. Then reply with one line per skill: loaded or error.
```

### measure.py

```python
"""Measure the first request of one or more sessions: first-turn usage, skill listing, agent listing, tools.
Usage: measure.py <session-id> [<session-id> ...]"""
import glob, json, os, sys

for sid in sys.argv[1:]:
    f = glob.glob(os.path.expanduser(f"~/.claude/projects/*/{sid}.jsonl"))[0]
    shape = None
    first = None
    skill = None
    agent = None
    blobs = []
    for line in open(f, encoding="utf-8"):
        d = json.loads(line)
        t = d.get("type")
        if first is None:
            if t == "api-request-shape" and shape is None:
                shape = d["shape"]
            elif t == "api-request-blob":
                blobs.append(d)
            elif t == "attachment":
                a = d["attachment"]
                if a.get("type") == "skill_listing":
                    skill = a
                elif a.get("type") == "agent_listing_delta":
                    agent = a
            elif t == "assistant":
                first = d["message"]["usage"]
                ver = d.get("version")
    print("==", sid, "version", ver)
    print("first usage", {k: first.get(k) for k in ("input_tokens", "cache_read_input_tokens", "cache_creation_input_tokens")},
          "total", sum(first.get(k) or 0 for k in ("input_tokens", "cache_read_input_tokens", "cache_creation_input_tokens")))
    if skill:
        lines = skill["content"].split("\n")
        print("skill listing: count", skill.get("skillCount"), "chars", len(skill["content"]), "lines", len(lines))
        print("  sample:", lines[:3])
    else:
        print("skill listing: none")
    if agent:
        print("agent listing types:", agent["addedTypes"], "chars", sum(len(x) for x in agent["addedLines"]))
    else:
        print("agent listing: none")
    if shape:
        print("tools:", [x["name"] for x in shape["tools"]], "tools chars", len(json.dumps(shape["tools"], ensure_ascii=False)))
        print("system chars", len(json.dumps(shape["system"], ensure_ascii=False)))
```

### lst.py

```python
"""Print the skill-listing lines of a session that are not bare names: lst.py <session-id>"""
import glob, json, os, sys

f = glob.glob(os.path.expanduser(f"~/.claude/projects/*/{sys.argv[1]}.jsonl"))[0]
for l in open(f):
    d = json.loads(l)
    if d.get("type") == "attachment" and d["attachment"].get("type") == "skill_listing":
        c = d["attachment"]["content"].split("\n")
        print("non-bare lines:", [x for x in c if x.count(" ") > 1 or ":" in x])
        print("gx lines:", [x for x in c if "gx-" in x])
        print("chars", len(d["attachment"]["content"]))
```

### calls.py

```python
"""Print every tool_use and its tool_result head in a session: calls.py <session-id>"""
import glob, json, os, sys

sid = sys.argv[1]
f = glob.glob(os.path.expanduser(f"~/.claude/projects/*/{sid}.jsonl"))[0]
for line in open(f, encoding="utf-8"):
    d = json.loads(line)
    if d.get("type") not in ("assistant", "user"):
        continue
    c = d["message"]["content"]
    if not isinstance(c, list):
        continue
    for b in c:
        if b.get("type") == "tool_use":
            print("USE", b["name"], json.dumps(b["input"])[:150])
        elif b.get("type") == "tool_result":
            x = b.get("content")
            x = x if isinstance(x, str) else json.dumps(x)
            print("RESULT", b.get("is_error"), x[:200].replace("\n", " "))
        elif b.get("type") == "text" and d["type"] == "assistant":
            print("TEXT", b["text"][:200].replace("\n", " "))
```
