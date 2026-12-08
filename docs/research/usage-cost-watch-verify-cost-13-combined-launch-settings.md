# Combined launch settings probe

Question: do the startup context settings chosen in "Leaner prefix scope" work together, in both ways gx launches a ticket? Builds on `docs/research/usage-cost-watch-verify-cost-10-listing-cut-launch-probe.md` (branch `research/usage-cost-watch-verify-cost-10-listing-cut-launch-probe`).

Claude Code 2.1.334, model `sonnet` (claude-sonnet-5-5), effort low, run on Dec 8, 2026. Code claims read at `47ffce33f`.

## Answers

1. **Names only: no.** The 9 listed skills become names and all other skills drop to names, but some bundled skills outside the list keep their full descriptions. In `-p` they are `claude-approvals`, `run` and `plugin-authoring`. In a pty they are those 3 plus `artifact-design`, `artifact-diagramming`, `artifact-capabilities`, `ship-local`, `steward` and `claude-in-chrome`. `gx-unslop` and `simplify` (one of the 9) load by name in both launches.
2. **Agent types and tools: yes.** `Plan`, `statusline-setup` and `claude-code-guide` are not in the agent listing. `ReportFindings` and `ListAgents` are not in the request's tools or deferred tool names. A `-p` launch has no `claude-code-guide` even with today's settings, so that rule only matters in a pty.
3. **Pty: the same holds.** The only difference is that 9 descriptions are left over instead of 3 (see answer 1).
4. **Tokens lost on the first request:** 6,098 in `-p` (22,511 to 16,413, -27%) and 6,672 in a pty (23,933 to 17,261, -28%).

## Suggested change

Use `"skillListingMaxDescChars":1` instead of both the `skillOverrides` name list and `skillListingBudgetFraction`.

| Launch with the cap | Skills with description text | First request | Under today |
| --- | --- | --- | --- |
| `-p`, cap and budget fraction | 0 of 54 (12 show `…`) | 16,077 | 6,434 |
| `-p`, cap only | 0 of 54 (all 54 show `…`) | 16,120 | 6,391 |
| pty, cap and budget fraction | 0 of 60 (18 show `…`) | 16,315 | 7,618 |

- `gx-unslop` and `simplify` load by name in all three.
- The guard hook fires with the cap and the budget fraction in `-p`.
- The budget fraction is not needed next to the cap. In `-p` it saves 43 tokens, because the other skills then show as `- name` instead of `- name: …`. Cap only was not run in a pty.
- A name list goes stale when Claude Code adds a bundled skill. The cap does not.
- A list of all 18 names as `name-only` with the budget fraction also works in a pty (16,276 tokens).
- `disableBundledSkills` is the other documented setting. Its documented effect is to turn the bundled skills off, so they would not load by name. It was not tested.

Docs: <https://code.claude.com/docs/en/skills> ("Skill descriptions are cut short", "Override skill visibility from settings", "Bundled skills") and the settings index at <https://code.claude.com/docs/en/settings-reference>. The docs do not say why bundled skills keep their descriptions under the budget. The per-key reference entries were past the part of the page that was read.

Where it goes: `claudeGuardSettings` and `loopDisallowedTools` in `ralphloop/agent/agent.go`. `harness.MergeClaudeSettings` keeps unknown scalar and object keys, so the new keys survive both runners' merges.

One more edit belongs with the ban. `GXWaitSentence` in `harness/systemprompt.go` says "do not call `ListAgents` in a loop". That sentence is still in the request after the tool is gone. Remove that part there, in `skills/gx-local-tracker.md` and in `harness/systemprompt_test.go`.

## Correction to the earlier probe

The listing cut probe says 9 bundled skills keep descriptions under the budget. Its own budget session (`89bf8b8a-15bc-4482-8ac1-a57a9ecc1a31`) has 12: the 9 plus `claude-approvals`, `run` and `plugin-authoring`. The list of 9 in the ticket comes from that count.

## Results

All launches used the same first prompt (except the separate hook check) from a detached worktree of the repo, so `CLAUDE.md`, the project skills and memory load as in a real ticket. "First request" is `input + cache_read + cache_creation` of the first assistant message, which does not depend on what was already cached.

