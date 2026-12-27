# Does a removed chat keep its spend in Stats

Ticket `gx:cleanup-ui/12`. Code read and run at `936626f9c`, on 2026-12-27. All runs used fixture servers with fake Claude and Codex; no real transcript or state folder was touched.

## Answer

**Yes. Removing a chat drops no spend from Stats.** Every Stats total, chart and table read the same before removal, after removal and after a server restart. This holds for both harnesses whose spend Stats shows: Claude and Codex.

One thing does change, only if `spend.db` itself is later lost and rebuilt: the dollar totals come back in full, but some spend of a removed chat moves to another project or group. No gx code deletes `spend.db`.

## Measured numbers

Removed in one call (`gx agents remove <ids> --yes`, which runs `RemoveTarget`, then `RemoveSession`): one plain Claude chat ($0.63), one plain Codex chat ($1.20) and one Claude Design chat ($2.70). The usage was made up and appended to the fixture's transcripts.

| Read (all projects unless said)                    | Before | After removal | After restart | After `spend.db` rebuild                |
| -------------------------------------------------- | ------ | ------------- | ------------- | --------------------------------------- |
| Spend page, Claude total (date range)              | $4.68  | $4.68         | $4.68         | $4.68                                   |
| Spend page, Codex total (date range)               | $1.20  | $1.20         | $1.20         | $1.20                                   |
| Spend page, session rows (4 Claude, 1 Codex)       | all 5  | all 5         | all 5         | all 5; Codex row moves `Chat` → `Other` |
| Tokens / Spend (est.) cards                        | $5.88  | $5.88         | $5.88         | $5.88                                   |
| Same, `Chat` group                                 | $2.28  | $2.28         | $2.28         | $1.08 (the Codex $1.20 is now `Other`)  |
| Same, project `demo`                               | $5.43  | $5.43         | $5.43         | $4.80, plus $0.63 "unassigned"          |
| Claude Agent groups card                           | $4.68  | $4.68         | $4.68         | $4.68                                   |
| Same, project `demo`                               | $4.23  | $4.23         | $4.23         | $3.60                                   |
| `cost` block of `GET /v1/stats` (web never draws it) | $5.88  | $5.88         | $5.88         | $5.88                                   |

The other project (`side`, one chat that was kept) read $0.45 in all four columns.

The removed chats' session rows also kept their names (for example `demo-1`), because the name comes from the conversation record, which removal does not delete.

A second run tested usage that gx had not collected yet: a response was appended and the chat removed at once. The response was still counted afterwards (+$0.45 in the Tokens / Spend cards, the Claude Agent groups card and the Spend page). Only the `cost` block missed it.

## Which totals read what

| Stats part                                              | Source                                             | Touched by removal |
| ------------------------------------------------------- | -------------------------------------------------- | ------------------ |
| Tokens and Spend (est.) cards (`tokens_spend`)          | `<state dir>/spend.db`                             | No                 |
| Claude Agent groups card (`claude_usage`)               | `spend.db`                                         | No                 |
| Spend page: limit windows, date ranges, session rows    | `spend.db` (limit lines from usage readings)       | No                 |
| `cost` block (in the API only)                          | `<state dir>/token-ledger.json`                    | No                 |
| Design stats cost                                       | epic frontmatter in the ticket store (ADR 0041)    | No                 |
| Claude spend limit and limit burn cards                 | account usage samples, not sessions                | No                 |

The last three rows of this table rest on the code; the fixture had no data for Design stats or the limit cards. The limit windows of the Spend page were empty too, but they read the same `spend.db` as the date ranges.

The only harnesses in these reads are Claude and Codex (`tokenSpendHarnesses` in `server/stats/statstokenspend.go`; `HarnessClaude` and `HarnessCodex` in `spendstore/store.go`).

## Why removal drops nothing

- `RemoveSession` deletes the session's folder under `<data dir>/sessions/<id>` and nothing else of note (`server/sessions/sessions.go`). Its hooks forget prompts, web attaches, workspace membership and the star (`server/server.go`). None of them touches a spend file or a transcript.
- A poll copies each response from the harness transcripts into `spend.db`, one row per response or request (`server/limits/tokenpoll.go`, `migrations/claudecollect.go`, `spendcollect/codex.go`). The poll reads every transcript under `~/.claude/projects` and the Codex home, not only those of live sessions.
- The transcripts stay on disk after removal (checked in the fixture for Claude and Codex).
- `spendstore` has no delete statement, and no other code deletes rows from it. A response's project and group are set when it is first stored and kept on later reads (`Upsert`).

## What could drop or move it later

- **Restart:** nothing changed (measured).
- **Pruning:** gx prunes neither `spend.db` nor the token ledger (code).
- **Lost or deleted `spend.db`:** gx rebuilds it from the transcripts. Totals come back, but a removed chat has lost its `meta.json`, which changes attribution:
  - A plain Claude chat loses its **project** (measured). `Attribute` in `migrations/ledgerattr.go` takes the project of a ticket-less chat only from the session's `meta.json`.
  - A Codex chat's group goes from `Chat` to `Other` (measured). Its project survived because its folder is inside the project's checkout (`CheckoutProjects`); outside a checkout it would be lost too (code, not run). A kept but Exited Codex chat should also turn `Other`, because only the live poll names `Chat` (code, not run). So this is not only about removal.
  - The Design chat kept project and group, from its conversation record and ticket (measured).
