# Why kept differences came back in review round 2

Ticket: `gx:mock-flow-proof-problems/02`. Data: `mock-review.json` of `gx:rebase-mid-implement-impl-2`.
Code: this repo at `271e575f4`.

## Answer

The rule "one Keep the build answer covers the same part, property, mock value and built value on
every screen" would **not** have stopped round 2 on its own.

- Round 2 asked 8 differences on 4 screens (g15 and g16).
- The rule covers 4 of them: `p[2] box` and `p[2] text` on the two g15 screens.
- It does not cover the other 4: the `text` of the whole part `panel`, once on each screen. Each
  of these has a value pair that no earlier answer holds.
- So all 4 screens would still be asked.
- The 4 uncovered ones are repeats of what elements inside the part already show (see "Whole-part
  values"). Covering them too would leave nothing to ask in g15 and g16.

Round 3 held no measured difference. Its two groups (and g17, g18 of round 2) are the "mock cannot
show dialog" items. They store no values, so no value rule applies to them.

## The table for g15 and g16

"Kept in round 1" means an exact match of part, property, mock value and built value on any screen.
The `Stopped …` words are the panel's stop step title.

| Group | Screen | Property | Mock → built | Kept in round 1? | What differs |
|---|---|---|---|---|---|
| g15 | b-page-conflict | `text` | `…Stopped 2 agents, saved their edits…` → `…Stopped the agents and saved their edits…` | No | Never asked with this pair. Round 1 g41 (fix) had the same mock value, but built `Stop agents and save their edits`. |
| g15 | b-page-conflict | `p[2] box` | `226.5625px 22px` → `264.03125px 22px` | Yes, g45: failed, old-base, resumed | |
| g15 | b-page-conflict | `p[2] text` | `Stopped 2 agents, saved their edits` → `Stopped the agents and saved their edits` | Yes, g45: failed, old-base, resumed | |
| g15 | b-page-rebasing | `text` | the same kind of pair, with this screen's words | No | New pair. It also holds `05 Prune slow tests` → `A conflict agent is fixing a conflict`, kept in g42 as `p[5] text`. |
| g15 | b-page-rebasing | `p[2] box` | `226.5625px 22px` → `264.03125px 22px` | Yes, g45: failed, old-base, resumed | |
| g15 | b-page-rebasing | `p[2] text` | as on conflict | Yes, g45: failed, old-base, resumed | |
| g16 | b-page-failed | `text` | whole failed panel | No | g44 (keep) had the same mock value on this screen; only the built value differs (the title fix changed it). |
| g16 | b-page-resumed | `text` | whole resumed panel | No | The same, against g44 on resumed. |

Why g15 came back for `p[2]`: round 1 answered "keep" for it only on failed, old-base and resumed.
On conflict and rebasing the build then still showed `Stop agents and save their edits`, which was
answered "fix" (g41). After the fix, those two screens showed the other built value.

Why g16 holds only `text`: on failed and resumed, `p[2]` was already approved by g45 (same screen),
so it was filtered out (`server/mockreview/groups.go:137-156`). Only the part's `text` had a new
built value.

## Whole-part values

### How the code makes them

`mockcapture/look.js` reads each hooked part (`data-mock-part`):

- `text` (lines 153-163, 186): the part's `innerText`, minus wording hidden by opacity 0, with
  spaces collapsed. So it holds the words of every element inside.
- `box` (line 174): width and height of the part's bounding rectangle.
- `child-count` (line 185): the number of top-level entries of the element tree with an opacity
  other than 0. The tree (lines 98-139) keeps only elements with a look of their own (text,
  background, border, shadow, icon or interactive) and looks through other wrappers.

`mockcapture/look.go:354-395` writes one row per part property, then `compareNodes`
(`look.go:399-424`) writes one row per element property (`p[2] text`) or element
(`p[7] element`, `present`/`absent`). `mockcapture/compare.go:82-98` turns each row into a flat
`Difference`. No field links a part row to element rows.

Exception: when a part holds sample content, `text` is only the part's own text nodes
(`look.go:366-370`), and `box` compares the height only (`look.go:90-104`).

### How many are repeats

Round 2: 4 of 8, all `text`. No `box` or `child-count` row came back.

I checked each by replacing, in the part's mock text, the mock words of each element `text` row with
its built words (rows asked in that round, plus rows the Person had kept on that screen).

| Screen | Result of the replacement |
|---|---|
| g15 conflict | Equals the built text, from round 2 rows alone |
| g15 rebasing | Equals the built text only with the kept `p[5] text` row added |
| g16 failed | All but the inserted words `– Resume agents Not started` |
| g16 resumed | All but the inserted words `Resume agents Not started –` |

The inserted words belong to extra elements (`p[7]`, `p[8]` and a `span` element rows, kept in
g44). An element row stores only `present`, not the element's text. That these elements hold those
words is my reading; the stored data cannot prove it.

In round 1 there are 28 whole-part rows (26 kept, 2 fix):

- `child-count`: in all 8 rows, the change equals extra minus missing top-level `element` rows.
- `text`: the replacement gives the built text for g41 and g45 (3 rows). For the others, what is
  left is only inserted words, which fit extra elements.
- `box`: cannot be worked out from the element rows. Margins and gaps are not stored.

### Can the code tell?

- **From the stored data:** only in part. Text of extra and missing elements is lost, and nothing
  links `box` to inner rows.
- **At compare time:** more is known. `report.compare` has both element trees, with each element's
  own text and box (`look.go:56-83`, `354-395`), and the part's `OwnText`. It does not check today
  whether inner rows explain a part row.

Options, none tested:

1. Drop a part's `text` and `child-count` rows when it has element rows. Risk: a change in the
   part's own text nodes shows only in `text`.
2. Drop them only when the element rows, replayed on the mock tree, give the built value.
3. Keep them as rows, and count them as covered when every element row of that part and screen is
   approved.
4. Store the text of extra and missing elements, so the review side can do options 2 or 3.

`box` needs its own decision under each option.

## Element keys

From code reading; no case of one text under two keys exists in this data.

A key is `tag[n]`: the n-th sibling of that tag among the elements in the tree
(`look.go:524-532`), with the parent's path in front. A paired or missing element uses the **mock**
side's number, an extra one uses the **built** side's (`look.go:458-520`). The same text gets
another key on another screen when:

- that screen has more or fewer earlier siblings of the same tag;
- a wrapper has a look on one screen and not on the other, so the path gains or loses a step such
  as `div[1]/`;
- the element uses another tag;
- an earlier sibling is hidden (`display: none` elements are skipped), or is itself a listed part on
  one screen and not the other (`look.js:105`).

Measured in this data:

- `Stopped 2 agents, saved their edits` is `p[2] text` on all 5 screens that have it.
- One key holds different texts: `p[3]` and `p[4]` differ by screen.
- Because mock and built numbering share one name space, **one key can mean two elements on one
  screen**. Example: on b-page-failed, `p[7] box-y` is the mock's 7th `p`, and `p[7] element` is an
  extra built `p`. This happens for 8 key and screen pairs in round 1.

## Would the rule hide something wrongly?

Measured: **no**. No part, property, mock value and built value was answered "keep" on one screen
and "fix" on another, with exact matching or with 1px on all positions.

This test is weak: one epic, one mock file, one width, and only 13 "fix" differences (all g41).

The data does show values that do not say which element they are about:

- `actions` `button[1] element` `absent` → `present` is one tuple on 5 screens. It is 79px wide on
  old-base and resumed (g47, "Queue") and 174px on push-refused, pushed and push-again-confirm
  (g46, "Remove from queue"). Both were kept, but under two different reasons. Under the rule,
  keeping one covers the other.
- All 10 element tuples have the values `absent`, `present`.

20 of the 79 distinct tuples appear on 2 or more screens.

## Tolerance: the code and the spec

`mockcapture/look.go:714-733`: `SameDifference` allows 1px only when the property is exactly
`box-x`, `box-y` or starts with `scroll[`. Element rows (`p[7] box-y`) and all `box` values must
match exactly. `docs/specs/better-mocks2.md:492-495` says "positions with 1px tolerance", with no
such limit. On this data the difference changes no result.

## Approval readers and writers

There are two stores:

- **Epic data:** `approvals` in `mock-review.json`, with screen (file, state, width) and both values
  (`tickets/mockreview/mockreview.go:230-245`).
- **Ticket lines:** `## Mock approvals`, each backed by a log event (`mockapprovals/mockapprovals.go`).
  They name mock file and state, not width. A line with no values covers any values of that part and
  property (`mockapprovals.go:209-218`).

The epic `rebase-mid-implement-impl-2` has no `## Mock approvals` section in any ticket. All 109
approvals are in the epic data.

### Writers

| What | Where |
|---|---|
| Review finish, "Keep the build" → epic data | `server/mockreview/finish.go:75`, `119-134`; `tickets/mockreview/mockreview.go:241` |
| `gx tickets mock-approve` before the build (citation) → ticket line, no values | `cmd/serverapi/tickets_mock_approve.go:19`; `server/ticketops/routes.go:52`; `server/ticketops/block.go:115-143` (`Write` at 140) |
| `mock-approve --question N` → ticket line with values | `server/ticketops/block.go:182-205`; `mockapprovals/answer.go:165-197` (`Write` at 190) |
| `--remove-unit` → log event only | `mockapprovals/answer.go:232-270` |
| Copy on fork or hand-over | `mockapprovals/copy.go:64`, `211`; called from `cmd/tickets/tickets_add_mock.go:177-179`, `tickets_mock_hand_over.go:86` |
| Removal of ticket lines after a repair or mock update | `tickets/mockrun/repair.go:121`; `mockapprovals/removal.go:47` |

Nothing removes an entry from the epic data's `approvals`.

### Readers of the epic data

| Reader | Where | Matches on screen? |
|---|---|---|
| `Kept` | `mockapprovals/mockapprovals.go:202-207` | Yes (file, state, width) |
| Review check, via `approved` → open differences | `server/mockreview/check.go:118-139`; `server/mockreview/groups.go:137-156` | Through `Kept` |
| Mock update after the review | `server/mockreview/update.go:55-72` (lines 64, 67) | Through `Kept` |
| Fork of states with open differences | `mockapprovals/copy.go:129-161` (line 153) | Through `Kept` |
| Repair and mock update: "is this part's removal approved?" | `tickets/mockrun/repair.go:211-233` (line 225) | Its own loop: file, state, part; not width |

The web review page and `server/mockreview/read.go` do not read approvals.

### Readers of ticket lines

| Reader | Where |
|---|---|
| Review check, every ticket of the epic | `server/mockreview/check.go:137` |
| `gx tickets mock add` | `cmd/tickets/tickets_mock.go:42`; `tickets/mockresults/verifyrow.go:48` |
| `gx tickets mock check` | `cmd/tickets/tickets_mock_check.go:56`; `tickets/mockrun/run.go:288`; `verifyrow.go:48` |
| Finish check | `cmd/tickets/tickets_finish_guard.go:84`; `tickets/mockresults/unsettled.go:108-128` |
| Context note (count of unchecked states) | `cmd/agent/agent_context_note.go:128` |
| Fork and hand-over | `mockapprovals/copy.go:29`, `230-258` |

`tickets mock repair` does not read approvals to prove a difference; it needs `--proof` values. The
finish check does not read the epic data: a web `fail` needs no approval there
(`unsettled.go:101-116`).

### What a cross-screen match would touch

Widening `Kept` changes all four of its users at once, including the mock update: it would then
take again states of screens the Person never saw an answer box for. `repair.go:225` has its own
match and would not change. Ticket lines use `Covers`, which is separate.

Options for where to widen: in `Kept`; at the review finish (write one approval per matching screen,
which misses screens measured later); or a new approval kind with no screen.

## Probe commands

`$REVIEW` is `mock-review.json` of `gx:rebase-mid-implement-impl-2`. `$SCRATCH` is any scratch
directory. Both probes only read.

```sh
jq -r '.rounds[] | "ROUND \(.number) finished=\(.finished) answers=\(.answers|tojson)", (.groups[] | "\(.id) [\(.recommendation)] \(.title) | screens=\([.screens[].screen.state]|join(",")) diffs=\([.screens[].differences[]?]|length) fix=\(.fix_tickets|tojson)")' "$REVIEW"
rg -c "^## Mock approvals" "$(dirname "$REVIEW")"
python3 -I "$SCRATCH/kept02.py" "$REVIEW"
```

`kept02.py`:

```python
#!/usr/bin/env python3
"""Evaluate "one Keep covers the same part, property, mock and built value on
every screen" against a mock-review.json. Read-only. Usage: kept02.py REVIEW"""
import json, re, sys
from collections import defaultdict

data = json.load(open(sys.argv[1]))


def position(prop):
    # mockcapture/look.go isPosition: the part's own box-x, box-y and scroll[n].
    return prop in ("box-x", "box-y") or prop.startswith("scroll[")


def nums(s):
    return [float(x) for x in re.findall(r"-?\d+(?:\.\d+)?(?=px)", s)]


def near(a, b):
    skel = lambda s: re.sub(r"-?\d+(?:\.\d+)?(?=px)", "#", s)
    return skel(a) == skel(b) and all(abs(x - y) <= 1 + 1e-9 for x, y in zip(nums(a), nums(b)))


def same(a, b, loose=False):
    if a["part"] != b["part"] or a["property"] != b["property"]:
        return False
    tol = position(a["property"]) or (loose and re.search(r"box(-[xy])?$", a["property"]))
    eq = near if tol else (lambda x, y: x == y)
    return eq(a["mock_value"], b["mock_value"]) and eq(a["built_value"], b["built_value"])


def rows():
    for r in data["rounds"]:
        answers = r.get("answers") or []
        for g in r.get("groups") or []:
            for s in g.get("screens") or []:
                scr = s["screen"]
                own = [a for a in answers if a["group"] == g["id"] and a.get("screen") == scr]
                whole = [a for a in answers if a["group"] == g["id"] and not a.get("screen")]
                a = (own or whole or [{}])[0]
                for d in s.get("differences") or []:
                    yield dict(d, round=r["number"], group=g["id"], state=scr["state"],
                               width=scr["width"], file=scr["file"], choice=a.get("choice", "-"))


ALL = list(rows())


def short(v, n=44):
    return v if len(v) <= n else v[:n] + "..."


def where(ms):
    seen = []
    for m in ms:
        t = f'{m["group"]}:{m["state"]}'
        if t not in seen:
            seen.append(t)
    return ", ".join(seen)


print("## inventory")
for r in data["rounds"]:
    print("round", r["number"], "finished", r.get("finished", False),
          "answers", [(a["group"], a.get("screen", {}).get("state"), a["choice"]) for a in r.get("answers") or []])
    for g in r.get("groups") or []:
        print("  ", g["id"], g.get("recommendation"), repr(g["title"]), "screens",
              [(s["screen"]["state"], len(s.get("differences") or []), s.get("not_opened", False),
                [u["part"] for u in s.get("unshown") or []]) for s in g.get("screens") or []])
print("mock files", sorted({d["file"].rsplit("/", 1)[1] for d in ALL}), "widths", sorted({d["width"] for d in ALL}))
print("approvals stored", len(data.get("approvals") or []))

print("\n## round 2 and 3 against round 1 kept")
kept1 = [d for d in ALL if d["round"] == 1 and d["choice"] == "keep"]
all1 = [d for d in ALL if d["round"] == 1]
for d in [d for d in ALL if d["round"] > 1]:
    m = [k for k in kept1 if same(k, d)]
    loose = [k for k in kept1 if same(k, d, True)]
    print(f'\nR{d["round"]} {d["group"]} {d["state"]} | {d["part"]} | {d["property"]} | {short(d["mock_value"])} -> {short(d["built_value"])} | answered {d["choice"]}')
    print("   exact:", where(m) or "NO", "" if len(loose) == len(m) else f"| loose 1px only: {where(loose)}")
    if not m:
        pp = [k for k in all1 if k["part"] == d["part"] and k["property"] == d["property"]]
        for k in pp:
            diff = [f for f in ("mock_value", "built_value") if k[f] != d[f]]
            print(f'   same part+property: {k["group"]}:{k["state"]} {k["choice"]} differs in {diff}: {short(k["mock_value"])} -> {short(k["built_value"])}')
        other = [k for k in all1 if k["part"] == d["part"] and k["property"] != d["property"]
                 and k["mock_value"] == d["mock_value"] and k["built_value"] == d["built_value"]]
        for k in other:
            print(f'   same values, other key: {k["group"]}:{k["state"]} {k["choice"]} {k["property"]}')

print("\n## whole-part rows and inner rows")
WHOLE = ("text", "box", "child-count")
for d in [d for d in ALL if d["property"] in WHOLE]:
    scr = (d["file"], d["state"], d["width"])
    inner = [k for k in ALL if (k["file"], k["state"], k["width"]) == scr and k["part"] == d["part"]
             and " " in k["property"] and (k["round"] == d["round"] or (k["round"] < d["round"] and k["choice"] == "keep"))]
    line = f'R{d["round"]} {d["group"]} {d["state"]} {d["part"]} {d["property"]} inner={len(inner)}'
    if d["property"] == "text":
        def apply(ks):
            t = d["mock_value"]
            for k in ks:
                if k["property"].endswith(" text"):
                    t = t.replace(k["mock_value"], k["built_value"], 1)
            return t
        now = apply([k for k in inner if k["round"] == d["round"]])
        both = apply(inner)
        line += f' explained_by_same_round={now == d["built_value"]} explained_with_kept={both == d["built_value"]}'
        if both != d["built_value"]:
            a, b = both.split(), d["built_value"].split()
            import difflib
            line += " left=" + str([(t, " ".join(a[i:j]), " ".join(b[k:l]))
                                    for t, i, j, k, l in difflib.SequenceMatcher(None, a, b).get_opcodes() if t != "equal"])
    else:
        line += " inner_props=" + str(sorted({k["property"] for k in inner}))
    print(line, f'| {short(d["mock_value"], 20)} -> {short(d["built_value"], 20)}' if d["property"] != "text" else "")

print("\n## child-count against top-level element rows")
for d in [d for d in ALL if d["property"] == "child-count"]:
    top = [k for k in ALL if (k["round"], k["state"], k["part"]) == (d["round"], d["state"], d["part"])
           and re.fullmatch(r"[\w-]+\[\d+\] element", k["property"])]
    delta = sum(1 if k["built_value"] == "present" else -1 for k in top)
    print(d["state"], d["part"], d["mock_value"], "->", d["built_value"], "top-level rows give", delta,
          "match", int(d["built_value"]) - int(d["mock_value"]) == delta)

print("\n## one key that is two elements on one screen")
rk = defaultdict(set)
for d in ALL:
    path = d["property"].rsplit(" ", 1)
    if len(path) == 2:
        rk[(d["round"], d["state"], d["part"], path[0])].add(path[1])
for k, v in sorted(rk.items()):
    if "element" in v and len(v) > 1:
        print(k, sorted(v))

print("\n## counts by round and choice")
counts = defaultdict(int)
for d in ALL:
    counts[(d["round"], d["choice"], "whole" if d["property"] in WHOLE else "other")] += 1
print(dict(sorted(counts.items())))

print("\n## tuples answered both keep and fix")
for loose in (False, True):
    hits = []
    for f in [d for d in ALL if d["choice"] == "fix"]:
        for k in [d for d in ALL if d["choice"] == "keep"]:
            if same(k, f, loose):
                hits.append((k, f))
    print("loose" if loose else "exact", len(hits))
    for k, f in hits:
        print(f'   {f["property"]}: keep R{k["round"]} {k["group"]} {k["state"]} / fix R{f["round"]} {f["group"]} {f["state"]}')

print("\n## tuples on more than one screen, by kind of value")
tup = defaultdict(set)
for d in ALL:
    tup[(d["part"], d["property"], d["mock_value"], d["built_value"])].add(d["state"])
multi = {k: v for k, v in tup.items() if len(v) > 1}
print("distinct tuples", len(tup), "on 2+ screens", len(multi))
el = {k: v for k, v in tup.items() if k[1].endswith("element")}
print("element rows: tuples", len(el), "distinct values", sorted({(k[2], k[3]) for k in el}))
for k, v in sorted(el.items()):
    boxes = sorted({(d["state"], d["mock_box"]["width"], d["built_box"]["width"], d["built_box"]["height"], d["choice"])
                    for d in ALL if (d["part"], d["property"], d["mock_value"], d["built_value"]) == k})
    print("  ", k[0], k[1], k[3], boxes)

print("\n## keys that one text pair has")
texts = defaultdict(set)
for d in ALL:
    if d["property"].endswith(" text"):
        texts[(d["mock_value"], d["built_value"])].add((d["property"], d["state"]))
for k, v in texts.items():
    keys = {p for p, _ in v}
    print(len(keys), short(k[0]), "->", short(k[1]), sorted(v))
print("\n## mock values that sit under more than one key")
mv = defaultdict(set)
for d in ALL:
    if d["property"].endswith(" text"):
        mv[d["mock_value"]].add((d["property"], d["state"]))
for k, v in mv.items():
    if len({p for p, _ in v}) > 1:
        print(short(k), sorted(v))
print("\n## one key holding different mock texts")
kk = defaultdict(set)
for d in ALL:
    if d["property"].endswith(" text"):
        kk[(d["part"], d["property"])].add((d["mock_value"], d["state"]))
for k, v in kk.items():
    if len({p for p, _ in v}) > 1:
        print(k, sorted((short(a, 30), s) for a, s in v))
```
