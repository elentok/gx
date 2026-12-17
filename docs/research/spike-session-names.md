# Spend bar sessions: names and links

Research for map ticket gx:spend-stats-spike-investigation/01. Window: the last 7 local days of `spend.db` (`day >= date('now','-6 day','localtime')`, 2026-12-11 to 2026-12-17), on a copy taken 2026-12-17 10:37. Numbers are roots and dollars.

## Summary

- A root is a Claude conversation id or a Codex thread id. In the window there are 1049 roots with a root id (1031 Claude, 18 Codex), $765.8, plus one pseudo-root (empty `root`) of 4911 rows and $106.72 (12.2% of $872.5) that has no id at all.
- The ticket `session_ids` list and the conversation record are the two sources that name a root and survive removing the session. Together they name 987 of 1049 roots ($719.3 of $765.8): 94.1% of roots, 93.9% of dollars.
- The harness's own title (Claude `ai-title`/`custom-title` in the transcript, Codex `thread_name` in `session_index.jsonl`) covers 1042 of 1049 roots ($765.6). Only 7 roots ($0.2) have no name at all.
- Gaps that need data gx does not keep today: Chat and Initiative roots (no gx-side record once the session is removed), and the 4911 root-less rows.

## Sources gx holds for a root

All paths are under the gx data dir (`~/.local/share/gx`) unless stated.

| Source | Key | What it gives | Survives session removal |
|---|---|---|---|
| Ticket `session_ids` (frontmatter of `tickets/<project>/<epic>/issues/NN-*.md`, also `.archive/<epic>/` and `.aged-out/`) | native conversation id | ticket address `project:epic/NN`, type, title (H1 of the file) | Yes. It holds native ids, not gx session ids (`tickets/schema/ticket.go:285`). Lives as long as the epic: live, then `.archive` (606 epics today), then `.aged-out`. |
| Conversation record (`conversations/<native id>.json`, `conversations/conversations.go:24`) | native conversation id | `ticket` (address), `dir`, `harness`, `design` flag | Yes. The package doc says it outlives removing the session. Written only when the session has a Ticket (`server/sessions/convrecord/convrecord.go:41`), so in the window only Design roots have one. |
| Session meta (`sessions/<id>/meta.json`, `server/sessions/sessiontypes.go:60`) | `conversation_id` (newest only) | `name`, `auto_name`, `ticket`, `flow`, `initiative`, `initiative_step`, `dir`, `project` | No. `RemoveSession` runs `os.RemoveAll` on the state dir (`server/sessions/sessions.go:760`). |
| `step_report` table in spend.db | `conversation` (and gx `session` id) | the step key, the only place spend.db links a native root to a gx session id | Yes, but only 13 Design roots in the window. |
| Claude transcript | file name = root id | title: custom title, `ai-title`, last prompt (`claudehistory/conversations.go:226`), cwd | Until Claude deletes it (`cleanupPeriodDays`, default 30; `docs/specs/subagents.md:206`). |
| Codex `session_index.jsonl` and rollouts | thread id | `thread_name`, rollout file (also archived or compressed) | Yes, kept by Codex. |
| spend.db `record` row | root | `grp`, `project`, `reason`, Codex `cwd`, day range | Yes. |

`migrations.Attribute` (`migrations/ledgerattr.go:117`) reads three of these, strongest first: ticket `session_ids`, conversation records, session metas. It uses them for group and project only and keeps no name.

## Per group: what gx knows, and what survives

Counts are from the probe run: roots (dollars). "Ticket" is a `session_ids` match. "Record" is a conversation record. "Meta name" is a live session meta with a name. "Title" is the harness title.