- **Rebuild after the harness's transcript is gone** (deleted by the person or by the harness): that spend cannot be recomputed (code, not run). This does not depend on removing the chat in gx.
- **A chat removed before its first response was ever collected** (the poll runs every 30s by default) would get the rebuild attribution above (code, not run).
- **The `cost` block** records only what the poll sees while a session is live, so usage in the last poll interval before a stop or removal never reaches it (measured). The web page does not draw this block.

## Limits of this research

- Fake harnesses and made-up usage. The fake's first transcript line names no `cwd`; the probe script adds one under the fixture's `HOME`, as real Claude records it. Without it gx stores the chat as `Other` instead of `Chat`.
- Not run: the "Remove exited" bulk call. It goes through the same `RemoveSession`.
- In a run without that added `cwd`, a kept Claude chat stored as `Other` turned `Chat` after other sessions were removed. `RewriteCodexGroups` also rewrites live Claude roots that it finds stored as `Other`. Dollars did not change.

## Probe commands

Run from a gx checkout at `936626f9c`. `$WORK` is any empty scratch folder; save the two scripts below in it. `$ROOT` is the fixture root (the parent of `$HOME` in the env file, under `/private/tmp/gxf…`). `$PID` is `$GXF_PID`.

Start the fixture in a background shell (the `workspaces` scenario allows a server restart):

```sh
go build -o "$WORK/bin/fakecodex" ./testutil/agentfake/cmd/fakecodex
scripts/proc-cap go run ./testutil/gxfixture --env --fakecodex "$WORK/bin/fakecodex" workspaces > "$WORK/fx.env"
```

Add a Codex chat and find the chat ids:

```sh
source "$WORK/fx.env"
"$GXF_GX" agents create --project demo --harness codex --dir "$GXF_REPO" --prompt hello
"$GXF_GX" agents list
```

Pick the plain `demo` chat named `Claude Code` (`$CHAT`), the new Codex chat (`$CODEX`), the `ws-design` chat (`$DESIGN`), the `side` chat (`$SIDE`) and the `demo` chat of the one-offs fix agent (`$FIX`). Then wait 40s, append, wait 40s, append, wait 45s:

```sh
python3 -I "$WORK/append_usage.py" "$ROOT" r1 $CHAT=70 $CODEX=200 $DESIGN=300 $SIDE=50 $FIX=100
python3 -I "$WORK/append_usage.py" "$ROOT" r2 $CHAT=70 $CODEX=200 $DESIGN=300 $SIDE=50 $FIX=100
python3 -I "$WORK/snap.py" "$ROOT" side > "$WORK/before.txt"
```

Remove, wait 40s, read; restart, wait 45s, read; delete the fixture's `spend.db`, restart, wait 50s, read:

```sh
"$GXF_GX" agents remove $CHAT $CODEX $DESIGN --yes
python3 -I "$WORK/snap.py" "$ROOT" side > "$WORK/after.txt"
"$ROOT/migrate/server" kill
"$ROOT/migrate/server" start
python3 -I "$WORK/snap.py" "$ROOT" side > "$WORK/restart.txt"
"$ROOT/migrate/server" kill
rm "$ROOT/state/gx/spend.db"
"$ROOT/migrate/server" start
python3 -I "$WORK/snap.py" "$ROOT" side > "$WORK/rebuild.txt"
go run ./testutil/gxfixture stop $PID
```

Check that the server only read the fixture's transcripts (must print 0):

```sh
sqlite3 "$ROOT/state/gx/spend.db" "select count(*) from progress where path not like '$ROOT/home/%'"
```

The late-usage run used the `agents` scenario with the same steps, then, with no wait in between:

```sh
python3 -I "$WORK/append_usage.py" "$ROOT" r3 $CHAT=100 && "$GXF_GX" agents remove $CHAT $CODEX $DESIGN --yes
```

`append_usage.py`:

