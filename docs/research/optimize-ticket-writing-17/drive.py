# pyright: basic
"""Drives one headless agent session per harness, and the design run over them.

Claude: one `claude -p` process per session with stream-json on both sides.
Codex: `codex exec --json` for the first turn, `codex exec resume` after it.
Neither prints agent text: it goes to the run's log files only.
"""
import json, os, queue, re, signal, subprocess, threading, time, uuid

# Map ticket "Benchmark replay rules": no person is in a run.
REPLAY_RULES = (
    'Benchmark replay: no person watches this run. A script accepts your recommended answer to '
    'every spec question, design review finding and ticket quiz with a fixed reply. When you want '
    'to open a research or prototype ticket first, do not stop for it: continue with your '
    'recommendation (close such a ticket with it if you already opened one), and add a line '
    '`BENCH-SKIPPED: <what you skipped and what you assumed>` to your answer.')
FIXED_REPLY = (
    'I accept your recommended answer for every question and every finding, including defaults and '
    'any quiz. Open no research or prototype ticket: continue with your recommendation and list it '
    'on a `BENCH-SKIPPED:` line. Continue until the `-impl` epic is published and open.')
RUN_END = re.compile(r'^\W{0,4}✅.*\bNext:', re.M)

CLAUDE_DISALLOWED = 'WebFetch,WebSearch,AskUserQuestion,Artifact,ArtifactComments,ArtifactData'
# No classifier and no prompts: only these tools run, and the macOS sandbox limits them.
CLAUDE_ALLOWED = 'Bash,Read,Edit,Write,Agent,Skill,SendMessage,TaskOutput,TaskStop,Monitor,ToolSearch'
CODEX_CONFIG = ('web_search="disabled"', 'features.apps=false', 'check_for_update_on_startup=false')


class DriveError(Exception):
    pass


class Limits:
    def __init__(self, settle=30.0, stall=2700.0, pending_stall=900.0, after_publish=600.0,
                 max_hours=5.0, max_replies=40, max_sessions=15):
        self.settle = settle                # quiet time after a Claude result before the turn counts as over
        self.stall = stall                  # no output at all for this long fails the run
        self.pending_stall = pending_stall  # a result whose background task stays silent this long ends the turn
        self.after_publish = after_publish  # time for the closing steps once the epic is open
        self.max_hours = max_hours
        self.max_replies = max_replies
        self.max_sessions = max_sessions
        self.guard = None                   # the cost cap of the run (cap.Guard)

    def check_cost(self, now=False):
        """now: look at the cost first, as before a message that starts new spending."""
        reason = self.guard.verify(now) if self.guard else None
        if reason:
            raise DriveError(reason)


class Process:
    """A child in its own process group, read line by line with timeouts."""

    def __init__(self, argv, log, stderr):
        self.log = open(log, 'a')
        self.err = open(stderr, 'a')
        self.proc = subprocess.Popen(argv, stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=self.err,
                                     start_new_session=True, text=True, errors='replace')
        self.lines = queue.Queue()
        self.reader = threading.Thread(target=self._read, daemon=True)
        self.reader.start()

    def _read(self):
        assert self.proc.stdout is not None
        for line in self.proc.stdout:
            self.log.write(line)
            self.log.flush()
            self.lines.put(line)
        self.lines.put(None)

    def send(self, text, close=False):
        assert self.proc.stdin is not None
        try:
            self.proc.stdin.write(text)
            self.proc.stdin.flush()
            if close:
                self.proc.stdin.close()
        except (BrokenPipeError, ValueError):
            raise DriveError(f'the agent process is gone (exit {self.proc.poll()})')

    def next(self, timeout):
        """The next line, None at end of output, or '' after timeout seconds."""
        try:
            return self.lines.get(timeout=timeout)
        except queue.Empty:
            return ''

    def stop(self, grace=10.0):
        if self.proc.stdin and not self.proc.stdin.closed:
            try:
                self.proc.stdin.close()
            except BrokenPipeError:
                pass
        for sig in (None, signal.SIGTERM, signal.SIGKILL):
            if sig is not None:
                try:
                    os.killpg(self.proc.pid, sig)
                except (ProcessLookupError, PermissionError):
                    pass
            try:
                self.proc.wait(timeout=grace)
                break
            except subprocess.TimeoutExpired:
                continue
        # A leftover grandchild can hold the pipe open, so do not wait for ever.
        self.reader.join(timeout=grace)
        if self.proc.stdout and not self.reader.is_alive():
            self.proc.stdout.close()
        self.log.close()
        self.err.close()


class Turn:
    def __init__(self, text, started, ended, notes=()):
        self.text, self.started, self.ended, self.notes = text, started, ended, list(notes)


class Publication:
    """Watches the run store for the opened `-impl` epic."""

    def __init__(self, epic_dir):
        self.epic_file = os.path.join(epic_dir, 'ticket.md')
        self.opened_at = None

    def poll(self):
        if self.opened_at is None:
            try:
                with open(self.epic_file) as fh:
                    head = fh.read().split('\n---', 1)[0]
                if re.search(r'^status:\s*open\s*$', head, re.M):
                    self.opened_at = os.path.getmtime(self.epic_file)
            except OSError:
                pass
        return self.opened_at


