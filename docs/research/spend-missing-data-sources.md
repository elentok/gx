# Missing Claude days: which saved source fills each one

Research for ticket gx:spend-missing-data/02. Measured read-only on one machine's stores on
2026-12-31, with code at db74a5bdb. The window is 6 October to 12 November 2026, by local day. All
paths in code references are repo-relative. No dollar amounts are given here: only counts, shares and
ratios.

## Summary

- **Queue work:** done tickets (`actual_cost`, `session_ids`), on the local day of `done_at`.
- **Design sessions:** conversation records, on the local day of `recorded_at`. Take every record
  that is marked `design` **or** names a map epic (the rule of `designRecord`,
  `migrations/grilling.go`).
- **Design from 6 to 22 October has no saved cost.** The first record with a cost is from 23 October.
  No other source holds it. Those days can show queue work only.
- **No session is named by two sources** in the window: tickets, records and `spend.db` share no
  session id. Epic `ticket.md` totals are rollups and must not be read.
- One possible overlap cannot be seen by id: 1,597 `spend.db` records before 13 November have no
  session (all 1,897 early records together equal about 12% of the November records' dollars).
- No other saved source is better. The ledgers and Claude Code's stats cache are inflated or
  incomplete.

## Sources

| Source | Covers | Day | Numbers inflated? |
| --- | --- | --- | --- |
| Done tickets with a cost | Queue work, 6 Oct to 12 Nov: 2,662 (Oct) and 2,432 (Nov) tickets | `done_at`, local | Oct yes; Nov repaired |
| Conversation records | Design, from 23 Oct: 260 (Oct) and 308 (Nov) records with a cost | `recorded_at`, local | Oct yes; Nov repaired |
| `spend.db` | 1,897 Claude records on 22 Oct and 2 to 12 Nov | `day` column | no (imported with current prices) |

"Repaired" means the recompute and reprice migration steps ran on it (see the map Notes).

Use the **local** day. A count by the UTC text of `done_at` puts 66 window tickets in October that
fall on 1 November local time.

### Tickets

- 48 October tickets have a cost and no session id. 68 October and 11 November tickets have more than
  one session; the others have exactly one.
- 81 October tickets have no `total_tokens`. No November ticket lacks it.
- No window ticket ran on Codex: `agent` is absent or `claude`, and no window session id is in
  `spend.db`.
- From 20 November, ticket stamps match `spend.db` for the same sessions: cost ratio 1.00, token
  ratio 0.98.

### Conversation records

`conversations/conversations.go`: `recorded_at` is the first save, and later saves keep it. Totals
include subagents.

| October 2026 records | Count | What they are |
| --- | --- | --- |
| Marked `design` | 173 | Design |
| Unmarked, epic is a map | 126 | Design (written before the mark, 23 to 26 Oct) |
| Unmarked, epic never in the ticket store | 15 (under 0.3% of October record dollars) | unknown; no grilling rounds, all on 24 Oct |

- The 2 unmarked November records also name a map epic.
- 45 `design` records from 11 to 19 October are backfilled with **zero** totals
  (`saveBackfilledDesign`, `migrations/grilling.go`). Zero there means "not kept", not "no spend".
- 7 October records have no totals.

## The right day

Test: for sessions from 20 November on, whose records `spend.db` holds in full, compare each candidate
day with the days `spend.db` has. ("From 20 November" because many earlier November records have an
empty `root`.)

### Tickets

| Period | Tickets | Dollars on the `done_at` day | Most spend on another day | Session spans over 1 day |
| --- | --- | --- | --- | --- |
| 20 to 30 Nov | 1,563 | 99.3% | 0.1% | 0.3% |
| December | 5,877 | 99.1% | 0.4% | 0.7% |

- `claimed_at` is about as good (99.3% and 99.4%).
- In the window, `claimed_at` and `done_at` fall on different days for 0.6% of October and 0.7% of
  November tickets. None took over 24 hours.
- A second check for October, where `spend.db` has nothing: the day shares of `budget-ledger.json`
  and of tickets by `done_at` overlap 97% (7 to 31 Oct). For 1 to 12 November they overlap 88%.

### Design records

1,152 records from 20 November to 30 December. 5.8% of sessions (6.7% of dollars) span more than one
day.

| Candidate day | Records that have it | Dollars on the right day | Most spend on another day |
| --- | --- | --- | --- |
| `recorded_at` | 1,152 | 96.8% | 3.4% |
| first grilling `at` | 830 | 96.0% | 4.5% |
| last grilling `at` | 830 | 95.6% | 3.0% |
| split over grilling rounds | 830 | 98.2% | 3.1% |
| split over grilling rounds, else `recorded_at` | 1,152 | **98.6%** | 2.3% |
| split over prompts in `~/.claude/history.jsonl` | 1,134 | 98.5% | 2.0% |
| the Design epic's `created_at` | 1,150 | 58.4% | 37.7% |
| its first child ticket | 1,140 | 57.6% | 39.2% |
| first git add of the epic in the ticket store | 1,150 | 58.4% | 37.7% |

- Ticket dates and git history date the epic, not the conversation. Do not use them.
- `recorded_at` was never later than the first day with spend (0 of 1,193 records recorded from 20
  November on). In the window, no grilling round is earlier than the record's `recorded_at` day. So
  no case of a late `recorded_at` was found, though the code allows one.
- Recommended: `recorded_at` alone. One record stays one row. Splitting over grilling rounds gains
  under 2 points.
- **No record lacks a day.** What lacks a second sign of the day: 61 costed October records have no
  grilling round (about 17% of October record dollars). In November, 41 records have neither grilling
  nor prompts (about 2% of November record dollars).
- `history.jsonl` starts on 5 November, so it cannot help October.
- Grilling shows more than one day for 8 October records (3.9% of October record dollars) and 8
  November records (2.9%).

## Double counting

Every case was counted over the window.

| Overlap | Found |
| --- | --- |
| A ticket session that is also a conversation record | 0 (5,132 sessions, 622 records) |
| One session on two tickets | 0 |
| One session id listed twice in one ticket | 4 tickets, all on 6 Oct |
| Map epic cost repeating its conversations | 0: none of 378 maps has `actual_cost`; 78 maps have window records, and their child tickets have no cost in the window |
| Other epic `ticket.md` cost repeating its tickets | **110 of 110** equal their ticket sum |
| Ticket session already in `spend.db` | 0 |
| Conversation record id already in `spend.db` | 0 |
| Grilling message id in two records (a forked chat) | 0 of 1,409 |
| Two records with equal ticket, cost and tokens | 0 |
| `spend.db` records before 13 Nov with a `root` | 300, from 9 sessions that are neither a ticket's nor a record's |
| `spend.db` records before 13 Nov with an empty `root` | 1,597: **cannot be matched** |

Rules for the fill:

1. Read `ticket.md` only for the epic's kind. Never add its `actual_cost` or `impl_step_stats`.
2. Add one session once, also when a ticket lists it twice. Whether those 4 stamps already summed it
   twice is not known.
3. For each session id, sum the `spend.db` Claude records with `root` = id. None: add the whole stamp.
   Some: add the stamp minus that sum, never below zero, and treat a gap of about 2% as equal. No
   window session is in this state today. For a ticket with several sessions, compare the sum over all
   of them.
4. For the empty-`root` records: subtract their dollars from the fill of the same day and group
   (Design from the records; Investigate from investigate tickets), never below zero. This may take
   away a little too much, because some may belong to unrecorded sessions. They reach 29% to 37% of
   the Design record dollars on their worst days (6 and 8 Nov).
5. Never add a ledger or the stats cache on top of tickets and records: they hold the same work.
6. A record that ran on past 12 November would repeat `spend.db` records that may have no `root`. One
   November record shows work after 12 November; its cost is negligible.

Forks do not inflate the records: from 20 November, record cost over `spend.db` cost is 0.996.

## Record fields

Columns of `spend.db` (`spendstore/store.go`).

| Column | Ticket | Conversation record | `spend.db` before 13 Nov |
| --- | --- | --- | --- |
| `id` | make one, stable (session and ticket) | make one (conversation id) | has it |
| `harness` | Claude | `harness` | has it |
| `day` | `done_at`, local | `recorded_at`, local | has it |
| `at` | `done_at`, or NULL | `recorded_at`, or NULL | has it |
| `root` | the session id; split unknown with several | `id` | 300 of 1,897 |
| `project` | the store folder | prefix of `ticket` | as stored, often empty |
| `grp` | from ticket `type` and epic (`attributeTickets`, `rootgroup.LaunchGroup`) | Design | has it |
| `step` | Slice step from type and fork parent (`epicstats.PartOf`, `StepKey`) | Claim check and Spec grilling unknown | as stored |
| `model` | only November tickets with `model_costs`: 663, from 9 Nov, which add up to `actual_cost` | unknown | has it where known |
| `input`, `output`, `cache_read`, `cache_write` | **unknown**: only `total_tokens` (none on 81 October tickets) | **unknown**: only `total_tokens` | has them |
| `dollars` | `actual_cost` | `totals.cost` | has it |
| `prompt`, `subagent`, `cwd` | unknown (`cwd` is Codex only) | unknown (`dir` is the folder) | as stored |

- A token split can only be estimated. From 20 November, `spend.db` shows cache read at 90% to 95% of
  tokens, cache write 4% to 10%, output under 1% and input near 0% (Design, Queue implement, Queue
  verify, Code review). An estimate is not a known value.
- With `at` NULL the day shows as "partial" (`spendcollect/coverage.go`). With `at` set it would not,
  so choose on purpose.
- `attributeTickets` and today's `spend.db` differ for a few types: `diagnose` tickets are stored as
  Investigate, from the launch opening, which is gone for the window.
- `spend.db` often has an empty `project` for Claude records, so filled rows with a project will look
  different from later days. Filed as gx:follow-ups/3253.

## Other sources

| Source | What it has | Verdict |
| --- | --- | --- |
| `token-ledger.json` | day, project, group, tokens and dollars; Claude from 5 Nov | **Inflated**: 3.8 times tickets plus records on 5 to 12 Nov, 3.5 times `spend.db` on 20 to 30 Nov. Has Triage and One-off, which are otherwise lost, but not usable as is |
| `budget-ledger.json` | dollars per day, project and epic; queue iterations; from 7 Oct | Same level as tickets in October (0.93 times, so also inflated); **3.8 times** the repaired tickets on 1 to 12 Nov. No Design, no session ids for old days (`seen` is kept 48 hours, `server/budget/ledger.go`). Good only as a day check |
| `~/.claude/stats-cache.json` | Claude Code's daily tokens by model, all projects, from 9 Oct | No dollars. **About 2 times** `spend.db` tokens on 13 to 25 Nov. 12 October days are missing, and 9 to 26 Oct hold only 1% to 26% of the ticket and record tokens. Not usable |
| `claude-usage.json` | 193,184 responses, 22 Oct to 13 Dec | Its ids before 13 Nov are all in `spend.db`. Adds nothing |
| `~/.claude/history.jsonl` | prompt times per session, from 5 Nov | No cost. A day helper only |
| Claude transcripts older than 13 Nov | a few files (22 Oct, 2 and 3 Nov) | Their 300 traced records are in `spend.db` already |
| `session-env`, `file-history` | per session | No window conversation record has an entry |
| `budget-log.jsonl` | budget alerts with a running total | Not a per-day or per-session record |
| `runs.json`, `~/.local/state/gx/logs`, `server.log*` | current runs; build and LSP logs; recent server logs | No window spend (`runs.json` is empty; the server logs were only checked for their dates) |

Provider terms: not checked. Every source is a file already on the machine, and no new way of getting
data from a tool is proposed.

## What stays unknown

- Design spend from 6 to 22 October.
- The token split of every ticket and record, and the model of most of them.
- Which sessions the 1,597 empty-`root` records before 13 November belong to.
- Whether the 15 October records with no epic were Design work.
- Whether the 4 tickets that list a session twice counted its cost twice.
- Triage, One-off, Chat and Other work before 13 November: not part of this question, and tickets and
  Design records do not hold it (one-off tickets aside).

## Probe commands

`D` is an empty scratch folder. Save each script below there under its name. All reads are read-only.

```sh
D=<scratch folder>
python3 -I -c "import sys,runpy; sys.path.insert(0,'$D'); runpy.run_path('$D/<script>.py')"
```

Run `overlap`, `pre13`, `maps`, `maps2`, `days`, `more`, `ledgers`, `last` and `usage`.

`load.py`

```python
import collections, datetime, json, os, re, sqlite3

HOME = os.path.expanduser('~')
STORE = HOME + '/.local/share/gx/tickets'
CONV = HOME + '/.local/share/gx/conversations'
DB = HOME + '/.local/state/gx/spend.db'
LO, HI = '2026-10-06', '2026-11-12'
UUID = re.compile(r'[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}')


def when(s):
    s = s.strip().strip('"\'')
    s = re.sub(r'(\.\d{6})\d+', r'\1', s).replace('Z', '+00:00')
    return datetime.datetime.fromisoformat(s).astimezone()


def day(d):
    return d.date().isoformat() if d else None


def scalar(fm, k):
    x = re.search(r'^%s: *(.+)$' % k, fm, re.M)
    return x[1].strip().strip('"\'') if x else None


def block(fm, k):
    x = re.search(r'^%s:(.*(?:\n[ \t]+.*)*)' % k, fm, re.M)
    return x[1] if x else ''


class Ticket:
    def __init__(self, path, fm):
        rel = os.path.relpath(path, STORE).split(os.sep)
        self.path, self.project = path, rel[0]
        self.archived = '.archive' in rel
        rest = [p for p in rel[1:] if p != '.archive']
        self.epic = rest[0] if rest else ''
        self.is_epic = rel[-1] == 'ticket.md'
        for k in ('type', 'status', 'kind', 'agent', 'original_address', 'id', 'parent'):
            setattr(self, k, scalar(fm, k))
        for k in ('done_at', 'completed_at', 'claimed_at', 'created_at', 'cancelled_at', 'iteration_finished_at', 'queued_at', 'merged_at', 'evolved_at'):
            v = scalar(fm, k)
            setattr(self, k, when(v) if v else None)
        c, t = scalar(fm, 'actual_cost'), scalar(fm, 'total_tokens')
        self.cost = float(c) if c else None
        self.tokens = int(t) if t else None
        self.sessions = UUID.findall(block(fm, 'session_ids'))
        self.models = dict((m, float(v)) for m, v in re.findall(r'^\s+(\S+): ([\d.e+-]+)$', block(fm, 'model_costs'), re.M))
        self.end = self.done_at or self.completed_at or self.cancelled_at or self.iteration_finished_at or self.claimed_at


def tickets():
    out = []
    for d, ds, fs in os.walk(STORE):
        if '.git' in ds:
            ds.remove('.git')
        for f in fs:
            if not f.endswith('.md'):
                continue
            p = os.path.join(d, f)
            t = open(p, errors='replace').read()
            if t.startswith('---'):
                out.append(Ticket(p, t[3:].split('\n---', 1)[0]))
    return out


def convs():
    out = []
    for f in os.listdir(CONV):
        if f.endswith('.json'):
            r = json.load(open(os.path.join(CONV, f)))
            r['at'] = when(r['recorded_at'])
            tot = r.get('totals') or {}
            r['cost'], r['tokens'] = tot.get('cost') or 0, tot.get('total_tokens') or 0
            out.append(r)
    return out


def db():
    return sqlite3.connect('file:%s?immutable=1' % DB, uri=True)


def roots(con):
    out, meta = collections.defaultdict(dict), {}
    q = "select root, harness, grp, project, day, sum(dollars), sum(input+output+cache_read+cache_write), count(*) from record where root<>'' group by root, harness, grp, project, day"
    for r, h, g, p, d, usd, tok, n in con.execute(q):
        a = out[r].setdefault(d, [0.0, 0, 0])
        a[0] += usd
        a[1] += tok
        a[2] += n
        meta[r] = (h, g, p)
    return out, meta


def inwin(d):
    return d is not None and LO <= d <= HI


def mon(d):
    return 'oct' if d < '2026-11-01' else 'nov'
```

`overlap.py`

```python
import collections, os
from load import *

ts, cs = tickets(), convs()
R, M = roots(db())
C = collections.Counter
tk = [t for t in ts if not t.is_epic and t.cost is not None and inwin(day(t.end))]
cw = [r for r in cs if inwin(day(r['at']))]
for m in ('oct', 'nov'):
    a = [t for t in tk if mon(day(t.end)) == m]
    print(m, 'n', len(a), 'no session', sum(not t.sessions for t in a), 'no tokens', sum(t.tokens is None for t in a),
          'models', sum(bool(t.models) for t in a), 'sessions/ticket', sorted(C(len(t.sessions) for t in a).items()))
    print(' harness', C(t.agent for t in a), 'types', C(t.type for t in a).most_common())
by = collections.defaultdict(list)
for t in ts:
    if not t.is_epic:
        for s in set(t.sessions):
            by[s].append(t)
win = {s for t in tk for s in t.sessions}
print('window sessions', len(win), 'shared by >1 ticket', sum(len(by[s]) > 1 for s in win))
print('dup id inside one ticket', sum(len(t.sessions) != len(set(t.sessions)) for t in tk))
cid = {r['id'] for r in cs}
print('ticket sessions also a conversation record', len(win & cid), 'records', len(cw))
for label, ids in (('ticket sessions', win), ('conv records', {r['id'] for r in cw})):
    print(label, 'n', len(ids), 'in spend.db', sum(s in R for s in ids))
con = db()
print('pre-13 by empty root', con.execute("select root='', count(*) from record where harness='claude' and day<='2026-11-12' group by 1").fetchall())
print('empty root by month', con.execute("select substr(day,1,7), count(*) from record where harness='claude' and root='' group by 1").fetchall())
```

`pre13.py`

```python
import collections, glob, json, os
from load import *

ts, cs = tickets(), convs()
C = collections.Counter
con = db()
rows = con.execute("select id, root, day, grp, project<>'', dollars from record where harness='claude' and day<='2026-11-12'").fetchall()
print('n', len(rows), 'with root', sum(bool(r[1]) for r in rows), 'groups', C((r[3], bool(r[1])) for r in rows))
tsess = {s for t in ts if not t.is_epic for s in t.sessions}
cid = {r['id'] for r in cs}
want = {r[0] for r in rows}
found = collections.defaultdict(set)
for p in glob.glob(HOME + '/.claude/projects/**/*.jsonl', recursive=True):
    parts = p.split('/.claude/projects/')[1].split('/')
    sess = parts[1].removesuffix('.jsonl')
    with open(p, errors='replace') as fh:
        for line in fh:
            if '"requestId"' not in line or ('2026-10-' not in line and '2026-11-0' not in line and '2026-11-1' not in line):
                continue
            d = json.loads(line)
            k = '%s/%s' % (d.get('requestId'), (d.get('message') or {}).get('id'))
            if k in want:
                found[k].add(sess)
print('records traced to a surviving transcript', len(found), 'of', len(want))
kind, sessions = C(), C()
for r in rows:
    s = found.get(r[0]) or ({r[1]} if r[1] else set())
    k = 'ticket' if s & tsess else 'conv' if s & cid else 'neither' if s else 'untraced'
    kind[k] += 1
    for x in s:
        sessions[k, x] += 1
print(kind, 'sessions', C(k for k, _ in sessions))
```

`maps.py`

```python
import collections, os
from load import *

ts, cs = tickets(), convs()
C = collections.Counter
kids = collections.defaultdict(list)
for t in ts:
    if not t.is_epic:
        kids[os.path.dirname(os.path.dirname(t.path))].append(t)
epics = [t for t in ts if t.is_epic]
ismap = {(e.project, e.epic) for e in epics if e.kind == 'map'}


def target(r):
    p, _, rest = r.get('ticket', '').partition(':')
    e, _, num = rest.partition('/')
    return p, e, num


byepic = collections.defaultdict(list)
for r in cs:
    if r.get('kind') != 'session':
        byepic[target(r)[:2]].append(r)
for kind in ('map', 'other'):
    for m in ('oct', 'nov'):
        es = [e for e in epics if (e.kind == 'map') == (kind == 'map') and e.cost and e.end and inwin(day(e.end)) and mon(day(e.end)) == m]
        sc = C()
        for e in es:
            tsum = sum(t.cost or 0 for t in kids[os.path.dirname(e.path)])
            csum = sum(r['cost'] for r in byepic[e.project, e.epic])
            near = lambda a: abs(a - e.cost) <= 0.02 * e.cost + .01
            sc['tickets' if near(tsum) else 'convs' if near(csum) else 'tickets+convs' if near(tsum + csum) else 'other'] += 1
        print(kind, m, 'n', len(es), dict(sc))
for m in ('oct', 'nov'):
    w = [r for r in cs if inwin(day(r['at'])) and mon(day(r['at'])) == m]
    print(m, 'records', len(w), 'with cost', sum(r['cost'] > 0 for r in w), 'no totals', sum(not r.get('totals') for r in w))
    for design in (True, False):
        g = [r for r in w if bool(r.get('design')) == design]
        sh, usd = C(), C()
        for r in g:
            p, e, num = target(r)
            ep = [x for x in epics if x.project == p and x.epic == e]
            k = ('map' if (p, e) in ismap else 'no-epic' if not ep else 'non-map', 'grill' if r.get('grilling') else 'nogrill')
            sh[k] += 1
            usd[k] += r['cost']
        total = sum(r['cost'] for r in w)
        print(' design' if design else ' unmarked', len(g), {k: (sh[k], '%.1f%%' % (100 * v / total)) for k, v in usd.items()})
```

`maps2.py`

```python
import collections, os
from load import *

ts, cs = tickets(), convs()
C = collections.Counter
maps = [t for t in ts if t.is_epic and t.kind == 'map']
kids = collections.defaultdict(list)
for t in ts:
    if not t.is_epic:
        kids[os.path.dirname(os.path.dirname(t.path))].append(t)
print('maps', len(maps), 'with actual_cost', sum(bool(e.cost) for e in maps))
with_records = [e for e in maps if any(r.get('ticket', '').split('/')[0] == e.project + ':' + e.epic and inwin(day(r['at'])) for r in cs)]
print('maps with window records', len(with_records))
print('their children with cost in window', sum(bool(t.cost) and inwin(day(t.end)) for e in with_records for t in kids[os.path.dirname(e.path)]))
print('unmarked by day', sorted(C(day(r['at']) for r in cs if inwin(day(r['at'])) and not r.get('design')).items()))
print('design by day', sorted(C(day(r['at']) for r in cs if inwin(day(r['at'])) and r.get('design')).items()))
w = [r for r in cs if inwin(day(r['at']))]
g = C()
for r in w:
    for i in {i['message_id'] for i in r.get('grilling') or []}:
        g[i] += 1
print('window records', len(w), 'grilling ids in >1 record', sum(v > 1 for v in g.values()), 'of', len(g))
same = C((r['ticket'], r['cost'], r['tokens']) for r in w if r['cost'])
print('same ticket+cost+tokens repeats', sum(v - 1 for v in same.values() if v > 1))
```

`days.py`

```python
import collections, json, os, subprocess
from load import *

ts, cs = tickets(), convs()
R, M = roots(db())
C = collections.Counter
CUT = '2026-11-20'


def pct(a, b):
    return '%.1f%%' % (100 * a / b) if b else '-'


def days_of(ids):
    out = C()
    for s in ids:
        for d, a in R.get(s, {}).items():
            out[d] += a[0]
    return out


for label, lo, hi in (('20-30 Nov', CUT, '2026-11-30'), ('Dec', '2026-12-01', '2026-12-30')):
    n = multi = cross = wrong = none_on = 0
    tot = C()
    for t in ts:
        if t.is_epic or not t.cost or not t.done_at or not (lo <= day(t.done_at) <= hi):
            continue
        if not t.sessions or not all(s in R for s in t.sessions) or min(min(R[s]) for s in t.sessions) < CUT:
            continue
        d = days_of(t.sessions)
        usd = sum(d.values())
        if not usd:
            continue
        n += 1
        multi += len(d) > 1
        cross += bool(t.claimed_at) and day(t.claimed_at) != day(t.done_at)
        wrong += max(d, key=d.get) != day(t.done_at)
        none_on += day(t.done_at) not in d
        tot['usd'] += usd
        tot['done'] += d.get(day(t.done_at), 0)
        if t.claimed_at:
            tot['claimed'] += d.get(day(t.claimed_at), 0)
    print(label, 'n', n, 'span>1', pct(multi, n), 'claimed!=done', pct(cross, n), 'majority wrong', pct(wrong, n),
          'none on done day', pct(none_on, n), '$ done', pct(tot['done'], tot['usd']), '$ claimed', pct(tot['claimed'], tot['usd']))
for m in ('oct', 'nov'):
    a = [t for t in ts if not t.is_epic and t.cost and inwin(day(t.end)) and mon(day(t.end)) == m]
    x = [t for t in a if t.claimed_at and t.done_at and day(t.claimed_at) != day(t.done_at)]
    far = [t for t in a if t.claimed_at and t.done_at and (t.done_at - t.claimed_at).total_seconds() > 86400]
    print(m, 'claimed!=done', pct(len(x), len(a)), '$', pct(sum(t.cost for t in x), sum(t.cost for t in a)), 'over 24h', len(far))

log = subprocess.run(['git', '-C', STORE, 'log', '--diff-filter=A', '--name-only', '--format=@%aI'], capture_output=True, text=True, env={**os.environ, 'GIT_OPTIONAL_LOCKS': '0'}).stdout
gitfirst, cur = {}, None
for line in log.splitlines():
    if line.startswith('@'):
        cur = day(when(line[1:]))
    elif line:
        p = line.replace('/.archive/', '/').split('/')
        if len(p) > 2:
            k = (p[0], p[1])
            gitfirst[k] = min(cur, gitfirst.get(k, cur))
epics = {(t.project, t.epic): t for t in ts if t.is_epic}
kidcreated = collections.defaultdict(list)
for t in ts:
    if not t.is_epic and t.created_at:
        kidcreated[t.project, t.epic].append(day(t.created_at))
hist = collections.defaultdict(C)
first_hist = None
for line in open(HOME + '/.claude/history.jsonl', errors='replace'):
    h = json.loads(line)
    d = datetime.datetime.fromtimestamp(h['timestamp'] / 1000).date().isoformat()
    first_hist = min(first_hist or d, d)
    if h.get('sessionId'):
        hist[h['sessionId']][d] += 1


def cands(r):
    p, _, rest = r['ticket'].partition(':')
    k = (p, rest.split('/')[0])
    g = C(day(when(i['at'])) for i in r.get('grilling') or [])
    c = {'recorded_at': day(r['at'])}
    if g:
        c['first grilling'], c['last grilling'] = min(g), max(g)
        c['spread grilling'] = g
    if hist.get(r['id']):
        c['first prompt'], c['last prompt'] = min(hist[r['id']]), max(hist[r['id']])
        c['spread prompts'] = hist[r['id']]
    if k in epics and epics[k].created_at:
        c['epic created_at'] = day(epics[k].created_at)
    if kidcreated.get(k):
        c['first child ticket'] = min(kidcreated[k])
    if k in gitfirst:
        c['git first add'] = gitfirst[k]
    c['grilling else recorded_at'] = g or C({day(r['at']): 1})
    c['prompts else grilling else recorded_at'] = hist.get(r['id']) or g or C({day(r['at']): 1})
    return c


w = [r for r in cs if r.get('design') and r['cost'] and CUT <= day(r['at']) <= '2026-12-30' and r['id'] in R and min(R[r['id']]) >= CUT]
usd_of = lambda r: sum(a[0] for a in R[r['id']].values())
tot = sum(usd_of(r) for r in w)
multi = [r for r in w if len(R[r['id']]) > 1]
print('design n', len(w), 'multi', pct(len(multi), len(w)), '$', pct(sum(usd_of(r) for r in multi), tot))
print('conv$/db$ %.3f' % (sum(r['cost'] for r in w) / tot))
stat = collections.defaultdict(C)
for r in w:
    d = {k: a[0] for k, a in R[r['id']].items()}
    usd = sum(d.values())
    for name, c in cands(r).items():
        s = stat[name]
        s['n'] += 1
        s['usd'] += usd
        if isinstance(c, str):
            s['hit'] += d.get(c, 0)
            s['wrong'] += max(d, key=d.get) != c
        else:
            z = sum(c.values())
            s['hit'] += sum(min(usd * v / z, d.get(k, 0)) for k, v in c.items())
            s['wrong'] += max(d, key=d.get) != max(c, key=c.get)
for name, s in stat.items():
    print(name, 'n', s['n'], 'right day', pct(s['hit'], s['usd']), 'majority wrong', pct(s['wrong'], s['n']))
for m in ('oct', 'nov'):
    w = [r for r in cs if inwin(day(r['at'])) and mon(day(r['at'])) == m and r['cost']]
    tot = sum(r['cost'] for r in w)
    print(m, 'records with cost', len(w), 'history starts', first_hist)
    for name, test in (('grilling', lambda r: bool(r.get('grilling'))), ('prompts', lambda r: r['id'] in hist),
                       ('session-env', lambda r: os.path.exists(HOME + '/.claude/session-env/' + r['id'])),
                       ('file-history', lambda r: os.path.exists(HOME + '/.claude/file-history/' + r['id']))):
        h = [r for r in w if test(r)]
        print(' has', name, len(h), '$', pct(sum(r['cost'] for r in h), tot))
    g = [r for r in w if r.get('grilling')]
    print(' grilling before recorded day', sum(min(cands(r)['spread grilling']) < day(r['at']) for r in g))
    mg = [r for r in g if len(cands(r)['spread grilling']) > 1]
    print(' grilling spans >1 day', len(mg), '$', pct(sum(r['cost'] for r in mg), tot))
    for label, x in (('neither', [r for r in w if not r.get('grilling') and r['id'] not in hist]), ('no grilling', [r for r in w if not r.get('grilling')])):
        print(' ', label, len(x), pct(sum(r['cost'] for r in x), tot))
    later = [r for r in cs if inwin(day(r['at'])) and mon(day(r['at'])) == m and (any(d > HI for d in hist.get(r['id'], {})) or any(day(when(i['at'])) > HI for i in r.get('grilling') or []))]
    print(' work after 12 Nov', len(later), sum(r['cost'] > 0 for r in later))
```

`more.py`

```python
import collections, json
from load import *

ts, cs = tickets(), convs()
con = db()
R, M = roots(con)
C = collections.Counter
print('first costed record', min(day(r['at']) for r in cs if r['cost']),
      'backfilled design before it', sum(r.get('design', False) and day(r['at']) < '2026-10-23' for r in cs))
late = [r for r in cs if r['id'] in R and r['cost'] and day(r['at']) >= '2026-11-20' and min(R[r['id']]) >= '2026-11-20']
print('recorded after first spend day', sum(min(R[r['id']]) < day(r['at']) for r in late), 'of', len(late))
sc = json.load(open(HOME + '/.claude/stats-cache.json'))
st = {e['date']: sum(e['tokensByModel'].values()) for e in sc['dailyModelTokens']}
dbt = dict(con.execute("select day, sum(input+output+cache_read+cache_write) from record where harness='claude' group by day"))
tk, cv = C(), C()
for t in ts:
    if not t.is_epic and t.tokens and t.end:
        tk[day(t.end)] += t.tokens
for r in cs:
    cv[day(r['at'])] += r['tokens']
print('missing October days', [d for d in ('2026-10-%02d' % i for i in range(6, 32)) if d not in st])
for d in sorted(st):
    print(d, 'cache/db %s' % ('%.2f' % (st[d] / dbt[d]) if dbt.get(d) else '-'), 'cache/(tickets+conv) %s' % ('%.2f' % (st[d] / (tk[d] + cv[d])) if tk[d] + cv[d] else '-'))
for g, *v in con.execute("select grp, sum(input), sum(output), sum(cache_read), sum(cache_write) from record where harness='claude' and day>='2026-11-20' and grp in ('Design','Queue implement','Queue verify','Code review') group by grp"):
    print(g, ['%.2f%%' % (100 * a / sum(v)) for a in v])
a = [t for t in ts if not t.is_epic and t.cost and inwin(day(t.end)) and t.models]
print('model_costs tickets', len(a), 'sum/cost', round(sum(sum(t.models.values()) for t in a) / sum(t.cost for t in a), 3), 'from', min(day(t.end) for t in a))
b = [t for t in ts if not t.is_epic and t.cost and day(t.end) and day(t.end) >= '2026-11-20' and t.sessions and all(s in R for s in t.sessions)]
print('tickets/db tokens', round(sum(t.tokens or 0 for t in b) / sum(x[1] for t in b for s in t.sessions for x in R[s].values()), 3),
      'cost', round(sum(t.cost for t in b) / sum(x[0] for t in b for s in t.sessions for x in R[s].values()), 3))
print('group by ticket type', C((t.type, M[t.sessions[0]][1]) for t in b).most_common(12))
for t in ts:
    if not t.is_epic and t.cost and inwin(day(t.end)) and len(t.sessions) != len(set(t.sessions)):
        print('dup session in ticket', day(t.end), t.type)
tp = [t for t in ts if not t.is_epic and t.sessions and t.sessions[0] in M and day(t.end) and day(t.end) >= '2026-11-20']
print('tickets with empty db project', sum(not M[t.sessions[0]][2] for t in tp), 'of', len(tp))
```

`ledgers.py`

```python
import collections, json
from load import *

ts, cs = tickets(), convs()
con = db()
C = collections.Counter
B = json.load(open(HOME + '/.local/state/gx/budget-ledger.json'))
L = json.load(open(HOME + '/.local/state/gx/token-ledger.json'))
tk, cv, tkroot = C(), C(), C()
for t in ts:
    if not t.is_epic and t.cost and t.end:
        tk[day(t.end)] += t.cost
        tkroot[day(t.end), t.project + ':' + t.epic] += t.cost
for r in cs:
    cv[day(r['at'])] += r['cost']
queue = dict(con.execute("select day, sum(dollars) from record where harness='claude' and grp not in ('Design','Chat','Other','One-off') group by day"))
alld = dict(con.execute("select day, sum(dollars) from record where harness='claude' group by day"))


def overlap(a, b, days):
    za, zb = sum(a.get(d, 0) for d in days), sum(b.get(d, 0) for d in days)
    return sum(min(a.get(d, 0) / za, b.get(d, 0) / zb) for d in days)


for label, lo, hi in (('7-31 Oct', '2026-10-07', '2026-10-31'), ('1-12 Nov', '2026-11-01', HI), ('20-30 Nov', '2026-11-20', '2026-11-30'), ('Dec', '2026-12-01', '2026-12-30')):
    ds = [d for d in sorted(set(B['days']) | set(tk)) if lo <= d <= hi]
    b, t = sum(B['days'].get(d, 0) for d in ds), sum(tk[d] for d in ds)
    print(label, 'budget/tickets %.2f' % (b / t), 'day overlap %.2f' % overlap(B['days'], tk, ds))
lk = collections.defaultdict(C)
for r in L['rows']:
    if r['harness'] == 'claude':
        lk[r['day']][r['group']] += r['dollars']
for label, lo, hi in (('5-12 Nov', '2026-11-05', HI), ('20-30 Nov', '2026-11-20', '2026-11-30'), ('Dec', '2026-12-01', '2026-12-30')):
    ds = [d for d in sorted(lk) if lo <= d <= hi]
    total = sum(sum(lk[d].values()) for d in ds)
    print(label, 'ledger/(tickets+conv) %.2f' % (total / sum(tk[d] + cv[d] for d in ds)),
          'ledger/db %s' % ('%.2f' % (total / sum(alld.get(d, 0) for d in ds)) if lo >= '2026-11-13' else '-'))
```

`last.py`

```python
import collections
from load import *

ts, cs = tickets(), convs()
C = collections.Counter
pre = collections.defaultdict(C)
for d, g, usd in db().execute("select day, grp, sum(dollars) from record where harness='claude' and day<='2026-11-12' group by day, grp"):
    pre[d][g] += usd
conv, tk = C(), C()
for r in cs:
    conv[day(r['at'])] += r['cost']
for t in ts:
    if not t.is_epic and t.cost:
        tk[day(t.end)] += t.cost
for d in sorted(pre):
    print(d, {g: '%.0f%% of day records' % (100 * v / conv[d]) if conv[d] else 'no records' for g, v in pre[d].items()})
tot = sum(sum(v.values()) for v in pre.values())
print('pre rows / Nov records %.1f%%' % (100 * tot / sum(v for d, v in conv.items() if '2026-11-01' <= d <= HI)))
```

`usage.py`

```python
import collections, json, os, sqlite3

S = os.path.expanduser('~/.local/state/gx')
d = json.load(open(S + '/claude-usage.json'))
db = sqlite3.connect('file:%s?immutable=1' % (S + '/spend.db'), uri=True)
ids = {r[0] for r in db.execute("select id from record where harness='claude'")}
by = collections.defaultdict(lambda: [0, 0])
for k, r in d['responses'].items():
    a = by[r['day']]
    a[0] += 1
    a[1] += k.replace('|', '/') in ids
print(len(d['responses']), min(by), max(by))
for k in sorted(by):
    if k < '2026-11-13':
        print(k, by[k][0], 'in db', by[k][1])
```

The shares of empty `project` came from:

```sql
select harness, substr(day,1,7), avg(project=''), count(*) from record group by 1,2;
```
