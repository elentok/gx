# Codex App Server hook facts in a real run

Research for map ticket `gx:small-task-lifecycle/11`. It settles claims C10, C11, C32, C33 and C34
for chats with the App Server pilot on. gx code was read at `1084fa355`. Codex CLI 0.177.4. Probes:
2026-12-24, on a throwaway folder and `CODEX_HOME`, model `gpt-6-luna`.

## Answers in short

All five facts hold in an App Server chat. Every row was seen in a probe.

| Question | Answer |
| --- | --- |
| `SessionStart` runs, with the same `source` values as a plain chat | **Holds** |
| Compaction keeps the conversation id (C10) | **Holds**, manual and automatic |
| When the event is sent (C11) | **Holds**: at the next turn that starts |
| Shell `CODEX_THREAD_ID` equals the hook's `session_id` (C32) | **Holds** |
| Codex waits for a synchronous hook before the model request (C33) | **Holds** |
| The hook's own environment has `CODEX_THREAD_ID` (C34) | **No**, it is unset, as in a plain chat |

## How the probe ran

- The chat ran in gx's own holder (`holder.RunHarnessHolder`, `CodexAppServer: true`), built from the
  repo. The arguments came from `harness.CodexArgs` and `Launch`, as
  `server/sessions/sessions.go` makes them for a plain web chat.
- `ps` showed the two processes gx makes: `codex <config> app-server --listen unix://…/app.sock` and
  `codex --remote unix://…/app.sock <config>`.
- Changed on purpose: the hook commands. `SessionStart` logged, saved the payload as gx's command
  does, then slept 10 s. The `PreToolUse` guard was `true`.
- No gx server ran. Text was typed through the holder socket, then Enter.

## The hook, event by event

| What happened | New id | `source` | When the hook ran |
| --- | --- | --- | --- |
| Chat launch | first id | `startup` | first prompt |
| `/clear` | yes | `clear` | next prompt |
| `/new` | yes | `startup` | next prompt |
| Agents view, `n` (new task) | yes | `startup` | next prompt |
| Plan, "Yes, clear context and implement" | yes | `clear` | at once: the choice starts a turn |
| `/compact` | no | `compact` | next prompt |
| Automatic compaction | no | `compact` | in the same turn, before the next model request |
| `/fork` | yes | `fork` | next prompt |
| `/side` with a prompt | yes (side thread) | `fork` | at once: the prompt starts a turn |
| `/resume`, with gx's own App Server client | old id | `resume` | next prompt |

- The rules in the spec's table fit every row. No App Server case needs a new rule.
- The id stayed the same over one `/compact` and three automatic compactions
  (`model_auto_compact_token_limit = 2000`).
- The short helper threads Codex starts after a first message are ephemeral. They ran no hook.

### A thread that stays loaded runs no hook

In the first chat the probe's observer stayed subscribed to every earlier thread. There, `/resume`
back to the first thread ran **no hook at all**, and gx's saved file kept the side chat's id. With
gx's own client (`codexapp.Reconnect`, which closes the old connection when the id changes), the
same steps ran `source=resume`.

So gx must not keep a subscription to a thread the chat has left. It does not today
(`server/sessions/sessionwatch.go`, `stopCodex` before the new watch). The list rules are not
affected either way, because resume keeps the list.

## Session id in the shell

The model ran `printenv CODEX_THREAD_ID`. It was equal to the hook's `session_id` for the launch,
`/clear`, `/new`, `/compact`, automatic compaction and `/fork`.

- Not checked in the shell: after plan clear-context, in a side chat, in an agents-view task, and
  after a `/resume` that ran a hook.
- The hook's own environment had no `CODEX_THREAD_ID` in any run. `gx agent session-start` must take
  the id from the payload.

## The wait for the hook

The hook slept 10 s. A second Codex home used a local fake API that logged each request. Times are
Unix seconds, last digits.

| Run | Hook start | Hook end | First request with the prompt |
| --- | --- | --- | --- |
| First prompt (`startup`) | 314.995 | 324.996 | 325.020 |
| `/clear`, then a prompt | 342.587 | 352.588 | 352.609 |

No request reached the fake API before the hook ended. In the real-model runs the first model output
also came after the hook ended, after plan clear-context and after automatic compaction too.

## What can be reached in such a chat