| Launch | Session id | First request | Skill listing chars (skills with a description) | Agent types | Tool definitions chars | Cost USD |
| --- | --- | --- | --- | --- | --- | --- |
| `-p`, today | `bcb09c6f-3d11-4705-896c-a92478b6a0c6` | 22,511 | 14,389 (54 of 54) | 7 | 26,272 | 0.091 |
| `-p`, chosen | `264538e7-c7d8-4a81-89b5-046dbec53ebd` | 16,413 | 1,870 (3 of 54) | 5 | 21,688 | 0.082 |
| pty, today | `77829fda-7496-4c50-a141-2f7cdf47686d` | 23,933 | 16,861 (60 of 60) | 8 | 25,541 | about 0.05 to 0.07 |
| pty, chosen | `ceebd33c-f535-4d49-8bd7-719f25d9a85f` | 17,261 | 4,342 (9 of 60) | 5 | 20,957 | about 0.087 |
| pty, 18 names `name-only` | `c139730b-10f4-4bd3-9e3b-0c6c62db1c31` | 16,276 | 913 (0 of 60) | 5 | 20,957 | about 0.04 to 0.05 |
| pty, cap 1, no name list | `9672b460-7db6-4ce5-bd84-17d877781c76` | 16,315 | 974 (18 show `…`) | 5 | 20,957 | about 0.04 |
| `-p`, chosen, hook check | `bb26b42a-eb68-4f69-ad5b-f62ab6dc27a5` | not compared | as chosen | as chosen | as chosen | 0.026 |
| `-p`, cap and fraction, then hook check | `173af826-031b-41bb-a5a1-a316a85e2e84` | 16,077 | 842 (12 show `…`) | 5 | 21,688 | 0.043 |
| `-p`, cap only | `8b080616-3dde-48d9-9231-9267169bdf54` | 16,120 | 968 (54 show `…`) | 5 | 21,688 | 0.033 |

Total spend: about $0.49 to $0.53. The `-p` costs are `total_cost_usd`. The pty costs are computed from token usage at the prices the `-p` totals imply ($4 per million for a 1-hour cache write, $0.20 for a cache read, $10 for output). The upper ends allow for a second request that was in flight when the probe killed the process. Session title calls are not counted.

The `Bash` guard hook still fires beside the new settings: `PreToolUse:Bash hook error: [gx agent guard-bash]: sed -i edits files behind Edit's back.` Both hook checks ran in `-p`. No pty launch tried a `Bash` command.

## How the launches match gx

- Flags follow `AgentArgs` (`ralphloop/agent/agent.go`), the headless runner's `launchArgs` (`nativerunner/headless.go`), and the pty path `ptyLaunchArgs` plus `claudeCommand` (`nativerunner/pty.go`, `harness/claude.go`), including `--append-system-prompt-file` with gx's cached loop prompt.
- Today's `--disallowedTools` is `Artifact,ArtifactComments,ArtifactData,AskUserQuestion,EnterPlanMode,ExitPlanMode,CronCreate,CronDelete,CronList,RemoteTrigger,EnterWorktree,ExitWorktree`. The earlier probe also banned `ArtifactCheck`, which gx does not. No run showed that tool.
- Differences from a real ticket launch: model `sonnet` at effort low, the prompt passed as an argument in the pty, no `PostToolUse` context hook (implement tickets only), no extra writable directories, no launch note. `--max-turns 1` stops the `-p` baseline and the cap-only launch after one request.

## Limits

- One launch per cell, on one machine, one Claude Code version.
- The listing of bundled skills depends on the version and on the features the account has.
- Only `gx-unslop` and `simplify` were loaded by name.
- Calling a denied agent type or tool was not tested.

## Claim list

Transcript claims are from local sessions on Dec 8, 2026 (Claude Code 2.1.334). Code claims were read at `47ffce33f`.

