# Changed-file check costs inside implementation tickets

Research for map ticket `gx:usage-cost-watch-changed-file-check-cost/01`. Code read at `9cf73efc2a75b612c15f90208f9d366e4d275315`. Data read Dec 10, 2026.

## Decision

The median gx implementation ticket used **$0.576 in agent usage**. The median ticket had **$0.013 in directly identified check turns**, or **2.55%** of its full agent cost. Across the sample, those turns were **$5.85 of $204.87 (2.86%)**. These figures price transcript usage at gx's rates. They do not measure subscription-limit units or invoice charges.

The strongest candidate is to **use the existing `gx check --tests-on-red-guards` flag on the first unfiltered changed-file check when the agent already has evidence that the guards are red for a reason outside the ticket**. Thirty-four pairs show the extra call this could remove. The dollars are small, and the records rarely establish that the agent could have known to use the flag before the first call. The sample does not establish net savings. Measure the targeted instruction change before rolling it out.

## Sample and attribution

- The cohort is every gx ticket marked `type: implement` with a completion date from Dec 5 through Dec 9, 2026, Asia/Jerusalem local time. There were 331 results with usable transcripts and recorded cost, including active and archived tickets. Actual completion dates were Dec 5 (54), Dec 6 (168), Dec 7 (39) and Dec 8 (70). Dec 9 had no completions in this cohort. Separate verify tickets, their full-suite checks, and other ticket types are outside the denominator.
- The denominator is all transcript usage for those tickets' recorded Claude sessions, including subagents, rather than only usage on the date of completion. Main and child JSONL files were deduplicated per file by Claude message ID and request ID, keeping the last usage record and gathering the tool calls. Pricing uses the message's model and the uncached input, 5-minute and 1-hour cache write, cache read and output rates in gx. Per-ticket records with `actual_cost` cover the full sample and sum to $204.8712, the same as the transcript sum. [gx transcript pricing](../../ralphloop/metrics/pricing.go)
- Direct check turns are assistant responses whose tool calls consist entirely of an identifiable changed-file check launch, a check-log read or wait, or an explicit check-related finish refusal. The probe detects the `gx check` command, excludes full mode, and joins the timestamped summary or log path in the tool result to a run record with the same ticket. A check invocation without a joined record remains a separate category. A check-related finish refusal is a matching response to a ticket-finish command. Any turn with both check and other calls, or the otherwise unclassified immediate assistant response to a known check result, goes in the ambiguous group. Each identified turn includes its own input, cache and output charges, including context from earlier work. [Check log records](../../check/record.go) · [Summary output](../../check/render.go)
- The 550 check records attributed to the sampled tickets by gx are changed, since or staged mode, including filtered runs. The probe joined 538 via transcript run IDs across 319 tickets. It counts each distinct joined run ID after the first per ticket as a subsequent run. There were 219 such runs across 161 tickets. This count includes retries after failure, partial checks before the final run, and checks after edits. The mechanism below uses a stricter definition of retry. Failed or interrupted launches without a record, records without a transcript link, and runs labeled as something other than a ticket in the check index cannot be joined by this method.

## Agent usage and local runtime

| Measure | Result |
| --- | ---: |
| Tickets | 331 |
| Full transcript cost | $204.87 |
| Median full cost per ticket | $0.57568 |
| Median directly identified check cost per ticket | $0.01314 |
| Median per-ticket share of directly identified check cost | 2.55% |
| Directly identified check cost, pooled | $5.85 (2.86%) |
| Direct check launches with a record | $4.89 |
| Direct check launches without a matched record | $0.37 |
| Direct check-log reads | $0.40 |
| Direct check-related finish refusals | $0.19 |
| Mixed turns and immediate responses to check output | $10.60 in total |
| Share if all of those ambiguous turns were counted | 8.03% pooled, 6.67% median per ticket |

