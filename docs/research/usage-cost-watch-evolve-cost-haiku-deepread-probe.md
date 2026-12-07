# gx-evolve: can Haiku deep-readers find what Sonnet deep-readers find?

Map ticket: `gx:usage-cost-watch-evolve-cost/06` (Haiku deepread probe). It runs the probe proposed in "Q5: models" of `docs/research/usage-cost-watch-evolve-cost-value-and-cheaper-design.md` (branch `research/evolve-value-and-cheaper-design`). The follow-up ratings (R real bug, U useful idea) and detection groups (S script, J script plus one judgement, A agent reads a transcript) come from that file. All dates are 2026.

## Answer

No. Haiku missed the bar. The bar was 80% of the 12 real bugs in groups S and J.

| Real bugs in S and J (12) | Haiku 5-5 | Sonnet 5-5 |
|---|---|---|
| Found | 5 (42%) | 11 (92%) |
| Found or partly found | 8 (67%) | 12 (100%) |

- Haiku is below the bar even when partial matches count.
- Haiku cost $0.98 for the 18 readers. Sonnet cost $7.55.
- Sonnet's score is high partly by construction. The filed follow-ups came from these same Sonnet reports (see "Limits").

## What ran

| Evolve run | Target | Date | Readers | Filed R and U follow-ups |
|---|---|---|---|---|
| `gx:one-offs/305` | epic `gx:logout-impl` | Dec 5 | 8 | 9 |
| `gx:one-offs/381` | map `gx:design-to-initiative` | Dec 5 | 2 | 4 |
| `gx:one-offs/382` | epic `gx:design-to-initiative-impl` | Dec 5 | 8 | 11 |

- All 18 Haiku readers ran `claude-haiku-5-5`. All 18 Sonnet readers ran `claude-sonnet-5-5` (transcripts).
- Haiku read the original digest files that Sonnet read. They were still on disk. `gx evolve inputs` could not rebuild them, because it refuses an archived epic (`unknown-epic`).
- Each Haiku reader got the exact Sonnet prompt, with only the digest folder and the report path changed. It was told to read that prompt from a file and follow it. Sonnet got the text directly.
- 17 Haiku readers wrote their report file. Reader `design-to-initiative-impl/11` replied with the text instead, saying system rules forbid writing report files. The saved file is that reply, unchanged.

## Matching

One rater (a Claude Sonnet agent) read all 36 reports against the Problem and Evidence of each follow-up. A report "found" a follow-up when it names the same fault with the same evidence, in any words. "Partly" means it shows the event but not the fault, or draws another conclusion. A run counts as found when any of its reports has it.

| Follow-up | Rating and group | Haiku | Sonnet | Fault, and what Haiku had |
|---|---|---|---|---|
| 1386 | R J | no | yes | a running fixture server delays the context cap. Haiku repeated the digest agent's wrong explanation |
| 1387 | R S | no | yes | the `slow` flag counts time waiting for a person |
| 1388 | U J | yes | yes | `gx brief` hides subtest errors and cuts lines |
| 1389 | U J | partly | yes | a small fix reruns the whole suite. Haiku gave the three run times, not the rule |
| 1384 | U A | partly | yes | verify verdicts are recorded only at the cap stop |
| 1385 | U A | partly | yes | the cap fork has no path for a half-done fix |
| 1391 | U A | no | yes | follow-up search hides where a promoted item went |
| 1392 | R J | partly | yes | the code-review coverage count has two meanings. Haiku said three tickets went unreviewed |
| 1394 | R J | partly | partly | a flaky test lost its last assertion. Both saw the lost assertion, neither the flake |
| 1428 | U S | yes | yes | spec round tickets have no session link |
| 1430 | R J | yes | yes | the spec context gate leaves no room for a redraft |
| 1431 | U A | partly | yes | no command sets one claim's status |
| 1432 | R J | no | yes | a Verification heading cannot name one story. The evidence is in a sub-agent digest that Haiku only searched |
| 1433 | U A | partly | yes | the cap prompt reopens the "10K left" escape |
| 1436 | R J | yes | yes | a ticket cites a deleted file and validates |
| 1437 | R J | yes | yes | the finish gate rejects the address its own hint gives |
| 1438 | R J | partly | yes | follow-up search does not read test-health |
| 1439 | U J | yes | yes | `gx brief` prints DOM and struct dumps |
| 1440 | R J | yes | yes | `gx brief` fails to rebuild itself |
| 1442 | R J | yes | yes | `rg` with no path hangs for 120s |
| 1443 | R A | partly | yes | the review orchestrator reads reports and garbles coverage |
| 1444 | R S | no | yes | `gx check` misses stale generated types. Haiku read the line and did not report it |
| 1445 | U A | yes | yes | gx-tdd does not define a red run |
| 1446 | U A | no | yes | an undocumented test rig trap. Haiku read the line and did not report it |

