"""Usage, tool audit and calibration stats for the benchmark (read only).

    python3 -B analyze.py usage    per worker usage and tool metadata, no reply text
    python3 -B analyze.py report   ratios and pass bar, and writes rows.csv
"""
import csv
import json
import re
import statistics as st
import sys
from collections import Counter
from pathlib import Path

HERE = Path(__file__).resolve().parent
BENCH = Path("/private/tmp/gx-rubric-calib")
HARNESSES = ("claude", "codex", "codex_medium")
BANDS = ("0-20K", "20-30K", "30-40K", "40-999K")
# Follow-ups in each band of the 124 the sample came from.
POPULATION = dict(zip(BANDS, (47, 28, 20, 29)))
# Checked by hand after the runs. The commit check in bench.py missed these.
BASE_HAS_FIX = {
    677: "c7b5cf64d already moved server/sessions under the test line limit",
    850: "b6eed3abd already seeds a Triage session that the e2e flows cover",
}


def events(path):
    for line in path.read_text().splitlines():
        try:
            yield json.loads(line)
        except ValueError:
            pass


def estimate_tokens(text):
    """'35K', '~35k', '30-40K' (midpoint) or '35000' as tokens."""
    text = text.replace(",", "")
    span = re.search(r"(\d+(?:\.\d+)?)\s*[Kk]?\s*(?:-|–|to)\s*~?(\d+(?:\.\d+)?)\s*[Kk]", text)
    if span:
        return round((float(span[1]) + float(span[2])) * 500)
    one = re.search(r"(\d+(?:\.\d+)?)\s*[Kk]", text)
    if one:
        return round(float(one[1]) * 1000)
    raw = re.search(r"\d{4,}", text)
    return int(raw[0]) if raw else None


def claude_worker(path, row_dir):
    out = dict(tools=Counter(), outside=0, denied=0, answer=None)
    for d in events(path):
        if d.get("type") == "assistant":
            for block in d["message"].get("content", []):
                if block.get("type") != "tool_use":
                    continue
                out["tools"][block["name"]] += 1
                target = block["input"].get("file_path") or block["input"].get("path") or ""
                if block["name"] != "StructuredOutput" and target.startswith(("/", "~", "..")):
                    resolved = str(Path(target).expanduser().resolve())
                    out["outside"] += not (resolved + "/").startswith(str(row_dir) + "/")
        elif d.get("type") == "result":
            u = d.get("usage", {})
            out.update(
                answer=d.get("structured_output"), usd=d.get("total_cost_usd"),
                turns=d.get("num_turns"), subtype=d.get("subtype"),
                denied=len(d.get("permission_denials") or []),
                input=u.get("input_tokens", 0) + u.get("cache_creation_input_tokens", 0),
                cached=u.get("cache_read_input_tokens", 0), output=u.get("output_tokens", 0),
                models=sorted(d.get("modelUsage", {})))
    return out


def codex_worker(path, row_dir):
    out = dict(tools=Counter(), outside=0, denied=0, answer=None)
    for d in events(path):
        item = d.get("item") or {}
        if d.get("type") == "item.completed":
            out["tools"][item.get("type")] += 1
            if item.get("type") == "command_execution":
                text = item.get("aggregated_output") or ""
                out["denied"] += "Operation not permitted" in text
                out["outside"] += bool(re.search(r"\.local/share/gx|/notes(\.git)?\b|/Users/david/dev",
                                                 item.get("command") or ""))
        elif d.get("type") == "thread.started":
            out["thread"] = d.get("thread_id")
        elif d.get("type") == "turn.completed":
            u = d["usage"]
            out.update(input=u["input_tokens"] - u["cached_input_tokens"],
                       cached=u["cached_input_tokens"], output=u["output_tokens"])
        elif d.get("type") in ("turn.failed", "error"):
            out["subtype"] = json.dumps(d)[:300]
    last = path.with_name(path.stem + ".last.json")
    if last.exists() and last.stat().st_size:
        out["answer"] = json.loads(last.read_text())
    if out.get("thread"):
        for session in Path.home().glob(f".codex/sessions/*/*/*/*{out['thread']}.jsonl"):
            found = re.findall(r'"used_percent":([\d.]+)', session.read_text())
            if found:
                out["weekly"] = (float(found[0]), float(found[-1]))
    return out


def workers(harness):
    parse = claude_worker if harness == "claude" else codex_worker
    out = {}
    for path in sorted((BENCH / harness).glob("*.jsonl")):
        fid = int(path.name.split(".")[0])
        w = parse(path, BENCH / "rows" / str(fid))
        meta = path.with_name(path.stem + ".meta.json")
        w.update(json.loads(meta.read_text()) if meta.exists() else {})
        w["retry"] = ".retry" in path.name
        out.setdefault(fid, []).append(w)
    return out


def usage():
    for harness in HARNESSES:
        for fid, tries in workers(harness).items():
            for w in tries:
                answer = w.pop("answer")
                w["tools"] = dict(w["tools"])
                w["estimate"] = answer and answer["estimate"][:40]
                print(harness, fid, w)
        if harness == "claude":
            all_tries = [w for t in workers(harness).values() for w in t]
            print("claude total USD", round(sum(w.get("usd") or 0 for w in all_tries), 3))