The ambiguous total is a sensitivity calculation. Some turns process a check result while explaining, editing or moving on to unrelated work. Some work that follows a failure, such as reading and repairing source, running a focused test, or finding a waiver, lacks a reliable link by this rule. Subagents account for $10.17 of the denominator and were left unassigned. The tool log does not determine the portion of later cache charges caused by check output. The direct share is a reproducible attribution proxy, and the inclusive figure neither establishes an upper bound nor isolates check-only tokens.

For the 538 joined runs, the median duration of the longest active kind among runs with an active kind was **41.9 seconds**. Kinds run partly in parallel and the run record stores per-kind durations, so this is a local runtime proxy rather than end-to-end elapsed time. No agent tokens are assigned based on these seconds. Long commands can occupy wall-clock time without proportionately increasing agent usage. [Check execution order](../../check/run.go) · [Recorded durations](../../check/record.go)

## The clearest redundant work

- Among the linked records, 197 failed guards, 30 failed tests, 10 failed lint, and 3 failed typecheck. Failure categories can overlap. Sizeguard appeared in 172 of the 197 guard failures. Most repeated checks cannot be treated as redundant: a later run may cover new content or use an additional kind. Only one repeated pass had the same tree, scope and kind filter as an earlier pass. Those fields do not prove the selected files were identical.
- In **34** consecutive linked pairs on the same ticket, the first unfiltered changed-file check skipped tests because guards failed and the agent explicitly ran `gx check --tests-on-red-guards` on the same recorded HEAD and tree. Both runs recorded the same guard failure names. The second run entered the test kind in all 34 pairs and it failed in two. The 34 first-launch turns cost **$0.30** in total and their retry-launch turns cost **$0.40**. A one-call workflow still pays for a launch. The $0.30 is the measured charge of the first launches that a perfectly targeted rule could bypass in those historical pairs. It excludes later context and diagnosis and is not a projection of net savings.
- There were **116** joined unfiltered runs where red guards skipped tests. A blanket change could launch tests on the other **82** guard-skipped runs too, including checks where the agent needed to fix the code anyway. The probe found an earlier unfiltered failure with matching guard names on the check-time HEAD tree for only **2 of the 34** pairs. Check-time HEAD can differ from the true epic merge base. Neither equality of guard names nor a record that predates the first run proves that the guard is outside the ticket's responsibility. Logs cannot tell us how often the agent knew that before launching.

## Required checks and missing measurement

The candidate is a small change to the implementation skill's instruction for the first unfiltered changed-file run. Its scope is the cases where existing evidence already establishes a guard failure outside the ticket. It uses the same invocation with the existing flag, retaining the same scope, checkout and check configuration. The selector still takes the same diff against HEAD plus untracked files, or the same merge-base diff for the automatic clean-ticket `--since` mode. Formatting, guards, typecheck, lint and the built-in filesize check keep their ordinary selection and behavior. An early red guard still reports the same guard failure and causes exit 1. The flag starts the existing test kind on that same run, so it can report the additional failures a forced second run would report. The finish guard still requires an unfiltered current-tree record, gates failed tests and guards as before, and applies its existing waiver rules. The flag changes the normal early-skip behavior, which is appropriate only in the same circumstances that justify the current override. [CLI behavior](../../cmd/check/check.go) · [File selection](../../check/select.go) · [Kind execution](../../check/run.go) · [Finish guard](../../cmd/tickets/tickets_finish_guard.go) · [Implementation instructions](../../skills/gx-implement/SKILL.md)

**Missing measurement.** Run one paired replay on a fixed set of implementation snapshots: cases with a demonstrably unrelated red guard visible before launch, cases with a ticket-owned red guard, and cases with green guards. Use matched isolated worktrees, the same agent model and context, and rotate run order to reduce warm-cache bias. Compare the current instructions with the first-run instruction above, from the first check through the same finish decision. Record dollars for that interval and local elapsed time separately. For each pair, compare the actual selected file list and plan, final tree hash, check kinds, failing guard and test names, exit status, and finish acceptance or rejection. Count how often advance evidence is available and whether extra test runs or agent turns erase the saving. The observed scope, HEAD and tree IDs alone cannot prove execution parity for the historical runs.