1. With the chosen settings, 3 of 54 skills keep a description in `-p` and 9 of 60 in a pty, all bundled and outside the list of 9. Proof: `inspect.py` on `264538e7` and `ceebd33c`.
2. `gx-unslop` and `simplify` load by name with the chosen settings. Proof: `inspect.py` on `264538e7` and `ceebd33c` (`Launching skill:` results, no error).
3. `Plan`, `statusline-setup`, `claude-code-guide`, `ReportFindings` and `ListAgents` are absent with the chosen settings. Proof: `inspect.py` on the same two sessions against `bcb09c6f` and `77829fda`.
4. `-p` with today's settings has no `claude-code-guide` type. Proof: `inspect.py` on `bcb09c6f`.
5. First request: 22,511 to 16,413 in `-p`, 23,933 to 17,261 in a pty. Proof: `USAGE 0` lines of `inspect.py` on the four sessions.
6. 18 `name-only` entries give 0 descriptions. Proof: `inspect.py` on `c139730b`.
7. `skillListingMaxDescChars: 1` cuts every bundled description to `…` with no name list. Proof: `inspect.py` on `9672b460`.
8. The guard hook fires with the chosen settings and with the cap in `-p`. Proof: the result text of `bb26b42a` and the `RESULT` line of `inspect.py` on `173af826`.
9. The earlier probe's budget session has 12 described skills. Proof: `inspect.py` on `89bf8b8a`.
10. `ListAgents` is still named in the request after the ban, by gx's own loop prompt. Proof: `mentions.py` on `ceebd33c`; `harness/systemprompt.go` `GXWaitSentence` (`47ffce33f`).
11. Today's ban list and merge behavior are as described above. Proof: `ralphloop/agent/agent.go`, `agentrunner/agentrunner.go`, `harness/claudesettings.go`, `nativerunner/headless.go`, `nativerunner/pty.go`, `harness/claude.go` (`47ffce33f`).
12. In `-p`, the cap with the budget fraction leaves no description text, loads `gx-unslop` and `simplify`, and sends 16,077 tokens first. Proof: `inspect.py` on `173af826`.
13. The cap without the budget fraction also leaves no description text and loads both skills, at 16,120 tokens (43 more). Proof: `inspect.py` on `8b080616`.

## Probe commands

The launches use the signed-in Claude Code account of this machine and need `gx` on `PATH` (for the hooks). Write the three scripts below into `$SP`.

```bash
SP=/path/to/an/empty/scratch/dir
GX=<a gx worktree>
git -C "$GX" worktree add --detach "$SP/probewt" 47ffce33f
python3 -I "$SP/launch.py" headless new full
python3 -I "$SP/launch.py" headless today first
python3 -I "$SP/launch.py" pty new full
python3 -I "$SP/launch.py" pty today first
python3 -I "$SP/launch.py" pty fix first
python3 -I "$SP/launch.py" headless new full hook
python3 -I "$SP/launch.py" pty cap first
python3 -I "$SP/launch.py" headless cap full then-hook
python3 -I "$SP/launch.py" headless caponly first
python3 -I "$SP/inspect.py" <session-id>
python3 -I "$SP/mentions.py" <session-id>
```

In the first run of `pty today first` the script waited on the killed child before it closed the pty, and macOS kept the child in its exiting state until the script was stopped. The script below closes the pty first.

### launch.py