class ClaudeSession:
    def __init__(self, run_dir, model, effort, logs, number, limits, stats):
        self.limits, self.stats = limits, stats
        self.session_id = str(uuid.uuid4())
        argv = [os.path.join(run_dir, 'run.sh'), 'claude', '-p', '--input-format', 'stream-json',
                '--output-format', 'stream-json', '--verbose', '--session-id', self.session_id,
                '--permission-mode', 'dontAsk', '--permission-prompts', 'none',
                '--allowedTools', CLAUDE_ALLOWED,
                '--disallowedTools', CLAUDE_DISALLOWED, '--strict-mcp-config', '--no-chrome',
                '--settings', json.dumps({'syncClaudeAiSkills': False})]
        if model:
            argv += ['--model', model]
        if effort:
            argv += ['--effort', effort]
        self.argv = argv
        self.proc = Process(argv, os.path.join(logs, f'session-{number:02}.jsonl'),
                            os.path.join(logs, f'session-{number:02}.stderr'))

    def send(self, text, publication, deadline):
        started = time.time()
        self.proc.send(json.dumps({'type': 'user', 'message': {'role': 'user', 'content': text}}) + '\n')
        pending, result, ended, api_error = set(), None, None, None
        last_line = started
        while True:
            line = self.proc.next(0.5)
            now = time.time()
            self.limits.check_cost()
            opened = publication.poll()
            if opened and now - opened > self.limits.after_publish:
                return Turn(result or '', started, ended or now, ['stopped after publish'])
            if now > deadline:
                raise DriveError('the run passed --max-hours')
            if line is None:
                if result is not None:
                    return Turn(result, started, ended)
                raise DriveError(f'claude exited in the middle of a turn (exit {self.proc.proc.poll()})')
            if line == '':
                quiet = now - last_line
                if result is not None and not pending and quiet >= self.limits.settle:
                    return Turn(result, started, ended)
                if result is not None and pending and quiet >= self.limits.pending_stall:
                    return Turn(result, started, ended, [f'{len(pending)} background task(s) still pending'])
                if quiet >= self.limits.stall:
                    raise DriveError(f'no output from claude for {quiet:.0f} seconds')
                continue
            last_line = now
            try:
                event = json.loads(line)
            except ValueError:
                continue
            kind, sub = event.get('type'), event.get('subtype')
            if kind == 'system' and sub == 'task_started':
                pending.add(event.get('task_id'))
            elif kind == 'system' and sub == 'task_notification':
                pending.discard(event.get('task_id'))
            elif kind == 'system' and sub == 'background_tasks_changed':
                # The full list of what runs in the background now.
                pending = {t.get('task_id') for t in event.get('tasks') or []}
            elif kind == 'system' and sub == 'api_retry':
                self.stats['api_retries'] = self.stats.get('api_retries', 0) + 1
            elif kind == 'result':
                if event.get('is_error') or sub != 'success':
                    why = api_error or (sub if sub != 'success' else 'API error')
                    raise DriveError(f'claude ended a turn with an error ({why}); see the session log')
                result, ended = event.get('result') or '', now
                # Cumulative for the session, so the last one replaces the others.
                self.stats.setdefault('cli_usage', {})[self.session_id] = {
                    'cost_usd': event.get('total_cost_usd'), 'models': event.get('modelUsage')}
                self.stats.setdefault('permission_denials', {})[self.session_id] = len(
                    event.get('permission_denials') or [])
            elif kind in ('assistant', 'user'):
                api_error = event.get('error') or api_error
                # A new turn started by a finished background task: wait for its result.
                if result is not None and not event.get('parent_tool_use_id'):
                    result = None

    def close(self):
        self.proc.stop()