## Probe commands

The probe reads the local gx ticket and check data and Claude session files. Only aggregates are printed. Write the Python below to `$GX_CHECK_COST_PROBE` with a file write and run it against a gx checkout that can resolve the recorded commits. The path variables are local to the rerun.

```sh
GX_CHECK_COST_PROBE=/private/tmp/gx-check-cost-probe.py
GX_CHECK_COST_REPO=/absolute/path/to/gx/checkout
python3 -I "$GX_CHECK_COST_PROBE" "$GX_CHECK_COST_REPO"
```

```python
import collections as C
import json
import re
import statistics as S
import subprocess
import sys
from datetime import datetime
from pathlib import Path
from zoneinfo import ZoneInfo

data = Path.home() / '.local/share/gx'
start, end = '2026-12-05', '2026-12-10'
zone = ZoneInfo('Asia/Jerusalem')
repo = sys.argv[1]

def day(value):
    value = re.sub(r'\.(\d+)', lambda m: '.' + m[1][:6].ljust(6, '0'), value)
    return datetime.fromisoformat(value.replace('Z', '+00:00')).astimezone(zone).date().isoformat()

def rows(path):
    with path.open() as stream:
        for line in stream:
            try:
                yield json.loads(line)
            except ValueError:
                continue

records = {}
by_ticket = C.defaultdict(list)
all_records = list(rows(data / 'check/gx.jsonl'))
for r in all_records:
    if r.get('link') == 'ticket' and r.get('scope') in ('changed', 'since', 'staged'):
        records[r['run']] = r
        by_ticket[r['epic'], r['ticket']].append(r)

tickets = {}
for p in (data / 'tickets/gx').glob('**/issues/*.md'):
    chunks = p.read_text().split('---', 2)
    if len(chunks) != 3 or chunks[0] or not re.search(r'^type: implement$', chunks[1], re.M):
        continue
    fm = chunks[1]
    when = re.search(r'^done_at: ["\']?([0-9T:+.Z-]+)', fm, re.M)
    if not when or not start <= day(when[1]) < end:
        continue
    ids = re.search(r'^session_ids:\s*\n((?: +-[^\n]+\n)+)', fm, re.M)
    ids = re.findall(r'[a-f0-9-]{36}', ids[1]) if ids else []
    ticket_id = re.search(r'^id: ["\']?([a-z0-9]+)', fm, re.M)
    actual = re.search(r'^actual_cost: ([0-9.]+)', fm, re.M)
    if ticket_id:
        tickets[p.parent.parent.name, ticket_id[1]] = ids, float(actual[1]) if actual else None, day(when[1])

needed = {sid for ids, _, _ in tickets.values() for sid in ids}
idx = C.defaultdict(list)
for p in (Path.home() / '.claude/projects').glob('*/*.jsonl'):
    if p.stem in needed:
        idx[p.stem].append(p)

check = re.compile(r'(?:^|&&|\|\||;|\n)[ \t]*(?:[A-Z_]+=[^\s]+[ \t]+)*gx[ \t]+check(?=[\s;|&]|$)')
run_id = re.compile(r'/(\d{8}T\d{6}\.\d{9})/(?:summary\.txt|[a-z-]+\.log)')
check_file = re.compile(r'(?:/gx/check/|/(?:guards|typecheck|format|lint|test)\.log\b)')

def cost(m):
    u = m.get('usage') or {}
    if not u or not any(u.get(x) for x in ('input_tokens', 'output_tokens', 'cache_read_input_tokens', 'cache_creation_input_tokens')):
        return 0
    price = {'claude-sonnet-5-5': (2, 2.5, 4, .1, 10), 'claude-opus-5-5': (4, 5, 8, .2, 20)}[m['model']]
    h = (u.get('cache_creation') or {}).get('ephemeral_1h_input_tokens', 0)
    amounts = [u.get('input_tokens', 0), u.get('cache_creation_input_tokens', 0) - h, h,
               u.get('cache_read_input_tokens', 0), u.get('output_tokens', 0)]
    return sum(x*y for x, y in zip(price, amounts)) / 1e6

def scan(path, key):
    messages, results, incoming = {}, {}, C.defaultdict(list)
    for i, r in enumerate(rows(path)):
        m = r.get('message') or {}
        blocks = m.get('content') or []
        if not isinstance(blocks, list):
            continue
        if r.get('type') == 'assistant':
            mid = (m['id'], r.get('requestId')) if m.get('id') else ('missing', i)
            _, tools, _ = messages.setdefault(mid, [m, {}, i])
            messages[mid][0] = m
            for b in blocks:
                if b.get('type') == 'tool_use':
                    tools[b['id']] = b
        elif r.get('type') == 'user':
            for b in blocks:
                if b.get('type') == 'tool_result':
                    results[b['tool_use_id']] = json.dumps(b.get('content') or '', ensure_ascii=False)
                    incoming[i].append(b['tool_use_id'])
    groups, seen, match_sizes = C.Counter(), set(), []
    check_tasks, check_reads = set(), set()
    calls_by_run = {}
    previous = -1
    for m, tools, i in messages.values():
        bits = [tid for q in range(previous + 1, i) for tid in incoming.get(q, ())]
        info = []
        for tid, b in tools.items():
            v = b.get('input') or {}
            cmd = v.get('command', '')
            response = results.get(tid, '')
            found = {rid for rid in run_id.findall(response) if rid in records and (records[rid]['epic'], records[rid]['ticket']) == key}
            if b['name'] == 'Bash' and check.search(cmd) and not re.search(r'\bgx\s+check\s+--full\b', cmd):
                label = 'launch' if found else 'launch-unmatched'
                seen.update(found)
                if v.get('run_in_background') or 'running in background' in response.lower():
                    check_tasks.update(re.findall(r'\bwith ID: ([0-9a-z]+)\b', response, re.I))
                match_sizes.extend((rid, len(response)) for rid in found)
            elif found and b['name'] in ('Bash', 'TaskOutput', 'Read', 'Monitor'):
                label = 'log-read'
                seen.update(found)
            elif ('/gx/check/' in str(v) or run_id.search(str(v))) and b['name'] in ('Bash', 'Read', 'Monitor'):
                label = 'log-read'
            elif b['name'] in ('TaskOutput', 'Monitor', 'TaskStop') and (v.get('task_id') in check_tasks or check_file.search(response)):
                label = 'poll'
            elif 'gx tickets' in cmd and ('--iteration-status finished' in cmd or '--check-failures' in cmd or '--known-failures' in cmd):
                label = 'finish-refusal' if re.search(r'no passing|must run|tests because guards|--check-failures with|the passing run .* is stale', response, re.I) else 'other'
            else:
                label = 'other'
            if label != 'other':
                check_reads.add(tid)
            info.append(label)
        dollars = cost(m)
        strict = [label for label in info if label != 'other']
        if strict and 'other' not in info:
            groups[strict[0] if len(set(strict)) == 1 else 'multi-check'] += dollars
            if strict == ['launch']:
                only = next(iter(tools))
                ids = run_id.findall(results.get(only, ''))
                signature = list(dict.fromkeys(rid for rid in ids if rid in seen))
                if len(signature) == 1:
                    called = tools[only]['input'].get('command', '')
                    calls_by_run[signature[0]] = dollars, '--tests-on-red-guards' in called
        elif strict or any(tid in check_reads for tid in bits):
            groups['mixed-or-response'] += dollars
        groups['total'] += dollars
        previous = i
    return groups, seen, match_sizes, calls_by_run

out, exclusions, models = [], C.Counter(), C.Counter()
for key, (ids, actual, finished) in tickets.items():
    if not ids or any(len(idx[sid]) != 1 for sid in ids):
        exclusions['missing-or-non-Claude'] += 1
        continue
    groups, seen, sizes, calls_by_run = C.Counter(), set(), [], {}
    try:
        for sid in ids:
            p = idx[sid][0]
            g, r, b, c = scan(p, key)
            groups.update(g)
            seen.update(r)
            sizes.extend(b)
            calls_by_run.update(c)
            for sub in p.with_suffix('').glob('subagents/*.jsonl'):
                sg, sr, sb, sc = scan(sub, key)
                groups['subagent'] += sg['total']
                groups['total'] += sg['total']
    except KeyError as exc:
        models[str(exc)] += 1
        exclusions['unpriced-model'] += 1
        continue
    if not groups['total']:
        exclusions['zero-priced-usage'] += 1
        continue
    out.append((key, finished, actual, groups, seen, sizes, calls_by_run))

direct = ('launch', 'launch-unmatched', 'log-read', 'poll', 'finish-refusal', 'multi-check')
group_total = C.Counter()
print('population', len(tickets), 'retained', len(out), 'exclusions', exclusions, models)
print('finish days', sorted(C.Counter(f for _, f, *_ in out).items()))
for _, _, _, g, _, _, _ in out:
    group_total.update(g)
print('group cost', group_total)
logged, linked = {}, {}
total, strict, share, broad, retry, elapsed, exact, repeated_raw = [], [], [], [], [], [], [], []
failure_kinds, duplicates, guard_classes, transitions, launch_cost, replay = [C.Counter() for _ in range(6)]
head_tree = {}
stored = C.defaultdict(list)
for r in all_records:
    if r.get('tree_id') and not r['kind_filter']:
        stored[r['tree_id']].append(r)

def guards_failed(r):
    return next((set(k.get('failed') or ()) for k in r['kinds']
                 if k['kind'] == 'guards' and k['status'] == 'fail'), set())

for key, finished, actual, g, seen, sizes, costs in out:
    total.append(g['total'])
    d = sum(g[k] for k in direct)
    strict.append(d)
    share.append(d / g['total'])
    broad.append((d + g['mixed-or-response']) / g['total'])
    if actual is not None:
        exact.append((actual, g['total']))
    hist = sorted(by_ticket[key], key=lambda r: r['time'])
    logged.update((r['run'], r) for r in hist)
    linked.update((rid, records[rid]) for rid in seen)
    chosen = [r for r in hist if r['run'] in seen]
    retry.append(max(0, len(chosen) - 1))
    for i, r in enumerate(chosen):
        guard_failed = any(k['kind'] == 'guards' and k['status'] == 'fail' for k in r['kinds'])
        tests_skipped = any(k['kind'] == 'test' and k.get('skip_reason') == 'guards failed' for k in r['kinds'])
        replay['unfiltered guard-skipped runs'] += not r['kind_filter'] and tests_skipped
        tags = ('partial' if r['kind_filter'] else 'unfiltered', r['exit'], guard_failed, tests_skipped)
        dollars, would_force = costs.get(r['run'], (0, False))
        launch_cost[tags] += dollars
        if i:
            p = chosen[i-1]
            transitions[(p['exit'], r['exit'], bool(r['kind_filter']), bool(p['kind_filter']), p['tree_id'] == r['tree_id'])] += 1
            if (p['tree_id'] and p['tree_id'] == r['tree_id'] and p['head'] == r['head']
                    and p['scope'] == r['scope'] == 'changed' and not p['kind_filter'] and not r['kind_filter']
                    and any(k.get('skip_reason') == 'guards failed' for k in p['kinds']) and would_force):
                replay['same tree/head guard override pairs'] += 1
                replay['retry launch dollars'] += dollars
                replay['initial launch dollars'] += costs.get(p['run'], (0, False))[0]
                replay['test entered on retry'] += any(k['kind'] == 'test' and k['status'] != 'skip' for k in r['kinds'])
                replay['test fail on retry'] += any(k['kind'] == 'test' and k['status'] == 'fail' for k in r['kinds'])
                failures = guards_failed(p)
                replay['same guard failed names'] += bool(failures) and failures == guards_failed(r)
                if p['head'] not in head_tree:
                    git = subprocess.run(['git', '-C', repo, 'rev-parse', '--verify', p['head'] + '^{tree}'],
                                         capture_output=True, text=True)
                    head_tree[p['head']] = git.stdout.strip() if git.returncode == 0 else ''
                head = head_tree[p['head']]
                replay['head tree resolved'] += bool(head)
                candidates = [b for b in stored[head] if b['time'] < p['time'] and b['exit'] == 1]
                replay['earlier unfiltered failed run of check-time HEAD tree'] += bool(candidates)
                replay['earlier unfiltered run of check-time HEAD tree with same guard failures'] += bool(failures) and any(failures <= guards_failed(b) for b in candidates)
        if r['exit'] == 1:
            status = Path(data / 'check' / r['run'] / 'summary.txt')
            if status.is_file():
                for kind in r['kinds']:
                    if kind['status'] == 'fail':
                        failure_kinds[kind['kind']] += 1
                guardlog = data / 'check' / r['run'] / 'guards.log'
                if guard_failed and guardlog.is_file():
                    body = guardlog.read_text(errors='replace')
                    guards = ('sleepguard', 'envguard', 'oldwords', 'playwrightguard', 'sizeguard', 'setstateguard', 'adrguard', 'skilltext')
                    hits = {a for a in guards if any(a in name for k in r['kinds'] if k['kind'] == 'guards' for name in k.get('failed', ())) or re.search(r'(?m)^FAIL[^\n]*\b' + a + r'\b', body)}
                    guard_classes.update(hits or {'other'})
        active = [k['duration_ms'] for k in r['kinds'] if k['status'] != 'skip']
        if active:
            elapsed.append(max(active) / 1000)
    prev = {}
    sizes = dict(sizes)
    for r in chosen:
        sig = (r['scope'], r['kind_filter'], r.get('tree_id'))
        if r.get('tree_id') and r['exit'] == 0 and sig in prev and prev[sig]['exit'] == 0:
            duplicates['same-tree-success-repeat'] += 1
            repeated_raw.append(sizes.get(r['run'], 0))
        prev[sig] = r

print('ticket median cost/checks/share/broad', *[round(S.median(xs), 6) for xs in (total, strict, share, broad)])
print('pooled checks/share/broad', sum(strict), sum(strict)/sum(total), sum(strict)/sum(total)+group_total['mixed-or-response']/sum(total))
print('actual crosscheck', len(exact), sum(a for a, _ in exact), sum(b for _, b in exact))
print('log linked/run total/tickets with links/retry tickets/retries', len(logged), len(linked), sum(bool(row[4]) for row in out), sum(n > 0 for n in retry), sum(retry))
print('linked scopes/filter/exit', C.Counter((r['scope'], bool(r['kind_filter']), r['exit']) for r in linked.values()))
print('local max-kind seconds median,total', S.median(elapsed), sum(elapsed), 'failures', failure_kinds)
print('duplicates', duplicates, sum(repeated_raw))
print('log run days', sorted(C.Counter(day(r['time']) for r in linked.values()).items()))
print('guard classes', guard_classes)
print('launch costs by (partial/full, exit, guards_fail, test_skipped)', launch_cost)
print('transitions by (exit before, after, partial after, before, same tree)', transitions)
print('replay', replay)
```
