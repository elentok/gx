#!/usr/bin/env python3
"""Extract usage and tool metadata of Claude Design runs (spec, review, create-tickets steps).

Run: python3 -I extract.py OUT.json
Reads ~/.claude/projects/*-design/ (top-level sessions and <session>/subagents/*.jsonl) of every
design directory that has at least one `writer N` subagent. Read-only. Writes numbers and file
paths only: no prompt text, file contents or tool output is stored.

Usage is counted once per message id (the maximum of each usage field over that id's lines).
Prices: the repo table in ralphloop/metrics/report_metrics.go (Opus 15/75/1.5/18.75, Sonnet
3/15/0.3/3.75 per million tokens: input, output, cache read, 5-minute cache write). A 1-hour
cache write is priced at 2x input (Opus 30, Sonnet 6).
"""
import json, os, re, sys, glob, shlex, subprocess
from datetime import datetime

ROOT = os.path.expanduser("~/.claude/projects")
STORE = os.path.expanduser("~/.local/share/gx/tickets/gx")
PRICE = {"opus": (15, 75, 1.5, 18.75, 30), "sonnet": (3, 15, 0.3, 3.75, 6), "haiku": (0.8, 4, 0.08, 1, 1.6)}


def price(model):
    m = (model or "").lower()
    for k, v in PRICE.items():
        if k in m:
            return v
    return PRICE["sonnet"]


def ts(s):
    return datetime.fromisoformat(s.replace("Z", "+00:00"))


WRITER = re.compile(r"^(writer \d|split .*ticket bodies)", re.I)
DRAFT = re.compile(r"^(Draft (impl )?ticket|Draft tickets|Draft .*breakdown)", re.I)
AMEND = re.compile(r"^(Amend|Apply|Fix) ", re.I)
REVIEW = re.compile(r"review", re.I)
SPEC = re.compile(r"^(Draft|Write) .*spec|^Draft the design spec", re.I)


def classify(desc):
    if WRITER.search(desc):
        return "writer"
    if DRAFT.search(desc):
        return "draft"
    if AMEND.search(desc):
        return "amend"
    if REVIEW.search(desc):
        return "re-review" if re.search(r"second|re-review", desc, re.I) else "review"
    if SPEC.search(desc):
        return "spec"
    return "other"


# ---- command classification -------------------------------------------------------------
def strip_heredoc(cmd):
    return re.sub(r"<<-?\s*['\"]?(\w+)['\"]?[^\n]*\n.*?\n\s*\1\b", " HEREDOC ", cmd, flags=re.S)


def segments(cmd):
    """Top-level commands split on && || ; newline and |. Keeps the first command of each pipe."""
    cmd = strip_heredoc(cmd)
    out, cur, q, i, first_done = [], [], None, 0, False

    def flush():
        nonlocal cur, first_done
        t = "".join(cur).strip()
        if t and not first_done:
            out.append(t)
        cur, first_done = [], False

    while i < len(cmd):
        ch = cmd[i]
        if q:
            cur.append(ch)
            if ch == "\\" and q == '"' and i + 1 < len(cmd):
                cur.append(cmd[i + 1]); i += 1
            elif ch == q:
                q = None
        elif ch in ('"', "'"):
            q = ch; cur.append(ch)
        elif ch == "\\" and i + 1 < len(cmd):
            cur.append(ch + cmd[i + 1]); i += 1
        elif cmd.startswith("&&", i) or cmd.startswith("||", i):
            flush(); i += 1
        elif ch in (";", "\n"):
            flush()
        elif ch == "|":
            t = "".join(cur).strip()
            if t and not first_done:
                out.append(t)
            cur, first_done = [], True
        else:
            cur.append(ch)
        i += 1
    flush()
    return out


def norm(seg):
    seg = re.sub(r"^((rtk|proxy|time|command)\s+)+", "", seg.strip())
    seg = re.sub(r"^(\w+=\S*\s+)+(?=\S)", "", seg)
    return seg.strip()


TESTRUN = re.compile(r"^(go test|pnpm (run )?(test|vitest|e2e|playwright|check)|pnpm exec (vitest|playwright)|vitest|playwright|make (test|check|e2e)|gx check|scripts/proc-cap|\./scripts/proc-cap)")


