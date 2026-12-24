# What a design session must still ask

Research for `gx:less-questions/01`, 2026-12-24.

## Answer

- A rule that asks by topic catches **14 of the 30** changed cards. One of the 14 became pointless
  because the Person took back an earlier note.
- Of the 16 it does not ask, **4 changed nothing**. Of the other 12, **7** show a sign that puts them
  in the top 10 of the final review. The last 5 are three questions back, one spec-fix idea and one
  fact update.
- None of the 30 picked a different listed option: 14 accepted with a note, 1 plainly accepted and 15
  replied in free text. So most changes are additions or questions, which a final review with a note
  can take.
- Estimate: about **14 cards per design** (mean, final review included), against 32 today. Range 11
  to 18. The median design goes from 22 to about 10.
- The 30 are not the whole risk. Another 28 changed cards were judged `person` but are technical,
  edge, process or closing cards. The topic rule would decide about 18 of them alone.

## Baseline

Subagents judged every card from its first 1,100 characters. These are their totals.

| Category | agent | default | person | All | Changed |
| --- | --- | --- | --- | --- | --- |
| product | 70 | 126 | 58 | 254 | 50 |
| edge | 134 | 25 | 10 | 169 | 13 |
| technical | 120 | 27 | 9 | 156 | 13 |
| process | 83 | 45 | 11 | 139 | 13 |
| look | 28 | 36 | 73 | 137 | 44 |
| repeat | 49 | 23 | 39 | 111 | 21 |
| closing | 41 | 12 | 2 | 55 | 2 |
| fact-fix | 54 | 1 | 0 | 55 | 2 |
| permission | 2 | 0 | 9 | 11 | 2 |
| **All** | **581** | **295** | **211** | **1,087** | **160** |

- Changed by verdict: agent 9 (1.5%), default 21 (7.1%), person 130 (62%).
- 525 rounds. 190 hold a `person` card. 353 hold a `person` or a `default` card.
- 34 designs. Cards per design: mean 32, median 22. `person` cards: mean 6.2, median 3.

## How this was checked

- **Counted** (scripts): every number in Baseline, the card selection and the changed rates.
- **Judged** (one reader, me, not checked by a second one): whether a rule would ask a card, whether a
  card would reach the top 10, and whether a "change" was real.
- Read in full, up to 4,000 characters a card: the 30 changed `agent` and `default` cards.
- Read in part: 40 random unchanged `agent` and `default` cards (seed 1, 1,600 characters), the 28
  changed `person` cards outside product, look, permission and repeat (650 characters), and 20 random
  `person` product cards (600 characters).