## Counts by group

Found, with found-or-partly in brackets.

| Group | Rating | Follow-ups | Haiku | Sonnet |
|---|---|---|---|---|
| S | R | 2 | 0 (0) | 2 (2) |
| S | U | 1 | 1 (1) | 1 (1) |
| J | R | 10 | 5 (8) | 9 (10) |
| J | U | 3 | 2 (3) | 3 (3) |
| A | R | 1 | 0 (1) | 1 (1) |
| A | U | 7 | 1 (5) | 7 (7) |
| All | R and U | 24 | 9 (18) | 23 (24) |

Haiku often saw the event and stopped there. It reported what happened and gave a local fix ("read the range", "quote the glob"). It less often asked which gx rule or code caused the event.

## Reading behaviour

| Measure | Haiku | Sonnet |
|---|---|---|
| Readers with one or two digests (13): read them in full | 13 | 13 (one through `cat`) |
| Readers with sub-agent digests (3): main digest read in full, sub-digests mostly searched | 3 | 3 |
| Map readers (2): search and line ranges only | 2 | 2 |
| Reports with a `Not read:` list that is not "none" | 5 | 4 (one more has no `Not read:` line) |
| Readers that read outside the digests (repo code, skills, ticket store, session transcripts) | 0 | 16 |

- No Haiku reader opened the ticket store, `~/.claude/skills`, the repo or a Sonnet report. So no filed follow-up leaked into a Haiku result, and there is no "with and without" split.
- The two map prompts told the reader to run `gx tickets show` and to read the skills. Haiku did neither.
- Sonnet's outside reads fed some of its hits. 1386 cites `contextcap.go`, 1437 cites the finish guard source and 1428 cites `evolve_map.go`. I infer that a digest-only rule would cost Sonnet part of this score. I did not measure it.

## Findings Haiku has that Sonnet lacks

None of these is among the 28 filed follow-ups of the three runs. No consultant rated them, and I did not check them in code.

- A split ticket leaves its dependents blocked on the empty parent, not on the child that built the code (`design-to-initiative-impl/16`).
- A silent `.catch` on `findBy*` left timers pending and cost a red run (`design-to-initiative-impl/16`).
- `gx brief conflicts` exits 1 whenever a conflict exists, so every call looks like an error (`logout-impl/86`).
- The test suite limit is `10m` and a 1515s run did not fail on it (`logout-impl/86`).
- Two lines of `fix-tickets.md` conflict: "do not re-run greps" and "open the file and confirm" (`design-to-initiative-impl/32`).
- `gxfixture --env` gives no ready signal and opens no browser (`logout-impl/67`).

## Spot check of Haiku claims

I checked 35 claims against the digests, the code or the transcripts. 20 held and 15 were wrong. I picked the claims that looked surprising plus claims with a number or a quote, so the sample is not random and 15 of 35 is not an error rate. The numbers and quotes mostly held. The errors are in causes and fixes. I did not spot check Sonnet claims the same way.

Wrong claims:

| Reader | Claim | What the source shows |
|---|---|---|
| `design-to-initiative-impl/08` | the digest session's model is Haiku 5.5, so its commit trailer is wrong | the session ran Sonnet 5.5. The reader took its own model for the session's |
| `design-to-initiative/06` | `spec-round-cap` marks a context budget stop | it fires when a map has two `spec-round-` tickets (`cmd/evolve/evolve_map.go`) |
| `design-to-initiative/07` | an untested review finding is "the refused-hand-in gap", and `design_faults` has no `refused_hand_ins` field | the two are unrelated, and the map ticket has `refused_hand_ins: 9` |
| `logout-impl/83` | passing `sonnet` as the model breaks the "never write a model alias in a skill" rule | the agent passed what `gx agent model` printed, as the rule says |
| `design-to-initiative-impl/32` | the same | the same |
| `logout-impl/15` | Read output was cut, so the agent read again | `... (N lines omitted)` is added by the digest writer (`claudehistory/export.go`) |
| `logout-impl/83` | a `cat` of a skill returned a short preview | the same digest cut |
| `design-to-initiative-impl/32` | a `cat` of reports was cut | the same digest cut |
| `logout-impl/86` | the commit trailer is hard-coded | no skill in the repo holds the trailer |
| `design-to-initiative/07` | the same | the same |
| `logout-impl/64` | the user rejected seven `verified add` calls | gx's cap stop interrupted them, and there were six |
| `logout-impl/64` | the fixture was left running across the interruption | the digest shows the agent stopped it first |
| `design-to-initiative-impl/11` | the agent guessed a file path | the ticket named the path (this is follow-up 1436) |
| `design-to-initiative-impl/10` | "the ticket's earlier summary" says work 70965 of 28000 | that line belongs to ticket 09 |
| `design-to-initiative-impl/09` | "Red-first: no" is unclear because the red run failed on assertions | the same record says one test failed on its deadline |