def kind_of(seg):
    s = norm(seg)
    if not s:
        return None
    w = s.split()[0]
    if re.match(r"^[A-Za-z_]\w*=", s):
        return "shell"
    if w == "cd":
        return "cd"
    if w in ("rg", "grep", "egrep", "ag"):
        return "rg"
    if w == "sed" and re.search(r"\s-\w*n", s):
        return "sed-n"
    if w in ("cat", "head", "tail", "nl", "bat", "less"):
        return "cat"
    if w == "gx":
        m = re.match(r"gx\s+tickets\s+(\w[\w-]*)", s)
        if m:
            v = m.group(1)
            if v == "draft":
                return "gx-draft"
            if v in ("add", "publish", "set", "section", "ensure-code-review", "ensure-verify", "epic", "ensure", "move"):
                return "gx-publish"
            if v in ("lint-claims", "verify-plan", "validate", "lint"):
                return "gx-lint"
            return "gx-read"
        if re.match(r"gx\s+check", s):
            return "test"
        return "gx-other"
    if TESTRUN.search(s) or re.search(r"\b(go test|vitest|playwright test)\b", s):
        return "test"
    if w in ("fd", "ls", "find", "wc", "stat", "tree", "realpath", "test", "["):
        return "ls/fd"
    if w == "git":
        return "git"
    if w in ("pnpm", "npx", "npm", "node", "go", "make"):
        return "build-other"
    if w in ("python3", "python", "bash", "sh", "zsh") or s.startswith("./"):
        return "script"
    if w in ("echo", "printf", "mkdir", "touch", "sleep", "date", "pwd", "true", "export", "set", "for", "do", "done", "if", "then", "fi", "sort", "uniq", "jq", "xargs", "tr", "cut", "awk", "tee", "diff", "mv", "cp", "rm"):
        return "shell"
    return "other"


def rule_breaks(cmd):
    """Names of repo-rule breaks found in one Bash command."""
    out = []
    segs = [norm(x) for x in segments(cmd)]
    for s in segs:
        if re.match(r"^npx\b", s):
            out.append("npx")
        if re.match(r"^pnpm exec\b", s):
            out.append("pnpm-exec")
        if re.match(r"^pnpm dlx\b", s):
            out.append("pnpm-dlx")
        if re.match(r"^find\b", s):
            out.append("find")
        if re.match(r"^(grep|egrep)\b", s):
            out.append("grep")
    # cd followed by a test or build runner in the same command (the repo rule: never cd plus runners)
    RUN = re.compile(r"^(go test|pnpm (run )?(test|vitest|e2e|playwright|tsc)\b|pnpm exec|vitest|playwright|tsc|make (test|check|e2e)|gx check)")
    for j, s in enumerate(segs):
        if s.startswith("cd ") and any(RUN.search(t) for t in segs[j + 1:]):
            out.append("cd+runner")
            break
    # raw go test without the proc cap
    for s in segs:
        if re.match(r"^go test\b", s) and "proc-cap" not in s and "-exec" not in s:
            out.append("go-test-list-only" if re.search(r"\s-list\b", s) else "go-test-uncapped")
    return out


READ_KINDS = {"cat", "sed-n"}


def path_args(seg):
    """File-like args of one cat/sed/head/tail/rg segment."""
    s = norm(seg)
    try:
        toks = shlex.split(s)
    except ValueError:
        toks = s.split()
    out = []
    for t in toks[1:]:
        if t.startswith(("-", "2>", ">", "&>", "$")) or "$" in t or t in ("2>&1", ">/dev/null"):
            continue
        if re.match(r"^\$?\d*(,\$?\d*)?[pd]?$", t) or re.match(r"^\d+,\d+p$", t):
            continue
        if re.match(r"^[0-9]+(,[0-9]+)?p;?", t):
            continue
        if "/" in t or re.search(r"\.\w{1,6}$", t):
            if not re.search(r"[\s|(){}]", t) or t.startswith(("/", "~", ".")):
                out.append(t)
    return out


def normpath(p):
    p = p.replace("~", os.path.expanduser("~"), 1) if p.startswith("~") else p
    p = re.sub(r"^/Users/david/dev/[^/]+/(\.worktrees/)?[^/]+-design/", "", p)
    p = re.sub(r"^/Users/david/dev/gx/[^/]+/", "", p)
    p = p.replace("/Users/david/.claude/skills/", "SKILLS/").replace("/Users/david/.dotfiles/", "DOT/")
    return p.strip("'\"")