The web chat box types into the Codex TUI (`server/sessions/prompt/keys.go:149`). The web terminal
view attaches to the same terminal (`server/sessions/webattach/attach.go:108`). So a slash command
reaches Codex from both. This part is from the code: no browser ran.

- Seen working in the App Server chat: `/clear`, `/new`, `/compact`, `/fork`, `/side`, `/resume`,
  `/plan` with "clear context", and the agents view (`←` on an empty prompt), with `n` for a new task.
- The agents view also lists Fork and Resume keys. These were not tried.
- A resume of an exited chat in gx, and a model switch, turn the pilot off
  (`sessions.go:348`). From then on research 10 applies.

## How gx learns about each

The hook is the only signal that carries `source`. App Server notifications cannot replace it.

| Event | What App Server sends | To whom |
| --- | --- | --- |
| `/clear`, `/new`, plan clear-context, new task | `thread/started` at once, not ephemeral, no parent | every connection |
| `/fork` | `thread/started` with `forkedFromId` | every connection |
| `/side` | `thread/started`, ephemeral, with `forkedFromId` | every connection |
| Compaction | `item/started` and `item/completed` of `contextCompaction` | subscribers only |
| `/resume` | `thread/status/changed`, `thread/goal/cleared` | every connection |
| A hook run | `hook/started`, `hook/completed`, with no `source` | subscribers only |

- `thread/started` looks the same for `/clear`, `/new`, plan clear-context and a new task.
- The schema has `thread/compacted`, but none arrived.
- gx subscribes to a new thread only after the hook has saved its id, so it can miss that thread's
  `hook/started`.

## What gx should do

No change to the design for these facts.

- Keep the hook as the one signal for removing the list, in both chat kinds.
- Keep gx's App Server client as it is: one subscription, to the current thread.
- Keep the spec line "The Codex rules cover chats with the App Server pilot on as well as off".

One difference from a plain chat was seen, outside this design. `thread/resume` of a side thread
fails with `no rollout found`. `codexapp.Reconnect` retries on any error, so while gx holds the side
id it has no turn id, and the web Interrupt cannot work. The retry is read from the code; the error
was seen. It is the pilot's form of gx:follow-ups/2554.

## Not confirmed

- Whether other ways back to a thread (agents view "Open", `/subagents`) run a hook.
- The web page itself: the chat box and terminal view were read, not driven.
- Editing an earlier prompt (Esc Esc) in an App Server chat.
- A real gx server in the loop. Its App Server client was run alone.

## Sources

- The probes below.
- `nativerunner/holder/codexapp.go`, `nativerunner/holder/holder.go`, `harness/codex.go`,
  `server/sessions/sessions.go`, `server/sessions/sessionwatch.go`,
  `server/sessions/codexapp/client.go`, `server/sessions/codexappwatch.go`,
  `server/sessions/prompt/keys.go`, `server/sessions/webattach/attach.go` and
  `docs/specs/small-task-lifecycle.md` at `1084fa355`.
- Protocol types from `codex app-server generate-ts --experimental` of the installed 0.177.4.
- The setup builds on `research/codex-hook-facts-10`.

## Probe commands

No probe was denied.

```sh
P=/path/to/an/empty/probe/folder   # a real path, not a symlink; keep it short for unix sockets
R=/path/to/a/gx/worktree           # at 1084fa355
mkdir -p "$P/work" "$P/userhome" "$P/home" "$P/fakehome" "$P/a" "$P/b" "$P/c" "$P/d" "$R/probe11tmp"
ln -s "$HOME/.codex/auth.json" "$P/home/auth.json"   # reuse the login; remove it at the end
# save main.go below as $R/probe11tmp/main.go (never commit it)
go -C "$R" build -o "$P/probe" ./probe11tmp
```

`$P/home/config.toml` (write the real path in place of `$P`):

```toml
model = "gpt-6-luna"
model_reasoning_effort = "low"

[projects."$P/work"]
trust_level = "trusted"
```

`main.go`. The `follow` observer is the one that kept old subscriptions; `gx` runs gx's own client.