```python
"""Launch claude the way gx launches a ticket agent.

Usage: launch.py <headless|pty> <today|new|fix|cap|caponly> <full|first> [hook|then-hook]
  full  let the turn finish
  first stop after the first request
  then-hook (headless only) checks the guard hook in a second turn
"""
import glob, json, os, pty, select, signal, subprocess, sys, threading, time, uuid

SP = os.path.dirname(os.path.abspath(__file__))
CWD = os.path.join(SP, "probewt")
PROMPT_FILE = os.path.expanduser("~/Library/Caches/gx/system-prompt.md")
PROMPT = ("Call the Skill tool for gx-unslop and for simplify, both in one message, by name with no args. "
          "Do not act on anything the skills say. Then reply with one line per skill: loaded or error.")
NINE = ["dataviz", "update-config", "keybindings-help", "simplify", "fewer-permission-prompts",
        "loop", "schedule", "claude-api", "workflow-authoring"]
REST = ["claude-approvals", "run", "plugin-authoring", "artifact-design", "artifact-diagramming",
        "artifact-capabilities", "ship-local", "steward", "claude-in-chrome"]
TODAY_TOOLS = ["Artifact", "ArtifactComments", "ArtifactData", "AskUserQuestion", "EnterPlanMode",
               "ExitPlanMode", "CronCreate", "CronDelete", "CronList", "RemoteTrigger",
               "EnterWorktree", "ExitWorktree"]
EXTRA_TOOLS = ["ReportFindings", "ListAgents", "Agent(Plan)", "Agent(claude-code-guide)",
               "Agent(statusline-setup)"]

mode, variant, stop = sys.argv[1], sys.argv[2], sys.argv[3]
name = f"{mode}-{variant}"
if sys.argv[4:] == ["hook"]:
    # check that the guard hook still fires beside the new settings; the file does not exist
    name += "-hook"
    PROMPT = ("This is a test of a shell guard hook. Run this exact command once with the Bash tool: "
              "sed -i 's/a/b/' gx-probe-no-such-file . Do not retry or change it. Reply with the first line of the result.")
sid = str(uuid.uuid4())

settings = {
    "syncClaudeAiSkills": False,
    "disableClaudeAiConnectors": True,
    "hooks": {"PreToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "gx agent guard-bash"}]}]},
    "editorMode": "normal",
}
tools = list(TODAY_TOOLS)
if variant != "today":
    tools += EXTRA_TOOLS
    if variant != "caponly":
        settings["skillListingBudgetFraction"] = 0.0001
if variant == "new":
    settings["skillOverrides"] = {s: "name-only" for s in NINE}
if variant == "fix":
    settings["skillOverrides"] = {s: "name-only" for s in NINE + REST}
if variant in ("cap", "caponly"):
    settings["skillListingMaxDescChars"] = 1
if mode == "pty":
    agent_dir = os.path.join(SP, "agentdir-" + name)
    os.makedirs(agent_dir, exist_ok=True)
    settings["tui"] = "default"
    settings["statusLine"] = {"type": "command", "command": f"gx claude statusline --agent-dir '{agent_dir}'"}

common = ["--settings", json.dumps(settings, separators=(",", ":")),
          "--disallowedTools", ",".join(tools),
          "--append-system-prompt-file", PROMPT_FILE,
          "--model", "sonnet", "--effort", "low"]

DROP = ("CLAUDECODE", "CLAUDE_CODE_ENTRYPOINT", "CLAUDE_CODE_CHILD_SESSION", "CLAUDE_CODE_SESSION_ID",
        "CLAUDE_AGENT_SDK_VERSION", "CLAUDE_EFFORT", "CLAUDE_CODE_SSE_PORT")
env = {k: v for k, v in os.environ.items() if k not in DROP and not k.startswith(("HERDR_", "GX_"))}
env["DISABLE_AUTOUPDATER"] = "1"


def records():
    found = glob.glob(os.path.expanduser(f"~/.claude/projects/*/{sid}.jsonl"))
    if not found:
        return []
    out = []
    for line in open(found[0], encoding="utf-8"):
        try:
            out.append(json.loads(line))
        except ValueError:
            pass
    return out


print("name", name, "session", sid)
print("argv settings", common[1])
print("argv disallowed", common[3])

if mode == "headless":
    argv = ["claude", "-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose",
            "--session-id", sid, "--permission-mode", "auto", "--permission-prompt-tool", "stdio"] + common
    if stop == "first":
        argv += ["--max-turns", "1"]
    # "then-hook" sends the guard hook check as a second turn, so the first request stays comparable
    prompts = [PROMPT]
    if sys.argv[4:] == ["then-hook"]:
        prompts.append("Now a test of a shell guard hook. Run this exact command once with the Bash tool: "
                       "sed -i 's/a/b/' gx-probe-no-such-file . Do not retry or change it. "
                       "Reply with the first line of the result.")
    p = subprocess.Popen(argv, cwd=CWD, env=env, stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                         stderr=subprocess.STDOUT, text=True)
    print("pid", p.pid, flush=True)
    watchdog = threading.Timer(150, p.kill)
    watchdog.start()

    def send():
        p.stdin.write(json.dumps({"type": "user", "message": {"role": "user", "content": prompts.pop(0)}}) + "\n")
        p.stdin.flush()

    send()
    for line in p.stdout:
        try:
            d = json.loads(line)
        except ValueError:
            print("raw", line[:200].rstrip())
            continue
        if d.get("type") == "result":
            print("result", d.get("subtype"), "cost", d.get("total_cost_usd"), "turns", d.get("num_turns"))
            print((d.get("result") or "")[:300])
            if prompts:
                send()
            else:
                p.stdin.close()
    p.wait()
    watchdog.cancel()
    print("exit", p.returncode)
else:
    argv = ["claude", "--session-id", sid, PROMPT, "--permission-mode", "auto"] + common
    pid, fd = pty.fork()
    if pid == 0:
        os.chdir(CWD)
        os.execvpe("claude", argv, env)
    print("pid", pid, flush=True)
    screen = bytearray()
    deadline = time.time() + 150
    done = None
    while time.time() < deadline and done is None:
        r, _, _ = select.select([fd], [], [], 0.3)
        if r:
            try:
                chunk = os.read(fd, 65536)
            except OSError:
                done = "child closed the pty"
                break
            screen += chunk
        for d in records():
            if d.get("type") != "assistant":
                continue
            if stop == "first":
                done = "first assistant record"
            elif d["message"].get("stop_reason") == "end_turn":
                done = "end_turn"
        if len(screen) > 0 and not records() and time.time() > deadline - 120:
            done = "no transcript after 30s (dialog?)"
    # give the transcript a moment to be flushed before the kill
    end = time.time() + (3 if stop == "full" else 0.5)
    while time.time() < end:
        r, _, _ = select.select([fd], [], [], 0.2)
        if r:
            try:
                screen += os.read(fd, 65536)
            except OSError:
                break
    try:
        os.killpg(pid, signal.SIGKILL)
    except ProcessLookupError:
        pass
    open(os.path.join(SP, name + ".screen"), "wb").write(bytes(screen))
    # macOS holds an exiting child until the pty is closed, so close before the wait
    os.close(fd)
    os.waitpid(pid, 0)
    print("done:", done or "timeout")
```