def bucket(p):
    if re.search(r"gx-to-tickets", p):
        return "skill:gx-to-tickets"
    if re.search(r"gx-local-tracker|gx-design|gx-to-spec|gx-grilling|writing-for-agents|codebase-design|SKILLS/|skills/", p):
        return "skill:other"
    if re.search(r"^/private/tmp|^/tmp|scratchpad|/\.claude/jobs/|/private/var|draft-body|(^|/)(plan|manifest)\.yaml$|(^|/)(manifest|plan)\b.*\.(md|json)$", p):
        return "plan/draft (scratch)"
    if re.search(r"docs/specs/", p):
        return "spec"
    if re.search(r"(^|/)(docs/|\.ai/|GLOSSARY|AGENTS|CLAUDE\.md|README)", p):
        return "docs"
    if re.search(r"e2e|playwright", p):
        return "e2e files"
    if re.search(r"_test\.go$|\.test\.[tj]sx?$", p):
        return "test files"
    return "code"


# ---- transcript loading -----------------------------------------------------------------
def load(path, keep_text=False):
    msgs, order, results, calls, stamps = {}, [], {}, {}, []
    texts = {}
    users = []
    for line in open(path):
        try:
            d = json.loads(line)
        except Exception:
            continue
        if d.get("timestamp"):
            stamps.append(d["timestamp"])
        m = d.get("message") or {}
        t = d.get("type")
        if t == "assistant":
            mid = m.get("id") or d.get("uuid")
            u = m.get("usage") or {}
            if mid not in msgs:
                msgs[mid] = dict(u={}, model=m.get("model"), ts=d.get("timestamp"), tools=[], idx=len(order))
                order.append(mid)
            cur = msgs[mid]
            for k, v in u.items():
                if isinstance(v, (int, float)):
                    cur["u"][k] = max(cur["u"].get(k, 0), v)
                elif isinstance(v, dict):
                    cc = cur["u"].setdefault(k, {})
                    for k2, v2 in v.items():
                        if isinstance(v2, (int, float)):
                            cc[k2] = max(cc.get(k2, 0), v2)
            if m.get("model"):
                cur["model"] = m["model"]
            for b in m.get("content") if isinstance(m.get("content"), list) else []:
                if b.get("type") == "tool_use" and b["id"] not in calls:
                    calls[b["id"]] = dict(id=b["id"], name=b["name"], input=b.get("input") or {}, msg=mid, ts=d.get("timestamp"))
                    cur["tools"].append(b["id"])
        elif t == "user":
            c = m.get("content")
            if not d.get("isSidechain") and d.get("timestamp"):
                if isinstance(c, str):
                    users.append((d["timestamp"], len(c), c.startswith("<")))
                elif isinstance(c, list) and not any(b.get("type") == "tool_result" for b in c):
                    tx = " ".join(b.get("text", "") for b in c if b.get("type") == "text")
                    users.append((d["timestamp"], len(tx), tx.startswith("<")))
            if isinstance(c, list):
                for b in c:
                    if b.get("type") == "tool_result":
                        r = b.get("content")
                        if isinstance(r, list):
                            r = " ".join(x.get("text", "") for x in r if isinstance(x, dict))
                        r = r or ""
                        results[b.get("tool_use_id")] = (len(r), bool(b.get("is_error")), d.get("timestamp"))
                        if keep_text:
                            texts[b.get("tool_use_id")] = r
    return dict(msgs=msgs, order=order, results=results, calls=calls, stamps=stamps, texts=texts, users=users)


def cost_of(u, model):
    p = price(model)
    cc = u.get("cache_creation") or {}
    w1h = cc.get("ephemeral_1h_input_tokens", 0)
    w5 = u.get("cache_creation_input_tokens", 0) - w1h
    return (u.get("input_tokens", 0) * p[0] + u.get("output_tokens", 0) * p[1] + u.get("cache_read_input_tokens", 0) * p[2] + max(w5, 0) * p[3] + w1h * p[4]) / 1e6


