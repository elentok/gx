# Claude usage attribution by Agent group

Map ticket `gx:usage-cost-watch-usage-by-group/02`, assumption A4. Measured December 11, 2026, against retained local Claude Code transcripts with usage timestamps from November 14 00:00 through December 11 00:00 UTC, end excluded. gx source revision `056d7bb738404607482136327777f385271a46c4`. Active on-disk retention and historical coverage constrain the results.

## A4 verdict

A4 holds for a historical backfill with a visible fallback. The opening and session-context rule assigned **5,647 of 6,025 Claude sessions (93.73%) and 98.64% of estimated USD**. Of those, 5,470 sessions had an explicit recognized opening command or Judge prompt. The 177 Interactive assignments used the earlier probe's CLI and working-folder criteria. The rule agreed with all 4,472 exact-ID launch records that yielded a clear group, or 74.22% of all observed sessions. Those records mainly cover queue work and give uneven coverage across groups. All 2,987 observed usage-bearing subagent files linked to a retained main transcript and agreed with its path at the transcript-record level. They contributed $1,807.58 of $5,480.63 (32.98%).

The 378 unresolved sessions held $74.32 (1.36%). Keep this usage visible in Other with a reason. Prefer durable launch identity for gx-started sessions and use the first meaningful recorded opening as the historical fallback. Grouping resolves the original mislabeling. The early-to-late Interactive mean moved from $0.94 to $0.97, while the pooled Design mean went from $1.88 to $2.57.

## Openings and launch checks

The probe takes the first meaningful user entry. It ignores meta messages, compaction summaries, tool results, harness notices and housekeeping commands, including a leading `/clear` or `/new`. It accepts command tags only at the start of a prompt, a literal slash command in the same position, or a narrow Judge prompt signature. It never searches later prompts for a replacement opening. Of the 177 in-scope Interactive sessions, 156 opened with ordinary text and 21 with a command outside the measured gx launch set. Two later invoked a listed command and stayed Interactive. Fifteen in-scope Interactive sessions and 521 Design sessions had a leading `/clear`. No leading `/new` or recognized literal slash-command openings were observed. All 5,023 recognized command openings had Claude command tags, and all 447 Judge openings matched the prompt signature. gx starts a Claude Continue with `/clear`, a Codex Continue with `/new`, and then sends the flow's skill command. The Claude sample validates the first form. [Continue action](../../server/sessions/chat/actionable.go#L59), [flow specs](../../tickets/schema/flow.go#L75), [Judge launch prompt](../../skills/judge_prompt.go#L37).

