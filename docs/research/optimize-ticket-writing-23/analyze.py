#!/usr/bin/env python3
"""Aggregates of the past-Design numbers. Prints no project name, epic name or path.

Run: python3 -I analyze.py designs.json
designs.json is the output of past.py.
"""
import collections, json, statistics, sys


def spread(values, digits=2):
    v = sorted(x for x in values if x is not None)
    if not v:
        return "none (n=0)"
    q = lambda f: v[min(len(v) - 1, int(f * len(v)))]
    return "median %.*f, p10 %.*f, p90 %.*f (n=%d)" % (digits, statistics.median(v), digits, q(0.1), digits, q(0.9), len(v))


def share(rows, num, den):
    n, d = sum(r[num] for r in rows), sum(r[den] for r in rows)
    each = [100 * r[num] / r[den] for r in rows if r[den]]
    pooled = "%.1f%% pooled (%d of %d)" % (100 * n / d, n, d) if d else "none"
    return "%s; per Design %s" % (pooled, spread(each, 1))


def main(src):
    data = json.load(open(src))
    ds = data["designs"]
    done = [d for d in ds if d["complete"]]
    timed = [d for d in ds if d["pipeline"]]
    print("generated", data["generated_at"][:16], "| oldest kept transcript", data["transcript_horizon"][:10])
    print("past Designs", len(ds), "| with an -impl epic", sum(d["has_impl"] for d in ds), "| timed", len(timed), "| complete", len(done))
    starts = sorted(d["pipeline"]["start"][:10] for d in done)
    print("complete Designs: spec start", starts[0], "to", starts[-1])
    print("end found by", dict(collections.Counter(d["timing_source"]["end"] for d in done)))
    rest = [d for d in ds if not d["complete"]]
    print("not complete:", len(rest), "| no session found", sum(not d["sessions_read"] for d in rest),
          "| a recorded session is gone", sum(d["recorded_sessions_missing"] > 0 for d in rest))
    print("by map creation month (all, complete):", {m: (sum(1 for d in ds if d["map_created_at"][:7] == m), sum(1 for d in done if d["map_created_at"][:7] == m)) for m in sorted({d["map_created_at"][:7] for d in ds})})
    print("harnesses in conversation records:", dict(collections.Counter(tuple(d["harnesses_recorded"]) for d in ds)))

    print("\n== Speed and cost (complete Designs)")
    for label, key, dg in (("published tickets", "published_tickets", 0), ("cost $", "cost_usd", 2), ("cost $ per ticket", "cost_per_ticket_usd", 2),
                           ("active s", "active_s", 0), ("active s per ticket", "active_s_per_ticket", 0), ("wall s", "wall_s", 0), ("waiting s", "waiting_s", 0),
                           ("research and other subagents $ (inside cost)", "other_subagent_cost_usd", 2)):
        print("%s: %s" % (label, spread([d["pipeline"][key] for d in done], dg)))
    total = sum(d["pipeline"]["cost_usd"] for d in done)
    tickets = sum(d["pipeline"]["published_tickets"] or 0 for d in done)
    print("pooled: $%.2f, %d tickets, $%.2f per ticket" % (total, tickets, total / tickets))
    for label, group in (("with writer subagents (today's pipeline)", [d for d in done if d["writers"]]), ("without writer subagents", [d for d in done if not d["writers"]])):
        cost, count = sum(d["pipeline"]["cost_usd"] for d in group), sum(d["pipeline"]["published_tickets"] or 0 for d in group)
        print("\n-- %s: n=%d, spec start %s to %s" % (label, len(group), min(d["pipeline"]["start"][:10] for d in group), max(d["pipeline"]["start"][:10] for d in group)))
        print("  pooled $%.2f, %d tickets, $%.2f per ticket" % (cost, count, cost / count))
        for key, dg in (("published_tickets", 0), ("cost_usd", 2), ("cost_per_ticket_usd", 2), ("active_s", 0), ("active_s_per_ticket", 0)):
            print("  %s: %s" % (key, spread([d["pipeline"][key] for d in group], dg)))
        for s in ("spec", "review", "writing"):
            rows = [d["steps"][s] for d in group if d["steps"][s]]
            tokens = [sum(r[k] for k in ("input", "output", "cache_read", "cache_write_5m", "cache_write_1h")) for r in rows]
            print("  %s: cost $ %s | active s %s | tokens %s" % (s, spread([r["cost_usd"] for r in rows]), spread([r["active_s"] for r in rows], 0), spread(tokens, 0)))
    print("\n== Per step")
    for s in ("spec", "review", "writing"):
        rows = [d["steps"][s] for d in done if d["steps"][s]]
        print("%s: n=%d, total $%.2f" % (s, len(rows), sum(r["cost_usd"] for r in rows)))
        for key, dg in (("cost_usd", 2), ("active_s", 0), ("responses", 0), ("tool_calls", 0), ("input", 0), ("output", 0), ("cache_read", 0), ("cache_write_5m", 0), ("cache_write_1h", 0)):
            print("  %s: %s" % (key, spread([r[key] for r in rows], dg)))
    print("\n== Writers (complete Designs with writer subagents)")
    with_w = [d for d in done if d["writers"]]
    rows = [w for d in with_w for w in d["writers"]]
    print("Designs", len(with_w), "| writers", len(rows), "| writer start dates", min(d["pipeline"]["start"][:10] for d in with_w), "on")
    for key, dg in (("tickets", 0), ("wall_s", 0), ("active_s", 0), ("cost_usd", 2), ("peak_context", 0), ("tool_calls", 0)):
        print("  %s: %s" % (key, spread([w[key] for w in rows], dg)))
    known = [d for d in with_w if d["pipeline"]["published_tickets"] and all(w["tickets"] for w in d["writers"])]
    print("  Designs where every writer has a ticket count:", len(known), "| of those, sum within 10% of published:",
          sum(abs(sum(w["tickets"] for w in d["writers"]) - d["pipeline"]["published_tickets"]) <= 0.1 * d["pipeline"]["published_tickets"] for d in known))

    print("\n== Process faults (complete Designs)")
    for key in ("spec_redrafts", "spec_rounds_with_questions", "review_findings", "review_changed_scope", "re_review_findings", "re_review_changed_scope",
                "writers_failed", "writers_repeated_label", "failed_draft_calls", "failed_publish_calls"):
        v = [d["faults"][key] for d in done if d["faults"][key] is not None]
        print("  %s: sum %d, Designs above zero %d, mean %.2f, %s" % (key, sum(v), sum(x > 0 for x in v), statistics.mean(v) if v else 0, spread(v, 1)))
    print("  review findings from the tracker, all past Designs:", sum(d["faults"]["review_findings"] is not None for d in ds), "of", len(ds))

    for name, group in (("all past Designs with an -impl epic", ds), ("complete Designs only", done), ("complete Designs with writer subagents", [d for d in done if d["writers"]])):
        q = [d["quality"] for d in group if d["quality"] and d["quality"]["impl_done"]]
        print("\n== Ticket quality from the build: %s (n=%d)" % (name, len(q)))
        print("  impl tickets done / all:", sum(r["impl_done"] for r in q), "/", sum(r["impl_tickets"] for r in q),
              "| Designs fully built", sum(r["impl_done"] >= r["impl_tickets"] for r in q))
        print("  paused with a question:", share(q, "paused_with_question", "impl_done"))
        print("  done tickets with a friction stamp:", sum(r["with_friction"] for r in q), "| with a ticket log", sum(r["with_ticket_log"] for r in q))
        print("  with a Spec deviations section:", share(q, "with_spec_deviations", "impl_done"))
        print("  above 2x estimated context:", share(q, "over_2x_estimate", "sized"))
        print("  sized tickets with no stamped prefix (48K used):", sum(r["sized_without_prefix"] for r in q))
        print("  Designs with a code-review ticket:", sum(r["code_review_tickets"] > 0 for r in q))
        print("  review fix tickets per impl ticket: %.2f pooled; per Design %s" % (sum(r["review_fix_tickets"] for r in q) / sum(r["impl_tickets"] for r in q), spread([r["review_fix_tickets"] / r["impl_tickets"] for r in q])))
        for kind in ("stamped", "recomputed"):
            n, c = sum(r[kind + "_cost_tickets"] for r in q), sum(r[kind + "_cost_usd"] for r in q)
            each = [r[kind + "_cost_usd"] / r[kind + "_cost_tickets"] for r in q if r[kind + "_cost_tickets"]]
            print("  build cost per impl ticket, %s: $%.2f pooled over %d tickets; per Design %s" % (kind, c / n if n else 0, n, spread(each)))
        full = [r for r in q if r["recomputed_cost_tickets"] >= 0.9 * r["impl_done"]]
        print("  Designs with 90%+ of tickets recomputable:", len(full), "| per Design", spread([r["recomputed_cost_usd"] / r["recomputed_cost_tickets"] for r in full if r["recomputed_cost_tickets"]]))
        print("  done tickets finished before the message-count fix:", sum(r["stamped_before_count_fix"] for r in q))


if __name__ == "__main__":
    main(sys.argv[1])