### inspect.py

```python
"""Summarise a probe session's requests: usage, listings, tools, tool calls.
Usage: inspect.py <session-id>"""
import collections, glob, json, os, sys

sid = sys.argv[1]
f = glob.glob(os.path.expanduser(f"~/.claude/projects/*/{sid}.jsonl"))[0]
usages = {}
shape = None
for line in open(f, encoding="utf-8"):
    d = json.loads(line)
    t = d.get("type")
    if t == "attachment":
        a = d["attachment"]
        at = a.get("type")
        if at == "skill_listing":
            lines = a["content"].split("\n")
            entries = [x for x in lines if x.startswith("- ")]
            described = [x for x in entries if ": " in x[2:]]
            print("SKILLS count", a.get("skillCount"), "chars", len(a["content"]), "entries", len(entries),
                  "other lines", len(lines) - len(entries), "with description", len(described))
            for x in described:
                print("   described:", x[:90])
            print("   names:", " | ".join(x[2:] for x in entries if x not in described))
        elif at == "agent_listing_delta":
            print("AGENTS", a["addedTypes"], "chars", sum(len(x) for x in a["addedLines"]))
        elif at == "deferred_tools_delta":
            print("DEFERRED", a.get("addedNames"))
    if t == "api-request-shape" and shape is None:
        shape = d["shape"]
    elif t == "assistant":
        m = d["message"]
        usages[m.get("id")] = (m.get("model"), m["usage"])
        for b in m["content"]:
            if b.get("type") == "tool_use":
                print("USE", b["name"], json.dumps(b["input"])[:100])
            elif b.get("type") == "text":
                print("TEXT", b["text"][:200].replace("\n", " "))
    elif t == "user" and isinstance(d["message"]["content"], list):
        for b in d["message"]["content"]:
            if b.get("type") == "tool_result":
                x = b.get("content")
                x = x if isinstance(x, str) else json.dumps(x)
                print("RESULT", b.get("is_error"), x[:150].replace("\n", " "))
if shape:
    names = [x["name"] for x in shape["tools"]]
    print("TOOLS", names, "chars", len(json.dumps(shape["tools"], ensure_ascii=False)))
    body = json.dumps(shape, ensure_ascii=False)
    for n in ["ReportFindings", "ListAgents", "claude-code-guide", "statusline-setup"]:
        print("  shape mentions", n, body.count(n))
for i, (mid, (model, u)) in enumerate(usages.items()):
    total = sum(u.get(k) or 0 for k in ("input_tokens", "cache_read_input_tokens", "cache_creation_input_tokens"))
    print("USAGE", i, model, "input", u.get("input_tokens"), "read", u.get("cache_read_input_tokens"),
          "write", u.get("cache_creation_input_tokens"), "total", total, "output", u.get("output_tokens"))
```

### mentions.py

```python
"""Print where the first request shape still names a removed tool.
Usage: mentions.py <session-id>"""
import glob, json, os, sys

f = glob.glob(os.path.expanduser(f"~/.claude/projects/*/{sys.argv[1]}.jsonl"))[0]
for line in open(f, encoding="utf-8"):
    d = json.loads(line)
    if d.get("type") != "api-request-shape":
        continue
    body = json.dumps(d["shape"], ensure_ascii=False)
    for word in ("ReportFindings", "ListAgents"):
        start = 0
        while (i := body.find(word, start)) >= 0:
            print(word, "...", body[max(0, i - 120):i + 60])
            start = i + len(word)
    break
```
