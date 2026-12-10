# Claude transcript cost and the weekly limit

Map ticket `gx:usage-cost-watch-usage-by-group/01`, assumption A3. Measured on December 10, 2026, with gx source at `640bde55913b30b7ec62b10f19cad7c9f1193f18`. All times below are UTC.

## A3 verdict

A fixed dollars-per-weekly-percentage-point conversion is unsupported across resets. Four intervals starting at a recorded 0% and ending at a recorded 88% cost **$12.44, $12.52, $11.66 and $9.86 per point**, in reset order. The December 5 interval cost about 15% less per point than the immediately preceding pre-anomaly interval and about 21% less than the mean of the two November intervals. Stopping the December 5 period at 47%, 88% or the first 99% gives $9.82, $9.86 and $9.81 per point respectively. The change survives comparing the same percentage-point span and choosing a different endpoint within the current period.

The comparison measures the relationship between the retained local recordings and the reported account percentage. It cannot establish whether the provider changed its quota or how it counts usage, how much usage is missing from this machine, or how much readings lagged the underlying use.

## Matched observations

The first and last times in each row are actual gx receipt times. Transcript turns are counted in `(first, last]`. The reset column is the weekly window's scheduled ending time. The reset times listed in the table all fall at 12:00 UTC. The final column shows millions of raw tokens per percentage point. Amounts are rounded for display.

| Reset date | Observation interval | Meter | Change (pp) | Estimated USD | USD/pp | M tokens/pp |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| Nov 7 | Nov 5 20:43:53 → Nov 7 11:40:01 | 81 → 100 | 19 | $18.79 | $0.99 | 4.68 |
| Nov 14 | Nov 7 12:00:54 → Nov 14 00:40:01 | 0 → 100 | 100 | $674.01 | $6.74 | 21.98 |
| Nov 21 | Nov 14 12:00:50 → Nov 21 11:58:54 | 0 → 88 | 88 | $1,094.82 | $12.44 | 42.15 |
| Nov 28 | Nov 21 12:04:43 → Nov 27 17:52:03 | 0 → first 100 | 100 | $1,267.01 | $12.67 | 41.43 |
| Nov 28 | Nov 21 12:04:43 → Nov 26 21:08:46 | 0 → 88 | 88 | $1,101.91 | $12.52 | 41.09 |
| Dec 5 | Nov 28 12:00:03 → Dec 1 09:57:08 | 0 → 88 | 88 | $1,025.88 | $11.66 | 31.18 |
| Dec 5 | Nov 28 12:00:03 → Dec 1 15:28:10 | 0 → first 100 | 100 | $1,138.04 | $11.38 | 30.66 |
| Dec 5 | Nov 28 12:00:03 → Dec 5 11:47:08 | 0 → 100, with contradictory readings inside | 100 | $2,126.80 | Unusable | Unusable |
| Dec 12 | Dec 5 12:02:08 → Dec 6 18:29:12 | 0 → 47 | 47 | $461.48 | $9.82 | 26.94 |
| Dec 12 | Dec 5 12:02:08 → Dec 8 12:53:14 | 0 → 88 | 88 | $867.58 | $9.86 | 26.79 |
| Dec 12 | Dec 5 12:02:08 → Dec 9 19:30:55 | 0 → first 99 | 99 | $970.73 | $9.81 | 28.42 |
| Dec 12 | Dec 5 12:02:08 → Dec 10 19:10:24 | 0 → last 99 | 99 | $991.09 | $10.01 | 29.28 |

The November 7 and 14 windows have sparse early transcript coverage and are excluded from the verdict. The November 21 window comes within 50 seconds of its start reset and 66 seconds of its end reset. Its matched estimate is $1,094.82, and the exact seven-day UTC reset boundaries contain $1,095.29 in local transcript cost. None of the rows spans a full reset-to-reset week with meter readings at both boundaries. The other rows through the first 100% stop at saturation or at the last observation available. The December 12 window was still open at capture.

Exact four-way counts for the matched 0→88% rows:

