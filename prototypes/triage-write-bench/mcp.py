"""PROTOTYPE, throwaway. Fake gx MCP server of the Write worker benchmark (gx:optimize-triage/10).

Serves, over stdio, the one submit tool of a worker role and a read-only git history tool.
gx binds the role, the rows, the repo and the revision through the arguments, so the model
cannot change them. The first --refuse submit calls are refused with a reason. Every call is
logged to <state>/calls.jsonl and accepted submissions are saved under <state>/saved/.
"""
import argparse
import json
import re
import subprocess as sp
import sys
import time
from pathlib import Path

LIMIT = 8000


def strings():
    return {"type": "array", "items": {"type": "string"}}


def obj(properties, optional=()):
    return {"type": "object", "additionalProperties": False, "properties": properties,
            "required": [k for k in properties if k not in optional]}


QUESTION = obj({"text": {"type": "string"}, "tag": {"type": "string", "enum": ["decide", "ask", "design"]},
                "options": strings(), "recommended": {"type": "string"}})

TOOLS = {
    "submit_verdict": dict(
        description="Save the verdict of one row. gx refuses a bad verdict with the reason; fix it and call again.",
        inputSchema=obj({
            "row": {"type": "integer"},
            "verdict": {"type": "string", "enum": ["relevant", "fixed", "obsolete"]},
            "evidence": {"type": "string"},
            "destination": {"type": "string", "enum": ["implement", "research", "grilling"]},
            "estimate": {"type": "string"},
            "files": strings(), "functions": strings(), "tests": strings(),
            "questions": {"type": "array", "items": QUESTION},
            "dependsOn": strings(),
        }, optional=("dependsOn",))),
    "submit_tickets": dict(
        description=("Save the ready-epic tickets of your rows, all in one call. gx refuses bad tickets "
                     "with the reason; fix them and call again with all tickets."),
        inputSchema=obj({"tickets": {"type": "array", "items": obj({
            "row": {"type": "integer"}, "title": {"type": "string"}, "body": {"type": "string"},
            "blockedBy": {"type": "array", "items": {"type": "integer"},
                          "description": "1-based positions in this list"},
        }, optional=("blockedBy",))}})),
    "git_history": dict(
        description=("Read-only git history of the checkout. Without `commit`: recent commits, optionally "
                     "of `paths`. With `commit`: its message and changed files, plus the diff when `patch`."),
        inputSchema=obj({"paths": strings(), "commit": {"type": "string"}, "patch": {"type": "boolean"},
                         "limit": {"type": "integer"}}, optional=("paths", "commit", "patch", "limit"))),
}

REFUSALS = {
    "submit_verdict": ("gx refused the verdict of row {rows}: `evidence` must begin with a commit hash or a "
                       "file:line reference. Fix it and call submit_verdict again for this row."),
    "submit_tickets": ("gx refused the tickets of row {rows}: every ticket body needs a `## Test seams` section "
                       "that names a test file. Fix them and call submit_tickets again with all tickets."),
}


def git(args, *command):
    return sp.run(["git", "-C", args.repo, "--no-pager", "--no-optional-locks", "-c", "core.fsmonitor=false",
                   *command], capture_output=True, text=True, errors="replace", timeout=30)


def history(args, call):
    paths = [str(p) for p in call.get("paths") or []]
    if any(p.startswith(("-", ":", "/")) or ".." in p.split("/") for p in paths):
        return True, "paths must be relative to the checkout"
    commit = call.get("commit") or ""
    if commit:
        if not re.fullmatch(r"[0-9a-f]{7,40}", commit):
            return True, "commit must be a hex hash"
        if git(args, "merge-base", "--is-ancestor", commit, args.revision).returncode:
            return True, "commit is not in this checkout's history"
        flags = ["--stat", "--no-renames", "--no-ext-diff", "--no-textconv"] + (["-p"] if call.get("patch") else [])
        done = git(args, "show", *flags, commit, "--", *paths)
    else:
        limit = max(1, min(int(call.get("limit") or 20), 50))
        done = git(args, "log", "--oneline", f"-n{limit}", args.revision, "--", *paths)
    if done.returncode:
        return True, "git failed"
    text = done.stdout or "no commits"
    return False, text if len(text) <= LIMIT else text[:LIMIT] + "\n[cut; narrow with paths]"


def submit(args, state, name, call):
    rows = [call.get("row")] if name == "submit_verdict" else sorted({t.get("row") for t in call.get("tickets") or []},
                                                                     key=str)
    allowed = {int(r) for r in args.rows.split(",")}
    if not rows or any(r not in allowed for r in rows):
        return True, f"gx refused: this worker may submit only rows {sorted(allowed)}", rows
    missing = [k for k in TOOLS[name]["inputSchema"]["required"] if k not in call]
    if missing:
        return True, f"gx refused: missing {', '.join(missing)}", rows
    refused = state / "refused"
    done = len(refused.read_text().split()) if refused.exists() else 0
    if done < args.refuse:
        with open(refused, "a") as f:
            f.write("1\n")
        return True, REFUSALS[name].format(rows=", ".join(map(str, rows))), rows
    (state / "saved").mkdir(exist_ok=True)
    (state / "saved" / f"{'-'.join(map(str, rows))}.json").write_text(json.dumps(call, indent=1))
    return False, f"saved row {', '.join(map(str, rows))}", rows


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--state", required=True)
    parser.add_argument("--rows", required=True)
    parser.add_argument("--repo", required=True)
    parser.add_argument("--revision", required=True)
    parser.add_argument("--tools", required=True, help="comma separated tool names")
    parser.add_argument("--refuse", type=int, default=1)
    args = parser.parse_args()
    state = Path(args.state)
    state.mkdir(parents=True, exist_ok=True)
    names = args.tools.split(",")

    def log(**entry):
        with open(state / "calls.jsonl", "a") as f:
            f.write(json.dumps(dict(at=time.time(), **entry)) + "\n")

    for line in sys.stdin:
        try:
            message = json.loads(line)
        except ValueError:
            continue
        method, ident, params = message.get("method"), message.get("id"), message.get("params") or {}
        if ident is None:
            continue
        reply = {"jsonrpc": "2.0", "id": ident}
        if method == "initialize":
            log(event="initialize", client=(params.get("clientInfo") or {}).get("name"))
            reply["result"] = {"protocolVersion": params.get("protocolVersion", "2025-06-18"),
                               "capabilities": {"tools": {}}, "serverInfo": {"name": "gx_triage", "version": "0"}}
        elif method == "tools/list":
            log(event="tools/list")
            reply["result"] = {"tools": [dict(name=n, **TOOLS[n]) for n in names]}
        elif method == "tools/call":
            name, call = params.get("name"), params.get("arguments") or {}
            rows = None
            if name not in names:
                error, text = True, "unknown tool"
            elif name == "git_history":
                error, text = history(args, call)
            else:
                error, text, rows = submit(args, state, name, call)
            log(event="call", tool=name, error=error, rows=rows, reply_chars=len(text))
            reply["result"] = {"content": [{"type": "text", "text": text}], "isError": error}
        elif method == "ping":
            reply["result"] = {}
        else:
            reply["error"] = {"code": -32601, "message": "method not found"}
        print(json.dumps(reply), flush=True)


if __name__ == "__main__":
    main()
