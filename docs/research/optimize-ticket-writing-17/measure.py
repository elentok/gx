# pyright: basic
"""Tokens, cost and context of one saved run. Numbers only: no transcript text.

Claude usage comes from the reader of the token profile (extract.load: once per
message id) and its price formula (reprice.cost). Codex has no message ids: its
rollouts hold running totals, so each response is the growth of the total.
"""
import glob, importlib.util, json, os, re, sys
from datetime import datetime

HERE = os.path.dirname(os.path.abspath(__file__))
FIELDS = ('input', 'cache_read', 'cache_write_5m', 'cache_write_1h', 'output')
WRITER = re.compile(r'^writer[ _-]?\d', re.I)  # "writer 1: ..." on Claude, task writer_1 on Codex
CONTEXT_GOAL = 150_000                         # map ticket "Small writers variant"
# Codex response items only the model writes.
MODEL_ITEMS = {'reasoning', 'function_call', 'custom_tool_call', 'local_shell_call', 'web_search_call'}


def _sibling(folder, name):
    path = os.path.join(HERE, '..', folder, name + '.py')
    spec = importlib.util.spec_from_file_location('otw_' + name, path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


sys.dont_write_bytecode = True
extract = _sibling('optimize-ticket-writing-01', 'extract')
reprice = _sibling('optimize-ticket-writing-13', 'reprice')


def epoch(stamp):
    return datetime.fromisoformat(stamp.replace('Z', '+00:00')).timestamp() if stamp else None


def response(at, model, **tokens):
    r = {f: int(tokens.get(f) or 0) for f in FIELDS}
    r.update(at=at, model=model, context=r['input'] + r['cache_read'] + r['cache_write_5m'] + r['cache_write_1h'])
    return r


# ---- Claude ---------------------------------------------------------------------------
def claude_agents(projects):
    """One entry per transcript file. A message id found in two files counts in the first."""
    agents, seen = [], {}
    mains = sorted(glob.glob(os.path.join(projects, '*/*.jsonl')))
    subs = sorted(glob.glob(os.path.join(projects, '*/*/subagents/**/*.jsonl'), recursive=True))
    for path in mains + subs:
        meta = {}
        if os.path.exists(path[:-6] + '.meta.json'):
            with open(path[:-6] + '.meta.json') as fh:
                meta = json.load(fh)
        loaded = extract.load(path)
        sub = '/subagents/' in path
        agent = {'id': os.path.basename(path)[:-6], 'kind': 'subagent' if sub else 'main',
                 'description': meta.get('description') or '', 'agent_type': meta.get('agentType'), 'responses': []}
        for mid in loaded['order']:
            message = loaded['msgs'][mid]
            usage = message['u']
            created = usage.get('cache_creation') or {}
            hour = created.get('ephemeral_1h_input_tokens', 0)
            r = response(epoch(message['ts']), message['model'],
                         input=usage.get('input_tokens'), cache_read=usage.get('cache_read_input_tokens'),
                         cache_write_5m=max(usage.get('cache_creation_input_tokens', 0) - hour, 0),
                         cache_write_1h=hour, output=usage.get('output_tokens'))
            if not any(r[f] for f in FIELDS):
                continue
            if mid in seen:
                old = seen[mid]
                for f in FIELDS + ('context',):
                    old[f] = max(old[f], r[f])
                continue
            r['id'] = mid
            seen[mid] = r
            agent['responses'].append(r)
        if agent['responses']:
            agents.append(agent)
    return agents, []


# ---- Codex ----------------------------------------------------------------------------
def codex_response(used, at, model):
    cached = used.get('cached_input_tokens', 0)
    written = used.get('cache_write_input_tokens', 0)
    return response(at, model, input=used.get('input_tokens', 0) - cached - written, cache_read=cached,
                    cache_write_5m=written, output=used.get('output_tokens', 0))


def codex_agents(sessions, live=False):
    """live: for a run still going. Also lists agents without a response yet, and as
    "pending" the responses whose usage record is written but not yet their reading,
    which Codex writes only after the response's tool call."""
    agents, notes = [], []
    for path in sorted(glob.glob(os.path.join(sessions, '**/rollout-*.jsonl'), recursive=True)):
        agent = {'id': os.path.basename(path)[:-6], 'kind': 'main', 'description': '', 'agent_type': None,
                 'responses': [], 'last_turn': None, 'pending': [], 'spawned': [], 'spoke': False}
        start, model, effort, total, inherited, began = None, None, None, None, None, None
        with open(path, errors='replace') as fh:
            for number, line in enumerate(fh):
                try:
                    record = json.loads(line)
                except ValueError:
                    continue
                payload = record.get('payload') or {}
                kind = record.get('type')
                if number == 0 and kind == 'session_meta':
                    start = payload.get('subagent_history_start_ordinal')
                    source = payload.get('source')
                    spawn = ((source.get('subagent') or {}).get('thread_spawn')
                             if isinstance(source, dict) and isinstance(source.get('subagent'), dict) else None)
                    if spawn is not None or payload.get('thread_source') == 'subagent':
                        spawn = spawn or {}
                        name = payload.get('agent_path') or spawn.get('agent_path') or spawn.get('agent_nickname') or ''
                        agent.update(kind='subagent', description=name.rsplit('/', 1)[-1],
                                     agent_type=payload.get('agent_role') or spawn.get('agent_role'))
                    continue
                # A child rollout starts with a copy of its parent's history.
                own = start is None or (record.get('ordinal') is not None and record['ordinal'] >= start)
                if own:
                    start = None
                if kind == 'turn_context' and own:
                    model, effort = payload.get('model') or model, payload.get('effort') or effort
                    continue
                if kind == 'response_item' and own and (
                        payload.get('type') in MODEL_ITEMS or payload.get('role') == 'assistant'):
                    began = began or record.get('timestamp')
                    agent['spoke'] = True
                if kind == 'token_usage_record' and own:
                    r = codex_response(payload.get('usage') or {}, epoch(record.get('timestamp')), model)
                    agent['pending'].append(r)
                if kind != 'event_msg':
                    continue
                item = payload.get('item') or {}
                if own and item.get('type') == 'SubAgentActivity' and item.get('kind') == 'started':
                    agent['spawned'].append(item.get('agent_thread_id'))
                if own and payload.get('type') in ('task_started', 'task_complete', 'turn_aborted'):
                    agent['last_turn'] = payload['type']
                info = payload.get('info')
                if payload.get('type') != 'token_count' or not info:
                    continue
                new = info.get('total_token_usage') or {}
                if not new.get('total_tokens'):
                    continue
                if not own:
                    inherited = new
                    continue
                last = info.get('last_token_usage') or {}
                if total is None:
                    total = inherited
                    # With no inherited reading, a first total above the first request holds
                    # the parent's spend: only the request is this agent's.
                    if total is None and new['total_tokens'] > (last.get('total_tokens') or new['total_tokens']):
                        total = {k: new.get(k, 0) - last.get(k, 0) for k in new}
                    total = total or {}
                if new['total_tokens'] == total.get('total_tokens'):
                    continue
                if new['total_tokens'] < total.get('total_tokens', 0):
                    notes.append(f'{agent["id"]}: the running total fell; counted the last request there')
                    used = last
                else:
                    used = {k: new.get(k, 0) - total.get(k, 0) for k in new}
                total = new
                # Dated by the response's first output, as on Claude: the reading itself can
                # come after a tool call of the response, such as the one that opens the epic.
                r = codex_response(used, epoch(began or record.get('timestamp')), model)
                r['effort'] = effort
                began = None
                # One request's size. A growth covering a missed reading would overstate it.
                r['context'] = last.get('input_tokens') or r['context']
                agent['responses'].append(r)
                agent['pending'] = []
        if live or agent['responses'] or agent['kind'] == 'subagent':
            agents.append(agent)
    return agents, notes


# ---- prices ---------------------------------------------------------------------------
def load_prices(path):
    with open(path) as fh:
        table = json.load(fh)
    for key in ('source', 'fetched', 'models'):
        if key not in table:
            raise ValueError(f'{path}: price table needs "{key}"')
    for model, price in table['models'].items():
        for tier in (price, price.get('long_context') or {}):
            if tier and not {'input', 'output', 'cache_read'} <= set(tier):
                raise ValueError(f'{path}: {model} needs input, output and cache_read prices')
    return table


def model_price(table, model):
    """The price of exactly this model; a date or context suffix is the same model."""
    if not model:
        return None
    name = re.sub(r'(\[1m\]|-\d{8})+$', '', model)
    return table['models'].get(model) or table['models'].get(name)


def response_cost(table, r):
    """Dollars, or None when no published price covers the response."""
    price = model_price(table, r['model'])
    if price is None:
        return None
    long = price.get('long_context')
    if long and r['context'] > long['above']:
        price = long
    # A write price is only needed when the response wrote to the cache.
    if (r['cache_write_5m'] and 'cache_write_5m' not in price) or (r['cache_write_1h'] and 'cache_write_1h' not in price):
        return None
    usage = dict(in_=r['input'], out=r['output'], cr=r['cache_read'],
                 cw=r['cache_write_5m'] + r['cache_write_1h'], cw1h=r['cache_write_1h'])
    return reprice.cost(usage, (price['input'], price['output'], price['cache_read'],
                                price.get('cache_write_5m', 0), price.get('cache_write_1h', 0)))


# ---- summary --------------------------------------------------------------------------
def total(table, responses):
    """cost_usd is None as soon as one response has no price."""
    out = {f: sum(r[f] for r in responses) for f in FIELDS}
    costs = [response_cost(table, r) for r in responses]
    unpriced = sorted({str(r['model']) for r, c in zip(responses, costs) if c is None})
    out.update(responses=len(responses), cost_usd=None if unpriced else round(sum(costs), 6))
    if unpriced:
        out.update(unpriced_models=unpriced, priced_part_usd=round(sum(c for c in costs if c is not None), 6))
    return out


def ticket_counts(epic_dir):
    """Published tickets: implement ones (the writers fill them) and all of them."""
    counts = {'all': 0, 'implement': 0, 'verify': 0, 'code-review': 0}
    for path in glob.glob(os.path.join(epic_dir, 'issues/*.md')):
        with open(path) as fh:
            head = fh.read().split('\n---', 1)[0]
        kind = re.search(r'^type:\s*(\S+)', head, re.M)
        counts['all'] += 1
        if kind and not re.search(r'^parent:', head, re.M):
            counts[kind.group(1)] = counts.get(kind.group(1), 0) + 1
    return counts


def per_ticket(value, count):
    return None if value is None or not count else round(value / count, 6)


def measure(harness, transcripts, epic_dir, prices, opened_at, seconds, checker_pattern):
    agents, notes = (claude_agents if harness == 'claude' else codex_agents)(transcripts)
    cut = opened_at if opened_at is not None else float('inf')
    published = lambda r: r['at'] is None or r['at'] <= cut
    inside = lambda a: [r for r in a['responses'] if published(r)]
    everything = [r for a in agents for r in inside(a)]
    after = [r for a in agents for r in a['responses'] if not published(r)]
    tickets = ticket_counts(epic_dir)
    checker = re.compile(checker_pattern, re.I)
    is_checker = lambda a: a['kind'] == 'subagent' and bool(checker.search(a['description']))
    checker_responses = [r for a in agents if is_checker(a) for r in inside(a)]
    whole = total(prices, everything)

    rows, writers = [], []
    for a in agents:
        rs = inside(a)
        row = {'id': a['id'], 'kind': a['kind'], 'description': a['description'], 'agent_type': a['agent_type'],
               'models': sorted({str(r['model']) for r in rs}), **total(prices, rs),
               'first_context': rs[0]['context'] if rs else None,
               'peak_context': max((r['context'] for r in rs), default=None)}
        if 'last_turn' in a:
            row['last_turn'] = a['last_turn']
            if a['kind'] == 'subagent' and a['last_turn'] != 'task_complete':
                notes.append(f'subagent {a["description"] or a["id"]} never completed its turn')
        rows.append(row)
        if a['kind'] == 'subagent' and WRITER.search(a['description']):
            writers.append({'description': a['description'], 'agent_type': a['agent_type'],
                            'peak_context': row['peak_context'], 'first_context': row['first_context'],
                            'over_goal': bool(row['peak_context'] and row['peak_context'] > CONTEXT_GOAL)})
    if not writers:
        notes.append('no writer subagent found (expected under 4 agent-written tickets)')

    result = {
        'prices': {'source': prices['source'], 'fetched': prices['fetched']},
        'tickets': tickets,
        'to_publish': whole,
        'after_publish': total(prices, after),
        'per_implement_ticket': {'cost_usd': per_ticket(whole['cost_usd'], tickets['implement']),
                                 'seconds': per_ticket(seconds, tickets['implement']),
                                 **{f: per_ticket(whole[f], tickets['implement']) for f in FIELDS}},
        'per_published_ticket': {'cost_usd': per_ticket(whole['cost_usd'], tickets['all']),
                                 'seconds': per_ticket(seconds, tickets['all']),
                                 **{f: per_ticket(whole[f], tickets['all']) for f in FIELDS}},
        'writers': writers,
        'writer_peak_context': max((w['peak_context'] or 0 for w in writers), default=None),
        'context_goal': CONTEXT_GOAL,
        'agents': rows,
        'notes': notes,
    }
    if checker_responses:
        checked = total(prices, checker_responses)
        without = total(prices, [r for a in agents if not is_checker(a) for r in inside(a)])
        result['claim_checker'] = {'pattern': checker_pattern, 'cost': checked, 'pipeline_without_it': without}
    return result
