"""PROTOTYPE, throwaway. Tables and rows.csv of the Judge benchmark (gx:optimize-triage/13).

    python3 -B report.py

Prints numbers only. Writes rows.csv and blind-faults.csv next to this file.
"""
import collections
import csv
import json
import re
import statistics as st
from pathlib import Path

import analyze
import prepare
import store

HERE, BENCH = prepare.HERE, prepare.BENCH
SELECTION = prepare.SELECTION
ROWS = [int(r) for r in SELECTION["rows"]]
# The real mix of the plan: ready, close or merge, backlog.
MIX = {"ready": 70.0, "close": 19.0, "backlog": 10.5}
STRATUM = {"ready": "ready", "question": "ready", "fixed": "close", "obsolete": "close", "merge": "close",
           "backlog": "backlog"}
CRITERIA = ("decision", "claims", "question", "files", "test_seams", "scope", "actionable")


def blind(row):
    path = BENCH / f"judge/{row}.result.json"
    data = json.loads(path.read_text())
    key = json.loads((BENCH / f"judge/{row}.key.json").read_text())
    out = json.loads(re.findall(r"```json\s*(.*?)```", data["result"], re.S)[-1])
    versions = {key[letter]: v for letter, v in out["versions"].items()}
    ranks = {key[letter]: i for i, letter in enumerate(out["ranking"], 1)}
    return versions, ranks, data


def today_result(row):
    action = store.plan(row)["action"]
    if action == "ready":
        return "ready_question" if row in store.asked() else "ready"
    return "close" if action in ("close", "merge") else "backlog"


def collect():
    results = analyze.results()
    out = []
    for row in ROWS:
        info = SELECTION["rows"][str(row)]
        versions, ranks, _ = blind(row)
        for arm, tag in (("today", None), ("claude", "c"), ("codex", "x")):
            if arm not in versions:
                continue
            grade = versions[arm]
            line = dict(row=row, group=info["group"], stratum=STRATUM[info["group"]], filer=info["filer"], arm=arm,
                        blind_outcome=grade["outcome"], blind_acceptable=int(bool(grade["acceptable"])),
                        blind_rank=ranks.get(arm), blind_versions=len(versions),
                        **{c: grade["grades"].get(c, "na") for c in CRITERIA})
            if arm == "today":
                line["result"] = today_result(row)
                record = store.plan(row)
                line["target"] = record.get("destination", "")
                line["tickets"] = len(store.ROWS[row].get("newAddresses") or []) if record["action"] == "ready" else 0
            else:
                ident = f"{tag}-{row}"
                saved, run = analyze.saved(ident), results[ident]
                use = analyze.usage(run)
                calls = [c for c in analyze.calls(ident) if c["tool"] == "submit_result"]
                tickets = saved.get("tickets") or []
                line.update(result=saved["result"],
                            target=saved.get("duplicateOf") or saved.get("closeReason") or saved.get("backlog") or "",
                            tickets=len(tickets), estimate=sum(t["estimate"] for t in tickets) or "",
                            check_passed=saved.get("check_passed", ""),
                            check_refusals=sum(c["error"] and "gx refused the tickets" in c.get("reason", "")
                                               for c in calls),
                            rule_refusals=sum(c["error"] and "gx refused the tickets" not in c.get("reason", "")
                                              for c in calls),
                            seconds=round(run["seconds"]), responses=use["responses"],
                            input=use.get("input", use.get("uncached", 0)), cache_write=use["cache_write"],
                            cache_read=use["cache_read"], output=use["output"], usd=use.get("usd", ""),
                            max_gap_s=use.get("max_gap_requests_s", use.get("max_gap_responses_s")),
                            cache_1h=use.get("ephemeral_1h", ""))
            out.append(line)
    return out


def mean(values):
    values = list(values)
    return st.mean(values) if values else 0


def tokens(line):
    """All input, cached or not, plus output."""
    if line["arm"] == "codex":
        return line["input"] + line["output"]
    return line["input"] + line["cache_write"] + line["cache_read"] + line["output"]