| Group | Roots | Ticket | Record | Meta name | Title | Survives removal | Needs new data |
|---|---|---|---|---|---|---|---|
| Queue implement | 428 ($259.7) | 428 | 0 | 0 | 428 | ticket address and title | none |
| Queue verify | 200 ($53.8) | 197 ($53.1) | 0 | 0 | 200 | ticket for 197; 3 have only the worktree dir name in the transcript path | 3 roots |
| Design (Claude) | 159 ($251.6) | 0 | 159 | 19 | 159 | record gives the map address (e.g. `gx:pace-judges`) | none |
| Code review | 25 ($59.2) | 25 | 0 | 0 | 25 | ticket | none |
| Evolve | 37 ($52.1) | 37 | 0 | 0 | 37 | ticket (one-off ticket) | none |
| Judge | 75 ($17.6) | 75 | 0 | 0 | 75 | ticket | none |
| Merge | 21 ($7.3) | 21 | 0 | 0 | 21 | ticket | none |
| Investigate | 26 ($7.2) | 23 ($4.9) | 0 | 1 | 26 | ticket for 23 | 3 roots |
| One-off | 11 ($3.4) | 11 | 0 | 0 | 11 | ticket | none |
| Chat | 36 ($30.7) | 0 | 0 | 12 ($17.0) | 36 | nothing from gx | all 36 (name and kind) |
| Initiative | 6 ($8.1) | 0 | 0 | 3 ($4.1) | 6 | nothing from gx | all 6 (the `project:slug` lives only in the meta) |
| Other (Claude) | 7 ($0.2) | 0 | 0 | 0 | 2 | nothing | all 7 |
| Design (Codex) | 7 ($8.9) | 0 | 7 | 2 | thread name 7 | record | none |
| Other (Codex) | 10 ($5.4) | 4 ($1.6) | 0 | 0 | thread name 8 | ticket for 4 | 6 |
| Chat (Codex) | 1 ($0.6) | 0 | 0 | 0 | thread name 1 | nothing from gx | 1 |

- Triage, Judge-of-triage, Queue CI fix, Queue PR text and Scheduled skill have no roots in the window.
- The Queue family and the other ticket-driven groups lose their link only when the epic is aged out of `.archive`; today `.archive` holds them (Queue implement: 348 roots live in an archived epic, 80 in a live one).
- A Design is named by its map address from the conversation record. The 19 Design roots with a live meta add the session name; it is not needed.
- Chat and Initiative are the real gap. The only gx-side name is `meta.name`, which is `auto_name` (a terminal title) for all 15 live ones. Initiative also keeps `initiative` and `initiative_step` only in the meta. After removal gx knows nothing; only the harness title remains.
- The clean fix is to write a conversation record for every session, not only those with a Ticket. `Recorder.Record` returns early when `s.Ticket == ""`. Add `name`, `flow`, `initiative` and `initiative_step` to `conversations.Record` and drop the early return. Do not rebuild names from transcript text.

## Codex roots and subagents

- Codex root = the root thread id. Subagent threads are rows with `<thread>#<tokens>` ids whose thread differs from the root: 23 subagent threads, $5.69 of the $14.9 Codex spend, folded into 18 roots.
- Root naming: conversation record 7 (Design), ticket 4 (Other), `thread_name` 16 of 18. Rollouts exist for all 18 (`~/.codex/sessions` or `archived_sessions`).
- Subagent naming: 9 of 23 have a `thread_name` in `session_index.jsonl` (all "Guardian review"). All 23 have a rollout file. No gx source names a Codex subagent.
- Claude subagents are not separate rows: their responses carry the parent root, so a bar row is the parent. The subagent page `/agents/<session>/<callId>` needs the live session (see pages).

## Pages a row can link to

Routes are in `webui/src/routes.tsx`, helpers in `webui/src/hrefs.ts`.

| Kind of root | Link | Works after the session is removed |
|---|---|---|
| Queue and other ticket groups | `/t/<project:epic/NN>` (`ticketPath`) | Yes, also for an archived epic. `gx tickets show gx:scheduled-full-test-runs-impl-3/03` (an archived ticket) prints its title. The server `FindTicket` (`server/ticketwrite/find.go`) uses the same `tickets.Locate`. Not checked in a browser. Fails once the epic is aged out. |
| The same, by epic | `/costs/<project:epic>` | Yes, live or archived (`server/epics/epiccosts.go:39` joins live and archived). |
| Design | `/d/<project:epic>` | Only while the map is live. `DesignPage` reads the live epic (`webui/src/design/DesignPage.tsx:115`, `archived: false`). For an archived map use `/archive-map/<address>`. In the window: 60 live, 98 archived, 1 gone (Claude), 7 live (Codex). |
| Design map (read-only) | `/map/<address>` or `/archive-map/<address>` | Yes, both sides. |
| Any live session | `/agents/<gx session id>` | No. The route key is the 6-hex gx session id (not the native root), and the page shows "gone" when the snapshot does not list it (`AgentsPage.tsx`). |
| Initiative | `/initiatives/<project:slug>` | The slug exists only in the meta today. |
| Chat, Other, Codex Other without a ticket | none | not applicable |

## Coverage of the last 7 days

Rooted rows only (1049 roots, $765.8). Exact output lines of the probe (`names.py`):

