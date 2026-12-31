# How to correct October 2026 saved costs and tokens

Research for map ticket `gx:spend-missing-data/01`. Measured on 2026-12-31, read-only, at
commit `db74a5bdb`. Question: what turns an October saved ticket or Design cost, and its
token count, into a value close to the real one?

## Answer

October **can** be corrected, but not with November's single rate. October work ran on two
models with very different errors. November has no Opus tickets to learn from.

For each ticket or Design record, let `C` be the saved cost, `T` the saved tokens **in
millions**, and `r = C / T` (saved dollars per million tokens).

Sonnet class, `r < 0.9` (fitted on November):

```
cost          = 0.2572 * C^0.3532  * T^0.3706
tokens (M)    = 0.4454 * T^1.3526  * C^-0.5195
```

Opus class, `r >= 1.8` (from transcripts, not from tickets):

```
cost   = C / 9.5
tokens = T / 1.9
```

Mixed, `0.9 <= r < 1.8` (an assumption, not tested):

```
s      = (r - 0.9) / 0.9
cost   = s * C / 9.5  +  (1 - s) * sonnet_cost
tokens = s * T / 1.9  +  (1 - s) * sonnet_tokens
```

Tickets with a cost and no `total_tokens` (all from 6 October): `cost = C / 4.04`, and leave
the tokens empty.

Over all October tickets with tokens, this divides cost by 6.3 and tokens by 2.1.
November's single pooled rate (4.53) would leave the month 39% higher than this rule.

## Error

Sonnet class, on November tickets held out from the fit (three splits, 1,920 to 2,432 test
tickets; a day counts when it has 50 tickets or more):

| | per ticket, median | per ticket, p90 | per day, median | per day, worst |
|---|---|---|---|---|
| Cost | 8-9% | 24-29% | 2-6% | 10-18% |
| Tokens | 7-10% | 20-34% | 5-7% | 11-24% |

Opus class, on whole transcript sessions (not tickets):

| Sessions | cost, median | cost, p90 | cost, total | tokens, median | tokens, p90 | tokens, total |
|---|---|---|---|---|---|---|
| 7 from 22 October | 3% | 35% | -3% | 7% | 30% | -6% |
| 36 from December, same `r` range | 11% | 55% | +24% | 15% | 64% | +21% |

A plus sign means the filled value is too high.

- **Opus days** cannot be measured. A day sums many tickets, so its error tends towards the
  total columns: from about right to about a quarter too high.
