# Haiku duplicate search probe

Research for `gx:usage-cost-watch-evolve-cost/10`, run on 2026-12-07.

## Result

The helper did not reach the bar. It had the right ticket among its candidates for **20 of 30**
findings. The bar is 24.

| Measure | Result |
| --- | --- |
| Right ticket among the candidates (up to 5) | 20 of 30 |
| Right ticket as the first candidate | 12 of 30 |
| `follow-up search`, default output | 9 of 30 |
| `follow-up search --all` | 24 of 30 |
| Mean candidates per finding | 3.7 |
| Addresses that do not exist | 0 |
| Cost of the 3 helper runs | $0.52 |

One of the three helper runs did not read the whole listing. This explains part of the shortfall.

| Group | In candidates | First |
| --- | --- | --- |
| Batches 1 and 3 (F1 to F10, F21 to F30), full listing read | 17 of 20 | 10 of 20 |
| Batch 2 (F11 to F20), lines 401 to 1000 never read | 3 of 10 | 2 of 10 |

- Six targets of batch 2 were on unread lines (F13, F14, F16, F17, F18, F19). All six were missed.
- The other four targets of batch 2 were on read lines. Three were hits and one (F12) was a miss.
- 17 of 20 is above the bar's rate of 80%. It is a small group picked after the run, so it does not
  show that a full read passes. I did not rerun batch 2.

## What went wrong in batch 2

- The brief told each helper to read the listing in 9 chunks of 200 lines. The chunks for offsets
  401, 601 and 801 were 26.8K to 28.3K tokens, over the Read tool's limit of 25K. All three runs got
  the same three errors (source: the three transcripts).
- Batches 1 and 3 read those 600 lines again in chunks of 100. Batch 2 did not. It wrote its
  candidates and replied `done`, with no word about the gap.
- The chunk size was my choice for this test. The spec does not fix one yet.

For the implementation:

- The brief or `gx evolve inputs` must keep each read under the Read limit. 100 lines per read worked.
- A helper can skip part of the listing and not say so. Nothing in the spec would notice it.

## Misses

| Finding | Target | Why |
| --- | --- | --- |
| F13 | `gx:follow-ups-archived/600` | Unread lines. A candidate is the same problem, see below. |
| F14 | `gx:follow-ups-archived/372` | Unread lines. Candidates arguably fit, see below. |
| F16 | `gx:follow-ups-archived/371` | Unread lines. Candidates arguably fit, see below. |
| F17 | `gx:follow-ups-archived/413` | Unread lines. |
| F18 | `gx:follow-ups-archived/510` | Unread lines. |
| F19 | `gx:follow-ups-archived/758` | Unread lines. |
| F12 | `gx:follow-ups-archived/1341` | Read the target, picked other `gx check` and red-guard tickets. |
| F22 | `gx:follow-ups-archived/1021` | Read the target, picked other unchecked-claim tickets. |
| F27 | `gx:follow-ups-archived/260` | Read the target, picked other epic-merge tickets. The note names the cause in code, the title names the fixture symptom. |
| F29 | `gx:follow-ups-archived/821` | Read the target, picked other slow-test tickets. The note never names the test. |

Misses where another ticket is a valid duplicate (my judgement from title and first Problem line):

- Clear, 1 finding. F13 got `gx:test-health/77`, "Mock-check agents declare "matches the mock" from
  empty screenshot reads". That is the same problem.
- Arguable, 2 findings. F14 got `gx:test-health/80` and `/85` and `gx:follow-ups-archived/66`, which
  cover the fixture wait in the note but not `--config`. F16 got `gx:follow-ups-archived/1254` and
  `/966`, which are about `gx brief` failure output. The note is about that too.

Counting these gives 21 of 30 (clear) or 23 of 30 (with the arguable ones). Both are under 24.

## Cost and size

Source for prices: `ralphloop/metrics/pricing.go`. Source for tokens: the three subagent transcripts.

