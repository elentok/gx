# Codex session id and SessionStart hook in a real run

Research for map ticket `gx:small-task-lifecycle/10`. It settles claims C32, C33 and the Codex plan
part of C11. gx code was read at `cc3a2e778`. Codex CLI 0.177.4, plain TUI with `--no-daemon`.
Probes: 2026-12-24, on a throwaway folder and `CODEX_HOME`, model `gpt-6-luna` at low effort (Codex
used medium effort in Plan mode).

## Answers in short

All three facts hold. Every row was seen in a probe.

| Question | Answer |
| --- | --- |
| `CODEX_THREAD_ID` in the shell equals the hook's `session_id` | **Holds**: new chat, `/clear`, `/new`, resume |
| Codex waits for a synchronous `SessionStart` hook before the model request | **Holds** |
| "Yes, clear context and implement" reports `source` `clear` | **Holds** |

## Session id in the shell

The model ran `printenv CODEX_THREAD_ID` in its shell tool. The hook logged the `session_id` of the
payload it read from standard input. Ids are shortened to their last six characters.

| Case | `source` | Hook `session_id` | Shell `CODEX_THREAD_ID` |
| --- | --- | --- | --- |
| New chat (launch) | `startup` | `3e2dce` | `3e2dce` |
| `/clear` | `clear` | `116663` | `116663` |
| `/new` | `startup` | `24c925` | `24c925` |
| `/resume` in the TUI, back to the first chat | `resume` | `3e2dce` | `3e2dce` |
| `codex resume <id> "<prompt>"` | `resume` | `116663` | `116663` |

The full ids were equal in every row.

- **The hook's own environment has no `CODEX_THREAD_ID`.** It was unset in every hook run.
  `gx agent session-start` must take the id from the payload on standard input, never from the env.
- As in research 08, the hook runs at the **next prompt**, not when `/clear` or `/new` is typed.

## The wait for the hook

The hook slept 10 s. A second Codex home pointed a custom model provider at a local fake API, which
logged when each request arrived. Times are Unix seconds, last digits.

| Run | Hook start | Hook end | First request that holds the prompt |
| --- | --- | --- | --- |
| Launch with a prompt (`startup`) | 121.985 | 132.126 | 132.152 |
| `/clear`, then a prompt (`clear`) | 153.321 | 163.322 | 163.334 |

- No request of any kind reached the API before the hook ended. Each turn sent two requests, both
  holding the prompt and both after the hook.
- The runs against the real model agree. In all of them (launch, `/clear`, `/new`, both resumes,
  plan) the first tool call or model message in the rollout came 1.2 to 1.5 s **after** the hook
  ended.
- The fake API runs used HTTP only (`wire_api = "responses"`). The order with the real provider's
  transport was seen from the rollout only, not from the wire.
- The hook timeout was not probed here. See research 09
  (`research/session-start-hook-wait-09`) for the source reading.

## Plan accept with cleared context

`/plan`, one prompt, then "Yes, clear context and implement".

- A new thread started (`b83d35`, the old one was `116663`).
- The hook got `source=clear`, with the new `session_id`.
- The new thread's first prompt waited for the hook too: hook end at 072.792, first model message
  at 074.005.

So under the spec's rule, gx removes the step list here, although the same work goes on. Research 08
already named this gap. A hook cannot tell it apart from `/clear`.

## What gx should do

No change to the design. All three facts that the spec rests on hold on 0.177.4.

- Keep the stored id from `gx agent progress start` (`CODEX_THREAD_ID`) and the compare with the
  event's `session_id`.
- Keep the synchronous hook. Do not add a delay or a poll.
- In `gx agent session-start`, read the id from the payload only.
- Remove the "Real Codex chat, at implementation" line from the spec's Verification section.

## Not confirmed

- Codex with the App Server pilot on: only the plain TUI was probed.
- `CODEX_THREAD_ID` inside a subagent's shell: not probed. This matters only if a subagent ever runs
  `gx agent progress start`.
- `/fork` and `/side` were not checked for the id. The spec keeps the list there.

## Sources

- The probes below.
- `harness/codex.go`, `harness/codexwatch.go`, `cmd/agentsession/agentsession.go` and
  `docs/specs/small-task-lifecycle.md` at `cc3a2e778`.
- The setup builds on `research/telling-clear-apart-08` and `research/session-start-hook-wait-09`.

## Probe commands

No probe was denied. All runs used a private tmux server and an empty folder.