A consultant would have to filter these out. This probe did not run one.

## Tokens, time and cost

Totals for 18 readers. Priced with the rows of `ralphloop/metrics/pricing.go`, one count per (message id, request id). Haiku 5-5 has a second, higher price for a turn whose prompt is over 100K tokens.

| Measure | Haiku 5-5 | Sonnet 5-5 |
|---|---|---|
| Turns | 159 | 183 |
| Tool calls (hand-back not counted) | 147 | 255 |
| Cache write tokens | 1.88M | 1.91M |
| Cache read tokens | 10.9M | 13.4M |
| Output tokens | 228K | 143K |
| Reader time, summed | 1266s | 1091s |
| Slowest reader | 180s | 107s |
| Median report length | 482 words | 517 words |
| Cost | $0.98 | $7.55 |
| Cost per reader | $0.055 | $0.42 |
| Cost with no long-prompt price | $0.46 | $7.55 |

- 32 Haiku turns paid the long-prompt price. The `logout-impl/86` reader (480 KB main digest, peak 314K tokens) cost $0.45, 46% of the Haiku total.
- Haiku cost 13% of Sonnet. At that ratio the $2.40 of deep-readers in a mean evolve run (earlier findings) becomes about $0.31.
- The ratio flatters Haiku. Sonnet's tokens include its outside reads, which Haiku did not make.
- One of Haiku's tool calls per reader is the read of its prompt file.

## Limits

- Sonnet is not an independent baseline. The consultant and the main session filed these follow-ups from the Sonnet reports. A second Sonnet run on the same digests would likely score under 92%. How much under is unknown, because I did not run one.
- So the probe shows that Haiku does not reproduce the filed findings. It does not show how much worse Haiku is than a fresh Sonnet run.
- One run per reader. Run-to-run spread is not measured.
- One rater, a Claude model, who knew which report was which.
- Three runs, all from Dec 5, one of them a map with only two readers.
- The Haiku readers ran on Dec 7, and some skills had changed since Dec 5. Haiku read no skill file, so this did not reach the results.
- A Haiku prompt that asks for the gx rule or code behind each event might score higher. Not tested.

## Probe commands

`pick.py`, `readers.py`, `reports.py` and `spot.py` are shown without parts that only printed hints during the work. I did not rerun them in this shorter form.

The scripts read local files only. The only model calls were the 18 Haiku subagents, one per `prompt-*.md`, started as `general-purpose` with model `haiku` and the prompt `Read <prompt file> and follow it exactly. It is your whole task.`

```sh
SCRATCH=/path/to/your/scratchpad/haiku
REPO=/path/to/a/gx/checkout
SESSION_SUBAGENTS=$HOME/.claude/projects/<project dir of the probe session>/<session id>/subagents
DIGESTS=${TMPDIR%/}                      # where gx evolve inputs wrote its folders
mkdir -p "$SCRATCH/reports" "$SCRATCH/digests"
git -C "$REPO" show research/evolve-value-and-cheaper-design:docs/research/usage-cost-watch-evolve-cost-value-and-cheaper-design.md > "$SCRATCH/background.md"
python3 -I "$SCRATCH/pick.py" "$SCRATCH"                               # runs, follow-up counts, reader counts
python3 -I "$SCRATCH/readers.py" "$SCRATCH" 222 271 305 381 382 482    # Sonnet prompts and transcripts
python3 -I "$SCRATCH/reports.py" "$SCRATCH"                            # Sonnet report text per reader
cp -a "$DIGESTS/gx-evolve-digests-2429681735" "$DIGESTS/gx-evolve-digests-1860097556" "$DIGESTS/gx-evolve-digests-664590222" "$SCRATCH/digests/"
python3 -I "$SCRATCH/build.py" "$SCRATCH"                              # prompt-*.md, Sonnet reports, manifest.json
# run the 18 Haiku readers, then:
python3 -I "$SCRATCH/runs2.py" "$SCRATCH" "$SESSION_SUBAGENTS"         # measure.json, missing reports
python3 -I "$SCRATCH/summary.py" "$SCRATCH"                            # tokens, cost, coverage, outside reads
python3 -I "$SCRATCH/calls.py" "$SCRATCH" haiku                        # every tool call
python3 -I "$SCRATCH/words.py" "$SCRATCH"                              # report lengths
python3 -I "$SCRATCH/fus.py" "$SCRATCH"                                # follow-up text, for matching
python3 -I "$SCRATCH/join.py" "$SCRATCH" haiku logout-impl             # repeat per who and epic
python3 -I "$SCRATCH/counts.py" "$SCRATCH"                             # spot check counts
python3 -I "$SCRATCH/spot.py" "$SCRATCH" "16-fa1f*" "passed 90K"       # spot check lookups, one per claim
```