- **The October month** moves +10% with an Opus factor of 7.5, and -7% with 11.75.
- **Not in these numbers:** whether October's Sonnet duplicate factor matched November's
  (see [Unknown](#unknown)). A careful reading is: month total within about 25%, a typical
  ticket within about 10-15%, some tickets off by half or more.

## Why one rate fails

- A saved value carries two faults. The store's two repair commits show them apart:

  | Week of November (from the 2nd) | 1st | 2nd | 3rd | 4th |
  |---|---|---|---|---|
  | Counted once per line (cost) | 2.59 | 2.19 | 2.25 | 2.78 |
  | Old prices | 1.84 | 1.85 | 1.86 | 1.82 |
  | Both | 4.77 | 4.05 | 4.18 | 5.04 |
  | Tokens (counting only) | 2.34 | 2.06 | 2.11 | 2.49 |

- The price fault depends on the model. The old table (`ralphloop/report_metrics.go`) priced
  every Opus at 15/75/1.5/18.75 and every Sonnet at 3/15/0.3/3.75 (input, output, cache
  read, cache write). The new table (`ralphloop/metrics/pricing.go`, `64a14b010`) has
  4/20/0.2 and 5 or 8 for Opus 5.5, and 2/10/0.1 and 2.5 or 4 for Sonnet 5.5.
- October Opus sessions: price fault 4.9. November tickets (Sonnet): 1.82.
- All 2,913 November sample tickets whose commits name a model name Sonnet. None names Opus.

## Which model a ticket ran on

No ticket field names the model. Two sources do:

- **Commits** of this repo: a `Co-Authored-By: Claude <tier>` line beside
  `Ralph-Loop-Ticket`. All October commit lines say 5.5 models.
- **`r`**, the saved cost per token. It is stored on every ticket that has tokens.

They agree. Of 1,973 October tickets with a named model: all 395 Opus tickets have
`r >= 1.8`, and 1,565 of 1,578 Sonnet tickets have `r < 0.9` (the other 13 are mixed). So
`r` can stand in for the model, also for the 674 tickets with no commit.

| October class | Tickets | Share of saved cost | Share of corrected cost |
|---|---|---|---|
| Opus | 453 | 56% | 37% |
| Mixed | 109 | 7% | 5% |
| Sonnet | 2,085 | 38% | 58% |

The effective divisor follows the mix: 7.9 on 6-12 October, 7.2 on 13-24, 4.3 on 25-31.

## Candidate corrections compared

November sample: 4,352 tickets (2-28 November) that both repair commits rewrote. Cost error,
fit on a random half of epic-days and tested on the other half:

| Correction | per ticket, median | p90 | month total |
|---|---|---|---|
| One rate, pooled | 21% | 48% | +5% |
| One rate, median | 19% | 57% | +25% |
| By ticket type | 17% | 56% | +21% |
| By `r` (six bins) | 19% | 54% | +22% |
| By elapsed time (six bins) | 17% | 53% | +18% |
| By saved cost size (six bins) | 11% | 33% | +6% |
| Regression on tokens | 12% | 34% | +1% |
| **Regression on tokens and cost** | **8%** | **29%** | **+1%** |
| Regression on tokens, cost, context, elapsed | 7% | 27% | +1% |

- The time splits (fit 1-14, test 15-28, and the reverse) agree on the best four.
- Two inputs are enough. Context window and elapsed time add about one point.
- The saved tickets sit close to the fit's range: median tokens 2.8 M (October Sonnet) and
  3.4 M (November), `r` 0.548 and 0.541. The factor on October Sonnet tickets runs from 2.1
  (1st percentile) to 5.9 (99th), median 3.5, so no clamp is needed.

## Code history: same counter and prices?

- **Prices:** unchanged from August to `64a14b010` (2 December).
- **Counting once per line:** present until `9bbeaab42` (28 November).
- **10 October** (`e15536c0c`): subagent transcripts started to count in cost.
- **23 October** (`43428ddb4`, `6b01ca6f0`, `11b45273b`): tokens added, sums over every
  session and linked conversation, and a backfill from transcripts.
- The store shows the backfill. Before 23 October, 1,307 October tickets had a cost, none
  had tokens, and 49 of them differ from today. From 24 October on, none differ.

So October values that have tokens were made by the same counter and prices as early
November's.

## Direct October evidence

- **Transcripts and `spend.db`:** seven sessions from 22 October remain, all Opus 5.5. Their
  records in `spend.db` are the 292 Claude records of that day.
- Saved-rule cost against real cost: median 9.3, pooled 9.2 (range 6.2 to 10.1). Duplicate
  part 1.9, price part 4.9. Tokens: 1.8.
- **No direct match to a saved value.** None of the seven sessions is linked to a ticket or
  has a conversation record. The "saved" side is the old rule run again on the transcript.
- December Opus sessions with the same `r` range agree on the median (9.7) and price (4.2),
  but count more duplicates (2.4) and have a long tail (pooled 11.8).
- 9.5 is chosen near both medians and the October pooled value. 1.9 for tokens sits between
  October (1.8) and December (2.1).

## Design records

127 October Design records have a cost. 87% of that cost is Opus class, 10% Sonnet, 3%
mixed. The same rule divides it by 9.0 overall.

This is less tested than for tickets. There is no old-against-repaired pair for a Design
record, because the conversation store has no history. Five long Opus transcripts (100
responses or more) give a median of 10.0 and a pooled 11.4.

## Tickets with no total_tokens

- 81 tickets, all done on 6 October: 71 implement, 9 code review, 1 research.
- 2.1% of October's saved cost.
- The 23 October backfill did not rewrite them with tokens. They hold the older counter's
  value: per line, old prices, and no subagents. No commit names their model.
- The rule uses the Sonnet-class factor of the other 6 October tickets (4.04). None of those
  is Opus class.

## Unknown

- **October's Sonnet duplicate factor.** No October Sonnet transcript remains. `r` matches
  November's, which supports the price part only. The duplicate factor moved between 2.2 and
  2.8 across November weeks, and December Sonnet sessions show 3.2.
- **Opus per ticket and per day.** No Opus ticket has both an old and a repaired value.
- **The mixed formula.** Nothing tests it. It covers 5% of the corrected cost.
- **Which tickets are counted twice, and which days they belong to.** Ticket 02 covers that.

## Probe commands

All commands only read the live stores. `$WORK` is any empty directory, and `$REPO` is a
checkout of this repo at `db74a5bdb` or later with all local branches.

```sh
WORK=/path/to/empty/dir
REPO=/path/to/gx/checkout
python3 -I "$WORK/probe.py" "$REPO"
```

Code history:

```sh
git -C "$REPO" log --date=iso --format='%h %ad %s' \
  -G'modelPricingTable|input: [0-9]|cacheRead: [0-9]|modelPrices = |\{tier: "' -- '*.go' '*.py'
git -C "$REPO" log --reverse --date=short --format='%h %ad %s' --since=2026-09-28 --until=2026-11-29 \
  -- transcript/transcript.go ralphloop/report_metrics.go ralphloop/metrics/report_metrics.go
git -C ~/.local/share/gx/tickets log --date=iso --format='@%h %ad | %s' \
  --since=2026-11-28 --until=2026-12-05 --reverse --shortstat
```

The `spend.db` records before November:

```sh
python3 -I -c "import sqlite3,os;d=sqlite3.connect('file:'+os.path.expanduser('~/.local/state/gx/spend.db')+'?immutable=1',uri=True);print(d.execute(\"select day,model,count(*) from record where harness='claude' and day<'2026-11-01' group by 1,2\").fetchall())"
```

`probe.py` prints every other number here. It prints ratios and counts, no amounts. The
"worst day" and table figures come from its `==` and `rule on november` lines.

```python
"""Measure the October cost correction. Read only; prints ratios and counts, no amounts."""
import os, re, sys, glob, json, math, random, subprocess, collections, statistics as st

REPO = sys.argv[1]
STORE = os.path.expanduser('~/.local/share/gx/tickets')
CONV = os.path.expanduser('~/.local/share/gx/conversations/*.json')
PROJECTS = os.path.expanduser('~/.claude/projects')
DEDUP, REPRICE = '529878bed7', '1eb085988c'  # the two repair commits in the ticket store

def git(*a, root=STORE, **k):
    return subprocess.run(['git', '-C', root, *a], capture_output=True, check=True, **k).stdout

def parse(text):
    if not text.startswith('---'):
        return None
    fm = text[3:].split('\n---', 1)[0]
    v = {m[1]: m[2].strip().strip('"') for m in re.finditer(r'^([a-z_0-9]+):[ \t]*(.*)$', fm, re.M)}
    return v

def key(path):
    p = [x for x in path.split('/') if x not in ('.archive', '.aged-out')]
    return '/'.join([p[0]] + p[-3:])

def snapshot(rev):
    ls = [l.split('\t') for l in git('ls-tree', '-r', rev).decode(errors='replace').split('\n')
          if '/issues/' in l and l.endswith('.md')]
    out = git('cat-file', '--batch', input='\n'.join(m.split()[2] for m, _ in ls).encode())
    pos, res = 0, {}
    for _, path in ls:
        nl = out.index(b'\n', pos)
        size = int(out[pos:nl].split()[2])
        v = parse(out[nl + 1:nl + 1 + size].decode(errors='replace'))
        pos = nl + 2 + size
        if v:
            res[key(path)] = v
    return res

def current():
    res = {}
    for d, ds, fs in os.walk(STORE):
        if '.git' in ds:
            ds.remove('.git')
        if os.path.basename(d) == 'issues':
            for f in fs:
                if f.endswith('.md'):
                    with open(os.path.join(d, f), errors='replace') as fh:
                        v = parse(fh.read())
                    if v:
                        res[key(os.path.relpath(os.path.join(d, f), STORE))] = v
    return res

def num(v, k):
    try:
        return float(v.get(k) or 0)
    except ValueError:
        return 0.0

def pct(x, p):
    x = sorted(x)
    return x[min(len(x) - 1, int(p * len(x)))]

# ---- rows: one per done ticket with a cost
cur = current()
A, B, C = snapshot(DEDUP + '~1'), snapshot(REPRICE + '~1'), snapshot(REPRICE)
models = collections.defaultdict(set)
for body in git('log', '--all', '--since=2026-10-01', '--until=2026-12-05', '--format=%x01%B',
                root=REPO).decode(errors='replace').split('\x01'):
    for t in re.findall(r'^Ralph-Loop-Ticket: (\S+)', body, re.M):
        models[t].update(m.lower() for m in re.findall(r'^Co-Authored-By: Claude (\w+)', body, re.M))

nov, octr = [], []
for k, v in cur.items():
    done, cost = v.get('done_at', ''), num(v, 'actual_cost')
    if done[:7] not in ('2026-10', '2026-11') or cost <= 0:
        continue
    addr = {'%s:%s/%s' % (k.split('/')[0], k.split('/')[1], v.get('id')), v.get('original_address')}
    r = dict(key=k, day=done[:10], type=v.get('type'), epic=k.split('/')[1], elapsed=num(v, 'elapsed_time'),
             ctx=num(v, 'actual_context_window'), model=tuple(sorted(set().union(*(models.get(a, set()) for a in addr)))))
    if done[:7] == '2026-10':
        r.update(cost=cost, tok=num(v, 'total_tokens'))
        octr.append(r)
        continue
    a, b, c = A.get(k), B.get(k), C.get(k)
    if a and b and c and a.get('done_at') == done:
        r.update(cost=num(a, 'actual_cost'), tok=num(a, 'total_tokens'), bcost=num(b, 'actual_cost'),
                 ncost=num(c, 'actual_cost'), ntok=num(c, 'total_tokens'))
        # keep only tickets that both repair steps rewrote
        if r['tok'] and r['ntok'] and r['ncost'] and r['cost'] != r['bcost'] != r['ncost']:
            nov.append(r)

def rate(r):
    return r['cost'] / r['tok'] * 1e6

def pooled(g, a, b):
    return sum(r[a] for r in g) / sum(r[b] for r in g)

print('november sample', len(nov), min(r['day'] for r in nov), max(r['day'] for r in nov),
      'pooled cost %.2f tokens %.2f' % (pooled(nov, 'cost', 'ncost'), pooled(nov, 'tok', 'ntok')))
for w in range(4):
    g = [r for r in nov if (int(r['day'][8:]) - 1) // 7 == w]
    print(' week', w + 1, len(g), 'dup %.2f price %.2f total %.2f tokens %.2f' % (
        pooled(g, 'cost', 'bcost'), pooled(g, 'bcost', 'ncost'), pooled(g, 'cost', 'ncost'), pooled(g, 'tok', 'ntok')))
for name, g in (('sonnet commits', [r for r in nov if r['model'] == ('sonnet',)]), ('no commit', [r for r in nov if not r['model']])):
    print(' ', name, len(g), 'median cost %.2f pooled %.2f, median tokens %.2f pooled %.2f' % (
        st.median(r['cost'] / r['ncost'] for r in g), pooled(g, 'cost', 'ncost'),
        st.median(r['tok'] / r['ntok'] for r in g), pooled(g, 'tok', 'ntok')))
print(' commit models in november sample', collections.Counter(r['model'] for r in nov))

# ---- candidate corrections
def solve(X, y):
    n = len(X[0])
    M = [[sum(x[i] * x[j] for x in X) for j in range(n)] + [sum(x[i] * t for x, t in zip(X, y))] for i in range(n)]
    for i in range(n):
        for j in range(n):
            if j != i:
                f = M[j][i] / M[i][i]
                M[j] = [u - f * v for u, v in zip(M[j], M[i])]
    return [M[i][n] / M[i][i] for i in range(n)]

def regression(features):
    def fit(train, a, b):
        x = lambda r: [1] + features(r)
        w = solve([x(r) for r in train], [math.log(r[a] / r[b]) for r in train])
        k = lambda r: math.exp(sum(i * j for i, j in zip(w, x(r))))
        s = sum(r[a] / k(r) for r in train) / sum(r[b] for r in train)
        fit.last = (w, s)
        return lambda r: r[a] / k(r) / s ** 1
    return fit

def grouped(keyf, est):
    def fit(train, a, b):
        g = collections.defaultdict(list)
        for r in train:
            g[keyf(train)(r)].append(r)
        k = {i: est(v, a, b) for i, v in g.items() if len(v) >= 30}
        d = est(train, a, b)
        return lambda r: r[a] / k.get(keyf(train)(r), d)
    return fit

def bins(f):
    cache = {}
    def make(train):
        if id(train) not in cache:
            xs = sorted(f(r) for r in train)
            cache[id(train)] = [xs[i * len(xs) // 6] for i in range(1, 6)]
        cut = cache[id(train)]
        return lambda r: sum(f(r) >= c for c in cut)
    return make

def median_ratio(g, a, b):
    return st.median(r[a] / r[b] for r in g)

L = math.log
TWO = lambda r: [L(r['tok'] / 1e6), L(r['cost'])]
CANDIDATES = [
    ('one rate, pooled', grouped(lambda t: (lambda r: 0), pooled)),
    ('one rate, median', grouped(lambda t: (lambda r: 0), median_ratio)),
    ('by type', grouped(lambda t: (lambda r: r['type']), median_ratio)),
    ('by saved cost per token', grouped(bins(rate), median_ratio)),
    ('by saved cost size', grouped(bins(lambda r: r['cost']), median_ratio)),
    ('by elapsed time', grouped(bins(lambda r: r['elapsed']), median_ratio)),
    ('regression: tokens', regression(lambda r: [L(r['tok'] / 1e6)])),
    ('regression: tokens, cost', regression(TWO)),
    ('regression: tokens, cost, ctx, elapsed', regression(lambda r: TWO(r) + [L(r['ctx'] + 1000), L(r['elapsed'] + 60)])),
]

def score(test, pred, b):
    a = [abs(pred(r) / r[b] - 1) for r in test]
    days = collections.defaultdict(lambda: [0, 0, 0])
    for r in test:
        d = days[r['day']]
        d[0] += pred(r); d[1] += r[b]; d[2] += 1
    de = [abs(p / t - 1) for p, t, n in days.values() if n >= 50]
    return 'ticket p50 %.0f p90 %.0f | day p50 %.0f max %.0f (%d days) | total %+.0f' % (
        100 * pct(a, .5), 100 * pct(a, .9), 100 * pct(de, .5), 100 * max(de), len(de),
        100 * (sum(pred(r) for r in test) / sum(r[b] for r in test) - 1))

random.seed(1)
groups = sorted({r['epic'] + r['day'] for r in nov})
random.shuffle(groups)
half = set(groups[::2])
SPLITS = [('fit 1-14', lambda r: r['day'] < '2026-11-15'), ('fit 15-28', lambda r: r['day'] >= '2026-11-15'),
          ('random half', lambda r: r['epic'] + r['day'] in half)]
for a, b in (('cost', 'ncost'), ('tok', 'ntok')):
    for sname, f in SPLITS:
        train, test = [r for r in nov if f(r)], [r for r in nov if not f(r)]
        print('==', a, sname, len(train), len(test), '(errors in %)')
        for name, m in CANDIDATES:
            print('  %-40s %s' % (name, score(test, m(train, a, b), b)))
    fit = regression(TWO)
    fit(nov, a, b)
    print(a, 'two-input regression on the whole sample: w', [round(x, 4) for x in fit.last[0]], 'scale %.4f' % fit.last[1])

# ---- the recommended rule
OPUS_COST, OPUS_TOK = 9.5, 1.9

def correct(cost, tok, opus=OPUS_COST):
    """(new cost, new tokens)."""
    t, per = tok / 1e6, cost / tok * 1e6
    if per >= 1.8:
        return cost / opus, tok / OPUS_TOK
    c = 0.2572 * cost ** 0.3532 * t ** 0.3706
    n = 0.4454 * t ** 1.3526 * cost ** -0.5195 * 1e6
    if per < .9:
        return c, n
    share = (per - .9) / .9  # 0 at the Sonnet edge, 1 at the Opus edge
    return cost * share / opus + c * (1 - share), tok * (share / OPUS_TOK + (1 - share) * n / tok)

for i, b in ((0, 'ncost'), (1, 'ntok')):
    pred = {r['key']: correct(r['cost'], r['tok'])[i] for r in nov}
    print('rule on november', b, score(nov, lambda r: pred[r['key']], b),
          'ticket p75 %.0f' % (100 * pct([abs(pred[r['key']] / r[b] - 1) for r in nov], .75)))

# ---- october
w = [r for r in octr if r['tok']]
cls = lambda r: 'opus' if rate(r) >= 1.8 else 'mixed' if rate(r) >= .9 else 'sonnet'
print('october tickets', len(octr), 'with tokens', len(w))
print(' class by commit model', sorted(collections.Counter((r['model'], cls(r)) for r in w).items()))
S, N = sum(r['cost'] for r in w), sum(correct(r['cost'], r['tok'])[0] for r in w)
print(' month factor cost %.2f tokens %.2f' % (S / N, sum(r['tok'] for r in w) / sum(correct(r['cost'], r['tok'])[1] for r in w)))
for c in ('opus', 'mixed', 'sonnet'):
    g = [r for r in w if cls(r) == c]
    print(' ', c, len(g), 'saved share %.2f corrected share %.2f' % (
        sum(r['cost'] for r in g) / S, sum(correct(r['cost'], r['tok'])[0] for r in g) / N))
for o in (7.5, 11.75):
    print('  opus factor', o, 'month %+.0f%%' % (100 * (sum(correct(r['cost'], r['tok'], o)[0] for r in w) / N - 1)))
print('  november single rate instead: month %+.0f%%' % (100 * (S / pooled(nov, 'cost', 'ncost') / N - 1)))
for lo, hi in ((6, 12), (13, 24), (25, 31)):
    g = [r for r in w if lo <= int(r['day'][8:]) <= hi]
    print(' days %d-%d factor %.2f' % (lo, hi, sum(r['cost'] for r in g) / sum(correct(r['cost'], r['tok'])[0] for r in g)))
k = [r['cost'] / correct(r['cost'], r['tok'])[0] for r in w if cls(r) == 'sonnet']
print(' sonnet-class factor p1 %.2f p50 %.2f p99 %.2f' % (pct(k, .01), pct(k, .5), pct(k, .99)))
print(' median saved $/MTok under 0.9: october %.3f november %.3f' % tuple(
    st.median(rate(r) for r in g if rate(r) < .9) for g in (w, nov)))
for name, f in (('nov', nov), ('oct sonnet', [r for r in w if cls(r) == 'sonnet']), ('oct opus', [r for r in w if cls(r) == 'opus'])):
    print(' medians', name, 'tokens M %.2f elapsed %.0f ctx %.0f' % (st.median(r['tok'] / 1e6 for r in f), st.median(r['elapsed'] for r in f), st.median(r['ctx'] for r in f)))
nt = [r for r in octr if not r['tok']]
six = [r for r in w if r['day'] == '2026-10-06']
print(' no tokens', len(nt), dict(collections.Counter(r['day'] for r in nt)), dict(collections.Counter(r['type'] for r in nt)),
      'saved share %.3f' % (sum(r['cost'] for r in nt) / sum(r['cost'] for r in octr)),
      '6 Oct factor %.2f, opus share that day %.2f' % (sum(r['cost'] for r in six) / sum(correct(r['cost'], r['tok'])[0] for r in six),
                                                       sum(r['cost'] for r in six if cls(r) == 'opus') / sum(r['cost'] for r in six)))
for when in ('2026-10-23', '2026-10-24', '2026-11-28'):
    old = snapshot(git('rev-list', '-1', '--before=' + when, 'HEAD').decode().strip())
    g = [(old[r['key']], r) for r in octr if r['key'] in old and num(old[r['key']], 'actual_cost')]
    print(' store before', when, 'oct tickets with cost', len(g), 'with tokens', sum('total_tokens' in o for o, _ in g),
          'cost differs from today', sum(abs(num(o, 'actual_cost') - r['cost']) > 1e-6 for o, r in g))

# ---- october Design records
n, old, new, byc = 0, 0, 0, collections.Counter()
for p in glob.glob(CONV):
    with open(p) as fh:
        r = json.load(fh)
    t = r.get('totals') or {}
    c = t.get('cost') or 0
    tk = t.get('total_tokens') or t.get('totalTokens') or 0
    if r.get('design') and str(r.get('recorded_at', ''))[:7] == '2026-10' and c and tk:
        n += 1; old += c; new += correct(c, tk)[0]
        byc[cls(dict(cost=c, tok=tk))] += c
print('october design records', n, 'factor %.2f' % (old / new), {k: round(v / old, 2) for k, v in byc.items()})

# ---- transcripts: count per line with old prices, against per response with new prices
OLD = {'opus': (15, 18.75, 18.75, 1.5, 75), 'sonnet': (3, 3.75, 3.75, .3, 15), 'haiku': (.8, 1, 1, .08, 4)}
NEW = {('opus', '5-5'): (4, 5, 8, .2, 20), ('opus', '5'): (5, 6.25, 10, .5, 25), ('sonnet', '5-5'): (2, 2.5, 4, .1, 10),
       ('sonnet', '5'): (2, 2.5, 4, .2, 10), ('haiku', '5-5'): (.1, .125, .2, .01, .5), ('haiku', '4-5'): (1, 1.25, 2, .1, 5),
       ('fable', '5-2'): (8, 10, 16, .2, 40), ('fable', '5-1'): (10, 12.5, 20, .25, 50)}

def price(model, u, old):
    i, o = u.get('input_tokens', 0), u.get('output_tokens', 0)
    r, w_ = u.get('cache_read_input_tokens', 0), u.get('cache_creation_input_tokens', 0)
    h = (u.get('cache_creation') or {}).get('ephemeral_1h_input_tokens', 0)
    if old:
        p = OLD[next((t for t in OLD if t in model), 'sonnet')]
    else:
        parts = model.replace('claude-', '').split('-')
        kk = (parts[0], '-'.join(x for x in parts[1:] if len(x) < 8))
        p = NEW.get(kk, NEW[('sonnet', '5-5')])
        if kk == ('haiku', '5-5') and i + r + w_ > 100000:
            p = (.5, .625, 1, .05, 2.5)
    return (i * p[0] + (w_ - h) * p[1] + h * p[2] + r * p[3] + o * p[4]) / 1e6, i + o + r + w_

def read(path):
    lines, seen = [], {}
    for s in open(path, errors='replace'):
        try:
            j = json.loads(s)
        except ValueError:
            continue
        m = j.get('message') or {}
        if j.get('type') == 'assistant' and m.get('usage') and m.get('model') != '<synthetic>':
            rec = (m.get('model', ''), m['usage'], j.get('timestamp', ''))
            lines.append(rec)
            seen[m.get('id') or len(lines)] = rec
    return lines, list(seen.values())

sessions = []
for p in glob.glob(PROJECTS + '/*/*.jsonl'):
    lines, resp = read(p)
    for f in glob.glob(p[:-6] + '/subagents/*.jsonl'):
        x, y = read(f); lines += x; resp += y
    if len(resp) < 10:
        continue
    share = collections.Counter()
    for m, u, _ in resp:
        share['opus' if 'opus' in m else 'sonnet' if 'sonnet' in m else 'other'] += price(m, u, True)[0]
    top, val = share.most_common(1)[0]
    s = dict(model=top if val > .9 * sum(share.values()) else 'mixed', day=min(t for _, _, t in lines)[:10],
             oc=sum(price(m, u, True)[0] for m, u, _ in lines), ot=sum(price(m, u, True)[1] for m, u, _ in lines),
             dc=sum(price(m, u, True)[0] for m, u, _ in resp), nc=sum(price(m, u, False)[0] for m, u, _ in resp),
             nt=sum(price(m, u, False)[1] for m, u, _ in resp), n=len(resp))
    if s['nc']:
        sessions.append(s)

per = lambda s: s['oc'] / s['ot'] * 1e6
SETS = [('opus, october', lambda s: s['model'] == 'opus' and s['day'][:7] == '2026-10'),
        ('opus, december, saved rate 2.0-3.5', lambda s: s['model'] == 'opus' and s['day'] >= '2026-12' and 2 <= per(s) <= 3.5),
        ('opus, >=100 responses', lambda s: s['model'] == 'opus' and s['n'] >= 100),
        ('sonnet, december', lambda s: s['model'] == 'sonnet' and s['day'] >= '2026-12')]
for name, f in SETS:
    g = [s for s in sessions if f(s)]
    print('transcripts', name, len(g))
    for label, a, b in (('dup cost', 'oc', 'dc'), ('price', 'dc', 'nc'), ('total cost', 'oc', 'nc'), ('tokens', 'ot', 'nt')):
        x = [s[a] / s[b] for s in g]
        print('   %-10s p10 %.2f p50 %.2f p90 %.2f pooled %.2f' % (label, pct(x, .1), st.median(x), pct(x, .9), pooled(g, a, b)))
    if 'opus' in name:
        for label, kk, a, b in (('cost', OPUS_COST, 'oc', 'nc'), ('tokens', OPUS_TOK, 'ot', 'nt')):
            e = [abs(s[a] / kk / s[b] - 1) for s in g]
            print('   fixed factor on', label, 'error p50 %.0f p90 %.0f total %+.0f' % (
                100 * pct(e, .5), 100 * pct(e, .9), 100 * (sum(s[a] for s in g) / kk / sum(s[b] for s in g) - 1)))
```

Transcripts expire after about 30 days, so the transcript numbers change on each run and the
22 October sessions will disappear.