```
all/ALL|1049($765.8)|821($458.8)|166($260.6)|166($260.6)|37($83.7)|37($83.7)|13($23.5)|1031($750.8)|1026($750.7)|16($14.9)|18($14.9)|987($719.3)|1003($742.6)|1042($765.6)|7($0.2)
claude/ALL|1031($750.8)|817($457.2)|159($251.6)|...|976($708.8)|992($732.1)|1026($750.7)|5($0.1)
codex/ALL|18($14.9)|4($1.6)|7($8.9)|...|11($10.5)|11($10.5)|16($14.9)|2($0.1)
```

Columns: `roots|ticket|conv_rec|conv_rec_ticket|live_meta|meta_name|step_report|transcript|title|codex_name|codex_rollout|durable_link|any_gx_name|any_name|none`.

| Naming source | Roots | Share of roots | Dollars | Share of dollars |
|---|---|---|---|---|
| Ticket `session_ids` | 821 | 78.3% | $458.8 | 59.9% |
| Conversation record | 166 | 15.8% | $260.6 | 34.0% |
| Durable gx link (ticket or record) | 987 | 94.1% | $719.3 | 93.9% |
| Live session meta name | 37 | 3.5% | $83.7 | 10.9% |
| Any gx source (durable or meta name) | 1003 | 95.6% | $742.6 | 97.0% |
| Harness title (Claude title or Codex thread name) | 1042 | 99.3% | $765.6 | 99.97% |
| No name at all | 7 | 0.7% | $0.2 | 0.03% |

- The 7 unnamed roots: 5 Claude Other roots ("unmarked automation": probe worktrees and a bare cwd) and 2 Codex roots (one Other with empty project).
- The pseudo-root: 4911 Claude rows with `root = ''`, $106.72, all with day 2026-12-09 to 2026-12-13 and step `~old`. Of 12 sampled, 10 message ids appear in exactly one transcript file (so the root is known) and 2 appear in two (a fork copy). `spendstore.Upsert` never changes a stored root (`spendstore/store.go:46`), so the empty value stays. In all, `spend.db` holds 194299 such rows since 2026-10-22. Rows older than 2026-12-14 leave the 7-day window on 2026-12-21, but they stay in longer windows.
- The clean fix for the pseudo-root is a one-time backfill that sets `root` from transcript lineage (as `SetCodexCwd` does for Codex cwd), and for a fork copy the root that wrote it first; it should not show an "unknown" row forever.

## Fallback when nothing is known

- `record.project` is empty for 776 of 1031 Claude roots (all 16 Codex roots have one), including 427 of 428 Queue implement roots, and also for rows first collected from 2026-12-14. So project is not a safe fallback label. Filed as gx:follow-ups/1884.
- Fall back to: group, harness, the transcript's cwd folder (for example `...-scheduled-full-test-runs-impl-3-item-03` names epic and item), the first and last day of spend, and the first 8 characters of the root id. For Codex use the `cwd` stored in the row.
- The last-resort label is "Claude Other 10415ff8 (Dec 12)". It is honest and stable.

## Probe commands

```
S=<scratchpad dir>
mkdir -p $S/db
# server was stopped (no -wal/-shm), so copy the file; a read-only open of the original failed with "unable to open database file"
cp /Users/david/.local/state/gx/spend.db $S/db/spend.db
python3 -I $S/names.py $S/db/spend.db detail > $S/out.txt
# extra checks used above (open the copy without -readonly)
sqlite3 $S/db/spend.db "select harness, grp, count(distinct root), round(sum(dollars),2) from record where day>=date('now','-6 day','localtime') group by 1,2 order by 4 desc"
sqlite3 $S/db/spend.db "select day, sum(root=''), sum(root<>'') from record where harness='claude' and day>='2026-12-09' group by 1"
sqlite3 $S/db/spend.db "select grp, sum(project=''), sum(project<>'') from record where harness='claude' and root<>'' and day>='2026-12-14' group by 1"
# fork-copy sample: how many transcript files hold one message id
cd /Users/david/.claude/projects && rg -l -F "<msg id without the req prefix>" . | wc -l
gx tickets show gx:scheduled-full-test-runs-impl-3/03
```

`names.py` (full text; it reads the files, prints a table, and writes nothing):