def summarise(L, label, kind, desc):
    resp = []
    for mid in L["order"]:
        m = L["msgs"][mid]
        u = m["u"]
        cc = u.get("cache_creation") or {}
        ctx = u.get("input_tokens", 0) + u.get("cache_read_input_tokens", 0) + u.get("cache_creation_input_tokens", 0)
        resp.append(dict(ts=m["ts"], in_=u.get("input_tokens", 0), out=u.get("output_tokens", 0), cr=u.get("cache_read_input_tokens", 0), cw=u.get("cache_creation_input_tokens", 0), cw1h=cc.get("ephemeral_1h_input_tokens", 0), ctx=ctx, cost=cost_of(u, m["model"]), ntools=len(m["tools"])))
    models = sorted({m["model"] for m in L["msgs"].values() if m["model"] and m["model"] != "<synthetic>"})
    tool_counts, cmd_kinds, breaks, reads = {}, {}, {}, []
    ncalls_bash = 0
    cm = []
    for cid, c in L["calls"].items():
        tool_counts[c["name"]] = tool_counts.get(c["name"], 0) + 1
        mi = L["msgs"][c["msg"]]["idx"]
        rl = L["results"].get(cid, (0, False, None))
        if c["name"] != "Bash":
            cm.append(dict(ts=c["ts"], name=c["name"], kinds=[], breaks=[], rl=rl[0], lat=((ts(rl[2]) - ts(c["ts"])).total_seconds() if rl[2] and c["ts"] else 0)))
        if c["name"] == "Read":
            fp = c["input"].get("file_path", "")
            reads.append(dict(p=normpath(fp), via="Read", chars=rl[0], msg=mi, lim=c["input"].get("limit"), off=c["input"].get("offset"), rng="%s+%s" % (c["input"].get("offset"), c["input"].get("limit"))))
        elif c["name"] == "Bash":
            ncalls_bash += 1
            cmd = c["input"].get("command", "")
            for b in rule_breaks(cmd):
                breaks[b] = breaks.get(b, 0) + 1
            segs = segments(cmd)
            ks = []
            cm.append(dict(ts=c["ts"], name="Bash", kinds=[k for k in (kind_of(x) for x in segs) if k], breaks=rule_breaks(cmd), rl=rl[0], lat=((ts(rl[2]) - ts(c["ts"])).total_seconds() if rl[2] and c["ts"] else 0)))
            for sg in segs:
                k = kind_of(sg)
                if k:
                    cmd_kinds[k] = cmd_kinds.get(k, 0) + 1
                    ks.append(k)
                if k in READ_KINDS or (norm(sg).split() or [""])[0] in ("head", "tail", "nl"):
                    mr = re.search(r"(\d+),(\$|\d+)p", sg)
                    mh = re.search(r"\b(head|tail)\s+(-n\s*)?-?(\d+)", sg)
                    rng = mr.group(0) if mr else (mh.group(0) if mh else "all")
                    for pa in path_args(sg):
                        reads.append(dict(p=normpath(pa), via=k, chars=rl[0], msg=mi, lim=None, off=None, rng=rng, multi=len(segs) > 1))
    stamps = L["stamps"]
    wall = (ts(stamps[-1]) - ts(stamps[0])).total_seconds() if stamps else 0
    return dict(label=label, kind=kind, desc=desc, models=models, start=stamps[0] if stamps else None, end=stamps[-1] if stamps else None, wall=wall, responses=len(resp), tool_calls=sum(tool_counts.values()), tools=tool_counts, cmd_kinds=cmd_kinds, bash_calls=ncalls_bash, breaks=breaks, reads=reads, resp=resp, cm=cm, users=L["users"])


def calibrate(L):
    """(delta context tokens, result chars) for responses that made exactly one tool call."""
    out = []
    ordr = L["order"]
    for i, mid in enumerate(ordr[:-1]):
        m = L["msgs"][mid]
        if len(m["tools"]) != 1:
            continue
        r = L["results"].get(m["tools"][0])
        if not r:
            continue
        u, u2 = m["u"], L["msgs"][ordr[i + 1]]["u"]
        c1 = u.get("input_tokens", 0) + u.get("cache_read_input_tokens", 0) + u.get("cache_creation_input_tokens", 0)
        c2 = u2.get("input_tokens", 0) + u2.get("cache_read_input_tokens", 0) + u2.get("cache_creation_input_tokens", 0)
        d = c2 - c1 - u.get("output_tokens", 0)
        if r[0] > 2000 and d > 0:
            out.append((d, r[0]))
    return out


def store_count(epic):
    for base in (STORE, STORE + "/.archive"):
        d = os.path.join(base, epic, "issues")
        if os.path.isdir(d):
            n = p = g = 0
            for f in os.listdir(d):
                if f.endswith(".md"):
                    head = open(os.path.join(d, f)).read().split("---")[1]
                    if re.search(r"^parent:", head, re.M):
                        p += 1
                    elif re.match(r"^\d+[a-z]?-(verify-|code-review)", f):
                        g += 1
                    else:
                        n += 1
            return n, p, g
    return None