```go
// Command probe11tmp drives a real Codex App Server chat through gx's own holder.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/server/sessions/codexapp"
	"golang.org/x/net/websocket"
)

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func main() {
	a := os.Args[1:]
	switch a[0] {
	case "start":
		start(a[1], a[2], a[3])
	case "hold":
		must(holder.RunHarnessHolder(a[1], agentrunner.Kind(harness.Codex), holder.HolderOptions{
			Cols: 200, Rows: 50, SessionID: os.Getenv("PROBE_UUID"), GXSession: "probe11",
			CodexAppServer: os.Getenv("PROBE_PLAIN") == "",
		}, a[2:]))
	case "screen":
		rows, _, err := client(a[1]).Screen(0)
		must(err)
		fmt.Println(strings.TrimRight(strings.Join(rows, "\n"), "\n "))
	case "type":
		c := client(a[1])
		must(c.TypeText(a[2]))
		time.Sleep(time.Second)
		logLine(filepath.Join(a[1], "typed.jsonl"), map[string]any{"t": now(), "typed": a[2]})
		must(c.SendKeys("\r"))
	case "key":
		keys := map[string]string{"enter": "\r", "up": "\x1b[A", "down": "\x1b[B", "left": "\x1b[D", "esc": "\x1b", "ctrlc": "\x03"}
		logLine(filepath.Join(a[1], "typed.jsonl"), map[string]any{"t": now(), "key": a[2]})
		must(client(a[1]).SendKeys(keys[a[2]]))
	case "stop":
		must(client(a[1]).Stop())
	case "observe":
		observe(a[1], a[2], a[3])
	}
}

func client(dir string) *holder.HolderClient {
	c, err := holder.DialHolder(dir)
	must(err)
	return c
}

func now() float64 { return float64(time.Now().UnixMilli()) / 1000 }

func logLine(path string, v any) {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	must(err)
	defer f.Close()
	must(json.NewEncoder(f).Encode(v))
}

// start builds the launch the way server/sessions startSessionHolderAs does for
// a plain web chat with the pilot on. Only the hook commands are swapped.
func start(probe, dir, codexHome string) {
	uuid, err := nativerunner.NewUUID()
	must(err)
	work := filepath.Join(probe, "work")
	env := append([]string{}, harness.CodexSessionEnv(dir)...)
	hooks := &harness.CodexHookCommands{
		Session:       "python3 -I " + probe + "/hook.py " + probe + "/hooks.jsonl 10",
		GuardBash:     "true",
		GuardQuestion: "true",
	}
	args := harness.CodexArgs(harness.CodexArgsInput{
		Model: "gpt-6-luna", Effort: "low", QuestionTool: true, Hooks: hooks,
		WritableRoots: harness.CodexWritableRoots(work),
	})
	h, err := harness.Lookup(agentrunner.Kind(harness.Codex))
	must(err)
	launch := h.Launch(harness.LaunchOptions{SessionID: uuid, Args: args, Env: env, Cwd: work, FilesOnly: true})
	argv := append([]string{"hold", dir, launch.Name}, launch.Args...)
	self, err := os.Executable()
	must(err)
	cmd := exec.Command(self, argv...)
	cmd.Dir = work
	cmd.Env = append(launch.Env, "PROBE_UUID="+uuid, "CODEX_HOME="+codexHome)
	errFile, err := os.Create(filepath.Join(dir, "holder-stderr.log"))
	must(err)
	cmd.Stdout, cmd.Stderr = errFile, errFile
	must(nativerunner.StartDetached(cmd))
	fmt.Println("holder pid", cmd.Process.Pid)
}

type msg struct {
	ID     json.RawMessage `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
	Params json.RawMessage `json:"params,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  json.RawMessage `json:"error,omitempty"`
}

// observe: "passive" never subscribes; "follow" calls thread/resume on each new
// id on one connection; "gx" runs gx's own client, replaced on each new id.
func observe(dir, out, mode string) {
	sessionFile := filepath.Join(dir, harness.CodexSessionFile)
	if mode == "gx" {
		current, stop := "", context.CancelFunc(func() {})
		for range time.Tick(100 * time.Millisecond) {
			if _, err := os.Stat(filepath.Join(dir, holder.ExitCodeFile)); err == nil {
				stop()
				return
			}
			id := harness.ReadCodexSessionID(dir)
			if id == "" || id == current {
				continue
			}
			stop()
			current = id
			ctx, cancel := context.WithCancel(context.Background())
			stop = cancel
			logLine(out, map[string]any{"t": now(), "sent": "gx-watch", "thread": id})
			last := ""
			go codexapp.Reconnect(ctx, holder.CodexAppSocket(dir), id, func(turn string) {
				logLine(out, map[string]any{"t": now(), "sent": "gx-turn", "thread": id, "turn": turn})
			}, func(err error) {
				if err.Error() != last {
					last = err.Error()
					logLine(out, map[string]any{"t": now(), "sent": "gx-watch-error", "thread": id, "error": last})
				}
			})
		}
	}
	for {
		conn, err := (&net.Dialer{}).DialContext(context.Background(), "unix", holder.CodexAppSocket(dir))
		if err != nil {
			time.Sleep(200 * time.Millisecond)
			continue
		}
		cfg, err := websocket.NewConfig("ws://localhost/", "http://localhost")
		must(err)
		ws, err := websocket.NewClient(cfg, conn)
		must(err)
		must(websocket.JSON.Send(ws, msg{ID: json.RawMessage("1"), Method: "initialize", Params: json.RawMessage(`{"clientInfo":{"name":"gx","version":"1"}}`)}))
		must(websocket.JSON.Send(ws, msg{Method: "initialized"}))
		current, next := "", 1
		incoming := make(chan msg)
		go func() {
			defer close(incoming)
			for {
				var m msg
				if websocket.JSON.Receive(ws, &m) != nil {
					return
				}
				incoming <- m
			}
		}()
		tick := time.NewTicker(100 * time.Millisecond)
	read:
		for {
			select {
			case m, ok := <-incoming:
				if !ok {
					break read
				}
				record(out, m)
			case <-tick.C:
				id := harness.ReadCodexSessionID(dir)
				if _, err := os.Stat(sessionFile); err != nil || mode != "follow" || id == "" || id == current {
					continue
				}
				current, next = id, next+1
				p, err := json.Marshal(map[string]any{"threadId": id, "excludeTurns": true})
				must(err)
				logLine(out, map[string]any{"t": now(), "sent": "thread/resume", "thread": id})
				must(websocket.JSON.Send(ws, msg{ID: json.RawMessage(fmt.Sprint(next)), Method: "thread/resume", Params: p}))
			}
		}
		tick.Stop()
		logLine(out, map[string]any{"t": now(), "closed": true})
		return
	}
}

// record keeps method names, ids and hook fields only.
func record(out string, m msg) {
	row := map[string]any{"t": now()}
	if m.Method == "" {
		row["reply"] = string(m.ID)
		if m.Error != nil {
			row["error"] = string(m.Error)
		}
		logLine(out, row)
		return
	}
	if strings.Contains(m.Method, "delta") || strings.Contains(m.Method, "Delta") {
		return
	}
	row["method"] = m.Method
	var p struct {
		ThreadID string `json:"threadId"`
		Turn     struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"turn"`
		Thread struct {
			ID         string          `json:"id"`
			ForkedFrom string          `json:"forkedFromId"`
			Source     json.RawMessage `json:"source"`
			Ephemeral  bool            `json:"ephemeral"`
		} `json:"thread"`
		Item struct {
			Type string `json:"type"`
		} `json:"item"`
		Run struct {
			EventName string `json:"eventName"`
			Status    string `json:"status"`
		} `json:"run"`
	}
	_ = json.Unmarshal(m.Params, &p)
	if p.ThreadID != "" {
		row["thread"] = p.ThreadID
	}
	if p.Turn.ID != "" {
		row["turn"] = p.Turn.ID
		row["turnStatus"] = p.Turn.Status
	}
	if p.Thread.ID != "" {
		row["thread"] = p.Thread.ID
		row["forkedFrom"] = p.Thread.ForkedFrom
		row["source"] = string(p.Thread.Source)
		row["ephemeral"] = p.Thread.Ephemeral
	}
	if p.Item.Type != "" {
		row["item"] = p.Item.Type
	}
	if p.Run.EventName != "" {
		row["hook"] = p.Run.EventName + " " + p.Run.Status
	}
	logLine(out, row)
}
```

`$P/hook.py`:

```python
"""SessionStart hook: save the payload as gx does, log structural fields, sleep.

hook.py <out.jsonl> <sleep-seconds>
"""
import json
import os
import sys
import time