### pick.py

```python
"""Join the rated follow-up list (background.md) to evolve runs and their deep-reader subagents."""
import collections, glob, json, os, re, sys

HERE = sys.argv[1]
ROOT = os.path.expanduser("~/.local/share/gx/tickets")
rated = {}
for line in open(HERE + "/background.md"):
    m = re.match(r"^\| \d+ \| (\d{4}) \| ([RUN]) \| ([SJA]) \| ([^|]+) \| (.*) \|$", line.rstrip())
    if m:
        rated[m.group(1)] = dict(v=m.group(2), d=m.group(3), outc=m.group(4).strip(), title=m.group(5))
assert len(rated) == 100, len(rated)

for p in glob.glob(ROOT + "/*/follow-ups*/issues/*.md"):
    txt = open(p, errors="replace").read()
    orig = re.search(r"^original_address:.*follow-ups/(\d+)", txt, re.M)
    num = orig.group(1) if orig else os.path.basename(p).split("-")[0]
    if num not in rated or "/gx/" not in p:
        continue
    src = re.search(r"^## Source\n(.*?)(?=^## |\Z)", txt, re.M | re.S)
    src = src.group(1).strip() if src else ""
    if not re.search(r"gx-evolve|evolve retro|retro of", src, re.I):
        continue
    rated[num].update(path=p, source=src)

byrun = collections.defaultdict(list)
for n, r in rated.items():
    m = re.search(r"gx:one-offs/(\d+)", r.get("source", ""))
    if m:
        byrun[m.group(1)].append(n)

out = {}
for oo, nums in sorted(byrun.items(), key=lambda x: int(x[0])):
    mains = glob.glob(os.path.expanduser("~/.claude/projects") + "/*item-%s/*.jsonl" % oo)
    runs = []
    for p in mains:
        subs = []
        for s in sorted(glob.glob(p[:-6] + "/subagents/*.jsonl")):
            first = model = None
            for line in open(s, errors="replace"):
                d = json.loads(line)
                if first is None and d.get("type") == "user":
                    c = d["message"]["content"]
                    first = c if isinstance(c, str) else " ".join(x.get("text", "") for x in c if isinstance(x, dict))
                if d.get("type") == "assistant":
                    model = d["message"].get("model")
                    break
            subs.append(dict(path=s, model=model, digest="gx-evolve-digests-" in (first or "")))
        runs.append(dict(main=p, subs=subs))
    cnt = collections.Counter(rated[n]["v"] + rated[n]["d"] for n in nums)
    out[oo] = dict(nums=sorted(nums), runs=runs, counts=dict(cnt))
    print("one-offs/%s fu=%d R-S/J=%d %s" % (oo, len(nums), cnt["RS"] + cnt["RJ"], dict(cnt)))
    for r in runs:
        print("   sonnet=%d opus=%d" % (sum("sonnet" in (s["model"] or "") for s in r["subs"]),
                                        sum("opus" in (s["model"] or "") for s in r["subs"])))
json.dump(dict(rated=rated, runs=out), open(HERE + "/pick.json", "w"))
```

### readers.py

```python
"""For each Sonnet deep-reader of the given runs: prompt, digests read, tool calls. Writes readers.json."""
import json, os, re, sys

HERE = sys.argv[1]
d = json.load(open(HERE + "/pick.json"))
out = []


def text(c):
    if isinstance(c, str):
        return c
    return "".join(x.get("text", "") for x in c if isinstance(x, dict))


for oo in sys.argv[2:]:
    run = [r for r in d["runs"][oo]["runs"] if r["subs"]][0]
    for s in run["subs"]:
        if "sonnet" not in (s["model"] or ""):
            continue
        prompt = None
        reads = {}
        for line in open(s["path"]):
            o = json.loads(line)
            c = (o.get("message") or {}).get("content")
            if o.get("type") == "user" and prompt is None:
                prompt = text(c)
            if not isinstance(c, list):
                continue
            for b in c:
                if isinstance(b, dict) and b.get("type") == "tool_use":
                    for f in re.findall(r"gx-evolve-digests-\d+/[\w.-]+?\.md", json.dumps(b["input"])):
                        reads[f] = reads.get(f, 0) + 1
        out.append(dict(oo=oo, path=s["path"], prompt=prompt, reads=reads))
json.dump(out, open(HERE + "/readers.json", "w"))
```

### reports.py