def main(out_path):
    files = subprocess.check_output(["rg", "-l", "--max-count", "1", '"description":"writer [0-9]', "-g", "*.jsonl", "."], cwd=ROOT, text=True).split()
    dirs = sorted({re.sub(r"^\./", "", f).split("/")[0] for f in files})
    runs = []
    calib = []
    for dname in dirs:
        base = os.path.join(ROOT, dname)
        agents = []
        draft_text, plan_text = "", ""
        for sess in sorted(glob.glob(base + "/*.jsonl")):
            sid = os.path.basename(sess)[:-6]
            L = load(sess, keep_text=True)
            calib += calibrate(L)
            a = summarise(L, sid[:8], "main", "main")
            a["sid"] = sid[:8]
            # events for phase detection
            ev = dict(spec=None, review=None, ct=None, branch=None)
            main_events = []
            for cid, c in L["calls"].items():
                cmd = json.dumps(c["input"]) if c["name"] != "Bash" else c["input"].get("command", "")
                t = c["ts"]
                main_events.append(t)
                if c["name"] in ("Agent", "Task"):
                    k = classify(c["input"].get("description", ""))
                    if k == "spec" and (ev["spec"] is None or t < ev["spec"]):
                        ev["spec"] = t
                    if k in ("review",) and (ev["review"] is None or t < ev["review"]):
                        ev["review"] = t
                if (re.search(r"gx agent step create-tickets", cmd) or re.search(r"gx-to-tickets/SKILL\.md", cmd)) and c["name"] in ("Bash", "Read"):
                    if ev["ct"] is None or t < ev["ct"]:
                        ev["ct"] = t
                if c["name"] == "Bash" and re.search(r"--design-step branch", cmd):
                    if ev["branch"] is None or t < ev["branch"]:
                        ev["branch"] = t
                if c["name"] == "Bash" and re.search(r"tickets draft", cmd) and cid in L["texts"]:
                    draft_text += "\n" + L["texts"][cid]
                if c["name"] in ("Write",) and re.search(r"/private/tmp|/tmp/|scratchpad", c["input"].get("file_path", "")):
                    plan_text += "\n" + str(c["input"].get("content", ""))
                if c["name"] == "Bash" and re.search(r"/private/tmp|/tmp/|scratchpad", cmd) and "<<" in cmd:
                    plan_text += "\n" + cmd
            a["ev"] = ev
            a["main_ts"] = sorted(main_events)
            a["resp_ts"] = [r["ts"] for r in a["resp"]]
            agents.append(a)
            subdir = os.path.join(base, sid, "subagents")
            for sp in sorted(glob.glob(subdir + "/*.jsonl")):
                aid = os.path.basename(sp)[6:-6]
                meta = {}
                mp = sp[:-6] + ".meta.json"
                if os.path.exists(mp):
                    meta = json.load(open(mp))
                desc = meta.get("description", "")
                SL = load(sp)
                calib += calibrate(SL)
                s = summarise(SL, aid[:8], classify(desc), desc)
                s["sid"] = sid[:8]
                s["agent_model_req"] = meta.get("model")
                agents.append(s)
        epic = re.sub(r"^-Users-david-dev-", "", dname)
        epic = re.sub(r"-design$", "", epic)
        m = re.match(r"^gx-(.*)$", epic)
        epic_name = m.group(1) if m else epic
        cnt = store_count(epic_name + "-impl") if m else None
        runs.append(dict(dir=dname, epic=epic_name, tickets=cnt, agents=agents, draft_chars=len(draft_text), plan_chars=len(plan_text), draft_has=bool(draft_text),
                         mention_text=(draft_text + "\n" + plan_text)))
    # coverage of writer code reads by plan/draft mentions, then drop text
    for r in runs:
        mt = r.pop("mention_text")
        for a in r["agents"]:
            if a["kind"] != "writer":
                continue
            for rd in a["reads"]:
                p = rd["p"]
                rd["bucket"] = bucket(p)
                rd["mentioned"] = bool(p and (p in mt or os.path.basename(p) in mt))
        for a in r["agents"]:
            if a["kind"] != "writer":
                for rd in a["reads"]:
                    rd["bucket"] = bucket(rd["p"])
    ratio = None
    if calib:
        import statistics
        ratio = statistics.median(c / d for d, c in calib)
    json.dump(dict(runs=runs, chars_per_token=ratio, calib_n=len(calib)), open(out_path, "w"))
    print("runs", len(runs), "agents", sum(len(r["agents"]) for r in runs), "chars/token", ratio, "n", len(calib))


if __name__ == "__main__":
    main(sys.argv[1])
