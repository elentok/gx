"""Usage and list price helpers, the same rules as sim.py. Reads usage numbers only."""
import json

PRICE = dict(i=2.0, w5=2.5, w1=4.0, r=0.10, o=10.0)


def usage(path):
    """One entry per message id: gx and transcripts repeat a message's usage per line."""
    seen = {}
    for line in open(path):
        try:
            e = json.loads(line)
        except ValueError:
            continue
        m = e.get("message") or {}
        u = m.get("usage")
        if e.get("type") == "assistant" and u and m.get("id") and m.get("model") != "<synthetic>":
            seen[m["id"]] = u
    out = []
    for u in seen.values():
        w1 = (u.get("cache_creation") or {}).get("ephemeral_1h_input_tokens", 0)
        out.append(dict(i=u.get("input_tokens", 0), w5=u.get("cache_creation_input_tokens", 0) - w1, w1=w1,
                        r=u.get("cache_read_input_tokens", 0), o=u.get("output_tokens", 0)))
    return out


def price(reqs, p=PRICE):
    return sum(x[k] * p[k] for x in reqs for k in p) / 1e6


def ctx(x):
    return x["i"] + x["w5"] + x["w1"] + x["r"]
