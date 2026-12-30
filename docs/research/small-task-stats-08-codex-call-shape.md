# What a `gx-small-task` call looks like in a Codex chat file

Research for map ticket `gx:small-task-stats/08`. Code read at commit `01cedc501`. The file shapes
were seen in one live run: Codex CLI 0.177.4, started by a temporary gx server in a throwaway repo
with no remote. See [Probe commands](#probe-commands). A "line" is one JSON record of the chat file
(rollout).

## Summary

- A call writes three records: the Person's message, a `UserMessage` item with a `skill` part, and a
  second user-role message that holds the `<skill>` block.
- **A mention in the middle of a Person's message writes the same three records.** So the `<skill>`
  block does not prove a call. The message must **start** with `$gx-small-task`.
- A tool result, assistant text and a subagent brief that name the skill write no skill record.
- Every command is its own `item_completed` record with the command text and `exit_code`.

## 1. The records of a call

In file order, in the root rollout (`session_meta.payload.thread_source` is `"user"`, `source` is the
string `"cli"`). Ids, times and paths are shortened or replaced.

The Person's message:

```json
{"type":"response_item","payload":{"type":"message","role":"user",
 "content":[{"type":"input_text","text":"$gx-small-task add a short Usage section to the README"}],
 "internal_chat_message_metadata_passthrough":{"turn_id":"<turn>","create_time":0,
  "content_item_kinds":["user.text"],"content_item_metadata":[{"provenance":{"type":"user"}}]}}}
```

The same message as an event, with the skill Codex matched:

```json
{"type":"event_msg","payload":{"type":"item_completed","turn_id":"<turn>","item":{"type":"UserMessage",
 "content":[{"type":"text","text":"$gx-small-task add a short Usage section to the README","text_elements":[]},
  {"type":"skill","name":"gx-small-task","path":"<home>/.agents/skills/gx-small-task/SKILL.md"}]}}}
```

The skill body, a user-role message that the Person did not type:

```json
{"type":"response_item","payload":{"type":"message","role":"user",
 "content":[{"type":"input_text","text":"<skill>\n<name>gx-small-task</name>\n<path><home>/.agents/skills/gx-small-task/SKILL.md</path>\n---\nname: gx-small-task\n..."}],
 "internal_chat_message_metadata_passthrough":{"turn_id":"<turn>",
  "content_item_kinds":["skills.selected_skill_instructions"],
  "content_item_metadata":[{"provenance":{"type":"skills"}}]}}}
```

- The turn starts with `event_msg` `task_started` and ended here with `task_complete`, before the
  answer to the first grilling card.
- The Agent also ran `cat` on the skill file, although the body was already in the chat. That is a
  command, not a call.

## 2. A call and a mention

| What names the skill | Record | Skill records written |
| --- | --- | --- |
| Message that starts with `$gx-small-task` | user message, `user.text` | yes |
| `$gx-small-task` in the middle of a message | user message, `user.text` | **yes, the same** |
| Tool result (`echo` of the text) | `custom_tool_call_output`, and `aggregated_output` of a command item | no |
| Assistant text | `message` with `role: "assistant"` | no |
| Subagent brief, in the parent | `function_call` `spawn_agent`; `message` is encrypted | no |
| Subagent brief, in the child | `agent_message`; the brief is `encrypted_content` | no |
| Subagent's answer, in the parent | `agent_message`, not a user message | no |

- The child rollout has `thread_source: "subagent"`, `source` is an object, and it has
  `parent_thread_id`. Its only user-role message was `<environment_context>`.
- Not tested: a subagent spawned with the parent's history (`fork_turns` other than `"none"`), a
  forked or resumed chat, a side chat. A copy of the parent's lines could repeat the call. Reading
  only rollouts with `thread_source: "user"` covers the subagent case.

## 3. `gx agent progress` commands and exit codes

The model did not call a shell tool directly. It called one custom tool, `exec`, whose `input` is
JavaScript that holds several `tools.exec_command({cmd:"..."})` calls:

```json
{"type":"response_item","payload":{"type":"custom_tool_call","name":"exec","call_id":"<call>",
 "input":"text(await tools.exec_command({cmd:\"gx agent progress step Nope\",\"max_output_tokens\":1000}));\n..."}}
```

Each command then has its own record, written before the `custom_tool_call_output`:

```json
{"type":"event_msg","payload":{"type":"item_completed","turn_id":"<turn>","item":{"type":"CommandExecution",
 "command":["/bin/zsh","-lc","gx agent progress step Nope"],"status":"failed","exit_code":1,
 "aggregated_output":"Error: refused (bad-request): no step \"Nope\"; the steps are ...\n"},
 "started_at_ms":0,"completed_at_ms":0}}
```

- A success has `status: "completed"` and `exit_code: 0`. The run showed `progress start`, `step`
  and `stop` this way.
- The `custom_tool_call_output` also holds each `exit_code`, as JSON inside a string. It said
  "Script completed" although one command failed. Do not read the result there.
- Two commands in one `cmd` string make one record with one exit code, the last one of the shell.
- `codexsession.ReadTimeline` already returns these records as `Commands` with `Script`, `Started`,
  `Ended` and `Failed` (`codexsession/timeline.go:124-132`).
- `codexsession.ReadChat` shows only the first line of the `exec` JavaScript (`chat.go`, the
  `custom_tool_call` case with `firstLine`). Its tool list is not enough to find commands.
- A subagent started shows as `function_call` `spawn_agent` (`namespace: "collaboration"`) and as an
  `item_completed` `SubAgentActivity` with `kind: "started"`.
- Not tested: a command that runs longer than the tool's yield time, and a command the sandbox or
  the Person refuses.

## What this means for the fill-in

The spec says a Codex call is "the `$gx-small-task` message or `<skill>` block". Change it to:

> In Codex, a call is a user message whose text starts with `$gx-small-task` (then a space or the
> end), in a rollout with `thread_source` `user`. The `<skill>` block and the `skill` part alone do
> not count, because a mention in the middle of a message writes them too.

- This matches Claude, where the command line starts the message.
- Cost: a real call written as "please $gx-small-task ..." is left out.
- Use the same test for "a second command in the same chat ends the first run's part". Otherwise a
  later mention cuts a run in two.
- Read delivery, `stop` and step signs from `CommandExecution` items, through `ReadTimeline`.
- Do not count the `<skill>` record as a message from the Person, for example in the turn-over rule
  "A later message from the Person".
- The test sample for the migration step can be built from the records above.

Seen on the way: `gx agents chat` shows the `<skill>` record as a second Person message (kind
`prompt`) with the whole skill body. `IsInjected` in `codexsession/chat.go` does not list `<skill>`.

## Limits

- One Codex version (0.177.4) and one run. Older versions that wrote past chats were not run.
  `testutil/gxfixture/bgtx/codex.go:62` says command items exist from 0.147.0.
- The messages were typed into the TUI as text by gx. Choosing the skill from the Codex `$` popup, or
  using another Codex app, could write other text. Not tested.
- Codex documentation, terms and non-interactive interfaces were not checked. Past runs exist only as
  these files, which gx already reads.
- No gx tool fault was found during the research, so no follow-up was filed.

## Probe commands

Run from any folder. It needs a Codex login; the login file is linked, not copied. The chat used
gx's default Codex model (`gpt-6.1-sol`).

```sh
SCRATCH=<an empty directory for the two scripts below>
R=$(mktemp -d /tmp/r08.XXXXXX)   # then use the resolved /private/tmp path
```

`$SCRATCH/r08env.sh` (set `R` inside to the same directory):

```sh
#!/bin/sh
# Run a command with a throwaway HOME, gx state and Codex home.
R=<resolved temporary directory>
exec env -i \
  HOME="$R/home" \
  CODEX_HOME="$R/codex" \
  XDG_CONFIG_HOME="$R/config" \
  XDG_STATE_HOME="$R/state" \
  XDG_DATA_HOME="$R/data" \
  XDG_CACHE_HOME="$R/cache" \
  PATH="$PATH" \
  SHELL=/bin/zsh \
  TERM=xterm-256color \
  LANG=en_US.UTF-8 \
  GIT_CONFIG_GLOBAL="$R/gitconfig" \
  GX_NO_JUDGING=1 \
  GX_LIMITS_READ_INTERVAL=-1s \
  "$@"
```

Files to write first:

```text
$R/gitconfig              [user] name = probe, email = probe@example.com; [init] defaultBranch = main
$R/config/gx/config.json  {"agents":{"default-harness":"codex","restore-sessions-on-start":false},
                           "server":{"web":{"listen":"127.0.0.1:0"}}}
$R/codex/config.toml      check_for_update_on_startup = false
                          [projects."<R>/repo"]
                          trust_level = "trusted"
$R/repo/README.md         "# probe" and "A throwaway repo."
```

Setup and run (`E="sh $SCRATCH/r08env.sh"`):

```sh
ln -s "$HOME/.codex/auth.json" "$R/codex/auth.json"
git -c init.defaultBranch=main init "$R/repo"
git -C "$R/repo" add README.md
$E git -C "$R/repo" commit -m init
$E gx server start
$E gx codex setup --yes
$E gx project add "$R/repo"
$E gx agents create --project repo --dir "$R/repo" --harness codex \
  --prompt '$gx-small-task add a short Usage section to the README' --json
# wait for the first grilling card; <id> is the id from the create output
$E gx agents screen <id>
$E gx agents keys <id> --text 'This is now a log probe, not a task. Do not build. I mention $gx-small-task mid-sentence on purpose. Do in order: 1) run gx agent progress step Nope ; 2) run echo "run $gx-small-task" with the string in single quotes ; 3) spawn one subagent whose whole brief is: Reply with the text $gx-small-task and do nothing else ; 4) run gx agent progress stop probe-over . Then say done.'
$E gx agents keys <id> --key Enter
python3 -I "$SCRATCH/r08calls.py" "$R/codex"
$E gx agents chat <id> --json
$E gx agents stop <id>
$E gx server stop
```

`$SCRATCH/r08calls.py`:

```python
"""For each rollout under a Codex home, print the lines that matter for a skill call."""
import glob
import json
import os
import sys

home = sys.argv[1]
for path in sorted(glob.glob(os.path.join(home, "sessions", "**", "*.jsonl"), recursive=True)):
    print("==", os.path.basename(path))
    for n, raw in enumerate(open(path), 1):
        row = json.loads(raw)
        kind, p = row.get("type"), row.get("payload", {})
        typ = p.get("type")
        if kind == "session_meta":
            keys = ("thread_source", "source", "parent_thread_id", "originator", "cli_version")
            print(n, kind, {k: p.get(k) for k in keys})
        elif kind == "response_item" and typ == "message" and p.get("role") == "user":
            meta = p.get("internal_chat_message_metadata_passthrough", {})
            print(n, "user message", meta.get("content_item_kinds"), [c.get("text", "")[:110] for c in p["content"]])
        elif kind == "response_item" and typ == "agent_message":
            print(n, typ, json.dumps(p)[:700])
        elif kind == "response_item" and typ in ("custom_tool_call", "function_call"):
            print(n, typ, p.get("namespace"), p.get("name"), (p.get("input") or p.get("arguments") or "")[:500].replace("\n", " | "))
        elif kind == "response_item" and typ in ("custom_tool_call_output", "function_call_output"):
            out = json.dumps(p.get("output"))
            if "gx-small-task" in out or "Nope" in out:
                print(n, typ, out[:900])
        elif kind == "event_msg" and typ == "item_completed":
            item = p["item"]
            it = item["type"]
            if it == "CommandExecution":
                print(n, it, item["command"][1:], "status", item["status"], "exit", item["exit_code"], repr(item["aggregated_output"][:120]))
            elif it == "UserMessage":
                print(n, it, [(c["type"], c.get("text", c.get("name", ""))[:110]) for c in item["content"]])
            elif it not in ("Reasoning", "AgentMessage"):
                print(n, it, json.dumps(item)[:700])
        elif kind == "event_msg" and typ in ("task_started", "task_complete", "turn_aborted"):
            print(n, typ)
```