out, nap = sys.argv[1], float(sys.argv[2])
raw = sys.stdin.read()
d = json.loads(raw)

target = os.environ.get("GX_CODEX_SESSION_FILE")
if target:
    with open(target + ".tmp", "w") as f:
        f.write(raw)
    os.replace(target + ".tmp", target)


def emit(phase):
    keep = {k: d.get(k) for k in ("hook_event_name", "source", "session_id")}
    tp = d.get("transcript_path")
    keep["rollout"] = os.path.basename(tp)[-42:] if tp else None
    keep["hook_env_thread_id"] = os.environ.get("CODEX_THREAD_ID")
    keep["has_session_file_env"] = bool(target)
    keep["phase"] = phase
    keep["t"] = round(time.time(), 3)
    with open(out, "a") as f:
        f.write(json.dumps(keep) + "\n")


emit("start")
time.sleep(nap)
emit("end")
```

`$P/run.sh` (write the real path in place of `$P`):

```sh
#!/bin/sh
# Run the probe driver with an environment that cannot reach the real gx or Codex homes.
P=$P
exec env -i HOME="$P/userhome" PATH="$PATH" USER="$USER" SHELL=/bin/zsh LANG=en_US.UTF-8 TERM=xterm-256color \
  XDG_CONFIG_HOME="$P/userhome/config" XDG_DATA_HOME="$P/userhome/data" XDG_STATE_HOME="$P/userhome/state" \
  CODEX_HOME="$P/home" PROBE_KEY=not-a-secret PROBE_PLAIN="$PROBE_PLAIN" \
  "$P/probe" "$@"
