# pyright: basic
"""The spending cap of a run: what it cost so far, and when to stop it.

The cost is measure.py's, over the run's own transcripts, for every session and
subagent of both harnesses. The agent's stream log says which responses the
transcripts must hold. A cost that cannot be computed stops the run too.
"""
import glob, json, os, threading, time

import login, measure

TRANSCRIPTS = ('home/.claude/projects', 'home/.codex/sessions')
# A transcript that holds some responses but not yet this one gets longer than a missing one.
LAG_FACTOR = 3
STALE = 120.0  # a check that does not finish for this long counts as a dead watch


def records(path):
    """The values of the complete lines, and how many of those lines are not JSON.
    A last line without a newline is still being written."""
    with open(path, 'rb') as fh:
        lines = fh.read().split(b'\n')[:-1]
    values, bad = [], 0
    for line in lines:
        if line.strip():
            try:
                values.append(json.loads(line))
            except ValueError:
                bad += 1
    return values, bad


def transcript_cost(table, claude_root, codex_root):
    """(measure.total of every response written so far, claude agents, codex agents)."""
    claude, _ = measure.claude_agents(claude_root)
    codex, _ = measure.codex_agents(codex_root, live=True)
    responses = [r for a in claude + codex for r in a['responses'] + a.get('pending', [])]
    return measure.total(table, responses), claude, codex


def claude_expected(events, agents):
    """(what, the transcripts hold it, its transcript holds something) for one stream log."""
    counted = {r['id'] for a in agents for r in a['responses']}
    names = {a['id'] for a in agents if a['responses']}
    subagents = set()
    for event in events:
        kind, sub, session = event.get('type'), event.get('subtype'), event.get('session_id')
        if kind == 'assistant':
            message = event.get('message') or {}
            mid, usage = message.get('id'), message.get('usage') or {}
            used = any(v for v in usage.values() if isinstance(v, (int, float)))
            if mid and used and message.get('model') != '<synthetic>':
                yield f'claude message {mid}', mid in counted, session in names
        elif kind == 'result' and (event.get('total_cost_usd') or 0) > 0:
            yield f'claude session {session}', session in names, False
        elif sub == 'task_started' and event.get('task_type') == 'local_agent':
            subagents.add(event.get('task_id'))
        elif sub == 'task_progress' and event.get('task_id') in subagents:
            name = f'agent-{event["task_id"]}'
            yield f'claude subagent {name}', name in names, False


def codex_turns(events, turns):
    """Adds, per thread, the turns of one stream log that show model output."""
    thread, spoke = None, False
    for event in events:
        kind = event.get('type') or ''
        if kind == 'thread.started':
            thread, spoke = event.get('thread_id'), False
        elif kind == 'turn.started':
            spoke = False
        item = (event.get('item') or {}).get('type')
        if not spoke and (kind == 'turn.completed' or (kind.startswith('item.') and item != 'error')):
            turns[thread] = turns.get(thread, 0) + 1
            spoke = True
        if kind in ('turn.completed', 'turn.failed'):
            spoke = False


def codex_expected(turns, agents):
    def of(thread):
        return [a for a in agents if thread and a['id'].endswith(thread)]

    for thread, count in turns.items():
        held = sum(len(a['responses']) + len(a['pending']) for a in of(thread))
        for n in range(1, count + 1):
            yield f'codex thread {thread} turn {n}', held >= n, held > 0
    works = any(a['responses'] for a in agents)
    for agent in agents:
        for thread in agent['spawned']:
            yield f'codex subagent {thread}', bool(of(thread)), False
        if agent['spoke']:
            # Where other rollouts hold usage, this one may be a first response still on its way.
            yield f'codex usage of {agent["id"]}', bool(agent['responses'] or agent['pending']), works