| Observation starts | Unique responses | Input | Cache write | Cache read | Output |
| --- | ---: | ---: | ---: | ---: | ---: |
| Nov 14 | 44,128 | 91,847 | 129,797,843 | 3,555,828,681 | 23,709,647 |
| Nov 21 | 41,163 | 84,432 | 139,451,434 | 3,453,306,935 | 23,039,806 |
| Nov 28 | 28,279 | 58,436 | 152,276,629 | 2,568,230,401 | 22,959,263 |
| Dec 5 | 26,997 | 55,446 | 130,678,959 | 2,207,101,616 | 20,055,879 |

## Coverage and the December 5 reset

- The archived gx history contained 892 weekly samples from Nov 5 20:43:53 to Dec 10 19:10:24, in six reset windows. Reset timestamps within one second of the same minute were treated as one reset. November 5 starts at 81%. The exact prior reset and its intervening meter readings are absent from this history. The last pre-reset sample on Dec 5 was 100% at 11:47:08. The next sample was 0% at 12:02:08 under a new Dec 12 reset timestamp.
- The Nov 28–Dec 5 series reaches 100% on Dec 1 at 15:28:10. It then reports 1% at 15:35:34, 2% at 15:39:53, 90% at 15:46:04 and 97% at 15:52:49, all with the same reset timestamp. It falls again to 50% on Dec 2 at 16:04:36. A previous live check saw 5% from the provider at Dec 1 16:13 UTC, so the Dec 1 history cannot be treated as one clean series. Across the recorded 100→1 drop, transcript cost still rose by $8.71. The exact seven days Nov 28–Dec 5 contain $2,126.94 in recorded usage, but the final 100% is insufficient to price all seven days per point. The earlier investigation records a plausible early reset and stale status-line readings, but does not establish the cause. See section 4 in `research/fresh-limit-claude-usage:docs/research/fresh-limit-claude-usage.md`.
- The five date slices Nov 5–9 show only 1,850 retained responses in total even though the meter moved substantially. Claude Code documents a default 30-day transcript retention period. This is a plausible source of undercounting, and exact historical completeness is unknown. No eligible local turns survive on Dec 4. That could reflect a pause at the limit or missing transcripts. The Nov 28 reset window has a gap of up to 39 hours between weekly readings. The current period stops at Dec 10 19:10:24 with 99% and no readings for the remaining 40 hours 49 minutes. [Claude Code transcript retention](https://code.claude.com/docs/en/settings-reference#cleanupperioddays)
- The scan read 10,492 retained local JSONL files, including main and subagent transcripts. It reduced 496,752 eligible assistant usage records to 213,140 message/request pairs. All eligible records had both IDs, each ID was unique across retained pairs, duplicate usage copies agreed, no selected lines failed JSON parsing, and every model matched a pricing row. Local files do not establish coverage of other clients or devices. Claude Code documents that cloud sessions share the same account rate limits. The meter reports percentage and reset time, with gx recording the receipt time. A new receipt can carry an earlier reading. [Claude Code cloud limits](https://code.claude.com/docs/en/claude-code-on-the-web#limitations), [status line rate-limit fields](https://code.claude.com/docs/en/statusline#rate-limit-usage), [gx history sampling](../../server/limits/limitshistory.go)

## Stats chart units

Use **estimated USD** to compare transcript usage across models and token types. Apply the same pricing table and coverage scope to every period and use the same unit for the trends and share pie. The dollar estimate is a model-price-weighted measure of recorded consumption and supports comparisons of that measure over time. Show the four raw token counts when token volume is the question. A raw aggregate combines tokens with different prices and in these 0→88% comparisons shifted more per point than dollars. Keep actual account weekly quota as a separate observed percentage series, with its own reset times and coverage. A group share of transcript dollars or of a given token category cannot be relabeled as that group's share of the weekly quota.

## Probe commands

Run from the gx source revision above. Save the Python block as `$SCRATCH/weekly_limit_probe.py` with a file editor. Set `GX_REPO` to the checkout containing the cited pricing file. The cutoff is fixed to the last meter receipt used in this report. The probe reads local files and outputs aggregates. Later runs may see fewer transcripts as sessions expire.

```sh
SCRATCH=/path/to/scratch
GX_REPO=/absolute/path/to/gx
python3 -I "$SCRATCH/weekly_limit_probe.py" "$HOME/.claude/projects" "$HOME/.local/state/gx/limit-history.json" "$GX_REPO/ralphloop/metrics/pricing.go"
```

The probe keeps one row per assistant message ID and request ID across all files. For duplicates it uses the earliest recorded timestamp and the usage record with the largest output count. It applies the model-specific input, output, cache-read and 5-minute/1-hour cache-write prices, including long prompts where the Go pricing table specifies a separate row. It reproduces `TurnCost` based on [gx's pricing table](../../ralphloop/metrics/pricing.go) and [transcript occupancy](../../transcript/transcript.go). The output for the contradictory meter rows is arithmetic evidence only.

```python
from collections import Counter, defaultdict
from datetime import datetime, timedelta, timezone
import json
import os
from pathlib import Path
import re
import sys


def epoch(s):
    return datetime.fromisoformat(s.removesuffix('Z') + '+00:00').timestamp()


def utc(s):
    return datetime.fromtimestamp(s, timezone.utc).isoformat(timespec='seconds')


def read_prices(path):
    rows = {}
    for tier, version, normal, long in re.findall(
        r'\{tier: "([^"]+)", version: "([^"]+)", pricing: pricing\{([^}]+)\}'
        r'(?:, long: &pricing\{([^}]+)\})?\}', path.read_text()
    ):
        rows[tier, version] = tuple(float(x) for x in normal.split(',')), (
            tuple(float(x) for x in long.split(',')) if long else None
        )
    assert len(rows) == 21
    return rows, int(re.search(r'const longPromptOver = ([\d_]+)', path.read_text())[1])


root, history_path, pricing_path = map(Path, sys.argv[1:])
prices, long_threshold = read_prices(pricing_path)
model_tier = re.compile(r'(fable|mythos|opus|sonnet|haiku)((?:-\d+)*)')
fallbacks = Counter()


def cost(model, tokens):
    match = model_tier.search(model.lower())
    tier, version = ('sonnet', '') if match is None else (
        match[1], '-'.join(p for p in match[2].split('-') if 0 < len(p) < 8)
    )
    if (tier, version) not in prices:
        fallbacks[model] += 1
        version = next(v for t, v in prices if t == tier)
    normal, long = prices[tier, version]
    inp, write, read, out, write_1h = tokens
    rates = long if long and inp + write + read > long_threshold else normal
    return sum(n * p for n, p in zip((inp, write-write_1h, write_1h, read, out), rates)) / 1e6


begin = epoch('2026-11-05T20:43:53Z')
end = epoch('2026-12-10T19:10:24Z')
history = defaultdict(list)
for row in json.loads(history_path.read_text())['samples']['claude-weekly']:
    at = row['received_at']
    if not begin <= at <= end:
        continue
    reset = round(row['resets_at'] / 60) * 60
    assert abs(reset-row['resets_at']) <= 1
    if at < reset:
        history[reset].append((at, row['used_percentage']))

turns, counts = {}, Counter()
partial_ids = set()
fields = ('input_tokens', 'cache_creation_input_tokens', 'cache_read_input_tokens', 'output_tokens')
timestamp = re.compile(rb'"timestamp"\s*:\s*"(2026-(?:11|12)-[^" ]+)"')
date_prefix = b'2026-11-05'
date_suffix = b'2026-12-10T19:10:25'
notes_bucket = '-' + '-'.join(Path.home().parts[1:]) + '-notes'

for project in sorted(root.iterdir()):
    if project.is_symlink() or not project.is_dir() or project.name.startswith(notes_bucket):
        continue
    for folder, dirs, files in os.walk(project, followlinks=False):
        dirs[:] = sorted(d for d in dirs if not (Path(folder)/d).is_symlink())
        for filename in sorted(files):
            path = Path(folder) / filename
            if not filename.endswith('.jsonl') or path.is_symlink() or path.stat().st_mtime < begin:
                continue
            counts['files'] += 1
            with path.open('rb') as stream:
                for line in stream:
                    if b'"assistant"' not in line or b'"usage"' not in line:
                        continue
                    candidates = timestamp.findall(line)
                    if not any(date_prefix <= t < date_suffix for t in candidates):
                        continue
                    try:
                        row = json.loads(line)
                    except (ValueError, UnicodeError):
                        counts['parse_error'] += 1
                        continue
                    if row.get('type') != 'assistant':
                        continue
                    at = epoch(row['timestamp'])
                    if not begin <= at <= end:
                        continue
                    msg = row.get('message') or {}
                    usage, model = msg.get('usage'), msg.get('model') or ''
                    if not usage or model.startswith('<'):
                        continue
                    key = msg.get('id'), row.get('requestId')
                    if not all(key):
                        counts['missing_id_records'] += 1
                        partial_ids.add(key)
                        continue
                    counts['eligible_records'] += 1
                    tokens = tuple(usage.get(f) or 0 for f in fields) + (
                        (usage.get('cache_creation') or {}).get('ephemeral_1h_input_tokens') or 0,
                    )
                    if key not in turns:
                        turns[key] = at, model, tokens
                        continue
                    first, old_model, old_tokens = turns[key]
                    if old_model != model or old_tokens != tokens:
                        counts['different_duplicate_usage'] += 1
                    best = (model, tokens) if (tokens[3], sum(tokens), tokens, model) > (
                        old_tokens[3], sum(old_tokens), old_tokens, old_model
                    ) else (old_model, old_tokens)
                    turns[key] = min(first, at), *best

priced = sorted((at, model, t, cost(model, t)) for at, model, t in turns.values())
print('scan', dict(counts), 'unique', len(priced), 'fallbacks', dict(fallbacks))
print('distinct ids', len({m for m, r in turns}), len({r for m, r in turns}),
      'incomplete identity values', len(partial_ids))


def report(label, start, finish):
    begin_at, begin_pct = start
    end_at, end_pct = finish
    selected = [row for row in priced if begin_at < row[0] <= end_at]
    types = tuple(sum(row[2][i] for row in selected) for i in range(len(fields)))
    dollars = sum(row[3] for row in selected)
    delta = end_pct-begin_pct if None not in (begin_pct, end_pct) else None
    ratio = round(dollars/delta, 4) if delta else None
    tokens_ratio = round(sum(types)/delta/1e6, 3) if delta else None
    print(label, utc(begin_at), utc(end_at), begin_pct, end_pct,
          delta, len(selected), *types, round(dollars, 4), ratio, tokens_ratio, sep='\t')


day_counts = Counter(utc(t[0])[:10] for t in priced)
print('daily', sorted(day_counts.items()))
for reset, entries in sorted(history.items()):
    entries.sort()
    print('window', utc(reset), len(entries))
    report('first to last', entries[0], entries[-1])
    peak = max(p for _, p in entries)
    report('first to first peak', entries[0], next(e for e in entries if e[1] == peak))
    at_88 = next((e for e in entries if e[1] >= 88), None)
    if at_88 and entries[0][1] < 88:
        report('first to 88+', entries[0], at_88)
    for a, b in zip(entries, entries[1:]):
        if b[1] < a[1]:
            report('meter decrease', a, b)
    if begin <= reset-604800 and reset < end:
        report('reset boundaries', (reset-604800, None), (reset, None))
    if reset == epoch('2026-12-12T12:00:00Z'):
        early = next(e for e in entries if e[0] >= reset-604800+30*3600)
        report('first 30 hours', entries[0], early)
    print('max sample gap (hours)', round(max(b[0]-a[0] for a, b in zip(entries, entries[1:]))/3600, 2))
```