Confirmation requires an exact native session ID joined to ticket `session_ids` or a gx session meta `conversation_id` with an independent launch marker. The probe uses `launch_design` for Design, explicit Triage metadata, and the Fix or Initiative launch fields. It does not use a matching path, a guessed ticket from the prompt, or the token ledger as confirmation. The metadata refers to the current conversation, so earlier Continue conversations can lose their exact-ID confirmation. Ticket type tells the launcher which skill to dispatch. In particular, `conflict-resolution` maps to Merge. The current launch forks a conflict-resolution child and starts a fresh `/gx-resolving-merge-conflicts` session. This accounts for 31 exact-ID Merge confirmations that a generic Queue mapping would have missed. [Session metadata](../../server/sessions/sessiontypes.go#L69), [ticket session IDs](../../tickets/schema/ticket.go#L285), [queue launch routing](../../ralphloop/agent/agent.go#L63), [recovery routing](../../server/recovery/launch.go#L10), [conflict launch](../../ralphloop/conflict.go#L604).

The table uses finer measured groups than the ledger glossary. Merge pools `gx-merge` and `gx-resolving-merge-conflicts`. Scheduled skill is a `newsletter` opening whose schedule was not independently joined. Interactive indicates the earlier baseline's scope and has no evidence of who typed the opening. The exact-ID result measures agreement where records survive. It leaves 1,175 assigned sessions and 378 unresolved sessions without an exact confirming record. [Ledger group definitions](../../GLOSSARY.md#L787).

| Measured group | Sessions | Session share | Independently confirmed | Unique responses | Est. USD | USD share |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Code review | 72 | 1.20% | 72 | 7,631 | $322.72 | 5.89% |
| Design | 668 | 11.09% | 79 | 39,287 | $1577.19 | 28.78% |
| Evolve | 131 | 2.17% | 54 | 8,101 | $310.88 | 5.67% |
| Initiative | 8 | 0.13% | 1 | 140 | $6.67 | 0.12% |
| Interactive | 177 | 2.94% | 0 | 6,941 | $190.10 | 3.47% |
| Investigate | 120 | 1.99% | 70 | 2,333 | $73.72 | 1.35% |
| Judge | 447 | 7.42% | 224 | 4,249 | $139.81 | 2.55% |
| Merge | 81 | 1.34% | 79 | 2,324 | $57.74 | 1.05% |
| One-off | 33 | 0.55% | 33 | 398 | $12.07 | 0.22% |
| Queue implement | 2,928 | 48.60% | 2,895 | 74,528 | $1898.99 | 34.65% |
| Queue verify | 951 | 15.78% | 950 | 24,984 | $547.83 | 10.00% |
| Scheduled skill | 1 | 0.02% | 0 | 18 | $0.78 | 0.01% |
| Triage | 30 | 0.50% | 15 | 9,110 | $267.81 | 4.89% |
| Unknown launch | 177 | 2.94% | 0 | 1,206 | $46.66 | 0.85% |
| Unmarked automation | 201 | 3.34% | 0 | 3,393 | $27.66 | 0.50% |
| **Total** | **6,025** | **100%** | **4,472** | **184,643** | **$5,480.63** | **100%** |

## Subagent links and token reconciliation

A Claude child lives at `<project>/<conversation-id>/subagents/agent-<id>.jsonl`. Each of the 2,987 usage-bearing children had a main transcript and at least one usage row with the same `sessionId` as the parent folder. Zero had a different nonempty `sessionId`. Every child had an `agentId` and a nonempty `parentUuid` on at least one usage row, and its sidecar had `toolUseId`. Thirty sidecars carried `parentAgentId` for an intermediate parent, with the transcript directly in the root's subagent folder. The probe checked presence for these extra fields. It used the directory and `sessionId` for root lineage. None of the stable response keys pointed to multiple root IDs. Twelve keys appeared in both a main and a child file under the same root. Deduplicating globally credits each of those keys once. [gx subagent traversal](../../ralphloop/metrics/session_days.go#L24), [Claude task records](../../transcript/taskrecords.go#L44).

The local scan retained 441,060 assistant usage records and 184,643 unique message-ID/request-ID pairs, with zero eligible records missing stable IDs. For copies of one response it used the earliest recorded timestamp and the usage record with the most output tokens, then used a deterministic token/model tiebreaker. Child usage is already included in the group totals. Summing the group rows reproduces the global deduplicated counts for every token type. Pricing reads gx's rates for each model and cache duration, with no model fallback observed. [Pricing table](../../ralphloop/metrics/pricing.go), [transcript usage reader](../../transcript/transcript.go#L601).

| Measured group | Input | Cache write | Cache read | Output |
| --- | ---: | ---: | ---: | ---: |
| Code review | 15,690 | 65,522,382 | 689,375,957 | 5,807,928 |
| Design | 82,386 | 201,516,978 | 4,735,435,854 | 35,456,540 |
| Evolve | 17,092 | 55,371,177 | 517,044,853 | 6,021,926 |
| Initiative | 328 | 739,025 | 9,309,679 | 104,822 |
| Interactive | 15,626 | 28,072,311 | 585,787,666 | 3,966,325 |
| Investigate | 4,950 | 8,312,243 | 181,785,634 | 1,049,385 |
| Judge | 8,500 | 32,490,191 | 203,163,785 | 3,825,363 |
| Merge | 4,752 | 6,600,557 | 221,657,056 | 1,143,728 |
| One-off | 834 | 1,879,788 | 22,064,057 | 234,729 |
| Queue implement | 152,270 | 222,837,029 | 5,697,237,197 | 45,444,419 |
| Queue verify | 51,320 | 69,883,608 | 1,676,073,210 | 10,877,338 |
| Scheduled skill | 36 | 126,404 | 1,147,889 | 16,096 |
| Triage | 18,444 | 49,366,895 | 812,639,838 | 5,436,126 |
| Unknown launch | 2,430 | 9,919,512 | 65,777,551 | 1,241,624 |
| Unmarked automation | 6,839 | 8,696,852 | 181,998,763 | 1,924,852 |
| **Total** | **381,497** | **761,334,952** | **15,600,498,989** | **122,551,201** |
| Of which had a subagent copy | 101,262 | 302,181,215 | 5,101,205,286 | 42,064,984 |

## Fallbacks

- **Unknown launch (177 sessions, $46.66).** These were ordinary-text CLI openings outside the earlier Interactive rule's home and worktree scope. This is partly a scope decision. Moving the boundary would assign more records, but the opening alone has no launch evidence to distinguish a Person's terminal from a script driving one. Preserve Other unless launch identity establishes a more specific group.
- **Unmarked automation (201 sessions, $27.66).** The opening and entry-point data showed 199 SDK CLI sessions and two ordinary-text queue-worktree CLI sessions. Across these sessions there were 189 ordinary-text openings and 12 tagged commands outside the measured launch set. The SDK entry point identifies how the command ran, without enough evidence to assign its work group. Use a known launch record where available, otherwise Other.
- **Missing or conflicting lineage (0 children, $0).** The scan enumerated child files even where no top-level main transcript existed. It found no usage-bearing child without a parent, no cross-root response keys, and no root with an absent meaningful opening and retained usage. In a rebuild with pruned files, keep usage counted once even if root assignment fails. Use a unique, corroborated root ID or report the usage under Other with the missing-link reason.
- Keep live and rebuilt classification stable per native root conversation. A later skill or phase within the same conversation should leave its group alone. A proper Continue starts a new conversation and gives it a new opening. Persist explicit launch group with the root ID where gx controls startup. Match known openings for historical data and report any disagreement with stronger launch evidence. A first command can identify work without proving that gx launched it.

## Interactive and Design baselines

The reset-aligned table replays the earlier probe's original and corrected labels on the same window of assistant usage. A session enters a row if it incurred usage in that window, with parent and child usage pooled. Means are estimated USD per session. The final interval is 31 hours and 13 minutes.

| UTC interval, end excluded | Old Interactive, first `/clear` | Corrected Interactive | Old Design, first `/gx-design` | Pooled Design |
| --- | ---: | ---: | ---: | ---: |
| Nov 14 12:00 to Nov 21 12:00 | 136 @ $2.27 | 51 @ $0.98 | 41 @ $1.73 | 164 @ $2.04 |
| Nov 21 12:00 to Nov 28 12:00 | 167 @ $2.22 | 69 @ $0.86 | 44 @ $2.06 | 206 @ $1.97 |
| Nov 28 12:00 to Dec 5 12:00 | 134 @ $3.00 | 41 @ $0.98 | 29 @ $1.88 | 156 @ $2.60 |
| Dec 5 12:00 to Dec 6 19:13 | 33 @ $3.18 | 11 @ $0.74 | 19 @ $2.14 | 52 @ $2.80 |

The earlier summary reported 313 Design conversations among 336 first-`/clear` sessions. This run reproduces all four rows in its detailed weekly table, including the classification of all 33 first-`/clear` conversations in the final interval as Design. Across the four rows there are 440 Design entries among 470 first-`/clear` entries. The other 30 entries are 15 Triage, 14 Interactive and one Scheduled skill. These are window/session entries, so a session with usage in two windows counts in each.

The earlier research also compared cohorts by session start date, aggregating each session instead of splitting by reset windows. On the same start-date ranges, using observed usage before December 8, corrected Interactive means were $0.94, $0.91 and $0.97. Pooled Design means were $1.88, $2.17 and $2.57.

| Session start date, UTC | Interactive count, mean, median | Design count, mean, median |
| --- | ---: | ---: |
| Nov 14–21 | 61, $0.94, $0.38 | 191, $1.88, $0.90 |
| Nov 22–27 | 58, $0.91, $0.42 | 173, $2.17, $1.03 |
| Nov 28–Dec 7 | 50, $0.97, $0.57 | 256, $2.57, $1.50 |

There were no retained eligible responses on Dec 4. Nov 20 had 480. Dec 9 and Dec 10 were also sparse, with 1,480 and 529 responses. Neither the absence of eligible turns nor a drop in file coverage establishes zero provider usage. A reopened session or a changing local retention window can shift a baseline slightly. This probe counted one more Interactive session than the earlier figures in each of the first and last start-date cohorts. These estimated USD use the local pricing table. The weekly limit remains a separately observed metric. [Earlier Interactive research](https://github.com/elentok/gx/blob/a8f3a826a7125a48d8927b6a1ce0d2ac3e15ed25/docs/research/usage-cost-watch-review-merge-cost-interactive-cause.md), [quota comparison](https://github.com/elentok/gx/blob/e36f84354fc53c94d34d7c3a3f82e9680abf5bb1/docs/research/usage-cost-watch-weekly-limit-comparison.md).

## Probe commands

Save the Python block as `$SCRATCH/gx-group-attribution.py` with a file editor. Run the two commands in order. They read local Claude and gx files, call no model, and report only aggregates. The scratch cache contains native conversation and message IDs. Keep it local and delete it when finished.

```sh
SCRATCH=/path/to/private/scratch
GX_REPO=/absolute/path/to/gx
python3 -I "$SCRATCH/gx-group-attribution.py" scan "$HOME/.claude/projects" "$HOME/.local/share/gx" "$GX_REPO/ralphloop/metrics/pricing.go" "$SCRATCH/gx-group-attribution.pickle"
python3 -I "$SCRATCH/gx-group-attribution.py" report "$HOME/.claude/projects" "$HOME/.local/share/gx" "$GX_REPO/ralphloop/metrics/pricing.go" "$SCRATCH/gx-group-attribution.pickle"
```

```python
from collections import Counter, defaultdict
from pathlib import Path
from statistics import mean, median
import json
import os
import pickle
import re
import sys

root, share, prices_path, cache = map(Path, sys.argv[2:])
lo, hi = '2026-11-14', '2026-12-11'
uuid = r'[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}'
command = re.compile(r'<command-name>/?([\w:.-]+)</command-name>')
literal = re.compile(r'^/([\w:.-]+)(?:\s|$)')
builtins = set('clear new model effort fast usage config mcp login context copy exit rename color status cost plugin agents memory resume permissions hooks skills theme terminal-setup stats voice compact help'.split())
groups = dict((s, g) for g, cmds in {
    'Design': 'gx-design gx-start-design',
    'Queue implement': 'gx-implement',
    'Queue verify': 'gx-verify-epic',
    'Code review': 'gx-code-review',
    'Merge': 'gx-merge gx-resolving-merge-conflicts',
    'Evolve': 'gx-evolve',
    'One-off': 'gx-one-off',
    'Investigate': 'gx-investigate',
    'Initiative': 'gx-initiative',
    'Triage': 'gx-triage-follow-ups gx-triage',
    'Queue PR text': 'gx-pr-text',
    'Queue CI fix': 'gx-ci-fix',
    'Scheduled skill': 'newsletter',
}.items() for s in cmds.split())
fields = ('input_tokens', 'cache_creation_input_tokens', 'cache_read_input_tokens', 'output_tokens')
noise = ('<local-command', '<bash-', '[Request interrupted', '<system-reminder>', '<task-notification>', 'Caveat:')
judge = re.compile(r'^(?:<pasted_content[^>]*>\s*)?(?:You are (?:a|the) gx Judge\b|# Judge rules\b|Read the frozen (?:Judge|assignment)\b)', re.I)
ticket_types = {'judge':'Judge','verify':'Queue verify','code-review':'Code review','merge':'Merge',
                'conflict-resolution':'Merge','evolve':'Evolve','prompt':'One-off','trunk-conflict':'One-off','investigate':'Investigate',
                'diagnose':'Investigate','pr-text':'Queue PR text','ci-fix':'Queue CI fix'}

def contents(value):
    if isinstance(value, list):
        return '\n'.join(x.get('text', '') for x in value if x.get('type') == 'text')
    return value or ''

def read_json(path):
    try:
        return json.loads(path.read_bytes())
    except (ValueError, OSError):
        return {}

def opening(text):
    tagged = command.search(text)
    if tagged and text.startswith(('<command-name>', '<command-message>')):
        return str(tagged[1]), 'tag'
    match = literal.match(text)
    if match:
        return str(match[1]), 'literal'
    if judge.match(text):
        return 'judge', 'judge'
    return '', 'text'

def scan():
    all_turns, mains, subs, count = {}, {}, {}, Counter()
    mtime_floor = 1794528000  # Nov 13 UTC, one day before the lower bound.
    excluded = '-' + '-'.join(Path.home().parts[1:]) + '-notes'
    for project in sorted(root.iterdir()):
        if project.is_symlink() or not project.is_dir() or project.name.startswith(excluded):
            continue
        for folder, dirs, names in os.walk(project, followlinks=False):
            dirs[:] = sorted(d for d in dirs if not (Path(folder) / d).is_symlink())
            for name in sorted(names):
                path = Path(folder) / name
                if not name.endswith('.jsonl') or path.is_symlink():
                    continue
                parts = path.relative_to(project).parts
                main = len(parts) == 1 and re.fullmatch(uuid, path.stem)
                child = len(parts) >= 3 and parts[1] == 'subagents' and name.startswith('agent-')
                parent = path.stem if main else parts[0] if child else ''
                if not parent:
                    count['other layout files'] += 1
                    continue
                if main:
                    mains.setdefault(parent, None)
                if path.stat().st_mtime < mtime_floor:
                    continue
                first, entry, cwd = '', '', ''
                original, original_after, lead = None, None, []
                opener, later, usage_started = None, None, False
                retained, record_parents, agent_ids, parent_ids = False, set(), set(), set()
                with path.open('rb') as stream:
                    for line in stream:
                        assistant = b'"assistant"' in line and b'"usage"' in line
                        branch = main and (opener is None or later is None) and b'"user"' in line
                        attrs = not child and (not first or not entry or not cwd)
                        if not (assistant or branch or attrs):
                            continue
                        try:
                            row = json.loads(line)
                        except (ValueError, UnicodeError):
                            count['parse errors'] += 1
                            continue
                        at = row.get('timestamp') or ''
                        typ, message = row.get('type'), row.get('message') or {}
                        first = first or at
                        entry, cwd = entry or row.get('entrypoint', ''), cwd or row.get('cwd', '')
                        if branch and typ == 'user' and not (row.get('isMeta') or row.get('isCompactSummary')
                                or (row.get('origin') or {}).get('kind') in ('task-notification', 'auto-continuation')):
                            body = message.get('content')
                            if isinstance(body, list) and any(x.get('type') == 'tool_result' for x in body):
                                continue
                            prompt = contents(body).lstrip()
                            if not prompt:
                                continue
                            raw = command.search(prompt)
                            if original is None:
                                original = raw[1] if raw else 'typed'
                            cmd, form = opening(prompt)
                            if cmd in builtins:
                                if opener is None:
                                    lead.append(cmd)
                                continue
                            if prompt.startswith(noise):
                                continue
                            if original_after is None:
                                original_after = raw[1] if raw else 'typed'
                            if opener is None:
                                opener = (cmd, form, usage_started)
                            elif later is None and (cmd in groups or cmd == 'judge'):
                                later = cmd
                        if not assistant or typ != 'assistant':
                            continue
                        model = message.get('model') or ''
                        u = message.get('usage')
                        if not u or not model or model.startswith('<'):
                            continue
                        usage_started = True
                        if not lo <= at < hi:
                            continue
                        if child:
                            record_parents.add(row.get('sessionId'))
                            agent_ids.add(row.get('agentId'))
                            parent_ids.add(row.get('parentUuid'))
                        key = message.get('id'), row.get('requestId')
                        if not all(key):
                            count['usage records missing stable ID'] += 1
                            continue
                        count['eligible records'] += 1
                        retained = True
                        tokens = tuple(u.get(f) or 0 for f in fields) + (
                            (u.get('cache_creation') or {}).get('ephemeral_1h_input_tokens') or 0,)
                        previous = all_turns.get(key)
                        source = (parent, child)
                        if previous is None:
                            all_turns[key] = [at, model, tokens, {source}]
                        else:
                            previous[0] = min(previous[0], at)
                            if (tokens[3], sum(tokens), tokens, model) > (
                                    previous[2][3], sum(previous[2]), previous[2], previous[1]):
                                previous[1:3] = model, tokens
                            previous[3].add(source)
                if child and retained:
                    meta = read_json(path.with_suffix('.meta.json'))
                    subs[str(path.relative_to(root))] = (parent, record_parents, agent_ids, any(parent_ids), tuple(sorted(meta)))
                elif main:
                    info = (first, entry, cwd.startswith(str(Path.home()) + '/'), bool(re.search(r'-item-\d+', cwd)),
                            original, original_after, opener, later, tuple(lead))
                    old = mains[parent]
                    if old is None or (first and (not old[0] or first < old[0])):
                        mains[parent] = info
    with cache.open('wb') as output:
        pickle.dump((all_turns, mains, subs, count), output)

def launch_evidence():
    evidence = defaultdict(set)
    for project in sorted((share / 'tickets').iterdir()):
        if project.is_symlink() or not project.is_dir():
            continue
        for path in project.rglob('issues/*.md'):
            if path.is_symlink() or any(p.is_symlink() for p in path.parents if p != share):
                continue
            with path.open(errors='replace') as f:
                if f.readline().strip() != '---':
                    continue
                front = []
                for line in f:
                    if line.strip() == '---':
                        break
                    front.append(line)
            front = ''.join(front)
            ids = re.search(r'^session_ids:\s*(.*(?:\n[ \t]+-[^\n]+)*)', front, re.M)
            if not ids:
                continue
            typ = re.search(r'^type:\s*([\w-]+)', front, re.M)
            group = ticket_types.get(typ[1] if typ else '')
            if not group:
                group = 'One-off' if 'one-offs' in path.parts or 'one-offs-archived' in path.parts else 'Queue implement'
                epic = path.parent.parent / 'ticket.md'
                if epic.is_file() and not epic.is_symlink():
                    with epic.open(errors='replace') as f:
                        if f.readline().strip() == '---':
                            for line in f:
                                if line.strip() == '---':
                                    break
                                if line.strip() == 'kind: map':
                                    group = 'Design'
                                    break
            for sid in re.findall(uuid, ids[0]):
                evidence[sid].add((group, 'ticket'))
    for path in (share / 'sessions').glob('*/meta.json'):
        if path.is_symlink() or path.parent.is_symlink():
            continue
        m = read_json(path)
        sid, group = m.get('conversation_id'), None
        if m.get('launch_design'):
            group = 'Design'
        elif m.get('flow') == 'triage':
            group = 'Triage'
        elif m.get('fix_of'):
            group = 'Investigate'
        elif m.get('initiative'):
            group = 'Initiative'
        if sid and group and m.get('harness') != 'codex':
            evidence[sid].add((group, 'launch metadata'))
    return evidence

def pricing():
    source = prices_path.read_text()
    pattern = r'\{tier: "([^"]+)", version: "([^"]+)", pricing: pricing\{([^}]+)\}(?:, long: &pricing\{([^}]+)\})?\}'
    table = {(tier, version): (tuple(map(float, normal.split(','))),
             tuple(map(float, long.split(','))) if long else None)
             for tier, version, normal, long in re.findall(pattern, source)}
    assert len(table) == 21
    cutoff = int(re.search(r'const longPromptOver = ([\d_]+)', source)[1])
    fallback = Counter()

    def price(model, t):
        m = re.search(r'(fable|mythos|opus|sonnet|haiku)((?:-\d+)*)', model.lower())
        assert m, model
        tier, version = m[1], '-'.join(p for p in m[2].split('-') if 0 < len(p) < 8)
        if (tier, version) not in table:
            fallback[model] += 1
            version = next(v for k, v in table if k == tier)
        norm, long = table[tier, version]
        inp, write, read, out, hour = t
        return sum(n * rate for n, rate in zip((inp, write-hour, hour, read, out),
                   long if long and inp+write+read > cutoff else norm)) / 1e6

    return price, fallback

def bucket(info):
    first, entry, home, queue, raw, raw_after, opener, later, lead = info
    if opener is None:
        return 'No opening'
    cmd, form, after_usage = opener
    if cmd == 'judge':
        return 'Judge'
    if cmd in groups:
        return groups[cmd]
    if entry == 'sdk-cli' or (queue and not cmd):
        return 'Unmarked automation'
    if entry == 'cli' and home and not queue:
        return 'Interactive'
    return 'Unknown launch'

def report():
    with cache.open('rb') as file:
        turns, mains, subs, count = pickle.load(file)
    evidence = launch_evidence()
    price, fallback = pricing()
    totals = defaultdict(lambda: [0, 0, 0, 0, 0, 0.0])
    sums = [0, 0, 0, 0, 0, 0.0]
    used_mains = set()
    unmatched = defaultdict(set)
    subtotals = defaultdict(lambda: [0, 0, 0, 0, 0, 0.0])
    lineage = Counter()
    observed = Counter()
    scales = [('weekly-1', '2026-11-14T12:00', '2026-11-21T12:00'),
              ('weekly-2', '2026-11-21T12:00', '2026-11-28T12:00'),
              ('weekly-3', '2026-11-28T12:00', '2026-12-05T12:00'),
              ('weekly-4', '2026-12-05T12:00', '2026-12-06T19:13'),
              ('A', '2026-11-14', '2026-11-22'), ('M', '2026-11-22', '2026-11-28'),
              ('B', '2026-11-28', '2026-12-08')]
    costs = defaultdict(lambda: defaultdict(float))
    daily = Counter()

    def bump(dest, vals):
        for i, x in enumerate(vals):
            dest[i] += x

    for at, model, t, sources in turns.values():
        cost = price(model, t)
        vals = (1, *t[:4], cost)
        bump(sums, vals)
        daily[at[:10]] += 1
        parents = {sid for sid, child in sources}
        child_copies = {sid for sid, child in sources if child}
        main_copies = {sid for sid, child in sources if not child}
        if child_copies and main_copies:
            lineage['both main and child'] += 1
        if len(parents) != 1:
            group = 'Conflicting lineage'
            unmatched[group].update(parents)
            sid = None
        else:
            sid = next(iter(parents))
            if sid not in mains:
                group = 'Missing parent'
                unmatched[group].add(sid)
            else:
                used_mains.add(sid)
                group = bucket(mains[sid]) if mains[sid] else 'No opening'
        bump(totals[group], vals)
        if child_copies:
            bump(subtotals[group], vals)
        if sid is None or mains.get(sid) is None:
            continue
        first, entry, home, queue, raw, after, opener, later, lead = mains[sid]
        for key, begin, finish in scales:
            if key.startswith('weekly'):
                if not begin <= at < finish:
                    continue
                if raw == 'clear':
                    costs[key, 'old interactive (/clear)'][sid] += cost
                    costs[key, 'from /clear: ' + group][sid] += cost
                if raw == 'gx-design':
                    costs[key, 'old Design (first raw /gx-design)'][sid] += cost
            elif not begin <= first < finish or at >= '2026-12-08':
                continue
            if group in ('Interactive', 'Design'):
                costs[key, 'new ' + group][sid] += cost
    confirmed = Counter()
    matrix = Counter()
    for sid in used_mains:
        info = mains[sid]
        group = bucket(info) if info else 'No opening'
        observed[group] += 1
        if info:
            first, entry, home, queue, raw, after, opener, later, lead = info
            if opener:
                form = opener[1]
                if group in ('Unknown launch','Unmarked automation','Interactive') and opener[0]:
                    form += '-unlisted-command'
                confirmed[group, form] += 1
                for flag in ('clear', 'new'):
                    if flag in lead:
                        confirmed[group, 'leading ' + flag] += 1
                if later and group == 'Interactive':
                    confirmed[group, 'later listed command'] += 1
                if opener[2]:
                    confirmed[group, 'usage before opening'] += 1
            confirmed[group, 'entry ' + (entry if entry in ('cli','sdk-cli') else 'other')] += 1
        labels = {g for g, source in evidence[sid]}
        if len(labels) == 1:
            expected = next(iter(labels))
            matrix[group, expected] += 1
            if expected == group:
                confirmed[group, 'independently confirmed'] += 1
                for source in {s for g, s in evidence[sid]}:
                    confirmed[group, 'confirmed by ' + source] += 1
            else:
                confirmed[group, 'launch discrepancy'] += 1
        elif labels:
            confirmed[group, 'conflicting sources'] += 1
    print('SCAN', dict(count), 'MAIN SESSIONS', len(used_mains), 'TOTAL', sums, 'PRICE FALLBACK', dict(fallback))
    print('DAY COVERAGE', sorted(daily.items()))
    n_linked, n_same, n_mismatch = 0, 0, 0
    sub_meta = Counter()
    sub_root = Counter()
    for path, (parent, ids, agents, has_parent_uuid, keys) in subs.items():
        n_linked += parent in mains
        n_same += parent in ids
        n_mismatch += bool(ids - {None, parent})
        sub_meta[('child agent id', bool(agents - {None}))] += 1
        sub_meta[('parentUuid present', has_parent_uuid)] += 1
        sub_meta['sidecar present'] += bool(keys)
        sub_meta['sidecar toolUseId'] += 'toolUseId' in keys
        sub_meta['sidecar parentAgentId'] += 'parentAgentId' in keys
        sub_meta['nested path'] += len(Path(path).parts) > 4
        sub_root[parent] += 1
    print('CHILDREN', len(subs), 'parent exists', n_linked, 'matching sessionId', n_same,
          'different sessionId', n_mismatch, 'links', dict(sub_meta), 'global duplicates', dict(lineage))
    print('CHILD TOTAL', [sum(v[i] for v in subtotals.values()) for i in range(6)], 'distinct parent roots', len(sub_root))
    print('UNMATCHED ROOT COUNTS', {k: len(v) for k, v in unmatched.items()})
    assert [sum(v[i] for v in totals.values()) for i in range(5)] == sums[:5]
    for g in sorted(totals):
        print('GROUP', g, observed[g], totals[g], 'CHILD', subtotals[g])
        print('FORMS', g, {k: v for (gg, k), v in sorted(confirmed.items()) if gg == g})
    print('EXACT ID CROSS TAB', sorted(matrix.items()))
    print('EXACT ID GRAND', sum(n for (a, b), n in matrix.items() if a == b), sum(matrix.values()))
    for key, _, _ in scales:
        for (scale, name), values in sorted(costs.items()):
            if scale == key:
                print('BASELINE', key, name, len(values), round(mean(values.values()), 4), round(median(values.values()), 4))

if sys.argv[1] == 'scan':
    scan()
else:
    report()

```