```

`$P/timeline.py`:

```python
"""Merge hook log, typed lines, observer logs and rollout items into one timeline.

timeline.py <probe-dir> <codex-home> <chat-dir> [since-unix-seconds]
"""
import datetime
import glob
import json
import os
import sys

p, home, chat = sys.argv[1], sys.argv[2], sys.argv[3]
since = float(sys.argv[4]) if len(sys.argv) > 4 else 0
rows = []


def read(path):
    if not os.path.exists(path):
        return []
    with open(path) as f:
        return [json.loads(x) for x in f]


def short(value):
    return value[-6:] if value else value


for d in read(f"{p}/hooks.jsonl"):
    env = "" if d["hook_env_thread_id"] is None else f" hook-env={short(d['hook_env_thread_id'])}"
    rows.append((d["t"], f"HOOK {d['phase']:5} source={d['source']} session_id={short(d['session_id'])}{env}"))
for d in read(f"{chat}/typed.jsonl"):
    rows.append((d["t"], f"TYPED {d.get('typed') or d.get('key')}"))
for name in ("follow", "passive"):
    for d in read(f"{p}/{name}.jsonl"):
        what = d.get("method") or d.get("sent") or ("closed" if d.get("closed") else "reply " + str(d.get("reply")))
        if what in ("thread/tokenUsage/updated", "account/rateLimits/updated", "skills/changed"):
            continue
        extra = " ".join(
            f"{k}={short(v) if k in ('thread', 'turn', 'forkedFrom') else v}"
            for k, v in d.items() if k not in ("t", "method", "sent", "reply", "closed") and v not in ("", None)
        )
        rows.append((d["t"], f"  {name:7} {what} {extra}"))
for path in glob.glob(f"{home}/sessions/*/*/*/*.jsonl"):
    tid = path[-42:-6]
    for line in open(path):
        d = json.loads(line)
        kind, pl = d.get("type"), d.get("payload") or {}
        sub = pl.get("type", "")
        if kind == "session_meta":
            text = f"meta id={short(pl.get('id'))} forked_from={short(pl.get('forked_from_id'))}"
        elif kind == "compacted":
            text = "compacted"
        elif kind == "event_msg" and sub in ("task_started", "task_complete", "context_compacted"):
            text = sub
        elif kind == "response_item" and sub in ("function_call", "custom_tool_call"):
            text = sub + " " + str(pl.get("arguments") or pl.get("input") or "")[:90].replace("\n", " ")
        elif kind == "response_item" and sub in ("function_call_output", "custom_tool_call_output"):
            text = sub + " " + json.dumps(pl.get("output"))[:200]
        elif kind == "response_item" and sub == "message" and pl.get("role") == "assistant":
            text = "assistant message " + json.dumps(pl.get("content"))[:90]
        else:
            continue
        t = datetime.datetime.fromisoformat(d["timestamp"].replace("Z", "+00:00")).timestamp()
        rows.append((t, f"  rollout {short(tid)} {text}"))