```python
"""Replay each reader's Write/Edit calls to get its final report. Adds report_path, report, ticket."""
import json, os, re, sys

HERE = sys.argv[1]
readers = json.load(open(HERE + "/readers.json"))
for r in readers:
    files = {}
    for line in open(r["path"]):
        c = (json.loads(line).get("message") or {}).get("content")
        if not isinstance(c, list):
            continue
        for b in c:
            if isinstance(b, dict) and b.get("type") == "tool_use" and b["name"] in ("Write", "Edit"):
                i = b["input"]
                if b["name"] == "Write":
                    files[i["file_path"]] = i["content"]
                elif i["file_path"] in files:
                    n = -1 if i.get("replace_all") else 1
                    files[i["file_path"]] = files[i["file_path"]].replace(i["old_string"], i["new_string"], n)
    cands = [p for p in files if p.endswith(".md")]
    assert len(cands) == 1, (r["path"], cands)
    r["report_path"] = cands[0]
    r["report"] = files[cands[0]]
    r["ticket"] = re.sub(r"^(evolve-ticket-|report-)", "", os.path.basename(cands[0])[:-3])
json.dump(readers, open(HERE + "/readers.json", "w"))
```

### build.py

```python
"""Write prompt-<epic>-<ticket>.md and reports/sonnet-<epic>-<ticket>.md. Digest dirs must already be
copied to <HERE>/digests/. Usage: build.py HERE"""
import json, os, re, sys

HERE = sys.argv[1]
EPIC = {"305": "logout-impl", "381": "design-to-initiative", "382": "design-to-initiative-impl"}
readers = json.load(open(HERE + "/readers.json"))
manifest = []
for r in readers:
    if r["oo"] not in EPIC:
        continue
    epic, t = EPIC[r["oo"]], r["ticket"]
    prompt = r["prompt"]
    old_dirs = sorted(set(re.findall(r"/var/folders/[\w/]+?/T/gx-evolve-digests-\d+", prompt)))
    assert len(old_dirs) == 1, (epic, t, old_dirs)
    new_dir = HERE + "/digests/" + os.path.basename(old_dirs[0])
    new = prompt.replace(old_dirs[0], new_dir)
    assert new.count(r["report_path"]) == 1, (epic, t)
    new = new.replace(r["report_path"], "%s/reports/haiku-%s-%s.md" % (HERE, epic, t))
    open("%s/prompt-%s-%s.md" % (HERE, epic, t), "w").write(new)

    on_disk = r["report_path"]
    src = "replayed from transcript"
    text = r["report"]
    if os.path.exists(on_disk):
        disk = open(on_disk).read()
        src = "original file" + ("" if disk == text else " (differs from replay)")
        text = disk
    open("%s/reports/sonnet-%s-%s.md" % (HERE, epic, t), "w").write(text)

    named = sorted(set(re.findall(r"[\w-]+\.md", " ".join(r["reads"]))))
    sizes = {n: os.path.getsize(new_dir + "/" + n) for n in named if os.path.exists(new_dir + "/" + n)}
    missing = [n for n in named if n not in sizes]
    manifest.append(dict(oo=r["oo"], epic=epic, ticket=t, transcript=r["path"], digest_dir=new_dir,
                         digests=sizes, missing=missing, report_source=src))
    print(epic, t, "digests", len(sizes), sum(sizes.values()), "missing", missing, "|", src, len(text))
json.dump(manifest, open(HERE + "/manifest.json", "w"), indent=1)
print(len(manifest), "readers")
```

### runs2.py