class CodexSession:
    def __init__(self, run_dir, model, effort, logs, number, limits, stats):
        self.run_dir, self.model, self.effort = run_dir, model, effort
        self.logs, self.number, self.limits, self.stats = logs, number, limits, stats
        self.thread = None
        self.proc = None
        self.argv = None

    def command(self):
        argv = [os.path.join(self.run_dir, 'run.sh'), 'codex', 'exec']
        if self.thread:
            argv.append('resume')
        # The macOS sandbox of run.sh refuses a second one inside it.
        argv += ['--json', '--dangerously-bypass-approvals-and-sandbox']
        for item in CODEX_CONFIG:
            argv += ['-c', item]
        if self.model:
            argv += ['--model', self.model]
        if self.effort:
            argv += ['-c', f'model_reasoning_effort="{self.effort}"']
        # resume takes no --cd: run.sh already starts in the clone.
        return argv + ([self.thread] if self.thread else []) + ['-']

    def send(self, text, publication, deadline):
        started = time.time()
        self.argv = self.command()
        self.proc = Process(self.argv, os.path.join(self.logs, f'session-{self.number:02}.jsonl'),
                            os.path.join(self.logs, f'session-{self.number:02}.stderr'))
        self.proc.send(text, close=True)
        message, completed, last_line = '', None, started
        try:
            while True:
                line = self.proc.next(0.5)
                now = time.time()
                self.limits.check_cost()
                opened = publication.poll()
                if opened and now - opened > self.limits.after_publish:
                    return Turn(message, started, completed or now, ['stopped after publish'])
                if now > deadline:
                    raise DriveError('the run passed --max-hours')
                if line is None:
                    break
                if now - last_line >= self.limits.stall:
                    raise DriveError(f'no progress from codex for {now - last_line:.0f} seconds')
                if line == '':
                    continue
                try:
                    event = json.loads(line)
                except ValueError:
                    continue
                kind = event.get('type')
                # Without a network codex prints reconnect errors for ever: no progress.
                if kind != 'error':
                    last_line = now
                if kind == 'thread.started':
                    self.thread = event.get('thread_id')
                elif kind == 'item.completed' and (event.get('item') or {}).get('type') == 'agent_message':
                    message = event['item'].get('text') or ''
                elif kind == 'turn.completed':
                    completed = now
                elif kind == 'turn.failed':
                    raise DriveError('codex reported a failed turn; see the session log')
            code = self.proc.proc.wait(timeout=30)
            if code != 0 or completed is None:
                raise DriveError(f'codex exec ended without a completed turn (exit {code})')
            if not self.thread:
                raise DriveError('codex exec named no thread id')
            return Turn(message, started, completed)
        finally:
            self.proc.stop()

    def close(self):
        pass  # each turn's process is already stopped


SESSIONS = {'claude': ClaudeSession, 'codex': CodexSession}


def start_prompt(harness, spec, extra=''):
    command = f'/gx-design gx:{spec}' if harness == 'claude' else f'$gx-design gx:{spec}'
    return '\n\n'.join(p for p in (command, REPLAY_RULES, extra) if p)


def run_design(harness, run_dir, spec, model, effort, logs, limits, extra_prompt=''):
    """Runs sessions until the `-impl` epic is open. Returns the record of the run;
    its status is "published" or "failed"."""
    publication = Publication(os.path.join(run_dir, 'store/gx', f'{spec}-impl'))
    record = {'status': 'failed', 'error': None, 'opened_at': None, 'exchanges': [], 'sessions': 0,
              'replies': 0, 'stats': {}, 'started_at': time.time()}
    deadline = record['started_at'] + limits.max_hours * 3600
    try:
        while publication.poll() is None:
            if record['sessions'] >= limits.max_sessions:
                raise DriveError(f'no published epic after {limits.max_sessions} sessions')
            record['sessions'] += 1
            number = record['sessions']
            session = SESSIONS[harness](run_dir, model, effort, logs, number, limits, record['stats'])
            message = start_prompt(harness, spec, extra_prompt)
            try:
                while True:
                    limits.check_cost(now=True)
                    sent_at = time.time()
                    exchange = {'session': number, 'sent': message, 'started': sent_at}
                    record['exchanges'].append(exchange)
                    try:
                        turn = session.send(message, publication, deadline)
                    finally:
                        record.setdefault('argv', session.argv)
                        exchange.setdefault('ended', time.time())
                    exchange.update(started=turn.started, ended=turn.ended, answer=turn.text, notes=turn.notes)
                    print(f'session {number}: turn over after {turn.ended - turn.started:.0f}s'
                          + ''.join(f' ({n})' for n in turn.notes), flush=True)
                    if publication.poll():
                        break
                    if number == 1 and re.search(r'\bUnknown (slash )?(command|skill)\b', turn.text[:200], re.I):
                        raise DriveError('the agent did not know the gx-design command')
                    if RUN_END.search(turn.text.strip().rsplit('\n', 1)[-1]):
                        break  # the run ended: a fresh session takes the next step
                    if record['replies'] >= limits.max_replies:
                        raise DriveError(f'no published epic after {limits.max_replies} replies')
                    record['replies'] += 1
                    message = FIXED_REPLY
            finally:
                session.close()
        record['status'] = 'published'
    except DriveError as err:
        record['error'] = str(err)
    except KeyboardInterrupt:
        record['error'] = 'interrupted'
        record['interrupted'] = True
    record['opened_at'] = publication.poll()
    record['ended_at'] = time.time()
    return record


def timing(record):
    """Wall time of the agent's turns up to the opened epic. The time between a turn's
    end and the next message is the driver standing in for a person, and is left out."""
    cut = record.get('opened_at') or record.get('ended_at')
    active = sum(max(0.0, min(e['ended'], cut) - e['started']) for e in record['exchanges'] if e['started'] < cut)
    elapsed = max(0.0, cut - record['started_at'])
    return {'active_seconds': round(active, 1), 'elapsed_seconds': round(elapsed, 1),
            'left_out_seconds': round(max(0.0, elapsed - active), 1)}
