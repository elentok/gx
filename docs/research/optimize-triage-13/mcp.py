"""PROTOTYPE, throwaway. Fake gx MCP server of the Judge benchmark (gx:optimize-triage/13).

Serves, over stdio, the one submit tool of a judge, a tool that opens one of the listed tickets
(the text as of the Triage, from --open) and a read-only git history tool. gx binds the follow-up,
the ticket list, the repo and the revision through the arguments, so the model cannot change them.
Ready tickets are checked with `gx tickets publish --dry-run` and `lint-claims` in a disposable
store. The first failing check goes back to the judge; the next one is saved with its check result.
Every attempt is saved under <state>/attempts/, the accepted result under <state>/saved/ and every
call is logged to <state>/calls.jsonl.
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


TICKET = obj({"title": {"type": "string"}, "body": {"type": "string"},
              "estimate": {"type": "integer",
                           "description": "tokens of work to implement this ticket, such as 35000"},
              "blockedBy": {"type": "array", "items": {"type": "integer"},
                            "description": "1-based positions in this list"}}, optional=("blockedBy",))
QUESTION = obj({"text": {"type": "string"}, "options": strings(), "recommended": {"type": "string"}})

TOOLS = {
    "submit_result": dict(
        description=("Save the one result of this follow-up. gx refuses a bad result with the reason; fix it and "
                     "call again with the whole result."),
        inputSchema=obj({
            "result": {"type": "string", "enum": ["close", "ready", "ready_question", "backlog"]},
            "evidence": {"type": "string", "description": "commit, file:line or ticket that proves the result"},
            "files": strings(),
            "closeReason": {"type": "string", "enum": ["fixed", "obsolete", "duplicate"]},
            "duplicateOf": {"type": "string", "description": "address of the older ticket, from the lists"},
            "tickets": {"type": "array", "items": TICKET},
            "decisions": {**strings(), "description": "choices you made without asking, each with its answer"},
            "question": {**QUESTION, "description": "only for ready_question"},
            "backlog": {"type": "string"},
            "backlogType": {"type": "string", "enum": ["grilling", "research"]},
            "openQuestions": {**strings(), "description": "backlog: each open question with its options"},
        }, optional=("files", "closeReason", "duplicateOf", "tickets", "decisions", "question", "backlog",
                     "backlogType", "openQuestions"))),
    "open_ticket": dict(
        description="Read one ticket of the lists in the prompt, by its address.",
        inputSchema=obj({"address": {"type": "string"}})),
    "git_history": dict(
        description=("Read-only git history of the checkout. Without `commit`: recent commits, optionally "
                     "of `paths`. With `commit`: its message and changed files, plus the diff when `patch`."),
        inputSchema=obj({"paths": strings(), "commit": {"type": "string"}, "patch": {"type": "boolean"},
                         "limit": {"type": "integer"}}, optional=("paths", "commit", "patch", "limit"))),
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
    slugs = [f"{args.epic}-{i}" for i in range(1, len(tickets) + 1)]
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
           "XDG_CONFIG_HOME": home + "/.config", "XDG_STATE_HOME": home + "/state",
           "XDG_CACHE_HOME": home + "/cache"}
    epic = f"gx:bench-{args.epic}"
    passed, output = True, []
    for command in (["publish", epic, "--manifest", str(path), "--dry-run", "--allow-file-overlap"],
                    ["lint-claims", epic, "--manifest", str(path)]):
        done = sp.run([args.check_gx, "tickets", *command], cwd=args.check_repo, env=env, capture_output=True,
                      text=True, errors="replace", timeout=90)
        passed &= done.returncode == 0
        output.append(f"$ {command[0]} (exit {done.returncode})\n{done.stdout}{done.stderr}")
    return passed, "\n".join(output)


def rule(listed, backlogs, call):
    """The first result rule the call breaks, or ""."""
    kind = call["result"]
    has = lambda key: bool(call.get(key))
    allowed = {"close": {"closeReason", "duplicateOf"}, "ready": {"tickets"},
               "ready_question": {"tickets", "question"}, "backlog": {"backlog", "backlogType", "openQuestions"}}[kind]
    for key in ("closeReason", "duplicateOf", "tickets", "question", "backlog", "backlogType", "openQuestions"):
        if has(key) and key not in allowed:
            return f"`{key}` does not belong to a {kind} result"
    if not call["evidence"].strip():
        return "`evidence` is empty"
    if kind == "close":
        if not has("closeReason"):
            return "a close needs `closeReason`"
        if call["closeReason"] == "duplicate" and call.get("duplicateOf") not in listed:
            return "a duplicate needs `duplicateOf`, an address from the lists in the prompt"
        if call["closeReason"] != "duplicate" and has("duplicateOf"):
            return "`duplicateOf` is only for a duplicate"
    if kind in ("ready", "ready_question") and not has("tickets"):
        return f"a {kind} result needs `tickets`"
    if kind == "ready_question":
        question = call.get("question")
        if not question:
            return "a ready_question result needs `question`"
        if not 2 <= len(question["options"]) <= 4:
            return "`question.options` needs 2 to 4 options"
        if question["recommended"] not in question["options"]:
            return "`question.recommended` must be one of the options, word for word"
    if kind == "backlog":
        if call.get("backlog") not in backlogs:
            return f"`backlog` must be one of {', '.join(sorted(backlogs))}"
        if not has("backlogType"):
            return "a backlog result needs `backlogType`"
    return ""


def submit(args, state, data, call, schema):
    if (state / "saved" / "result.json").exists():
        return True, "gx already saved the result of this follow-up"
    if problem := wrong(schema, call, "input") or rule(data["tickets"], data["backlogs"], call):
        return True, f"gx refused: {problem}"
    note = {}
    if args.check_gx and call["result"] in ("ready", "ready_question"):
        attempts = state / "attempts"
        attempts.mkdir(exist_ok=True)
        number = len(list(attempts.iterdir())) + 1
        folder = attempts / str(number)
        folder.mkdir()
        passed, output = check(args, folder, call)
        (folder / "check.json").write_text(json.dumps(dict(passed=passed, output=output, call=call), indent=1))
        if not passed and number == 1:
            return True, ("gx refused the tickets. Fix every miss below, then call submit_result again with the "
                          "whole result.\n" + output[:LIMIT])
        note = dict(check_passed=passed, attempt=number)
    (state / "saved").mkdir(exist_ok=True)
    (state / "saved" / "result.json").write_text(json.dumps(dict(call, **note), indent=1))
    return False, "saved"


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--state", required=True)
    parser.add_argument("--open", required=True)
    parser.add_argument("--repo", required=True)
    parser.add_argument("--revision", required=True)
    parser.add_argument("--tools", required=True, help="comma separated tool names")
    parser.add_argument("--check-gx")
    parser.add_argument("--check-repo")
    parser.add_argument("--check-home")
    parser.add_argument("--epic")
    args = parser.parse_args()
    data = json.loads(Path(args.open).read_text())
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
            extra = {}
            if name not in names:
                error, text = True, "unknown tool"
            elif name == "git_history":
                error, text = history(args, call)
            elif name == "open_ticket":
                address = str(call.get("address"))
                found = data["tickets"].get(address)
                error = found is None
                text = "not in the lists" if error else found["body"][:3 * LIMIT]
                extra = dict(address=address)
            else:
                error, text = submit(args, state, data, call, TOOLS[name]["inputSchema"])
                extra = dict(reason=text[:600] if error else "", result=call.get("result"))
            log(event="call", tool=name, error=error, reply_chars=len(text), **extra)
            reply["result"] = {"content": [{"type": "text", "text": text}], "isError": error}
        elif method == "ping":
            reply["result"] = {}
        else:
            reply["error"] = {"code": -32601, "message": "method not found"}
        print(json.dumps(reply), flush=True)


if __name__ == "__main__":
    main()