```python
"""Match the Haiku subagent transcripts to the prompt files; extract missing reports; measure tokens, cost,
tool calls, duration, digest coverage and outside reads for Haiku and Sonnet readers.
Usage: runs2.py HERE HAIKU_SUBAGENT_DIR"""
import datetime, glob, json, os, re, sys

HERE, SUBS = sys.argv[1], sys.argv[2]
manifest = json.load(open(HERE + "/manifest.json"))
# $/MTok: input, write5m, write1h, read, output (ralphloop/metrics/pricing.go)
PRICES = {"sonnet": (2, 2.5, 4, 0.10, 10), "haiku": (0.10, 0.125, 0.20, 0.01, 0.5)}
HAIKU_LONG = (0.5, 0.625, 1, 0.05, 2.5)


def text(c):
    if isinstance(c, str):
        return c
    return "".join(x.get("text", "") for x in c or [] if isinstance(x, dict))


def load(path):
    return [json.loads(l) for l in open(path) if l.strip()]


def measure(path, digest_dir, digest_names):
    ev = load(path)
    seen, models, uses, results, times = {}, set(), [], {}, []
    for o in ev:
        if o.get("timestamp"):
            times.append(datetime.datetime.fromisoformat(o["timestamp"].replace("Z", "+00:00")))
        m = o.get("message") or {}
        if o.get("type") == "assistant" and m.get("usage"):
            seen[(m["id"], o.get("requestId"))] = (m.get("model"), m["usage"])
            models.add(m.get("model"))
        c = m.get("content")
        if isinstance(c, list):
            for b in c:
                if isinstance(b, dict) and b.get("type") == "tool_use":
                    if all(x["id"] != b["id"] for x in uses):
                        uses.append(b)
                if isinstance(b, dict) and b.get("type") == "tool_result":
                    results[b["tool_use_id"]] = (text(b.get("content")), bool(b.get("is_error")))
    tok = dict(inp=0, w5=0, w1=0, cr=0, out=0, turns=0, long_turns=0, peak=0)
    cost = flat = 0.0
    for model, u in seen.values():
        tier = "haiku" if "haiku" in model else "sonnet"
        inp, cr = u.get("input_tokens", 0), u.get("cache_read_input_tokens", 0)
        cc, out = u.get("cache_creation_input_tokens", 0), u.get("output_tokens", 0)
        w1 = (u.get("cache_creation") or {}).get("ephemeral_1h_input_tokens", 0)
        occ = inp + cr + cc
        p = PRICES[tier]
        flat += (inp * p[0] + (cc - w1) * p[1] + w1 * p[2] + cr * p[3] + out * p[4]) / 1e6
        if tier == "haiku" and occ > 100000:
            p = HAIKU_LONG
            tok["long_turns"] += 1
        cost += (inp * p[0] + (cc - w1) * p[1] + w1 * p[2] + cr * p[3] + out * p[4]) / 1e6
        for k, v in (("inp", inp), ("w5", cc - w1), ("w1", w1), ("cr", cr), ("out", out), ("turns", 1)):
            tok[k] += v
        tok["peak"] = max(tok["peak"], occ)

    # digest coverage: line numbers returned by Read, and Bash calls that name a digest
    covered = {n: set() for n in digest_names}
    grepped = {n: 0 for n in digest_names}
    for u in uses:
        res, err = results.get(u["id"], ("", True))
        if err:
            continue
        i = u["input"]
        if u["name"] == "Read":
            n = os.path.basename(i.get("file_path", ""))
            if n in covered:
                covered[n] |= {int(x) for x in re.findall(r"^\s*(\d+)\t", res, re.M)}
        elif u["name"] == "Bash":
            cmd = i.get("command", "")
            for n in digest_names:
                if n in cmd or n[:12] in cmd:
                    grepped[n] += 1
    share, lines_read, lines_total = {}, 0, 0
    for n in digest_names:
        total = sum(1 for _ in open(os.path.join(digest_dir, n), errors="replace"))
        got = len([x for x in covered[n] if x <= total])
        share[n] = round(got / total, 2) if total else 0
        lines_read += got
        lines_total += total

    outside = []
    for u in uses:
        blob = json.dumps(u["input"])
        if u["name"] in ("Write", "Edit", "SubagentHandback", "SendMessage"):
            continue
        hit = re.findall(r"\.local/share/gx/tickets[^\"' ]*|gx tickets [a-z-]+(?: [\w:./-]+)?|\.claude/skills[^\"' \\]*"
                         r"|\.dotfiles[^\"' \\]*|/dev/gx/[^\"' \\]*|reports/(?:sonnet|haiku)[^\"' \\]*|follow-ups[\w/-]*"
                         r"|\.claude/projects[^\"' \\]*", blob)
        if hit:
            outside.append(dict(tool=u["name"], hits=hit, cmd=(u["input"].get("command") or u["input"].get("file_path")
                                                              or u["input"].get("skill") or blob)[:300],
                                result_chars=len(results.get(u["id"], ("", 0))[0]),
                                result_error=results.get(u["id"], ("", 0))[1]))
    calls = {}
    for u in uses:
        calls[u["name"]] = calls.get(u["name"], 0) + 1
    return dict(models=sorted(models), tok=tok, cost=cost, flat=flat, calls=calls,
                ncalls=len([u for u in uses if u["name"] != "SubagentHandback"]),
                seconds=(max(times) - min(times)).total_seconds(), share=share,
                lines_read=lines_read, lines_total=lines_total, bash_touch=sum(grepped.values()),
                outside=outside), uses


def assigned(m):
    """The digest files the prompt gives the reader (globs and candidate lists expanded)."""
    every = sorted(os.listdir(m["digest_dir"]))
    key = (m["epic"], m["ticket"])
    pats = {("logout-impl", "86"): r"86-9f73c212", ("logout-impl", "83"): r"83-6c8561b6",
            ("design-to-initiative-impl", "32"): r"32-39fb8ae4",
            ("design-to-initiative", "06"): r"(6319a00f|c6cd7e58|54e48c97)",
            ("design-to-initiative", "07"): r"(6319a00f|e1e113e0)"}
    if key in pats:
        return [f for f in every if re.match(pats[key], f)]
    prompt = open("%s/prompt-%s-%s.md" % (HERE, *key)).read()
    return [f for f in every if f in prompt]


# The caller told each reader: "Read <prompt file> and follow it exactly."
haiku = {}
for p in glob.glob(SUBS + "/*.jsonl"):
    first = next((text(o["message"]["content"]) for o in load(p) if o.get("type") == "user"), "")
    got = re.match(r"Read \S+/prompt-(.+)-([0-9][0-9a-z]*)\.md ", first)
    if got:
        haiku.setdefault((got.group(1), got.group(2)), []).append((p, len(first) < 400))

out = []
for m in manifest:
    key = (m["epic"], m["ticket"])
    assert len(haiku.get(key, [])) == 1, (key, haiku.get(key))
    path, exact = haiku[key][0]
    names = assigned(m)
    h, uses = measure(path, m["digest_dir"], names)
    s, _ = measure(m["transcript"], m["digest_dir"], names)
    rp = "%s/reports/haiku-%s-%s.md" % (HERE, *key)
    source = "file written by reader"
    if not os.path.exists(rp):
        final = None
        for u in uses:
            if u["name"] == "SubagentHandback":
                final = u["input"]["message"]
        if final is None:
            for o in load(path):
                if o.get("type") == "assistant":
                    t = text(o["message"]["content"])
                    final = t or final
        open(rp, "w").write(final)
        source = "extracted from final hand-back"
    elif not any(u["name"] == "Write" and u["input"].get("file_path") == rp for u in uses):
        source = "file written by someone else (not this reader's Write)"
    out.append(dict(epic=m["epic"], ticket=m["ticket"], path=path, exact_prompt=exact, report_source=source,
                    digests=names, haiku=h, sonnet=s))
json.dump(out, open(HERE + "/measure.json", "w"), indent=1)
```