| Run | Model | Peak prompt tokens | Cost |
| --- | --- | --- | --- |
| Batch 1 | `claude-haiku-5-5` | 258,009 | $0.212 |
| Batch 2 (partial read) | `claude-haiku-5-5` | 166,076 | $0.113 |
| Batch 3 | `claude-haiku-5-5` | 253,042 | $0.190 |

Two numbers in the spec section "Evolve skill: duplicate search" do not match what I measured.

- The spec says the helper's read costs under $0.10. A run that read everything cost $0.19 to $0.21.
  Haiku 5.5 charges 5 times more for a request with a prompt over 100K tokens, and these runs
  passed that.
- The spec says the listing is about 410 KB. I built 548 KB (1,723 entries). The archive alone is
  420 KB (1,351 entries). The rest is 28 tickets of `gx:follow-ups` and 344 other open or draft
  tickets with a `category`.

A full read needs about 255K tokens of context. It fit in Haiku 5.5, with no compaction in any run.
A light model with a 200K window could not hold it. I did not test the Codex light model.

## Keyword search baseline

- Command: `gx tickets follow-up search --project gx <words>`, one call per finding.
- Query rule, from the finding text only: up to 5 words that occur in the listing. Test names first,
  then code identifiers, then plain words. In each group, the rarest word first. Ticket addresses,
  hashes, run ids and session ids are removed.
- The default output shows the target for 9 of 30. It shows at most 10 archived hits, newest first
  (source: `gx tickets follow-up search --help`).
- `--all` shows it for 24 of 30, inside a hit list with a median of 52 lines and a maximum of 385.
- Of the helper's 10 misses, the default search found 2 (F12, F22).

This is a floor for search. The `gx-follow-up` skill lets the agent run several queries and choose
the words itself.

## Method

- Listing: one line per ticket, `address | title | first line of ## Problem`. All tickets of
  `gx:follow-ups` and `gx:follow-ups-archived`, plus open and draft tickets with a `category` in other
  live epics. A ticket with no `# ` heading takes its title from the file name, as `gx tickets show`
  does. 104 entries have no `## Problem` line.
- Population: 689 "seen again" notes. 510 have at least 200 characters after the header. They sit on
  233 tickets (6 open, 227 archived).
- Sample: 30 tickets, seeded random (seed 20261207), split in proportion (1 open, 29 archived), then
  one random note per ticket.
- Two drawn notes named no test, flow, command, symbol or message (`/1012` and `/897`, both in
  `follow-ups-archived`). I replaced them from the same group with a second seed. I did this after
  reading the draw and before any model or search run.
- Redaction: the "seen again" header was cut, and three sentence parts that pointed at the target
  ("Same cause and fix as above" and two like it). The script also removes the target's own address.
- Three fresh general-purpose agents on model `haiku`, 10 findings each. The answer key was in a
  directory the brief did not name. The transcripts show that each agent read only its findings file
  and the listing, and wrote one candidates file.
- No batch was rerun.

## Limits