```sh
P=/path/to/an/empty/probe/folder   # must be a real path, not a symlink
mkdir -p "$P/work" "$P/userhome" "$P/home" "$P/fakehome"
ln -s "$HOME/.codex/auth.json" "$P/home/auth.json"   # reuse the login; remove it at the end
```

`$P/home/config.toml` (write the real path in place of `$P`):

```toml
model = "gpt-6-luna"
model_reasoning_effort = "low"

[projects."$P/work"]
trust_level = "trusted"
```

`$P/hook.py`:

```python
"""SessionStart hook: log structural payload fields, then sleep.

hook.py <out.jsonl> <sleep-seconds>
"""
import json
import os
import sys
import time

out, nap = sys.argv[1], float(sys.argv[2])
d = json.load(sys.stdin)


def emit(phase):
    keep = {k: d.get(k) for k in ("hook_event_name", "source", "session_id")}
    tp = d.get("transcript_path")
    keep["rollout"] = os.path.basename(tp)[-42:] if tp else None
    keep["hook_env_thread_id"] = os.environ.get("CODEX_THREAD_ID")
    keep["phase"] = phase
    keep["t"] = round(time.time(), 3)
    with open(out, "a") as f:
        f.write(json.dumps(keep) + "\n")


emit("start")
time.sleep(nap)
emit("end")
```

`$P/codex.sh`:

```sh
#!/bin/sh
# Start a throwaway Codex with a sleeping SessionStart hook and gx's launch flags.
# codex.sh <probe-dir> <codex-home> [codex args...]
P="$1"
H="$2"
shift 2
exec env -i HOME="$P/userhome" PATH="$PATH" USER="$USER" SHELL=/bin/zsh LANG=en_US.UTF-8 TERM=xterm-256color \
  CODEX_HOME="$H" PROBE_KEY=not-a-secret \
  codex "$@" -c check_for_update_on_startup=false --no-daemon --dangerously-bypass-hook-trust \
  -c "hooks.SessionStart=[{hooks=[{type=\"command\",command=\"python3 -I $P/hook.py $P/hooks.jsonl 10\"}]}]"
```

`$P/step.sh`:

```sh
#!/bin/sh
# Type one line into the probe Codex and log the time of Enter.
# step.sh <probe-dir> <text>
tmux -L probe10 send-keys -t x -l "$2"
sleep 1
python3 -I -c 'import json,sys,time; print(json.dumps({"t": round(time.time(),3), "typed": sys.argv[1]}))' "$2" >>"$1/typed.jsonl"
tmux -L probe10 send-keys -t x Enter
```

`$P/timeline.py`:

```python
"""Merge hook log, typed lines and rollout items into one timeline.

timeline.py <probe-dir> <codex-home>
Prints ids, kinds, times and tool output only.
"""
import datetime
import glob
import json
import os
import sys

p, home = sys.argv[1], sys.argv[2]
rows = []


def read(path):
    if not os.path.exists(path):
        return []
    with open(path) as f:
        return [json.loads(x) for x in f]


for d in read(f"{p}/hooks.jsonl"):
    sid = d["session_id"]
    same = "" if d["hook_env_thread_id"] is None else f" hook-env={d['hook_env_thread_id']}"
    rows.append((d["t"], f"HOOK {d['phase']:5} source={d['source']} session_id={sid}{same}"))
for d in read(f"{p}/typed.jsonl"):
    rows.append((d["t"], f"TYPED {d['typed']}"))
for path in glob.glob(f"{home}/sessions/*/*/*/*.jsonl"):
    tid = path[-42:-6]
    for line in open(path):
        d = json.loads(line)
        kind, pl = d.get("type"), d.get("payload") or {}
        sub = pl.get("type", "")
        text = ""
        if kind == "session_meta":
            text = f"meta id={pl.get('id')} session_id={pl.get('session_id')} forked_from={pl.get('forked_from_id')}"
        elif kind == "event_msg" and sub in ("task_started", "task_complete", "user_message"):
            text = sub
        elif kind == "response_item" and sub in ("function_call", "custom_tool_call", "reasoning"):
            text = sub + " " + str(pl.get("arguments") or pl.get("input") or "")[:90].replace("\n", " ")
        elif kind == "response_item" and sub in ("function_call_output", "custom_tool_call_output"):
            text = sub + " " + json.dumps(pl.get("output"))[:200]
        elif kind == "response_item" and sub == "message" and pl.get("role") == "assistant":
            text = "assistant message " + json.dumps(pl.get("content"))[:90]
        else:
            continue
        t = datetime.datetime.fromisoformat(d["timestamp"].replace("Z", "+00:00")).timestamp()
        rows.append((t, f"  rollout {tid[-6:]} {text}"))
rows.sort(key=lambda r: r[0])
for t, text in rows:
    print(f"{t:.3f} {text}")
```