class Guard:
    """Watches one run from its own thread, and kills the run's processes on a stop."""

    def __init__(self, run_dir, logs, prices, max_cost, interval, grace):
        self.run_dir, self.logs, self.prices = run_dir, logs, prices
        self.max_cost, self.interval, self.grace = max_cost, interval, grace
        self.stop = None            # ('over' or 'unknown', reason)
        self.cost_at_stop = None
        self.transcript_cost = 0.0  # the highest seen: a deleted transcript was still paid for
        self.cli_cost = 0.0         # Claude's own count, known at each turn end
        self.unmatched = []
        self.waiting = {}           # what the transcripts lack, by the time it was first seen
        self.failing_since = None
        self.checked = time.monotonic()
        self.lock = threading.Lock()
        self.done = threading.Event()
        self.wake = threading.Event()  # ends the watch's wait: a stop, or the end of the run
        self.thread = threading.Thread(target=self._watch, daemon=True)

    @property
    def cost(self):
        return max(self.transcript_cost, self.cli_cost)

    def start(self):
        self.thread.start()

    def _trip(self, kind, reason):
        if self.stop is None:
            self.stop, self.cost_at_stop = (kind, reason), round(self.cost, 6)
            self.wake.set()

    def _over(self):
        if self.cost > self.max_cost:
            self._trip('over', f'cost ${self.cost:.4f} is over the cap of ${self.max_cost:.2f}')
            return True
        return False

    def _read(self):
        """Updates the costs. Returns the expectations, the unpriced models and the bad files."""
        events, cli, turns = [], {}, {}
        for path in sorted(glob.glob(os.path.join(self.logs, '*.jsonl'))):
            # A line of the log that is not JSON is the agent's noise, not lost usage.
            found = [e for e in records(path)[0] if isinstance(e, dict)]
            events.append(found)
            codex_turns(found, turns)
            for e in found:
                if e.get('type') == 'result' and e.get('total_cost_usd') is not None:
                    cli[e.get('session_id')] = e['total_cost_usd']
        self.cli_cost = max(self.cli_cost, sum(cli.values()))
        roots = [os.path.join(self.run_dir, r) for r in TRANSCRIPTS]
        whole, claude, codex = transcript_cost(self.prices, *roots)
        known = whole['cost_usd'] if whole['cost_usd'] is not None else whole['priced_part_usd']
        self.transcript_cost = max(self.transcript_cost, known)
        bad = [os.path.basename(p) for root in roots
               for p in glob.glob(os.path.join(root, '**/*.jsonl'), recursive=True) if records(p)[1]]
        expected = [x for found in events for x in claude_expected(found, claude)]
        expected += codex_expected(turns, codex)
        return expected, whole.get('unpriced_models'), bad

    def check(self, final=False):
        """One look at the run. final: the run is over, so nothing may still be on its way."""
        with self.lock:
            now = time.monotonic()
            problem, expected, unpriced = None, [], None
            try:
                expected, unpriced, bad = self._read()
                if bad:
                    problem = f'lines that are not JSON in {", ".join(bad[:3])}'
            except Exception as err:
                problem = f'{type(err).__name__} while reading the transcripts: {str(err)[:200]}'
            self.checked = time.monotonic()
            if self._over():
                # Also after an earlier "unknown" stop: the run is over the cap.
                if self.stop and self.stop[0] == 'unknown':
                    self.stop = ('over', f'cost ${self.cost:.4f} is over the cap of ${self.max_cost:.2f}')
                return
            if unpriced:
                self._trip('unknown', f'no price for model(s) {", ".join(unpriced)}')
            if problem:
                self.failing_since = now if self.failing_since is None else self.failing_since
                if final or now - self.failing_since >= 2 * self.interval:
                    self._trip('unknown', problem)
                return
            self.failing_since = None
            self.unmatched = sorted({what for what, held, _ in expected if not held})
            self.waiting = {what: self.waiting.get(what, now) for what in self.unmatched}
            for what, held, partial in expected:
                if held:
                    continue
                if final:
                    # A stop can cut the last message of a transcript that otherwise works.
                    if not partial:
                        self._trip('unknown', f'no transcript holds the usage of {what}')
                elif now - self.waiting[what] >= self.grace * (LAG_FACTOR if partial else 1):
                    self._trip('unknown', f'no transcript holds the usage of {what} after '
                                          f'{now - self.waiting[what]:.0f} seconds')

    def _watch(self):
        told = False
        while not self.done.is_set():
            self.wake.clear()
            try:
                if self.stop is None:
                    self.check()
                if self.stop:
                    # Again and again until the run ends: nothing may start after the stop.
                    login.kill_run_processes(self.run_dir)
                    if not told:
                        told = True
                        print(f'cost cap: stopping the run: {self.stop[1]}', flush=True)
            except Exception as err:
                self._trip('unknown', f'the cost watch failed: {type(err).__name__}: {str(err)[:200]}')
            self.wake.wait(0.5 if self.stop else self.interval)

    def verify(self, check_now=False):
        """Why the run must stop, or None. The driver calls this while it waits."""
        if not self.done.is_set():
            if not self.thread.is_alive():
                self._trip('unknown', 'the cost watch is not running')
            elif time.monotonic() - self.checked > max(STALE, 4 * self.interval):
                self._trip('unknown', 'the cost watch hangs')
        if check_now and self.stop is None:
            self.check()
        return f'cost cap: {self.stop[1]}' if self.stop else None

    def close(self):
        self.done.set()
        self.wake.set()
        if self.thread.ident is not None:
            self.thread.join(timeout=STALE)

    def result(self):
        """The record of run.json, from one last look after the run's processes are gone."""
        self.close()
        self.check(final=True)
        return {'max_cost_usd': self.max_cost, 'cost_usd': round(self.cost, 6),
                'transcript_cost_usd': round(self.transcript_cost, 6), 'cli_cost_usd': round(self.cli_cost, 6),
                'stop': self.stop and self.stop[0], 'reason': self.stop and self.stop[1],
                'cost_at_stop_usd': self.cost_at_stop, 'unmatched': self.unmatched}