rows.sort(key=lambda r: r[0])
for t, text in rows:
    if t >= since:
        print(f"{t:.3f} {text}")
```

Chat `a`, real model. Run the two observers in the background. Wait for each reply before the next
line (about 30 s; the hook alone takes 10 s).

```sh
ASK='Run the command: printenv CODEX_THREAD_ID . Then reply done.'
run() { sh "$P/run.sh" "$@"; }
run start "$P" "$P/a" "$P/home"
run observe "$P/a" "$P/follow.jsonl" follow &
run observe "$P/a" "$P/passive.jsonl" passive &
run type "$P/a" "$ASK"
for c in /clear /new /compact /fork; do run type "$P/a" "$c"; sleep 30; run type "$P/a" "$ASK"; sleep 40; done
run type "$P/a" "/side Reply with the single word ok"; sleep 30
run key "$P/a" ctrlc; sleep 5
run type "$P/a" /resume; sleep 6                     # pick the oldest chat
run key "$P/a" down; run key "$P/a" down; run key "$P/a" down; run key "$P/a" enter; sleep 6
run type "$P/a" "$ASK"; sleep 30
run type "$P/a" /plan; sleep 4
run type "$P/a" "Write the final proposed plan now, one step: print hello. Do not ask questions and do not run commands."
sleep 30
run key "$P/a" down; run key "$P/a" enter; sleep 40  # "Yes, clear context and implement"
run key "$P/a" left; sleep 4                         # agents view
run type "$P/a" "?"; run key "$P/a" esc              # its key list
run type "$P/a" n; sleep 4
run type "$P/a" "Reply with the single word ok"; sleep 25
python3 -I "$P/timeline.py" "$P" "$P/home" "$P/a"
run stop "$P/a"
```

Chat `b`, automatic compaction. Add `model_auto_compact_token_limit = 2000` to the top of
`$P/home/config.toml` first.

```sh
run start "$P" "$P/b" "$P/home"; sleep 8
run type "$P/b" "$ASK"; sleep 45
run type "$P/b" "$ASK"; sleep 45
python3 -I "$P/timeline.py" "$P" "$P/home" "$P/b"
run stop "$P/b"
```

`$P/fakeapi.py`:

```python
"""A local stand-in for the Responses API: log when each request arrives.

fakeapi.py <out.jsonl> <port-file> <marker>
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
               "encoding": self.headers.get("Content-Encoding"), "has_prompt": marker.encode() in body}
        with open(out, "a") as f:
            f.write(json.dumps(row) + "\n")

    def do_GET(self):
        self.record(b"")
        self.send_response(404)
        self.end_headers()

    def do_POST(self):
        body = self.rfile.read(int(self.headers.get("Content-Length", 0)))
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

Start it in the background, then write `$P/fakehome/config.toml` with its port:

```sh
python3 -I "$P/fakeapi.py" "$P/requests.jsonl" "$P/port" PROBEMARK &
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

`$P/resume-seq.sh` (write the real path in place of `$P`):

```sh
#!/bin/sh
# prompt, /clear, prompt, /resume the older thread, prompt. Uses the fake API home.
P=$P
D="$P/$1"
run() { sh "$P/run.sh" "$@"; }
run start "$P" "$D" "$P/fakehome"
sleep 10
run type "$D" "Reply with ok. PROBEMARK"
sleep 18
run type "$D" /clear
sleep 5
run type "$D" "Again ok. PROBEMARK"
sleep 18
run type "$D" /resume
sleep 5
run screen "$D"
run key "$D" down
sleep 1
run key "$D" enter
sleep 6
run type "$D" "Third ok. PROBEMARK"
sleep 18
python3 -I "$P/timeline.py" "$P" "$P/fakehome" "$D"
```

Chat `c` ran the same steps with no observer (it gave the wait times). Chat `d` ran them with gx's
own client.

```sh
sh "$P/resume-seq.sh" c; run stop "$P/c"
run observe "$P/d" "$P/follow.jsonl" gx &
run observe "$P/d" "$P/passive.jsonl" passive &
sh "$P/resume-seq.sh" d; run stop "$P/d"
kill "$FAKE"
unlink "$P/home/auth.json"
rm -r "$R/probe11tmp"
```