The one report "written by someone else" was saved by the probe session. I compared it with the reader's hand-back and the two are identical.

### summary.py

```python
import json, sys

d = json.load(open(sys.argv[1] + "/measure.json"))
for who in ("haiku", "sonnet"):
    rs = [r[who] for r in d]
    tok = {k: sum(r["tok"][k] for r in rs) for k in ("inp", "w5", "w1", "cr", "out", "turns", "long_turns")}
    print(who, "models", sorted({m for r in rs for m in r["models"]}))
    print("  tokens", tok, "max peak", max(r["tok"]["peak"] for r in rs))
    print("  cost %.3f (without long tier %.3f)" % (sum(r["cost"] for r in rs), sum(r["flat"] for r in rs)))
    print("  calls", sum(r["ncalls"] for r in rs), "seconds sum %.0f max %.0f" % (
        sum(r["seconds"] for r in rs), max(r["seconds"] for r in rs)))
    lr, lt = sum(r["lines_read"] for r in rs), sum(r["lines_total"] for r in rs)
    sh = [v for r in rs for v in r["share"].values()]
    print("  Read-tool lines %d of %d (%.0f%%); files >=90%%: %d, 1-89%%: %d, 0%%: %d, of %d" % (
        lr, lt, 100 * lr / lt, sum(v >= .9 for v in sh), sum(0 < v < .9 for v in sh), sum(v == 0 for v in sh), len(sh)))
for r in d:
    h, s = r["haiku"], r["sonnet"]
    print("%-26s %-5s files %2d | H read %3.0f%% bash %2d calls %2d $%.3f peak %6d long %2d %4.0fs | S read %3.0f%% bash %2d calls %2d $%.3f %4.0fs | %s exact=%s" % (
        r["epic"], r["ticket"], len(r["digests"]), 100 * h["lines_read"] / h["lines_total"], h["bash_touch"], h["ncalls"], h["cost"],
        h["tok"]["peak"], h["tok"]["long_turns"], h["seconds"], 100 * s["lines_read"] / s["lines_total"], s["bash_touch"],
        s["ncalls"], s["cost"], s["seconds"], r["report_source"], r["exact_prompt"]))
for who in ("haiku", "sonnet"):
    print("=== outside", who)
    for r in d:
        for o in r[who]["outside"]:
            print(r["epic"], r["ticket"], o["tool"], o["result_chars"], "ERR" if o["result_error"] else "", o["cmd"][:200].replace("\n", " "))
```

The `outside` list is a text match. The one Haiku hit is an `rg` over a digest for a string that names a gx command. Sonnet's count of 16 readers leaves out reads of its own saved tool output.

### calls.py