- Not read: the other `person` cards, including every changed look and repeat card.
- "Ask" below means: asked under the rule in [Proposed rule](#proposed-rule).

## The 30 changed cards

"Top 10" is filled only for cards the rule does not ask.

| Card | What the Person did | Ask? | Top 10? |
| --- | --- | --- | --- |
| better-mocks2 R11 Q1 (gx opens and measures the built page) | Accepted, asked about fixed window sizes | No | No |
| better-mocks2 R19 Q6 (when the retro runs) | No pick, proposed making the review a ticket | Yes | |
| better-mocks2 R32 Q5 (page structure for Agents) | Accepted, asked for a gx command that also serves other projects | Yes | |
| better-mocks2 R34 Q7 (how to read page code) | No pick, asked about speed and another parser | No | Yes: new requirement |
| better-mocks2 R38 Q16 (shared parts catalog) | Plain accept. **Wrongly marked changed** | No | No |
| better-mocks2 R42 Q1 (one draft for failed proof) | Accepted, note repeats the choice. **Not a change** | No | No |
| better-mocks2 R47 Q2 (screens in verify) | No pick, did not understand the card | No | No |
| better-prs R4 Q3 (notes and the PR text skill) | Accepted, asked to remove the old setting | Yes | |
| better-prs R4 Q4 (project and global notes) | Accepted, added PR flow fixes not related to the card | No | Yes: visible |
| better-prs R6 Q3 (attach a merged or closed PR) | Accepted, added a confirm before marking merged | No | Yes: visible, changes stored state |
| better-prs R14 Q2 (multi-line editor) | Accepted, asked to reuse an existing input | Yes | |
| better-prs R16 Q2 (how gx remembers a request) | No pick, asked for the cleanest way | No | No |
| better-prs R23 Q6 (keys in the notes box) | Accepted, added vi mode | No | Yes: visible |
| better-prs R28 Q1 (split into Slices) | No pick, changed PR polling, then took that back | No | No |
| better-prs R29 Q2 (refresh button) | No reply, pointless after the take-back | Yes | |
| small-task-lifecycle R2 Q4 (link limits) | No pick, questioned how links are collected | No | Yes: visible limit |
| small-task-lifecycle R3 Q10 (edit into a duplicate) | Accepted, "not sure". **No change** | No | Yes: visible |
| mock-check-gate R1 Q2 (no-progress fork) | No pick, asked how this state happens | No | Yes: adds a stop |
| mock-check-gate R15 Q1 (projects without the fixture) | Accepted, forked a design for those projects | Yes | |
| small-tasks R18 Q6 (claim fix on a folder mark) | No pick, suggested changing the behaviour | No | No |
| unified-composer R23 Q1 (Send slot rule) | No pick, critiqued the mock | Yes | |
| unified-composer R24 Q1 (same) | No pick, padding is wrong | Yes | |
| unified-composer R25 Q1 (same) | Accepted, padding still wrong | Yes | |
| website R9 Q2 (design outside gx, text not quoted) | No pick, questioned the public wording | Yes | |
| bionic-reading R1 Q3 (which pages change) | Accepted, added one more place | Yes | |
| spend-stats-hourly R8 Q1 (how far back to fill) | Accepted, asked to backfill at startup on every machine | No | Yes: writes data |
| spend-stats-hourly R13 Q1 (two stories that conflict) | Accepted, dropped the new prototype ticket | Yes | |
| spend-stats-sections R11 Q5 (by hour or by day) | No pick, the card used an outdated interval | Yes | |
| pq-session-cookies R8 Q3 (who checks clients) | Accepted, said Firefox is now installed | No | No |
| marketing-scenario R1 Q2 (README feature text) | Pointed to text decided elsewhere | Yes | |

## Where I disagree with the verdicts

- Of the 9 `agent` misses, few are real `agent` errors:
  - unified-composer R23, R24 and R25 are look questions with a mock. They should be `person`.
  - spend-stats-hourly R13 Q1 drops a user story, so it is scope, not a fact fix.
  - spend-stats-sections R11 Q5 adds a view, and marketing-scenario R1 Q2 needs text only the Person
    can point to. Both should be `person`.
  - small-task-lifecycle R3 Q10 is not a change.
- The `changed` flag is wrong in both directions:
  - 3 of the 30 are not real changes (R38 Q16, R42 Q1, R3 Q10).
  - 3 of the 40 "unchanged" cards had no pick, only a question or confusion:
    pq-session-cookies R11 Q2, small-tasks R26 Q2, better-mocks2 R50 Q6. So real pushback is probably
    higher than 30 of 876. The sample is too small to say by how much.
- small-tasks R26 Q2 (`default`) decides whether a worktree and branch are deleted. It should be
  `person`.

## 40 unchanged cards

The rule asks **12 of 40** (30%, 95% interval about 18% to 45%).

| Asked because | Cards |
| --- | --- |
| Scope or a new thing | website R14 Q1, cost-popover R3 Q1, faster-go-tests R15 Q1, human-review-comment R5 Q2, better-mocks2 R19 Q1 |
| Changes how something works today | better-mocks2 R38 Q3, better-mocks2 R20 Q4 |
| Look or wording | onboarding-docs R1 Q1, model-select R10 Q2, spend-stats-hourly R23 Q1 |
| Money or data loss | small-tasks R26 Q2, unified-composer R36 Q1 |

- **Not asked (28):** better-prs R23 Q3 and R1 Q6, scheduled-runs R27 Q1 and R16 Q2,
  starred-sidebar R5 Q4, R5 Q1, R5 Q2 and R6 Q4, faster-go-tests R10 Q1, pq-strict-https R26 Q1 and
  R2 Q1, pq-session-cookies R11 Q2, mock-check-gate R3 Q2 and R6 Q2, better-mocks2 R50 Q18, R20 Q2,
  R10 Q7, R50 Q6, R2 Q2 and R11 Q7, multi-repo R7 Q1, small-task-lifecycle R8 Q2 and R4 Q12,
  onboarding-projects R4 Q1, spike-investigation R2 Q1, e2e-cleanup R13 Q9, small-tasks R25 Q2,
  spend-stats-hourly R15 Q1.
- **Close calls:** better-prs R23 Q3 and starred-sidebar R5 Q2 are asked under a strict reading of the
  map's Destination (14 of 40). The words "beyond what the Person already asked for" keep them out.
- Two of the 28 are closing cards, which the map already removes.
- About half of the 28 match a top-10 sign. The signs alone do not narrow a long list enough, so the
  order of the signs matters.

## Changed answers outside the 30

The 28 changed `person` cards in technical, edge, process and closing are lost if the rule asks by
topic only.

- The rule would still ask about 10: better-mocks2 R19 Q2, R30 Q1, R40 Q2, model-select R9 Q2,
  scheduled-runs R1 Q1 and R9 Q1, faster-go-tests R1 Q1 and R2 Q4, pq-strict-https R17 Q3,
  onboarding-docs R3 Q2.
- It would decide about 18 alone. At least 6 of those picked another listed option:
  better-mocks2 R44 Q1 (phone menu names), scheduled-runs R1 Q2 (custom check command) and R21 Q2
  (skipping a project), queue-prompt R5 Q3 (slash text), spend-stats-sections R7 Q5 (empty Pinned
  page), onboarding-docs R7 Q2 (install trial).
- Several of these are small visible behaviour. The final review is the only place that catches them.
- I did not rank these 18 against the top-10 signs.

## Proposed rule

```text
Ask the Person only when a choice:
- adds or drops a feature, screen, command or setting;
- changes or removes how something works today, beyond what the Person already asked for;
- sets how something looks, or the words gx's users will read;
- spends money, or can delete or rewrite data or published work;
- needs a fact or file only the Person has.
Decide every other choice, including how an agreed feature behaves in detail.
Record each one for the final review.
```

- In the gx repo, "something works today" includes verify, gates, checks and ticket flow. They are
  product behaviour, not process.
- "Words users will read" and "a fact or file only the Person has" go a little beyond the map's
  Destination.
- I did not add a clause for new requirements (a tool or a version). It would catch one card
  (R34 Q7). A top-10 sign covers it.

## Top 10 signs

Rank the decided choices by the first sign they match, in this order:

1. It writes, deletes or backfills stored data.
2. It adds a stop, a manual step or a new requirement for the Person or a project.
3. The Person will see or press it: a key, control, confirm, message, limit or order.
4. It was a close call: the Agent saw a real alternative and named a tradeoff.
5. It rests on a fact nobody checked, or goes against an earlier answer of the Person.

Leave out claim fixes with no change in behaviour, test plans, ticket splits and internal names.

- Sign 4 has the best support in numbers: `default` cards changed 7.1% of the time, `agent` cards
  1.5%.
- Among `agent` and `default` cards, changed rates by category were: product 9 of 196, technical 5 of
  147, look 3 of 64, process 4 of 128, repeat 3 of 72, edge 4 of 159, closing 0 of 53.
- The order of signs 1 to 3 is my judgement. It was not tested.

## Cards per design

| Part | Cards over 34 designs | Basis |
| --- | --- | --- |
| Unchanged `agent` and `default` still asked | 254 | 30% of 846, from the sample |
| Changed `agent` and `default` still asked | 14 | judged above |
| `person` product, look, permission | 126 | 90% of 140; 18 of 20 sampled product cards |
| `person` technical, edge, process, closing | 14 | 10 of 28 changed, plus a guess of 4 of 13 |
| `person` repeat | 30 | a guess, 30 of 39 |
| **All** | **438** | **13 per design** |

- Plus one final review card: about **14**. Plus the manual checklist in designs that need one.
- The sample interval gives 11 to 18.
- The median design has about 10 (22 scaled by the same share).
- This replays today's cards. It does not model fewer repeats from clearer or earlier scope cards.
- 19 is the median number of `agent` and `default` cards per design today. After the rule takes its
  share, about 13 are left, so the top 10 holds most of them in a typical design. The largest design
  has 122, so there the order of the signs decides what the Person sees. 15 of the 30 changed cards
  come from the two designs better-mocks2 and better-prs, where top-10 placement is least certain.

## Open points

- Does "money" include agent usage and tokens? I counted a model switch as money and verify token
  cost (R47 Q2) as not.
- The rule still asks many look cards. Looks were 137 of 1,087 cards. To get far below 14, the look
  questions would have to be grouped.
- Codex sessions are not counted.
- Card text was cut at 1,100 characters for the verdicts.

## Probe commands

The verdicts came from subagents that followed the brief below, so a rerun will not give the same
verdicts. Of the commands here, I ran `merge.py` and `probe.py`. The `extract.py` and `analyze.py`
lines are read from their arguments: the session that started this research ran them.

```bash
W=/path/to/work-dir   # holds the scripts and brief.md below
SINCE=2026-12-10
python3 "$W/extract.py" "$W/rounds" "$SINCE"
python3 "$W/analyze.py" "$W/rounds" "$W/compact"
# Subagents then read $W/compact/*.md by $W/brief.md and write $W/out-a.jsonl to $W/out-d.jsonl.
python3 -I "$W/merge.py"
python3 -I "$W/probe.py" "$W" stats
python3 -I "$W/probe.py" "$W" changed
python3 -I "$W/probe.py" "$W" sample
python3 -I "$W/probe.py" "$W" person
python3 -I "$W/probe.py" "$W" product
```

`extract.py` (one edit for this copy: the home path in two filters is now `PREFIX`):

```python
"""Extract grilling rounds (question cards + the person's reply) from Claude design sessions."""
import glob, json, os, re, sys
from collections import defaultdict

ROOT = os.path.expanduser("~/.claude/projects")
PREFIX = os.path.expanduser("~/dev/").replace("/", "-")
OUT = sys.argv[1]
SINCE = sys.argv[2]
CARD = re.compile(r"^❓ \*\*Q\d+\*\*", re.M)

def text_of(content):
    if isinstance(content, str):
        return content
    return "\n".join(b.get("text", "") for b in content if isinstance(b, dict) and b.get("type") == "text")

rounds = defaultdict(list)
seen = set()
sessions = defaultdict(set)
for d in sorted(os.listdir(ROOT)):
    if "private-tmp" in d or not d.endswith("-design") or "-impl" in d and not d.startswith(PREFIX + "gx-multi-impl"):
        continue
    if d.endswith("less-questions-design"):
        continue
    name = re.sub("^" + re.escape(PREFIX), "", d)
    for f in sorted(glob.glob(os.path.join(ROOT, d, "*.jsonl"))):
        pending = None
        step = ""
        for line in open(f, errors="replace"):
            try:
                e = json.loads(line)
            except ValueError:
                continue
            if e.get("isSidechain"):
                continue
            m = e.get("message") or {}
            c = m.get("content")
            if c is None:
                continue
            if e.get("type") == "assistant":
                for b in c if isinstance(c, list) else []:
                    if b.get("type") == "tool_use" and b.get("name") == "Bash":
                        s = re.search(r"gx agent step ([a-z-]+)(.*)", b["input"].get("command", ""))
                        if s:
                            step = (s.group(1) + s.group(2))[:120]
                t = text_of(c)
                if CARD.search(t):
                    if e.get("uuid") in seen:
                        pending = None
                        continue
                    seen.add(e.get("uuid"))
                    pending = {"date": e.get("timestamp", "")[:10], "session": os.path.basename(f)[:8], "step": step, "text": t, "reply": ""}
                    rounds[name].append(pending)
                    sessions[name].add(f)
            elif e.get("type") == "user" and pending is not None:
                if e.get("isMeta"):
                    continue
                t = text_of(c).strip()
                if not t or t.startswith("<task-notification") or t.startswith("<system-reminder"):
                    continue
                pending["reply"] = t
                pending = None

os.makedirs(OUT, exist_ok=True)
tot = 0
print(f"{'design':60} first      last       sess rounds cards")
for name, rs in sorted(rounds.items(), key=lambda kv: min(r["date"] for r in kv[1])):
    rs.sort(key=lambda r: r["date"])
    if rs[-1]["date"] < SINCE:
        continue
    cards = sum(len(CARD.findall(r["text"])) for r in rs)
    tot += cards
    print(f"{name:60} {rs[0]['date']} {rs[-1]['date']} {len(sessions[name]):4} {len(rs):5} {cards:5}")
    with open(os.path.join(OUT, name + ".md"), "w") as o:
        for i, r in enumerate(rs, 1):
            o.write(f"\n\n=== ROUND {i} | {r['date']} | session {r['session']} | step: {r['step']}\n{r['text']}\n--- REPLY\n{r['reply'][:3000]}\n")
print("total cards", tot)
```

`analyze.py`:

```python
"""Per-card stats: type, step, recommended answer, the person's choice, notes. Writes compact cards for classification."""
import glob, os, re, sys, json
from collections import Counter, defaultdict

SRC, OUT = sys.argv[1], sys.argv[2]
os.makedirs(OUT, exist_ok=True)
norm = lambda s: re.sub(r"[^a-z0-9]+", " ", s.lower()).strip()
recs = []
for f in sorted(glob.glob(SRC + "/*.md")):
    design = os.path.basename(f)[:-3]
    body = open(f).read()
    compact = []
    for rd in re.split(r"\n\n=== ROUND ", body)[1:]:
        head, rest = rd.split("\n", 1)
        num, date, sess, step = [x.strip() for x in head.split(" | ", 3)]
        text, reply = rest.rsplit("\n--- REPLY\n", 1)
        parts = re.split(r"(?m)^(?=❓ \*\*Q\d+\*\*)", text)
        answers = re.split(r"(?m)^(?=Q\d+ - )", reply)
        amap = {}
        for a in answers:
            m = re.match(r"Q(\d+) - ", a)
            if m:
                amap[m.group(1)] = a.strip()
        for p in parts[1:]:
            q = re.match(r"❓ \*\*Q(\d+)\*\*(?: *[-–—:] *)?(.*)", p)
            n = q.group(1)
            t = re.search(r"\*\*(.+?)\*\*", q.group(2))
            title = t.group(1) if t else q.group(2)[:100]
            blk = re.search(r"```gx-question\n(.*?)```", p, re.S)
            y = blk.group(1) if blk else ""
            typ = (re.search(r"^type:\s*([\w-]+)", y, re.M) or [None, "none"])[1]
            rec = (re.search(r"^recommended:\s*[\"']?([\w-]+)", y, re.M) or [None, ""])[1]
            opts = dict(re.findall(r"- id:\s*[\"']?([\w-]+)[\"']?\s*\n\s*label:\s*[\"']?(.*?)[\"']?\s*$", y, re.M))
            a = amap.get(n, "")
            note = ""
            res = "unparsed"
            if a:
                first, _, more = a.partition("\n")
                note = more.strip()
                val = first[len(f"Q{n} - "):]
                if val.startswith(title):
                    val = val[len(title):].lstrip(": ")
                if typ == "yes-no":
                    m = re.match(r"(Yes|No)\b", val)
                    if m:
                        res = "rec" if m.group(1).lower() == (rec or "yes").lower() else "other"
                elif opts:
                    hit = [k for k, l in opts.items() if norm(l) and norm(val).endswith(norm(l)) or norm(val) == norm(l)]
                    if hit:
                        res = "rec" if hit[0].lower() == rec.lower() else "other"
                if res == "unparsed" and val.strip():
                    res = "freetext"
            elif reply.strip():
                res = "freetext-round"
            else:
                res = "no-reply"
            recs.append(dict(design=design, round=int(num), date=date, step=step.split(" ")[0] or "?", steptitle=step, q=n, title=title, type=typ, res=res, note=bool(note), words=len(re.sub(r"```.*?```", "", p, flags=re.S).split())))
            pb = re.sub(r"```gx-question.*?```", "", p, flags=re.S).strip()
            compact.append(f"## {design} R{num} Q{n} | {step} | result={res}\n{pb[:1100]}\nANSWER: {(a or reply)[:500]}\n")
    open(f"{OUT}/{design}.md", "w").write("\n".join(compact))
json.dump(recs, open(OUT + "/recs.json", "w"))

def table(key, rs=recs):
    g = defaultdict(list)
    for r in rs:
        g[key(r)].append(r)
    for k, v in sorted(g.items(), key=lambda kv: -len(kv[1])):
        c = Counter(r["res"] for r in v)
        dec = c["rec"] + c["other"]
        print(f"{str(k)[:52]:52} n={len(v):4} rec={c['rec']:4} other={c['other']:3} rec%={100*c['rec']//max(dec,1):3} free={c['freetext']+c['freetext-round']:3} noreply={c['no-reply']:3} notes={sum(r['note'] for r in v):3} words={sum(r['words'] for r in v)//len(v)}")
print("ALL"); table(lambda r: "all")
print("TYPE"); table(lambda r: r["type"])
print("STEP"); table(lambda r: r["step"])
print("SPECIAL"); table(lambda r: "shared understanding" if "shared understanding" in r["title"].lower() else "accept defaults" if "defaults" in r["title"].lower() else "other")
rec_clean = [r for r in recs if r["res"] == "rec" and not r["note"]]
print("rec with no note:", len(rec_clean), "of", len(recs))
print("DESIGN"); table(lambda r: r["design"])
```

`merge.py` (its last list also shows unchanged cards with `result=other`):

```python
import glob, json, os
from collections import Counter
B = os.path.dirname(os.path.abspath(__file__))
rows = [json.loads(l) for f in sorted(glob.glob(B + "/out-?.jsonl")) for l in open(f) if l.strip()]
recs = {f"{r['design']} R{r['round']} Q{r['q']}": r for r in json.load(open(B + "/compact/recs.json"))}
print("cards", len(rows), "unique", len({r["id"] for r in rows}), "joined", sum(r["id"] in recs for r in rows))
print("verdict", Counter(r["verdict"] for r in rows))
print("changed by verdict", Counter(r["verdict"] for r in rows if r["changed"]))
print("cat x verdict")
for c, n in Counter(r["cat"] for r in rows).most_common():
    v = Counter(r["verdict"] for r in rows if r["cat"] == c)
    ch = sum(r["changed"] for r in rows if r["cat"] == c)
    print(f"  {c:11} {n:4} {dict(v)} changed={ch}")
print("result x verdict", Counter((r["verdict"], recs[r["id"]]["res"]) for r in rows if r["id"] in recs))
rk = lambda i: i.rsplit(" Q", 1)[0]
allr = {rk(r["id"]) for r in rows}
print("rounds", len(allr), "with a person card", len({rk(r["id"]) for r in rows if r["verdict"] == "person"}),
      "with person or default", len({rk(r["id"]) for r in rows if r["verdict"] != "agent"}))
print("changed but agent/default, or option 'other' and not person:")
for r in rows:
    x = recs.get(r["id"], {})
    if r["verdict"] != "person" and (r["changed"] or x.get("res") == "other"):
        print("  ", r["id"], r["cat"], r["verdict"], x.get("res"), "|", x.get("title", "")[:110])
```

`probe.py`:

```python
"""Select and print cards for the 'what to ask' check.

probe.py W MODE [START END]   W holds rounds/, compact/recs.json and out-?.jsonl
MODE: changed (changed agent/default), sample (40 unchanged agent/default, seed 1),
      person (changed person cards in technical/edge/process/closing),
      product (20 person product cards, seed 1), stats
"""
import glob, json, random, re, statistics, sys
from collections import Counter

W, MODE = sys.argv[1], sys.argv[2]
rows = [json.loads(l) for f in sorted(glob.glob(W + "/out-?.jsonl")) for l in open(f) if l.strip()]
recs = {f"{r['design']} R{r['round']} Q{r['q']}": r for r in json.load(open(W + "/compact/recs.json"))}


def card(cid):
    design, rn, qn = re.match(r"(\S+) R(\d+) (Q\d+)", cid).groups()
    body = open(f"{W}/rounds/{design}.md").read()
    for rd in re.split(r"\n\n=== ROUND ", body)[1:]:
        if rd.split(" | ", 1)[0] != rn:
            continue
        text, reply = rd.split("\n", 1)[1].rsplit("\n--- REPLY\n", 1)
        for p in re.split(r"(?m)^(?=❓ \*\*Q\d+\*\*)", text)[1:]:
            if p.startswith(f"❓ **{qn}**"):
                a = [x for x in re.split(r"(?m)^(?=Q\d+ - )", reply) if x.startswith(qn + " - ")]
                return p.strip(), (a[0] if a else reply).strip()


if MODE == "stats":
    des = lambda i: i.split(" ")[0]
    ds = sorted({des(r["id"]) for r in rows})
    per = Counter(des(r["id"]) for r in rows)
    person = Counter(des(r["id"]) for r in rows if r["verdict"] == "person")
    other = Counter(des(r["id"]) for r in rows if r["verdict"] != "person")
    print("designs", len(ds), "cards mean", round(len(rows) / len(ds), 1), "median", statistics.median(per[d] for d in ds))
    print("person median", statistics.median(person[d] for d in ds))
    print("agent+default median", statistics.median(other[d] for d in ds), "designs with <=10", sum(other[d] <= 10 for d in ds), "max", max(other.values()))
    for c in sorted({r["cat"] for r in rows}):
        x = [r for r in rows if r["cat"] == c]
        a = [r for r in x if r["verdict"] != "person"]
        p = [r for r in x if r["verdict"] == "person"]
        print(c, "agent+default changed", sum(r["changed"] for r in a), "/", len(a), "| person changed", sum(r["changed"] for r in p), "/", len(p))
    print("results of changed agent+default", Counter(recs[r["id"]]["res"] for r in rows if r["changed"] and r["verdict"] != "person"))
    sys.exit()

low = sorted((r for r in rows if r["verdict"] != "person" and not r["changed"]), key=lambda r: r["id"])
prod = sorted((r for r in rows if r["verdict"] == "person" and r["cat"] == "product"), key=lambda r: r["id"])
sel = {
    "changed": lambda: [r for r in rows if r["changed"] and r["verdict"] != "person"],
    "sample": lambda: random.Random(1).sample(low, 40),
    "person": lambda: [r for r in rows if r["changed"] and r["verdict"] == "person" and r["cat"] in ("technical", "edge", "process", "closing")],
    "product": lambda: random.Random(1).sample(prod, 20),
}[MODE]()
print("#", MODE, len(sel))
a = int(sys.argv[3]) if len(sys.argv) > 3 else 0
b = int(sys.argv[4]) if len(sys.argv) > 4 else len(sel)
for i, r in list(enumerate(sel, 1))[a:b]:
    p, reply = card(r["id"])
    print(f"\n########## {i}. {r['id']} | cat={r['cat']} verdict={r['verdict']} changed={r['changed']} result={recs[r['id']]['res']}")
    print(p[:4000])
    print("--- REPLY:", reply[:1500])
```

`brief.md`, the classification brief (its output and reply format sections are left out):

```text
Each card starts with `## <design> R<round> Q<n> | step | result=`. The result compares the reply with
the Agent's recommendation: rec, other, freetext, freetext-round, no-reply, unparsed.

Judge from the card's content, not from its result.

Category (pick one):
- product: what the person sees or does, a feature in or out, scope, the Destination.
- look: visual taste, mock choice, wording on screen.
- technical: internals, architecture, storage, algorithm, an error path the person rarely sees.
- edge: a rare edge case, a fallback, a bound or a threshold.
- process: how the work is split, tested, verified, ordered or recorded.
- fact-fix: a correction to the spec, a review finding or claim with one sensible answer.
- closing: "Shared understanding", "Accept these defaults?".
- permission: spend, usage limit, running something, a real-world action.
- repeat: asks again because the first card was unclear, or re-asks something already settled.

Verdict (pick one):
- agent: the Agent could decide it alone and just list it in a summary. One answer is clearly better
  given the code, the stated goal or an earlier answer, and a wrong pick is cheap to fix.
- default: has a real alternative, but a "decided unless you object" line would do.
- person: needs the Person. Taste, scope, money, risk, or a preference the Agent cannot know.

For every other, freetext or note that changed the outcome, ask whether the Agent could have
predicted it. If not, the verdict is person.

changed is true when the reply overrode or materially changed the recommendation.
```