def quantile(values, p):
    return st.quantiles(values, n=4, method="inclusive")[{0.25: 0, 0.75: 2}[p]]


def within(ratio):
    return 2 / 3 <= ratio <= 1.5


def summary(pairs):
    """pairs of (estimate, work)."""
    r = [w / e for e, w in pairs]
    k = st.median(r)
    loo = [w / (e * st.median(r[:i] + r[i + 1:])) for i, (e, w) in enumerate(pairs)]
    return dict(n=len(r), k=round(k, 3), p25=round(quantile(r, .25), 2), p75=round(quantile(r, .75), 2),
                calibrated=f"{sum(within(x / k) for x in r)}/{len(r)}",
                loo=f"{sum(map(within, loo))}/{len(r)}", raw=f"{sum(map(within, r))}/{len(r)}",
                over2x=f"{sum(not .5 <= x / k <= 2 for x in r)}/{len(r)}",
                pearson=round(st.correlation([e for e, _ in pairs], [w for _, w in pairs]), 2),
                est_median=st.median(e for e, _ in pairs), work_median=st.median(w for _, w in pairs))


def weighted(rows, key):
    """Median and within share, with each band weighted by its population."""
    count = Counter(t["band"] for t in rows)
    ratios = sorted((t["work"] / t[key], POPULATION[t["band"]] / count[t["band"]]) for t in rows)
    total, seen = sum(w for _, w in ratios), 0
    for k, weight in ratios:
        seen += weight
        if seen >= total / 2:
            break
    return round(k, 3), f"{sum(w for r, w in ratios if within(r / k)) / total:.0%}"


def report():
    rows = json.loads((BENCH / "rows.json").read_text())
    got = {h: workers(h) for h in HARNESSES}
    table = []
    for row in rows:
        line = dict(followup=row["followup"], band=row["band"], ticket=" ".join(row["tickets"]),
                    base=row["base"][:9], old_estimate=row["old"], work=row["work"],
                    old_ratio=round(row["work"] / row["old"], 2),
                    base_has_fix=BASE_HAS_FIX.get(row["followup"], ""))
        for h in HARNESSES:
            tries = got[h].get(row["followup"], [])
            good = next((w for w in tries if w["answer"]), None)
            est = good and estimate_tokens(good["answer"]["estimate"])
            line.update({
                f"{h}_estimate": est, f"{h}_ratio": est and round(row["work"] / est, 2),
                f"{h}_verdict": good and good["answer"]["verdict"],
                f"{h}_destination": good and good["answer"]["destination"],
                f"{h}_attempts": len(tries),
                f"{h}_seconds": good and good.get("seconds"),
                f"{h}_input_new": good and good.get("input"),
                f"{h}_input_cached": good and good.get("cached"),
                f"{h}_output": good and good.get("output")})
        line["claude_usd"] = round(sum(w.get("usd") or 0 for w in got["claude"].get(row["followup"], [])), 4)
        table.append(line)
    with open(HERE / "rows.csv", "w", newline="") as f:
        writer = csv.DictWriter(f, fieldnames=list(table[0]), lineterminator="\n")
        writer.writeheader()
        writer.writerows(table)
    valid = [t for t in table if not t["base_has_fix"]]
    for label, rows_in in (("valid rows", valid), ("all rows", table)):
        print("==", label)
        for name in ("old",) + HARNESSES:
            key = "old_estimate" if name == "old" else f"{name}_estimate"
            sel = [t for t in rows_in if t[key]]
            if len(sel) < 4:
                continue
            s = summary([(t[key], t["work"]) for t in sel])
            print(name, s, "weighted", weighted(sel, key))
            for band in BANDS:
                r = [t["work"] / t[key] for t in sel if t["band"] == band]
                if r:
                    print(f"   {band}: n={len(r)} median={st.median(r):.2f} range={min(r):.2f}-{max(r):.2f} "
                          f"within={sum(within(x / s['k']) for x in r)}/{len(r)}")
            if name == "old":
                continue
            for field in ("seconds", "input_new", "input_cached", "output"):
                v = [t[f"{name}_{field}"] for t in sel]
                print(f"   {field}: median={st.median(v)} mean={st.mean(v):.0f} max={max(v)} total={sum(v):.0f}")
            print("   verdicts", Counter(t[f"{name}_verdict"] for t in sel),
                  Counter(t[f"{name}_destination"] for t in sel))
    both = [t for t in table if t["claude_estimate"] and t["codex_estimate"]]
    if len(both) > 3:
        print("claude vs codex pearson", round(st.correlation(
            [t["claude_estimate"] for t in both], [t["codex_estimate"] for t in both]), 2))
    print("claude USD", round(sum(t["claude_usd"] for t in table), 3))


if __name__ == "__main__":
    {"usage": usage, "report": report}[sys.argv[1]]()
