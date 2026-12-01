#!/usr/bin/env python3
"""Price the saved profile data again. Same usage, new price per response.

Run: python3 -I reprice.py DATA.json OUT.json
DATA.json is the output of ../optimize-ticket-writing-01/extract.py. It stores no model per
response, only the old cost. The model is found as the one old price that gives that exact cost.
The script fails if no price, or two prices, fit a response that has tokens.
Prices: https://platform.claude.com/docs/en/about-claude/pricing, fetched 2026-12-01.
"""
import collections, json, sys

# input, output, cache read, 5-minute cache write, 1-hour cache write ($ per million tokens)
OLD = {"opus": (15, 75, 1.5, 18.75, 30), "sonnet": (3, 15, 0.3, 3.75, 6), "haiku": (0.8, 4, 0.08, 1, 1.6)}
NEW = {"opus": (4, 20, 0.20, 5, 8), "sonnet": (2, 10, 0.10, 2.5, 4), "haiku": (0.1, 0.5, 0.01, 0.125, 0.2)}
HAIKU_LONG = (0.5, 2.5, 0.05, 0.625, 1)  # Haiku 5.5, prompt over 100,000 tokens


def cost(r, p):
    w1 = r["cw1h"]
    return (r["in_"] * p[0] + r["out"] * p[1] + r["cr"] * p[2] + max(r["cw"] - w1, 0) * p[3] + w1 * p[4]) / 1e6


def main(src, dst):
    data = json.load(open(src))
    count = collections.Counter()
    for run in data["runs"]:
        for a in run["agents"]:
            for r in a["resp"]:
                if not (r["in_"] or r["out"] or r["cr"] or r["cw"]):
                    model = "none"
                    r["cost"] = 0.0
                else:
                    fit = [m for m, p in OLD.items() if abs(cost(r, p) - r["cost"]) < 1e-9]
                    if len(fit) != 1:
                        sys.exit("cannot find the model of a response: %s fits %s" % (r, fit))
                    model = fit[0]
                    p = HAIKU_LONG if model == "haiku" and r["ctx"] > 100_000 else NEW[model]
                    r["cost"] = cost(r, p)
                r["model"] = model
                count[(run["epic"] != "main", model)] += 1
    data["prices"] = NEW
    json.dump(data, open(dst, "w"))
    print("responses by (in sample, model):", dict(count))


if __name__ == "__main__":
    main(*sys.argv[1:3])