- The author of each note had seen the target ticket, so the wording may leak. Overlap (share of the
  target's title and Problem words that appear in the finding) has a median of 20%, from 8% to 48%.
- 3 findings share a test name with the target. All 3 were hits. Without them the helper got 17 of 27.
- Hits did not rise with overlap: 10 of 15 in the lower half and 10 of 15 in the higher half.
- A note is not a Retro finding. Some notes are one line of run ids, others are long profiles.
- 29 of 30 targets are archived. The test says little about matching open follow-ups.
- Each batch ran once, so the run-to-run spread is unknown.
- Some notes keep words such as "this test" or "this flow". They do not say which ticket.
- The brief used here is my wording. The pinned brief of the skill does not exist yet.

## Per finding

Rank is the place of the target among the candidates. Search columns say whether the target was shown.

| Finding | Target | Rank | Search | Search `--all` |
| --- | --- | --- | --- | --- |
| F1 | `follow-ups-archived/687` | 4 of 5 | no | no |
| F2 | `follow-ups-archived/542` | 1 of 5 | yes | yes |
| F3 | `follow-ups-archived/71` | 1 of 4 | yes | yes |
| F4 | `follow-ups/1364` | 1 of 5 | yes | yes |
| F5 | `follow-ups-archived/317` | 1 of 1 | no | yes |
| F6 | `follow-ups-archived/405` | 1 of 5 | no | yes |
| F7 | `follow-ups-archived/835` | 1 of 1 | no | yes |
| F8 | `follow-ups-archived/538` | 3 of 4 | no | yes |
| F9 | `follow-ups-archived/810` | 3 of 3 | no | yes |
| F10 | `follow-ups-archived/533` | 2 of 5 | yes | yes |
| F11 | `follow-ups-archived/867` | 1 of 2 | no | yes |
| F12 | `follow-ups-archived/1341` | miss | yes | yes |
| F13 | `follow-ups-archived/600` | miss | no | yes |
| F14 | `follow-ups-archived/372` | miss | no | yes |
| F15 | `follow-ups-archived/861` | 4 of 5 | no | no |
| F16 | `follow-ups-archived/371` | miss | no | yes |
| F17 | `follow-ups-archived/413` | miss | no | no |
| F18 | `follow-ups-archived/510` | miss | no | yes |
| F19 | `follow-ups-archived/758` | miss | no | yes |
| F20 | `follow-ups-archived/51` | 1 of 4 | no | yes |
| F21 | `follow-ups-archived/146` | 1 of 3 | yes | yes |
| F22 | `follow-ups-archived/1021` | miss | yes | yes |
| F23 | `follow-ups-archived/982` | 1 of 3 | yes | yes |
| F24 | `follow-ups-archived/318` | 4 of 5 | no | no |
| F25 | `follow-ups-archived/862` | 2 of 5 | no | yes |
| F26 | `follow-ups-archived/858` | 1 of 1 | yes | yes |
| F27 | `follow-ups-archived/260` | miss | no | no |
| F28 | `follow-ups-archived/373` | 1 of 5 | no | yes |
| F29 | `follow-ups-archived/821` | miss | no | no |
| F30 | `follow-ups-archived/144` | 4 of 5 | no | yes |

## Probe commands

The ticket store changes over time, so a rerun can draw another sample. The table above records the
sample of this run.

Setup. `$WORK` holds the scripts, `$KEY` the answers, `$RUN` what the helper may see. Save the three
scripts below into `$WORK`.

```sh
STORE=$HOME/.local/share/gx/tickets/gx
WORK=<scratch dir>/work
KEY=$WORK/key
RUN=<scratch dir>/dedupe-run
python3 -I $WORK/build.py $STORE $KEY $RUN
```

Then one general-purpose agent per batch `<b>` (1, 2, 3), with model `haiku` and this prompt. `<a>` is
the batch's first finding number (1, 11, 21).

```text
You are a duplicate-search helper. New findings may already be tracked by an existing ticket. For each finding, propose the existing tickets that may be the same problem.

Read these two files and nothing else:
- Findings: $RUN/findings-<b>.md (one `## F<n>` section per finding).
- Listing of existing tickets: $RUN/listing.md. It has 1723 lines, one ticket per line: `address | title | first line of the Problem`. Closed and archived tickets count as matches too.

How to read:
1. Read the findings file.
2. Read the whole listing with the Read tool in 9 calls with limit 200 and offset 1, 201, 401, 601, 801, 1001, 1201, 1401, 1601. Read every chunk before you decide.
Do not use Bash, Grep, search tools or any other file.

For each finding give up to 5 candidate addresses, best first, or `none`. Copy each address exactly as the listing has it.

Then write the result with the Write tool to $RUN/candidates-<b>.md, one line per finding, like this:
F<a>: gx:epic/12, gx:epic/40
F<a+1>: none
Reply with the single word: done
```

Score and cost. The transcripts are the three subagent output files of the session.

```sh
python3 -I $WORK/score.py $KEY $RUN
python3 -I $WORK/usage.py <batch 1 transcript> <batch 2 transcript> <batch 3 transcript>
```

`build.py`:

```python
#!/usr/bin/env python3
"""Build the follow-ups listing and sample 'seen again' notes. Reads the store, never writes it.

usage: build.py <ticket store of the project> <out dir> <run dir>
"""
import collections
import glob
import json
import os
import random
import re
import sys

STORE, OUT = sys.argv[1], sys.argv[2]
SEED = 20261207
MIN_BODY = 200  # characters of note text left after the "seen again" header
SAMPLE = 30
FOLLOWUPS = ("follow-ups", "follow-ups-archived")


def read_ticket(path):
    text = open(path, encoding="utf-8").read()
    front, body = {}, text
    m = re.match(r"^---\n(.*?)\n---\n", text, re.S)
    if m:
        for line in m.group(1).splitlines():
            kv = re.match(r"^([a-z_]+):\s*(.*)$", line)
            if kv:
                front[kv.group(1)] = kv.group(2).strip().strip('"')
        body = text[m.end():]
    return front, body


def title_of(body):
    m = re.search(r"^# (.+)$", body, re.M)
    return m.group(1).strip() if m else ""


def problem_line(body):
    m = re.search(r"^## Problem[ \t]*\n(.*?)(?=^## |\Z)", body, re.M | re.S)
    if not m:
        return ""
    for line in m.group(1).splitlines():
        if line.strip():
            return line.strip()
    return ""


tickets = []
for epic in sorted(os.listdir(STORE)):
    if epic.startswith(".") or not os.path.isdir(os.path.join(STORE, epic, "issues")):
        continue
    if epic.endswith("-archived") and epic not in FOLLOWUPS:
        continue
    for path in sorted(glob.glob(os.path.join(STORE, epic, "issues", "*.md"))):
        front, body = read_ticket(path)
        if "id" not in front:
            continue
        if epic not in FOLLOWUPS:
            if front.get("status") not in ("open", "draft") or not front.get("category"):
                continue
        # with no H1, gx titles a ticket from its file name slug
        slug = re.sub(r"^[0-9a-z]+-", "", os.path.basename(path)[:-3]).replace("-", " ")
        tickets.append({
            "epic": epic, "id": front["id"], "addr": f"gx:{epic}/{front['id']}",
            "title": title_of(body) or slug.capitalize(),
            "problem": problem_line(body), "body": body,
            "original": front.get("original_address", ""),
        })


def sort_key(t):
    n = re.match(r"(\d+)(.*)", t["id"])
    return (t["epic"], int(n.group(1)) if n else 0, n.group(2) if n else t["id"])


tickets.sort(key=sort_key)
os.makedirs(OUT, exist_ok=True)
with open(os.path.join(OUT, "listing.md"), "w", encoding="utf-8") as f:
    for t in tickets:
        f.write(f"{t['addr']} | {t['title']} | {t['problem']}\n")

# A note starts at a line (plain, bullet, bold or heading) that opens with "seen again",
# with an optional date before it.
START = re.compile(
    r"^(?P<mark>#{2,4} |[-*] )?(?:\*\*)?(?:\d{4}-\d\d-\d\d,? )?seen again", re.I)


def notes_of(body):
    lines = body.splitlines()
    out, i = [], 0
    while i < len(lines):
        m = START.match(lines[i])
        if not m:
            i += 1
            continue
        mark = (m.group("mark") or "").strip()
        j = i + 1
        while j < len(lines):
            ln = lines[j]
            if START.match(ln) or re.match(r"^#{1,4} ", ln):
                break
            if mark.startswith("#"):
                j += 1
                continue
            if ln.strip() == "":
                # keep going only into indented text, or a list right after a lead-in
                k = j + 1
                while k < len(lines) and lines[k].strip() == "":
                    k += 1
                if k >= len(lines):
                    break
                nxt = lines[k]
                lead_in = lines[j - 1].rstrip().endswith(":")
                if nxt.startswith((" ", "\t")) or (lead_in and nxt.startswith(("-", "*", "```"))):
                    j = k
                    continue
                break
            if mark in ("-", "*") and re.match(r"^[-*] ", ln):
                break
            j += 1
        out.append("\n".join(lines[i:j]).rstrip())
        i = j
    return out


HEADER = re.compile(
    r"^(?:#{2,4} |[-*] )?(?:\*\*)?(?:\d{4}-\d\d-\d\d,? )?seen again(?:\*\*)?"
    r"[,.]?\s*(?:\d{4}-\d\d-\d\d)?[,.:]?\s*", re.I)


def strip_header(note):
    return HEADER.sub("", note, count=1).strip()


pool = collections.defaultdict(list)  # addr -> eligible notes
counts = collections.Counter()
by_addr = {t["addr"]: t for t in tickets}
for t in tickets:
    if t["epic"] not in FOLLOWUPS:
        continue
    for note in notes_of(t["body"]):
        counts[(t["epic"], "notes")] += 1
        if len(strip_header(note)) >= MIN_BODY:
            counts[(t["epic"], "eligible")] += 1
            pool[t["addr"]].append(note)

rng = random.Random(SEED)
strata = {e: sorted((a for a in pool if by_addr[a]["epic"] == e),
                    key=lambda a: sort_key(by_addr[a])) for e in FOLLOWUPS}
total = sum(len(v) for v in strata.values())
quota = {FOLLOWUPS[0]: round(SAMPLE * len(strata[FOLLOWUPS[0]]) / total)}
quota[FOLLOWUPS[1]] = SAMPLE - quota[FOLLOWUPS[0]]

picked = []
for e in FOLLOWUPS:
    for addr in rng.sample(strata[e], quota[e]):
        picked.append((addr, rng.choice(pool[addr])))
rng.shuffle(picked)  # so batches mix live and archived

# Notes that name no test, flow, command, symbol or message cannot be matched by anyone.
# Found by reading the draw, before any model or search run. Replaced from the same stratum.
NO_SUBJECT = ("gx:follow-ups-archived/1012", "gx:follow-ups-archived/897")
spare_rng = random.Random(SEED + 1)
taken = {a for a, _ in picked}
for i, (addr, _) in enumerate(picked):
    if addr in NO_SUBJECT:
        stratum = strata[by_addr[addr]["epic"]]
        new = spare_rng.choice([a for a in stratum if a not in taken and a not in NO_SUBJECT])
        taken.add(new)
        picked[i] = (new, spare_rng.choice(pool[new]))
        print("replaced", f"F{i + 1}", addr, "->", new)

# Explicit pointers to the target, removed by hand.
HAND_CUTS = {
    "gx:follow-ups-archived/533": ["Same cause and fix as above. "],
    "gx:follow-ups-archived/810": [", not from the 11-27 counts above",
                                   " All three agents cited this ticket and added no entry."],
}


def redact(addr, note):
    t = by_addr[addr]
    text = strip_header(note)
    for cut in HAND_CUTS.get(addr, []):
        assert cut in text, (addr, cut)
        text = text.replace(cut, "")
    numbers = {t["id"], t["original"].rsplit("/", 1)[-1]} - {""}
    for n in numbers:
        pat = rf"(?:gx:follow-ups(?:-archived)?/|follow-ups? #?){n}(?![0-9a-z])"
        text, hits = re.subn(pat, "[ref]", text, flags=re.I)
        if hits:
            print("redacted own address in", addr, hits)
    text, hits = re.subn(r"seen again", "seen", text, flags=re.I)
    if hits:
        print("redacted inner 'seen again' in", addr, hits)
    return text


sample = [{"fid": f"F{n}", "target": a, "note": note, "finding": redact(a, note)}
          for n, (a, note) in enumerate(picked, 1)]
json.dump(sample, open(os.path.join(OUT, "sample.json"), "w"), indent=1)

RUN = sys.argv[3]  # what the helper sees: listing and findings, no answers
os.makedirs(RUN, exist_ok=True)
with open(os.path.join(RUN, "listing.md"), "w", encoding="utf-8") as f:
    f.write(open(os.path.join(OUT, "listing.md"), encoding="utf-8").read())
for b in range(3):
    with open(os.path.join(RUN, f"findings-{b + 1}.md"), "w", encoding="utf-8") as f:
        for s in sample[b * 10:(b + 1) * 10]:
            f.write(f"## {s['fid']}\n\n{s['finding']}\n\n")

lines = open(os.path.join(OUT, "listing.md"), "rb").read().split(b"\n")
print("largest 200-line chunk, bytes:",
      max(sum(len(x) + 1 for x in lines[i:i + 200]) for i in range(0, len(lines), 200)))
print("listing lines:", len(lines) - 1,
      "empty problem:", sum(1 for t in tickets if not t["problem"]))
json.dump({t["addr"]: {"title": t["title"], "problem": t["problem"]} for t in tickets},
          open(os.path.join(OUT, "tickets.json"), "w"), indent=1)

print("listing entries:", len(tickets),
      "bytes:", os.path.getsize(os.path.join(OUT, "listing.md")))
print("per epic:", dict(collections.Counter(
    t["epic"] if t["epic"] in FOLLOWUPS else "other live epics" for t in tickets)))
print("notes:", {f"{a} {b}": c for (a, b), c in sorted(counts.items())})
print("tickets with an eligible note:", {e: len(v) for e, v in strata.items()})
print("quota:", quota)
```

`score.py`. I fixed one query bug after the first scoring run: a Go test written as `pkg.TestName`
matched nothing. The fix did not change any total.

```python
#!/usr/bin/env python3
"""Score the helper's candidates and the keyword-search baseline against the answer key.

usage: score.py <key dir> <run dir>
"""
import json
import re
import subprocess
import sys

KEY, RUN = sys.argv[1], sys.argv[2]
sample = json.load(open(f"{KEY}/sample.json"))
tickets = json.load(open(f"{KEY}/tickets.json"))
listing = open(f"{KEY}/listing.md", encoding="utf-8").read().lower().splitlines()

candidates = {}
for b in (1, 2, 3):
    for line in open(f"{RUN}/candidates-{b}.md", encoding="utf-8"):
        m = re.match(r"\W*(F\d+)\s*:\s*(.*)", line)
        if m:
            candidates[m.group(1)] = re.findall(r"[a-z][\w-]*:[\w-]+/[0-9a-z]+", m.group(2))

# Query rule for the baseline, built from the finding text only: up to 5 tokens that occur
# somewhere in the listing; test names first, then code identifiers, then plain words, and
# inside each group the token on the fewest listing lines first.
NOISE = set("""gx-evolve retro ticket tickets session sessions epic one-offs head main run runs
log logs tree branch agent agents failed passed same this that with from then when only also""".split())


def df(token):
    return sum(token.lower() in line for line in listing)


def query(text):
    text = re.sub(r"\b[a-z][\w-]*:[\w-]+(/[0-9a-z]+)?", " ", text)  # ticket addresses
    text = re.sub(r"\S*/\.local/\S*|\b[0-9a-f]{7,40}\b|\b\d{8}T[\d.]+\S*|\b[0-9a-f-]{36}\b",
                  " ", text)  # paths of run files, hashes, run ids, session ids
    # a Go test written as pkg.TestName is searched by its test name alone
    text = re.sub(r"\b[\w.]+\.(?=Test[A-Z_])", " ", text)
    seen, ranked = set(), []
    for tok in re.findall(r"[A-Za-z_][\w.-]*[\w]", text):
        low = tok.lower()
        if len(tok) < 4 or low in NOISE or low in seen:
            continue
        seen.add(low)
        n = df(tok)
        if n == 0:
            continue
        if re.match(r"Test[A-Z_]|.*\.(e2e|test)\.tsx?$", tok):
            group = 0
        elif re.search(r"[a-z][A-Z]|_|\w\.\w|\w-\w", tok):
            group = 1
        else:
            group = 2
        ranked.append((group, n, len(ranked), tok))
    return [r[3] for r in sorted(ranked)[:5]]


def shown(out, addr):
    return bool(re.search(re.escape(addr) + r"(?![0-9a-z])", out))


def search(words, *flags):
    return subprocess.run(["gx", "tickets", "follow-up", "search", "--project", "gx", *flags,
                           *words], capture_output=True, text=True, check=True).stdout


def words_of(text):
    stop = {"the", "and", "that", "with", "for", "not", "are", "its", "was", "from"}
    return {w for w in re.findall(r"[a-z_][a-z0-9_]{2,}", text.lower())} - stop


rows = []
for s in sample:
    fid, target = s["fid"], s["target"]
    got = candidates.get(fid, [])
    rank = got.index(target) + 1 if target in got else 0
    t = tickets[target]
    head = words_of(t["title"] + " " + t["problem"])
    overlap = len(head & words_of(s["finding"])) / max(len(head), 1)
    testname = any(w in s["finding"] for w in
                   re.findall(r"Test[A-Za-z0-9_]{8,}", t["title"] + " " + t["problem"]))
    q = query(s["finding"])
    out_all = search(q, "--all")
    line_no = next(i for i, line in enumerate(listing, 1)
                   if line.startswith(target.lower() + " |"))
    rows.append({"fid": fid, "target": target, "rank": rank, "n": len(got), "got": got,
                 "overlap": overlap, "testname": testname, "query": q,
                 "search": shown(search(q), target),
                 "search_all": shown(out_all, target),
                 "all_hits": len(re.findall(r"(?m)^\s*gx:", out_all)),
                 "line": line_no})

json.dump(rows, open(f"{KEY}/scores.json", "w"), indent=1)
print("fid target rank/candidates overlap testname search search--all query")
for r in rows:
    print(r["fid"], r["target"], f"{r['rank'] or '-'}/{r['n']}", f"{r['overlap']:.0%}",
          "T" if r["testname"] else ".", "Y" if r["search"] else "n",
          "Y" if r["search_all"] else "n", " ".join(r["query"]))


def tally(name, subset):
    n = len(subset)
    print(f"{name} (n={n}): in candidates {sum(r['rank'] > 0 for r in subset)},",
          f"first {sum(r['rank'] == 1 for r in subset)},",
          f"search {sum(r['search'] for r in subset)},",
          f"search --all {sum(r['search_all'] for r in subset)}")


tally("all", rows)
tally("shared test name", [r for r in rows if r["testname"]])
tally("no shared test name", [r for r in rows if not r["testname"]])
by_overlap = sorted(rows, key=lambda r: r["overlap"])
tally("lower-overlap half", by_overlap[:15])
tally("higher-overlap half", by_overlap[15:])
ov = sorted(r["overlap"] for r in rows)
print("overlap median %.0f%%, min %.0f%%, max %.0f%%"
      % (50 * (ov[14] + ov[15]), 100 * ov[0], 100 * ov[-1]))
print("candidates per finding: mean %.1f" % (sum(r["n"] for r in rows) / len(rows)))
print("invented addresses:", [a for r in rows for a in r["got"] if a not in tickets])
hits = sorted(r["all_hits"] for r in rows)
print("search --all hit list size: median", (hits[14] + hits[15]) / 2, "min", hits[0], "max", hits[-1])
tally("batches 1 and 3 (read the whole listing)",
      [r for r in rows if not 11 <= int(r["fid"][1:]) <= 20])
tally("batch 2 (skipped listing lines 401-1000)",
      [r for r in rows if 11 <= int(r["fid"][1:]) <= 20])
print("batch 2 target lines:", [(r["fid"], r["line"], "unread" if 401 <= r["line"] <= 1000 else "read",
                                 "hit" if r["rank"] else "miss") for r in rows[10:20]])
print("\nmisses:")
for r in rows:
    if r["rank"]:
        continue
    t = tickets[r["target"]]
    print(f"\n{r['fid']} target {r['target']} (line {r['line']}) | {t['title']} | {t['problem'][:220]}")
    for a in r["got"]:
        print(f"   got {a} | {tickets[a]['title']} | {tickets[a]['problem'][:220]}")
```

`usage.py`:

```python
#!/usr/bin/env python3
"""Summarise one subagent transcript: model, tool calls, token usage, cost, compaction.

usage: usage.py <transcript.jsonl> ...
Prices are the claude-haiku-5-5 row of ralphloop/metrics/pricing.go, USD per million tokens:
input, 5-minute cache write, 1-hour cache write, cache read, output.
"""
import json
import sys

SHORT = (0.10, 0.125, 0.20, 0.01, 0.50)
LONG = (0.50, 0.625, 1.00, 0.05, 2.50)
LONG_OVER = 100_000

for path in sys.argv[1:]:
    calls, usage, models, flags = [], {}, set(), []
    results = {}
    for line in open(path, encoding="utf-8"):
        d = json.loads(line)
        if d.get("isCompactSummary") or d.get("subtype") == "compact_boundary":
            flags.append("compaction")
        msg = d.get("message") or {}
        content = msg.get("content")
        if d.get("type") == "assistant":
            models.add(msg.get("model"))
            if msg.get("usage"):
                usage[msg.get("id")] = msg["usage"]  # last record per message wins
            for c in content or []:
                if c.get("type") == "tool_use":
                    i = c.get("input", {})
                    calls.append((c["id"], c["name"], (i.get("file_path") or "").rsplit("/", 1)[-1]
                                  or str(i)[:100], i.get("offset"), i.get("limit")))
        elif isinstance(content, list):
            for c in content:
                if c.get("type") == "tool_result":
                    results[c.get("tool_use_id")] = (bool(c.get("is_error")), str(c.get("content")))
    tot = {"input": 0, "output": 0, "write5m": 0, "write1h": 0, "read": 0}
    peak = 0
    for u in usage.values():
        cc = u.get("cache_creation") or {}
        w1h = cc.get("ephemeral_1h_input_tokens", 0)
        w5 = u.get("cache_creation_input_tokens", 0) - w1h
        r = u.get("cache_read_input_tokens", 0)
        tot["input"] += u.get("input_tokens", 0)
        tot["output"] += u.get("output_tokens", 0)
        tot["write5m"] += w5
        tot["write1h"] += w1h
        tot["read"] += r
        peak = max(peak, u.get("input_tokens", 0) + w5 + w1h + r)
    cost = 0.0
    for u in usage.values():  # priced per request: the long rate applies over 100K prompt tokens
        cc = u.get("cache_creation") or {}
        w1h = cc.get("ephemeral_1h_input_tokens", 0)
        w = u.get("cache_creation_input_tokens", 0)
        r = u.get("cache_read_input_tokens", 0)
        long = u.get("input_tokens", 0) + w + r > LONG_OVER
        p_in, p_w5, p_w1h, p_read, p_out = LONG if long else SHORT
        cost += (u.get("input_tokens", 0) * p_in + (w - w1h) * p_w5 + w1h * p_w1h
                 + r * p_read + u.get("output_tokens", 0) * p_out) / 1e6
    print(path.rsplit("/", 1)[-1], "models:", models, "api messages:", len(usage))
    print(" tokens:", tot, "peak prompt:", peak, "cost USD: %.3f" % cost, flags)
    for cid, name, target, off, lim in calls:
        err, text = results.get(cid, (None, ""))
        note = "ERROR " + text[:160] if err else f"{len(text)} chars"
        print("  ", name, target, off or "", lim or "", "->", note)
```