def table(lines, name, key):
    groups = collections.defaultdict(list)
    for line in lines:
        groups[key(line)].append(line)
    print(f"\n-- {name}")
    for group, found in sorted(groups.items()):
        usd = [l["usd"] for l in found if l["usd"] != ""]
        print(f"{group:16} n={len(found):2} usd mean {mean(usd):.3f} min {min(usd, default=0):.3f} max "
              f"{max(usd, default=0):.3f} | tokens {mean(map(tokens, found)) / 1000:.0f}K input "
              f"{mean(l['input'] for l in found) / 1000:.1f}K write {mean(l['cache_write'] for l in found) / 1000:.1f}K "
              f"read {mean(l['cache_read'] for l in found) / 1000:.0f}K out "
              f"{mean(l['output'] for l in found) / 1000:.1f}K | req {mean(l['responses'] for l in found):.1f} "
              f"s {mean(l['seconds'] for l in found):.0f}")


def weighted(lines, value):
    total = sum(MIX.values())
    return sum(share * mean(value(l) for l in lines if l["stratum"] == s) for s, share in MIX.items()) / total


def main():
    lines = collect()
    fields = ["row", "group", "stratum", "filer", "arm", "result", "target", "tickets", "estimate", "check_passed",
              "check_refusals", "rule_refusals", "seconds", "responses", "input", "cache_write", "cache_read",
              "output", "usd", "max_gap_s", "cache_1h", "blind_outcome", "blind_acceptable", "blind_rank",
              "blind_versions", *CRITERIA]
    with open(HERE / "rows.csv", "w", newline="") as f:
        writer = csv.DictWriter(f, fields, lineterminator="\n")
        writer.writeheader()
        writer.writerows(lines)
    with open(HERE / "blind-faults.csv", "w", newline="") as f:
        writer = csv.writer(f, lineterminator="\n")
        writer.writerow(["row", "arm", "criterion", "severity", "claim", "evidence"])
        for row in ROWS:
            for arm, v in sorted(blind(row)[0].items()):
                for fault in v["faults"]:
                    writer.writerow([row, arm, fault["criterion"], fault["severity"], fault["claim"],
                                     fault["evidence"]])

    for line in lines:
        if line["arm"] != "today":
            print(line["row"], line["group"], line["arm"], line["result"], line["target"], "today",
                  today_result(line["row"]), "usd", line["usd"], "tok", tokens(line), "chk", line["check_passed"],
                  line["check_refusals"], line["rule_refusals"])
    for arm in ("claude", "codex"):
        mine = [l for l in lines if l["arm"] == arm]
        print(f"\n######## {arm}: {len(mine)} rows")
        table(mine, "all", lambda l: "all")
        table(mine, "by new result", lambda l: l["result"])
        table(mine, "by today's stratum", lambda l: l["stratum"])
        table(mine, "by group", lambda l: l["group"])
        print("weighted tokens per follow-up", round(weighted(mine, tokens)))
        if arm == "claude":
            plain = weighted(mine, lambda l: l["usd"])
            asked = {l["row"] for l in lines if l["row"] in store.asked()}
            share = sum(len([1 for r in store.ROWS if r in store.asked()]) for _ in [0]) / sum(
                1 for r in store.ROWS if store.plan(r)["action"] == "ready")
            ready = [l for l in mine if l["stratum"] == "ready"]
            ready_mean = (share * mean(l["usd"] for l in ready if l["row"] in asked)
                          + (1 - share) * mean(l["usd"] for l in ready if l["row"] not in asked))
            other = sum(MIX[s] * mean(l["usd"] for l in mine if l["stratum"] == s) for s in ("close", "backlog"))
            reweighted = (MIX["ready"] * ready_mean + other) / sum(MIX.values())
            print(f"weighted usd {plain:.3f}; asked share of today's ready rows {share:.3f}, reweighted "
                  f"{reweighted:.3f}")
        print("questions", sum(l["result"] == "ready_question" for l in mine), "of", len(mine), "weighted share",
              round(weighted(mine, lambda l: float(l["result"] == "ready_question")), 3))
        print("results", collections.Counter(l["result"] for l in mine), "splits",
              sum(l["tickets"] > 1 for l in mine))
        ready = [l for l in mine if l["tickets"]]
        print("ticket results", len(ready), "check passed", sum(l["check_passed"] is True for l in ready),
              "refused once by check", sum(l["check_refusals"] > 0 for l in ready), "rule refusals",
              sum(l["rule_refusals"] for l in mine), "estimates",
              sorted(l["estimate"] for l in ready))
        print("max gap", max(l["max_gap_s"] for l in mine), "max seconds", max(l["seconds"] for l in mine),
              "median seconds", st.median(l["seconds"] for l in mine))

    today = {l["row"]: l for l in lines if l["arm"] == "today"}
    print("\n######## quality")
    for arm in ("today", "claude", "codex"):
        mine = [l for l in lines if l["arm"] == arm]
        ready = [l for l in mine if l["result"].startswith("ready")]
        print(arm, "accepted", sum(l["blind_acceptable"] for l in mine), "/", len(mine), "| ready accepted",
              sum(l["blind_acceptable"] for l in ready), "/", len(ready), "| outcome",
              dict(collections.Counter(l["blind_outcome"] for l in mine)), "| mean rank",
              round(mean(l["blind_rank"] for l in mine), 2), "| not accepted",
              [l["row"] for l in mine if not l["blind_acceptable"]])
        if arm != "today":
            pair = [l for l in ready if today[l["row"]]["result"].startswith("ready")]
            print(arm, "paired ready", sum(l["blind_acceptable"] for l in pair), "today",
                  sum(today[l["row"]]["blind_acceptable"] for l in pair), "of", len(pair), [l["row"] for l in pair])
            same = [l for l in mine if l["result"].split("_")[0] == today[l["row"]]["result"].split("_")[0]]
            print(arm, "same outcome kind as today", len(same), "/", len(mine), "differs",
                  [(l["row"], today[l["row"]]["result"], l["result"]) for l in mine
                   if l["result"] != today[l["row"]]["result"]])

    answers = [(q.get("default"), rnd["answers"].get(q["id"])) for rnd in store.RECORD["rounds"]
               for q in rnd["questions"]]
    print("\ntoday's answers", len(answers), "not the recommended one", sum(a != b for a, b in answers))
    blind_usd = sum(blind(r)[2]["total_cost_usd"] for r in ROWS)
    workers = {i: analyze.usage(r).get("usd", 0) for i, r in analyze.results().items() if r["harness"] == "claude"}
    probes = sum(v for i, v in workers.items() if "list" in i)
    print(f"spend: judges ${sum(workers.values()) - probes:.3f} list probes ${probes:.3f} blind ${blind_usd:.3f} "
          f"total ${sum(workers.values()) + blind_usd:.3f}")
    print("blind models", {m for r in ROWS for m in blind(r)[2].get("modelUsage", {})})
    for model in ("claude-opus-5-5",):
        use = collections.Counter()
        for r in ROWS:
            for name, u in blind(r)[2].get("modelUsage", {}).items():
                use.update({k: v for k, v in u.items() if isinstance(v, (int, float))})
        print("blind usage", dict(use))
    for harness in ("c", "x"):
        on, off = (analyze.usage(analyze.results()[f"{harness}-{n}"]) for n in ("liston", "listoff"))
        size = on["first_input"] - off["first_input"]
        judges = [l for l in lines if l["arm"] == ("claude" if harness == "c" else "codex")]
        requests = mean(l["responses"] for l in judges)
        print(harness, "title list tokens", size, "mean requests", round(requests, 1),
              "claude usd per judge" if harness == "c" else "input tokens per judge",
              round((size * 2.5 + size * 0.1 * (requests - 1)) / 1e6, 4) if harness == "c" else round(size * requests))


if __name__ == "__main__":
    main()
