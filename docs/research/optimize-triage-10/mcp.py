"""PROTOTYPE, throwaway. Fake gx MCP server of the Write worker benchmark (gx:optimize-triage/10).

Part 2 adds --check-*: a ticket submission is checked with `gx tickets publish --dry-run` and
`lint-claims` in a disposable store. The first failing submission goes back to the worker; the
next one is saved with its check result. Every attempt is saved under <state>/attempts/.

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
            "estimate": {"type": "integer",
                         "description": "tokens of work to implement this ticket, such as 35000"},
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


def wrong(schema, value, where):
    """The first way value breaks schema, or ""."""
    kind = schema.get("type")
    want = {"object": dict, "array": list, "string": str, "integer": int, "boolean": bool}[kind]
    if not isinstance(value, want) or (kind == "integer" and isinstance(value, bool)):
        return f"{where} must be {kind}"
    if "enum" in schema and value not in schema["enum"]:
        return f"{where} must be one of {', '.join(schema['enum'])}"
    if kind == "object":
        for key in schema["required"]:
            if key not in value:
                return f"{where}.{key} is missing"
        for key, item in value.items():
            if key not in schema["properties"]:
                return f"{where}.{key} is not a field"
            if problem := wrong(schema["properties"][key], item, f"{where}.{key}"):
                return problem
    if kind == "array":
        for i, item in enumerate(value):
            if problem := wrong(schema["items"], item, f"{where}[{i}]"):
                return problem
    return ""


def check(args, folder, call):
    """The publish checks of gx on one submission. Returns (passed, output)."""
    tickets = call["tickets"]
    slugs = [f"f{t['row']}-{i}" for i, t in enumerate(tickets, 1)]
    manifest = []
    for slug, ticket in zip(slugs, tickets):
        (folder / f"{slug}.md").write_text(ticket["body"])
        entry = dict(slug=slug, type="implement", expected_context_window=ticket["estimate"], body=f"{slug}.md")
        blockers = [slugs[i - 1] for i in ticket.get("blockedBy") or [] if 0 < i <= len(slugs) and slugs[i - 1] != slug]
        if blockers:
            entry["blocked_by"] = blockers
        manifest.append(entry)
    path = folder / "manifest.yaml"
    path.write_text(json.dumps(manifest, indent=1))
    home = args.check_home
    env = {"PATH": "/usr/bin:/bin:/opt/homebrew/bin", "HOME": home, "XDG_DATA_HOME": home + "/data",
           "XDG_STATE_HOME": home + "/state", "XDG_CACHE_HOME": home + "/cache"}
    epic = f"gx:bench-{args.epic}"
    passed, output = True, []
    # gx chains overlapping rows in code, so a file overlap is not the writer's fault.
    for command in (["publish", epic, "--manifest", str(path), "--dry-run", "--allow-file-overlap"],
                    ["lint-claims", epic, "--manifest", str(path)]):
        done = sp.run([args.check_gx, "tickets", *command], cwd=args.check_repo, env=env, capture_output=True,
                      text=True, errors="replace", timeout=90)
        passed &= done.returncode == 0
        output.append(f"$ {command[0]} (exit {done.returncode})\n{done.stdout}{done.stderr}")
    return passed, "\n".join(output)


def submit(args, state, name, call, schema):
    rows = [call.get("row")] if name == "submit_verdict" else sorted({t.get("row") for t in call.get("tickets") or []},
                                                                     key=str)
    allowed = {int(r) for r in args.rows.split(",")}
    if not rows or any(r not in allowed for r in rows):
        return True, f"gx refused: this worker may submit only rows {sorted(allowed)}", rows
    if problem := wrong(schema, call, "input"):
        return True, f"gx refused: {problem}", rows
    note = {}
    if args.check_gx and name == "submit_tickets":
        if set(rows) != allowed:
            return True, f"gx refused: send the tickets of every row {sorted(allowed)} in one call", rows
        attempts = state / "attempts"
        attempts.mkdir(exist_ok=True)
        number = len(list(attempts.iterdir())) + 1
        folder = attempts / str(number)
        folder.mkdir()
        passed, output = check(args, folder, call)
        (folder / "check.json").write_text(json.dumps(dict(passed=passed, output=output, tickets=call["tickets"]),
                                                      indent=1))
        if not passed and number == 1:
            return True, ("gx refused the tickets. Fix every miss below, then call submit_tickets again with all "
                          "tickets.\n" + output[:LIMIT]), rows
        note = dict(passed=passed, attempt=number)
    refused = state / "refused"
    done = len(refused.read_text().split()) if refused.exists() else 0
    if done < args.refuse:
        with open(refused, "a") as f:
            f.write("1\n")
        return True, REFUSALS[name].format(rows=", ".join(map(str, rows))), rows
    (state / "saved").mkdir(exist_ok=True)
    (state / "saved" / f"{'-'.join(map(str, rows))}.json").write_text(json.dumps(dict(call, **note), indent=1))
    return False, f"saved row {', '.join(map(str, rows))}", rows


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--state", required=True)
    parser.add_argument("--rows", required=True)
    parser.add_argument("--repo", required=True)
    parser.add_argument("--revision", required=True)
    parser.add_argument("--tools", required=True, help="comma separated tool names")
    parser.add_argument("--refuse", type=int, default=1)
    parser.add_argument("--compact", action="store_true", help="today's verdict reply, without functions and tests")
    parser.add_argument("--check-gx")
    parser.add_argument("--check-repo")
    parser.add_argument("--check-home")
    parser.add_argument("--epic")
    args = parser.parse_args()
    if args.compact:
        schema = TOOLS["submit_verdict"]["inputSchema"]
        for key in ("functions", "tests"):
            del schema["properties"][key]
            schema["required"].remove(key)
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
                error, text, rows = submit(args, state, name, call, TOOLS[name]["inputSchema"])
            log(event="call", tool=name, error=error, rows=rows, reply_chars=len(text))
            reply["result"] = {"content": [{"type": "text", "text": text}], "isError": error}
        elif method == "ping":
            reply["result"] = {}
        else:
            reply["error"] = {"code": -32601, "message": "method not found"}
        print(json.dumps(reply), flush=True)


if __name__ == "__main__":
    main()