```python
"""Append priced usage to chosen chats' transcripts inside a fixture root only.

usage: append_usage.py ROOT TAG CHAT=SIZE...   (CHAT is a gx session id)
SIZE is input tokens in thousands; output is a tenth of it.
"""
import datetime
import glob
import json
import os
import sys

root, tag = os.path.realpath(sys.argv[1]), sys.argv[2]
assert root.startswith("/private/tmp/gxf"), "refusing: not a fixture root"


def now():
    return datetime.datetime.now(datetime.timezone.utc).isoformat().replace("+00:00", "Z")


def inside(path):
    assert os.path.realpath(path).startswith(root + "/"), "refusing: " + path
    return path


for arg in sys.argv[3:]:
    chat, size = arg.split("=")
    inp = int(size) * 1000
    out = inp // 10
    with open(f"{root}/data/gx/sessions/{chat}/meta.json") as f:
        meta = json.load(f)
    conv = meta["conversation_id"]
    if meta["harness"] == "codex":
        (path,) = glob.glob(f"{root}/home/.codex/sessions/*/*/*/rollout-*{conv}.jsonl")
        # total_token_usage is cumulative in every field.
        seen_in = seen_out = 0
        with open(path) as f:
            for line in f:
                p = json.loads(line).get("payload", {})
                if p.get("type") == "token_count" and p.get("info"):
                    t = p["info"]["total_token_usage"]
                    seen_in, seen_out = t["input_tokens"], t["output_tokens"]
        use = lambda i, o: {"input_tokens": i, "cached_input_tokens": 0, "output_tokens": o, "total_tokens": i + o}
        lines = [
            {"type": "turn_context", "timestamp": now(), "payload": {"model": "gpt-6-sol"}},
            {"type": "event_msg", "timestamp": now(), "payload": {"type": "token_count", "info": {
                "total_token_usage": use(seen_in + inp, seen_out + out), "last_token_usage": use(inp, out)}}},
        ]
    else:
        (path,) = glob.glob(f"{root}/home/.claude/projects/*/{conv}.jsonl")
        # The fake's opening names no cwd. Real claude does, and gx groups a root
        # as Chat only when its opening ran under HOME.
        with open(inside(path)) as f:
            first, *rest = f.read().splitlines(keepends=True)
        opening = json.loads(first)
        if "cwd" not in opening:
            opening["cwd"] = f"{root}/home/dev/{meta['project']}"
            opening["entrypoint"] = "cli"
            with open(path, "w") as f:
                f.write(json.dumps(opening) + "\n" + "".join(rest))
        lines = [{
            "type": "assistant", "timestamp": now(), "sessionId": conv,
            "requestId": f"req-{tag}-{chat}", "uuid": f"u-{tag}-{chat}",
            "message": {"id": f"msg-{tag}-{chat}", "role": "assistant", "model": "claude-sonnet-4-5",
                        "content": [{"type": "text", "text": "probe"}],
                        "usage": {"input_tokens": inp, "output_tokens": out}},
        }]
    with open(inside(path), "a") as f:
        for line in lines:
            f.write(json.dumps(line) + "\n")
    print(tag, chat, meta["harness"], meta["project"], inp, out)
```

`snap.py`:

```python
"""Print every spend number the Stats page reads from one fixture server.

usage: snap.py ROOT [PROJECT...]   (read only)
"""
import datetime
import json
import os
import subprocess
import sys
import urllib.parse

root = os.path.realpath(sys.argv[1])
assert root.startswith("/private/tmp/gxf"), "refusing: not a fixture root"


def get(path):
    out = subprocess.check_output(
        ["curl", "-sf", "--unix-socket", f"{root}/state/gx/server.sock", "http://gx" + path])
    return json.loads(out)


def cost_groups(block):
    out = {}
    for g in block["groups"]:
        t = sum(v["value"] for v in g["tokens"])
        d = round(sum(v["value"] for v in g["spend"]), 4)
        if t or d:
            out[g["group"]] = [t, d]
    return out


for project in ["", "demo", *sys.argv[2:]]:
    s = get("/v1/stats?range=14" + (f"&project={project}" if project else ""))
    name = project or "all"
    print(name, "cost (token ledger):", cost_groups(s["cost"]))
    print(name, "tokens_spend (spend.db):", cost_groups(s["tokens_spend"]))
    extra = {k: v for k, v in s["tokens_spend"].items() if k not in ("days", "groups")}
    print(name, "tokens_spend other keys:", json.dumps(extra, sort_keys=True))
    usage = {}
    for day in s["claude_usage"]["days"]:
        for g in day["groups"]:
            row = usage.setdefault(g["group"], [0, 0])
            row[0] += g["input"] + g["output"] + g["cache_read"] + g["cache_write"]
            row[1] = round(row[1] + g["dollars"], 4)
    print(name, "claude_usage (spend.db):", usage)

for w in get("/v1/stats/spend")["windows"]:
    print("spend page limit window", w["harness"], w["limit_id"], "total:", round(w["total"], 4))

today = datetime.date.today().isoformat()
base = f"/v1/stats/spend?from={today}&to={today}"
page = get(base)
for w in page["windows"]:
    print("spend page", w["harness"], "total:", round(w["total"], 4))
    for bar in w["bars"]:
        if not bar["dollars"]:
            continue
        at = int(datetime.datetime.fromisoformat(bar["at"]).timestamp())
        q = urllib.parse.urlencode({"sessions_at": at, "sessions_harness": w["harness"], "sessions_limit": w["limit_id"]})
        sessions = get(base + "&" + q)["sessions"]
        print("spend page", w["harness"], "bar", bar["at"][11:16], "=", round(bar["dollars"], 4), "sessions:", sessions["count"])
        for r in sessions["rows"]:
            print("    ", r["id"][:8], r["name"], r["group"], round(r["dollars"], 4), r.get("link") or "")
```