```python
"""Print every tool call of the readers: calls.py HERE haiku|sonnet [epic ticket]"""
import json, sys

HERE, who = sys.argv[1], sys.argv[2]
d = json.load(open(HERE + "/measure.json"))
man = {(m["epic"], m["ticket"]): m for m in json.load(open(HERE + "/manifest.json"))}
for r in d:
    key = (r["epic"], r["ticket"])
    if len(sys.argv) > 3 and list(key) != sys.argv[3:5]:
        continue
    path = r["path"] if who == "haiku" else man[key]["transcript"]
    print("=====", *key)
    done = set()
    for line in open(path):
        c = (json.loads(line).get("message") or {}).get("content")
        if not isinstance(c, list):
            continue
        for b in c:
            if isinstance(b, dict) and b.get("type") == "tool_use" and b["id"] not in done:
                done.add(b["id"])
                i = b["input"]
                if b["name"] == "Read":
                    s = "%s %s %s" % (i["file_path"].split("/")[-1][-60:], i.get("offset", ""), i.get("limit", ""))
                elif b["name"] == "Bash":
                    s = i["command"].replace(HERE, "$H").replace("\n", " ")[:220]
                else:
                    s = str(i.get("file_path") or i.get("skill") or "")[-70:]
                print(" ", b["name"], s)
```

### words.py

```python
import glob, statistics, sys

for who in ("haiku", "sonnet"):
    n = [len(open(p).read().split()) for p in glob.glob(sys.argv[1] + "/reports/%s-*.md" % who)]
    print(who, len(n), "reports, median words", statistics.median(n), "max", max(n), "total", sum(n))
```

### fus.py

```python
"""Print Problem, Evidence and Source of the filed R and U follow-ups of the three runs."""
import json, re, sys

HERE = sys.argv[1]
d = json.load(open(HERE + "/pick.json"))
for oo in ("305", "381", "382"):
    for n in d["runs"][oo]["nums"]:
        r = d["rated"][n]
        if r["v"] == "N":
            continue
        txt = open(r["path"]).read()

        def sec(name):
            m = re.search(r"^## %s\n(.*?)(?=^## |\Z)" % name, txt, re.M | re.S)
            return " ".join(m.group(1).split()) if m else ""

        print("## %s %s%s run %s | %s" % (n, r["v"], r["d"], oo, r["title"]))
        print("P:", sec("Problem")[:600])
        print("E:", sec("Evidence")[:600])
        print("S:", " ".join(r["source"].split())[:200])
```

### join.py

```python
"""Join the reports of one run: join.py HERE haiku|sonnet EPIC"""
import glob, os, re, sys

HERE, who, epic = sys.argv[1:4]
pat = re.compile(r"^%s-%s-([0-9][0-9a-z]*)\.md$" % (who, re.escape(epic)))
for p in sorted(glob.glob(HERE + "/reports/*.md")):
    m = pat.match(os.path.basename(p))
    if m:
        print("@@@@", who, epic, m.group(1))
        print(open(p).read())
```

### counts.py

```python
"""Count tool calls in digests for the spot check. Usage: counts.py HERE"""
import glob, re, sys

HERE = sys.argv[1]


def one(pat):
    p, = glob.glob(HERE + "/digests/*/" + pat)
    return open(p, errors="replace").read()


t = one("83-6c8561b6-510a-4e58-90fd-ac15dbc7769b.md")
print("83 Yield calls", len(re.findall(r"^\*\*Yield\*\*", t, re.M)))
print("83 'accepts between' errors", t.count("accepts between 2 and 3"))
t = one("86-9f73c212-7b89-4caf-973e-e633c0cfc1f6.md")
print("86 rebase --continue commands", len(re.findall(r'"command": "[^\n]*rebase --continue', t)))
print("86 gx brief conflicts commands", len(re.findall(r'"command": "[^\n]*gx brief conflicts', t)))
t = one("15-81b32f8a*.md")
head = t.split("passed gx's 90K")[0]
print("impl-15 Read calls before the 90K sentence", len(re.findall(r"^\*\*Read\*\*", head, re.M)))
for pat in ("06-d853*", "08-8b9e*", "10-1ad9*"):
    d = one(pat)
    print(pat, "LSP calls", len(re.findall(r"^\*\*LSP\*\*", d, re.M)), "Read calls", len(re.findall(r"^\*\*Read\*\*", d, re.M)))
```

### spot.py

```python
"""Show digest lines for the spot check. Usage: spot.py HERE FILE_GLOB REGEX [maxhits]"""
import glob, os, re, sys

HERE, pat, rx = sys.argv[1:4]
limit = int(sys.argv[4]) if len(sys.argv) > 4 else 6
for p in sorted(glob.glob(HERE + "/digests/*/" + pat)):
    n = 0
    for i, line in enumerate(open(p, errors="replace"), 1):
        m = re.search(rx, line)
        if m:
            print("%s:%d: %s" % (os.path.basename(p)[:14], i, line[max(0, m.start() - 120):m.end() + 160].rstrip()))
            n += 1
            if n >= limit:
                break
```