Real-model runs. Wait for each reply before the next line (about 30 s). `ASK` is the one prompt.

```sh
ASK='Run the command: printenv CODEX_THREAD_ID . Then reply done.'
start() { tmux -L probe10 -f /dev/null new-session -d -s x -x 200 -y 50 -c "$P/work" "sh $P/codex.sh $P $1"; }

start "$P/home --approve-for-me"
sh $P/step.sh $P "$ASK"
sh $P/step.sh $P /clear;  sleep 5; sh $P/step.sh $P "$ASK"
sh $P/step.sh $P /new;    sleep 5; sh $P/step.sh $P "$ASK"
sh $P/step.sh $P /resume; sleep 5
tmux -L probe10 send-keys -t x Down Down Enter      # pick the oldest chat
sleep 5; sh $P/step.sh $P "$ASK"
sh $P/step.sh $P /quit;   sleep 4
start "$P/home resume <id-after-clear> --approve-for-me '$ASK'"
sleep 35
sh $P/step.sh $P /plan;   sleep 4
sh $P/step.sh $P "Write the final proposed plan now, one step: print hello. Do not ask questions and do not run commands."
sleep 30
tmux -L probe10 send-keys -t x Down Enter           # "Yes, clear context and implement"
sleep 40
python3 -I $P/timeline.py $P $P/home
tmux -L probe10 kill-server
```

`$P/fakeapi.py`:

```python
"""A local stand-in for the Responses API: log when each request arrives.

fakeapi.py <out.jsonl> <port-file> <marker>
Logs the method, path, time and whether the body holds the marker. It stores no body.
"""
import http.server
import json
import sys
import time

out, port_file, marker = sys.argv[1], sys.argv[2], sys.argv[3]


class Handler(http.server.BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def record(self, body):
        row = {"t": round(time.time(), 3), "method": self.command, "path": self.path.split("?")[0],
               "has_prompt": marker.encode() in body}
        with open(out, "a") as f:
            f.write(json.dumps(row) + "\n")

    def do_GET(self):
        self.record(b"")
        self.send_response(404)
        self.end_headers()

    def do_POST(self):
        body = self.rfile.read(int(self.headers.get("Content-Length", 0)))
        if self.headers.get("Content-Encoding"):
            row = {"t": round(time.time(), 3), "encoding": self.headers["Content-Encoding"]}
            with open(out, "a") as f:
                f.write(json.dumps(row) + "\n")
        self.record(body)
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.end_headers()
        item = {"type": "message", "role": "assistant", "id": "msg_1",
                "content": [{"type": "output_text", "text": "ok"}]}
        usage = {"input_tokens": 1, "input_tokens_details": None, "output_tokens": 1,
                 "output_tokens_details": None, "total_tokens": 2}
        for event in ({"type": "response.created", "response": {"id": "resp_1"}},
                      {"type": "response.output_item.done", "output_index": 0, "item": item},
                      {"type": "response.completed", "response": {"id": "resp_1", "usage": usage}}):
            self.wfile.write(f"event: {event['type']}\ndata: {json.dumps(event)}\n\n".encode())
        self.wfile.flush()


server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
with open(port_file, "w") as f:
    f.write(str(server.server_address[1]))
server.serve_forever()
```

Start it, then write `$P/fakehome/config.toml` with its port:

```sh
python3 -I $P/fakeapi.py $P/requests.jsonl $P/port PROBEMARK &
FAKE=$!
```

```toml
model = "gpt-6-luna"
model_provider = "probe"

[model_providers.probe]
name = "probe"
base_url = "http://127.0.0.1:<port>/v1"
wire_api = "responses"
env_key = "PROBE_KEY"

[projects."$P/work"]
trust_level = "trusted"
```

```sh
start "$P/fakehome 'Reply with ok. PROBEMARK'"
sleep 25
sh $P/step.sh $P /clear; sleep 4; sh $P/step.sh $P "Again ok. PROBEMARK"
sleep 25
# compare $P/requests.jsonl with $P/hooks.jsonl
tmux -L probe10 kill-server
kill "$FAKE"
unlink "$P/home/auth.json"
```