```python
import json, os, re, sqlite3, sys, glob, collections

HOME = os.path.expanduser("~")
DB = sys.argv[1]
DATA = HOME + "/.local/share/gx"
WINDOW = "date('now','-6 day','localtime')"

db = sqlite3.connect("file:%s?mode=ro" % DB, uri=True)
rows = db.execute(
    "select harness, root, grp, project, sum(dollars), count(*), max(cwd), max(reason), "
    "min(day), max(day) from record where day >= " + WINDOW + " group by harness, root"
).fetchall()
roots = {}
for h, root, grp, proj, usd, n, cwd, reason, d0, d1 in rows:
    if root == "":
        print("NO-ROOT pseudo-root:", h, n, "records", "$%.2f" % usd)
        continue
    roots[root] = dict(h=h, grp=grp, proj=proj, usd=usd, n=n, cwd=cwd, reason=reason)

# 1. tickets: native session id -> ticket facts
tk = {}
TK = DATA + "/tickets/*/"
paths = [(p, "live") for p in glob.glob(TK + "*/issues/*.md")]
paths += [(p, "archive") for p in glob.glob(TK + ".archive/*/issues/*.md")]
paths += [(p, "aged-out") for p in glob.glob(TK + ".aged-out/*/*/issues/*.md")]
for p, where in paths:
    parts = p.split("/")
    project, epic = parts[parts.index("tickets") + 1], parts[-3]
    txt = open(p, errors="replace").read()
    m = re.match(r"---\n(.*?)\n---\n(.*)", txt, re.S)
    if not m:
        continue
    fm, body = m.groups()
    ids = []
    sm = re.search(r"^session_ids:\n((?:\s+- .*\n?)+)", fm + "\n", re.M)
    if sm:
        ids = re.findall(r"- (\S+)", sm.group(1))
    if not ids:
        continue
    tid = re.search(r'^id: "?([^"\n]+)', fm, re.M)
    typ = re.search(r"^type: (\S+)", fm, re.M)
    h1 = re.search(r"^# (.*)$", body, re.M)
    for i in ids:
        tk[i] = dict(where=where, addr="%s:%s/%s" % (project, epic, tid.group(1) if tid else "?"),
                     type=typ.group(1) if typ else "", title=h1.group(1) if h1 else "")

# 2. conversation records
cv = {}
for p in glob.glob(DATA + "/conversations/*.json"):
    try:
        r = json.load(open(p))
    except Exception:
        continue
    cv[r["id"]] = r

# 3. session metas (live state dirs)
metas = {}
for p in glob.glob(DATA + "/sessions/*/meta.json"):
    try:
        m = json.load(open(p))
    except Exception:
        continue
    if m.get("conversation_id"):
        metas[m["conversation_id"]] = m

# 4. step_report
sr = set(r[0] for r in db.execute("select distinct conversation from step_report"))

# 5. Claude transcript title
tr_title = {}
tr_dir = {}
tr_exists = set()
for p in glob.glob(HOME + "/.claude/projects/*/*.jsonl"):
    rid = os.path.basename(p)[:-6]
    if rid not in roots:
        continue
    tr_exists.add(rid)
    tr_dir[rid] = p.split("/")[-2]
    t = ""
    with open(p, errors="replace") as f:
        for line in f:
            if '"ai-title"' in line or '"custom-title"' in line:
                try:
                    d = json.loads(line)
                except Exception:
                    continue
                t = d.get("customTitle") or d.get("aiTitle") or t
                if d.get("type") == "custom-title" and d.get("customTitle"):
                    break
    if t:
        tr_title[rid] = t

# 6. Codex thread names and rollouts
cx_name = {}
try:
    for line in open(HOME + "/.codex/session_index.jsonl"):
        d = json.loads(line)
        cx_name[d["id"]] = d.get("thread_name", "")
except Exception:
    pass
cx_roll = set()
for base in ("sessions", "archived_sessions"):
    for p in glob.glob(HOME + "/.codex/" + base + "/**/rollout-*.jsonl", recursive=True):
        m = re.search(r"-([0-9a-f]{8}-[0-9a-f-]{27})\.jsonl$", p)
        if m and m.group(1) in roots:
            cx_roll.add(m.group(1))

agg = collections.defaultdict(lambda: collections.Counter())
usd = collections.defaultdict(lambda: collections.Counter())
for rid, r in roots.items():
    key = (r["h"], r["grp"])
    f = {}
    f["ticket"] = rid in tk
    f["conv_rec"] = rid in cv
    f["conv_rec_ticket"] = bool(cv.get(rid, {}).get("ticket"))
    f["live_meta"] = rid in metas
    f["meta_name"] = bool(metas.get(rid, {}).get("name"))
    f["step_report"] = rid in sr
    f["transcript"] = rid in tr_exists
    f["title"] = rid in tr_title
    f["codex_name"] = bool(cx_name.get(rid))
    f["codex_rollout"] = rid in cx_roll
    f["durable_link"] = f["ticket"] or f["conv_rec_ticket"]
    f["any_gx_name"] = f["durable_link"] or f["meta_name"]
    f["any_name"] = f["any_gx_name"] or f["title"] or f["codex_name"]
    f["none"] = not f["any_name"]
    f["no_durable"] = not f["durable_link"]
    for tot in (key, (r["h"], "ALL"), ("all", "ALL")):
        agg[tot]["roots"] += 1
        usd[tot]["roots"] += r["usd"]
        for k, v in f.items():
            if v:
                agg[tot][k] += 1
                usd[tot][k] += r["usd"]

keys = ["roots", "ticket", "conv_rec", "conv_rec_ticket", "live_meta", "meta_name", "step_report",
        "transcript", "title", "codex_name", "codex_rollout", "durable_link", "any_gx_name", "any_name", "none"]
print("group|" + "|".join(keys))
for k in sorted(agg, key=lambda k: (k[0], k[1] != "ALL", -usd[k]["roots"])):
    c, u = agg[k], usd[k]
    print("%s/%s|" % k + "|".join("%d($%.1f)" % (c[x], u[x]) for x in keys))

print()
print("ticket link where, by group (roots, dollars)")
wc = collections.defaultdict(collections.Counter)
wu = collections.defaultdict(collections.Counter)
for rid, r in roots.items():
    if rid in tk:
        k = (r["h"], r["grp"], tk[rid]["where"])
        wc[k]["n"] += 1
        wu[k]["n"] += r["usd"]
for k in sorted(wc):
    print("%s/%s %s: %d ($%.1f)" % (k + (wc[k]["n"], wu[k]["n"])))

print()
print("design conversation-record tickets: does the epic still exist?")
dc = collections.Counter()
for rid, r in roots.items():
    c = cv.get(rid)
    if not c or not c.get("ticket"):
        continue
    proj, _, rest = c["ticket"].partition(":")
    epic = rest.split("/")[0]
    base = DATA + "/tickets/" + proj + "/"
    if os.path.isdir(base + epic):
        s = "live"
    elif os.path.isdir(base + ".archive/" + epic):
        s = "archive"
    else:
        s = "gone"
    dc[(r["h"], r["grp"], s)] += 1
for k in sorted(dc):
    print(k, dc[k])

print()
print("roots with a transcript dir that names a worktree (-item-NN or -impl/-design suffix), no ticket link")
wt = collections.Counter()
for rid, r in roots.items():
    if rid in tk or cv.get(rid, {}).get("ticket"):
        continue
    d = tr_dir.get(rid, "")
    if re.search(r"-item-\w+$|-impl(-\d+)?$|-design$", d):
        wt[(r["h"], r["grp"])] += 1
for k in sorted(wt):
    print(k, wt[k])

print()
print("codex subagent threads (thread id differs from root)")
subs = db.execute(
    "select substr(id,1,instr(id,'#')-1) t, root, round(sum(dollars),2) from record "
    "where harness='codex' and day >= " + WINDOW + " group by t"
).fetchall()
subs = [s for s in subs if s[0] != s[1]]
named = sum(1 for s in subs if cx_name.get(s[0]))
rolls = set()
for base in ("sessions", "archived_sessions"):
    for p in glob.glob(HOME + "/.codex/" + base + "/**/rollout-*.jsonl*", recursive=True):
        m = re.search(r"-([0-9a-f]{8}-[0-9a-f-]{27})\.jsonl", p)
        if m:
            rolls.add(m.group(1))
print("subagent threads: %d ($%.2f); with thread_name in session_index: %d; with a rollout file: %d" % (
    len(subs), sum(s[2] for s in subs), named, sum(1 for s in subs if s[0] in rolls)))
print("names:", sorted(set(cx_name[s[0]] for s in subs if cx_name.get(s[0])))[:6])

print()
print("claude chat/initiative roots: live meta names")
for rid, r in roots.items():
    if r["grp"] in ("Chat", "Initiative") and rid in metas:
        m = metas[rid]
        print(r["grp"], "name=%r auto=%s initiative=%r state=%s" % (m.get("name"), m.get("auto_name"), m.get("initiative"), m.get("status", {}).get("state")))

if len(sys.argv) > 2 and sys.argv[2] == "detail":
    for rid, r in roots.items():
        if rid not in tk and not cv.get(rid, {}).get("ticket") and not metas.get(rid, {}).get("name"):
            print("UNNAMED", r["h"], r["grp"], r["proj"], r["reason"], round(r["usd"], 2), rid[:8], "title" if rid in tr_title else "-", tr_dir.get(rid, "")[-45:])
```

## Filed follow-up

- gx:follow-ups/1884: `record.project` is empty for most Claude roots although their tickets name project gx; cause not found.
