# pyright: basic
"""Tests of the benchmark script. No model is called and no real login is read.

Run: python3 -I tests/test_bench.py
The end-to-end tests need macOS, the frozen set and GX_BENCH_GX=<gx binary>.
"""
import base64, contextlib, glob, io, json, os, shutil, signal, subprocess, sys, tempfile, time, unittest, uuid
from unittest import mock

sys.dont_write_bytecode = True
TESTS = os.path.dirname(os.path.abspath(__file__))
HERE = os.path.dirname(TESTS)
sys.path.insert(0, HERE)
import backup, bench, cap, drive, fetchcheck, grade, login, measure  # noqa: E402

ACCESS = 'fake-access-token-0123456789abcdef'
REFRESH = 'fake-refresh-token-0123456789abcdef'
PRICES = os.path.join(HERE, 'prices-claude-2026-12-01.json')


def write(path, data):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, 'w') as fh:
        fh.write(data if isinstance(data, str) else json.dumps(data))


def lines(path, *records):
    write(path, ''.join(json.dumps(r) + '\n' for r in records))


def jwt(hours):
    body = base64.urlsafe_b64encode(json.dumps({'exp': time.time() + hours * 3600}).encode()).decode().rstrip('=')
    return f'header.{body}.signature'


def claude_login(path, hours=8):
    write(path, {'claudeAiOauth': {'accessToken': ACCESS, 'refreshToken': REFRESH, 'refreshTokenExpiresAt': 1,
                                   'expiresAt': (time.time() + hours * 3600) * 1000, 'scopes': ['a']},
                 'mcpOAuth': {'server': {'refreshToken': REFRESH}}})
    return path


def codex_login(path, hours=48):
    write(path, {'OPENAI_API_KEY': None, 'last_refresh': '2026-12-01T00:00:00Z',
                 'tokens': {'access_token': jwt(hours), 'id_token': jwt(hours) + 'id', 'refresh_token': REFRESH,
                            'account_id': 'acc'}})
    return path


def files_holding(folder, needle):
    found = []
    for base, _, names in os.walk(folder):
        for name in names:
            path = os.path.join(base, name)
            if os.path.isfile(path) and not os.path.islink(path):
                with open(path, 'rb') as fh:
                    if needle.encode() in fh.read():
                        found.append(path)
    return found


def wait_for(condition, seconds=30):
    end = time.time() + seconds
    while not condition():
        if time.time() > end:
            raise AssertionError('timed out')
        time.sleep(0.1)


class Temp(unittest.TestCase):
    def setUp(self):
        self.tmp = os.path.realpath(tempfile.mkdtemp(prefix='otw-test-'))
        self.addCleanup(shutil.rmtree, self.tmp, ignore_errors=True)

    def at(self, *parts):
        return os.path.join(self.tmp, *parts)


class LoginTest(Temp):
    def test_claude_copy_has_no_refresh_token_and_is_removed(self):
        source = claude_login(self.at('live.json'))
        run = self.at('run')
        hours = login.install(run, 'claude', source=source)
        copy = os.path.join(run, login.CLAUDE_FILE)
        self.assertAlmostEqual(hours, 8, delta=0.1)
        self.assertEqual(os.stat(copy).st_mode & 0o777, 0o600)
        self.assertEqual(files_holding(run, REFRESH), [])
        self.assertEqual(list(json.load(open(copy))), ['claudeAiOauth'])
        write(copy + '.backup', 'x')
        write(os.path.join(run, 'home/.claude/projects/a.jsonl'), f'cat printed {ACCESS} here')
        redacted = login.remove(run)
        self.assertEqual(redacted, ['home/.claude/projects/a.jsonl'])
        self.assertEqual(files_holding(run, ACCESS), [])
        self.assertEqual(os.listdir(os.path.dirname(copy)), ['projects'])
        self.assertEqual(login.remove(run), [])
        self.assertTrue(os.path.exists(source))

    def test_codex_copy_keeps_an_empty_refresh_token(self):
        source = codex_login(self.at('live.json'))
        login.install(self.at('run'), 'codex', source=source)
        copy = json.load(open(self.at('run', login.CODEX_FILE)))
        self.assertEqual(copy['tokens']['refresh_token'], '')
        self.assertEqual(files_holding(self.at('run'), REFRESH), [])

    def test_a_login_that_expires_soon_is_refused_and_nothing_is_written(self):
        for harness, source in (('claude', claude_login(self.at('a.json'), hours=1)),
                                ('codex', codex_login(self.at('b.json'), hours=1))):
            with self.assertRaises(login.LoginError):
                login.install(self.at(harness), harness, source=source)
            self.assertFalse(os.path.exists(self.at(harness)))

    def test_errors_do_not_quote_the_file(self):
        write(self.at('bad.json'), '{"x": "' + REFRESH)
        with self.assertRaises(login.LoginError) as caught:
            login.claude_copy(self.at('bad.json'))
        self.assertNotIn(REFRESH, str(caught.exception))
        self.assertIsNone(caught.exception.__cause__)

    def fake_security(self, body):
        path = self.at('security')
        write(path, '#!/bin/sh\n' + body)
        os.chmod(path, 0o700)
        return mock.patch.object(login, 'SECURITY', path)

    def test_claude_login_is_read_from_the_keychain(self):
        stored = claude_login(self.at('item.json'))
        # The fake serves only this one read, so any write or delete call fails.
        with self.fake_security(f'[ "$*" = "find-generic-password -s Claude Code-credentials -w" ] '
                                f'|| exit 9\ncat {stored}\n'):
            hours = login.install(self.at('run'), 'claude', source=login.CLAUDE_KEYCHAIN)
        self.assertAlmostEqual(hours, 8, delta=0.1)
        self.assertEqual(files_holding(self.at('run'), REFRESH), [])
        self.assertTrue(files_holding(self.at('run'), ACCESS))

    def test_keychain_errors_do_not_quote_the_item(self):
        for body in (f'echo {REFRESH}; exit 44\n', f'echo "not json {REFRESH}"\n'):
            with self.fake_security(body), self.assertRaises(login.LoginError) as caught:
                login.claude_copy(login.CLAUDE_KEYCHAIN)
            self.assertNotIn(REFRESH, str(caught.exception))
            self.assertIsNone(caught.exception.__cause__)

    def test_setup_token_goes_to_a_file_and_is_removed(self):
        write(self.at('token'), ACCESS + '\n')
        login.install(self.at('run'), 'claude', token_file=self.at('token'))
        self.assertEqual(open(self.at('run', login.TOKEN_FILE)).read(), ACCESS)
        login.remove(self.at('run'))
        self.assertEqual(files_holding(self.at('run'), ACCESS), [])

    def test_watcher_cleans_after_the_parent_is_killed(self):
        run = self.at('run')
        os.makedirs(run)
        source = claude_login(self.at('live.json'))
        code = ('import sys, subprocess, time; sys.dont_write_bytecode = True\n'
                'sys.path.insert(0, sys.argv[1]); import login\n'
                'login.start_watcher(sys.argv[2]); login.install(sys.argv[2], "claude", source=sys.argv[3])\n'
                'subprocess.Popen(["/bin/sleep", "600"], cwd=sys.argv[2], start_new_session=True)\n'
                'print("ready", flush=True); time.sleep(600)')
        parent = subprocess.Popen([sys.executable, '-I', '-c', code, HERE, run, source], stdout=subprocess.PIPE,
                                  text=True)
        self.assertEqual(parent.stdout.readline().strip(), 'ready')
        self.assertTrue(os.path.exists(os.path.join(run, login.CLAUDE_FILE)))
        parent.kill()
        parent.wait()
        parent.stdout.close()
        wait_for(lambda: not os.path.exists(os.path.join(run, login.CLAUDE_FILE))
                 and not os.path.exists(os.path.join(run, login.SECRETS_FILE)))
        wait_for(lambda: not login.run_processes(run))


class DriveTest(Temp):
    """The session protocol against a scripted process, without the sandbox."""

    def session(self, harness, script, **limits):
        write(self.at('run.sh'), '#!/bin/sh\nexec /usr/bin/env python3 -I ' + self.at('agent.py') + ' "$@"\n')
        os.chmod(self.at('run.sh'), 0o700)
        write(self.at('agent.py'), 'import json, sys, time\n'
              'def emit(**e): print(json.dumps(e), flush=True)\n' + script)
        self.stats = {}
        session = drive.SESSIONS[harness](self.tmp, 'm', 'low', self.tmp, 1, drive.Limits(**limits), self.stats)
        self.addCleanup(session.close)
        return session

    def send(self, session):
        return session.send('go', drive.Publication(self.at('none')), time.time() + 30)

    def test_claude_waits_for_background_tasks(self):
        session = self.session('claude', (
            'sys.stdin.readline()\n'
            'emit(type="system", subtype="task_started", task_id="t")\n'
            'emit(type="result", subtype="success", result="waiting")\n'
            'time.sleep(1.5)\n'
            'emit(type="system", subtype="task_notification", task_id="t")\n'
            'emit(type="assistant", message={})\n'
            'time.sleep(1.5)\n'
            'emit(type="result", subtype="success", result="finished")\n'
            'time.sleep(20)\n'), settle=0.7)
        self.assertEqual(self.send(session).text, 'finished')

    def test_claude_ends_a_turn_when_a_background_task_stays_silent(self):
        session = self.session('claude', (
            'sys.stdin.readline()\n'
            'emit(type="system", subtype="background_tasks_changed", tasks=[{"task_id": "server"}])\n'
            'emit(type="result", subtype="success", result="r")\ntime.sleep(20)\n'), settle=0.2, pending_stall=1)
        self.assertEqual(self.send(session).notes, ['1 background task(s) still pending'])

    def test_claude_errors(self):
        for script, want, limits in (
                ('emit(type="result", subtype="error_max_turns", is_error=True)\ntime.sleep(20)\n', 'error', {}),
                ('sys.stdin.readline()\n', 'exited', {}),
                ('time.sleep(20)\n', 'no output', {'stall': 0.7}),
                ('emit(type="assistant", error="authentication_failed")\n'
                 'emit(type="result", subtype="success", is_error=True)\ntime.sleep(20)\n',
                 'authentication_failed', {})):
            with self.subTest(want), self.assertRaisesRegex(drive.DriveError, want):
                self.send(self.session('claude', script, **limits))

    def test_codex_resumes_its_thread(self):
        session = self.session('codex', (
            'sys.stdin.read()\n'
            'emit(type="thread.started", thread_id="th1")\n'
            'emit(type="item.completed", item={"type": "agent_message", "text": " ".join(sys.argv[1:])})\n'
            'emit(type="turn.completed")\n'))
        first, second = self.send(session).text, self.send(session).text
        self.assertTrue(first.startswith('codex exec --json --dangerously-bypass-approvals-and-sandbox'))
        self.assertIn('web_search="disabled"', first)
        self.assertTrue(second.startswith('codex exec resume --json'))
        self.assertTrue(second.endswith('th1 -'))

    def test_codex_errors(self):
        reconnect = 'for _ in range(100): emit(type="error", message="Reconnecting"); time.sleep(0.1)\n'
        for script, want, limits in (('emit(type="turn.failed")\n', 'failed turn', {}),
                                     ('sys.exit(2)\n', 'exit 2', {}), (reconnect, 'no progress', {'stall': 0.7})):
            with self.subTest(want), self.assertRaisesRegex(drive.DriveError, want):
                self.send(self.session('codex', script, **limits))

    def test_run_end_line(self):
        self.assertTrue(drive.RUN_END.search('✅ Spec: done. Next: start a fresh session'))
        self.assertTrue(drive.RUN_END.search('**✅ Spec: done. Next: x**'))
        self.assertFalse(drive.RUN_END.search('Next: I will draft the spec'))

    def test_timing_leaves_out_the_gaps(self):
        record = {'started_at': 100, 'opened_at': 180, 'ended_at': 200,
                  'exchanges': [{'started': 100, 'ended': 130}, {'started': 150, 'ended': 190}]}
        self.assertEqual(drive.timing(record), {'active_seconds': 60, 'elapsed_seconds': 80, 'left_out_seconds': 20})


def claude_record(mid, at, model='claude-sonnet-5-5', output=1_000_000, **usage):
    return {'type': 'assistant', 'timestamp': at, 'message': {'id': mid, 'model': model, 'content': [],
            'usage': {'input_tokens': 0, 'output_tokens': output, **usage}}}


class MeasureTest(Temp):
    def epic(self):
        for name, head in (('01-a', 'type: implement'), ('02-b', 'type: implement'), ('03-v', 'type: verify'),
                           ('04-f', 'type: implement\nparent: "01"')):
            write(self.at('epic/issues', name + '.md'), f'---\n{head}\n---\n')
        return self.at('epic')

    def run_measure(self, harness, **kwargs):
        args = dict(opened_at=measure.epoch('2026-12-01T10:00:00Z'), seconds=100, checker_pattern=r'claim.?check')
        args.update(kwargs)
        return measure.measure(harness, self.at('t'), self.epic(), measure.load_prices(PRICES), **args)

    def test_claude_counts_each_message_once_up_to_publication(self):
        early, late = '2026-12-01T09:00:00Z', '2026-12-01T11:00:00Z'
        lines(self.at('t/p/s.jsonl'),
              claude_record('m1', early, output=5), claude_record('m1', early),  # the larger value wins
              claude_record('m2', early, output=0, cache_creation_input_tokens=1_000_000,
                            cache_creation={'ephemeral_1h_input_tokens': 400_000}),
              claude_record('m3', late))
        lines(self.at('t/p/s/subagents/agent-a.jsonl'),
              claude_record('m1', early),  # a forked copy of the main message
              claude_record('w1', early, output=0, cache_read_input_tokens=151_000))
        write(self.at('t/p/s/subagents/agent-a.meta.json'), {'description': 'writer 1: x', 'agentType': 'gx-writer'})
        lines(self.at('t/p/s/subagents/agent-c.jsonl'), claude_record('c1', early))
        write(self.at('t/p/s/subagents/agent-c.meta.json'), {'description': 'claim checker'})
        got = self.run_measure('claude')
        # m1 $10, m2 600K x 2.5 + 400K x 4 = $3.10, w1 $0.0151, c1 $10
        self.assertAlmostEqual(got['to_publish']['cost_usd'], 23.1151)
        self.assertAlmostEqual(got['after_publish']['cost_usd'], 10)
        self.assertEqual(got['to_publish']['responses'], 4)
        self.assertEqual(got['tickets'], {'all': 4, 'implement': 2, 'verify': 1, 'code-review': 0})
        self.assertAlmostEqual(got['per_implement_ticket']['cost_usd'], 23.1151 / 2)
        self.assertEqual(got['per_implement_ticket']['seconds'], 50)
        self.assertEqual(got['writers'], [{'description': 'writer 1: x', 'agent_type': 'gx-writer',
                                           'peak_context': 151_000, 'first_context': 151_000, 'over_goal': True}])
        self.assertAlmostEqual(got['claim_checker']['pipeline_without_it']['cost_usd'], 13.1151)

    def test_a_model_without_a_price_reports_tokens_only(self):
        lines(self.at('t/p/s.jsonl'), claude_record('a', None), claude_record('b', None, model='claude-new-9'))
        got = self.run_measure('claude')
        self.assertIsNone(got['to_publish']['cost_usd'])
        self.assertIsNone(got['per_implement_ticket']['cost_usd'])
        self.assertEqual(got['to_publish']['unpriced_models'], ['claude-new-9'])
        self.assertEqual(got['to_publish']['priced_part_usd'], 10)
        self.assertEqual(got['to_publish']['output'], 2_000_000)

    def test_prices_match_one_model_and_its_long_tier(self):
        table = measure.load_prices(PRICES)
        self.assertIsNotNone(measure.model_price(table, 'claude-haiku-5-5-20261001'))
        self.assertIsNone(measure.model_price(table, 'claude-sonnet-5'))
        r = measure.response(None, 'claude-haiku-5-5', input=200_000)
        self.assertAlmostEqual(measure.response_cost(table, r), 0.1)

    def codex_rollouts(self):
        def count(n, last):
            total = {'input_tokens': 1000 * n, 'cached_input_tokens': 500 * n, 'output_tokens': 10 * n,
                     'total_tokens': 1010 * n}
            return {'type': 'event_msg', 'timestamp': '2026-12-01T09:00:00Z', 'payload': {
                'type': 'token_count', 'info': {'total_token_usage': total, 'last_token_usage': {
                    'input_tokens': last, 'cached_input_tokens': 500, 'output_tokens': 10, 'total_tokens': last + 10}}}}
        context = {'type': 'turn_context', 'payload': {'model': 'gpt-x', 'effort': 'low'}}
        lines(self.at('t/2026/rollout-a-main.jsonl'),
              {'type': 'session_meta', 'payload': {'id': 'main', 'source': 'exec'}}, context,
              count(1, 1000), count(1, 1000), count(2, 1000))
        own = [{'type': 'session_meta', 'ordinal': 0, 'payload': {
                    'subagent_history_start_ordinal': 3, 'agent_path': '/root/writer_1',
                    'source': {'subagent': {'thread_spawn': {'agent_role': None}}}}},
               dict(context, ordinal=1), dict(count(2, 1000), ordinal=2),
               dict(context, ordinal=3), dict(count(3, 1000), ordinal=4),
               {'type': 'event_msg', 'ordinal': 5, 'payload': {'type': 'task_complete'}}]
        lines(self.at('t/2026/rollout-b-child.jsonl'), *own)

    def test_codex_counts_growth_and_skips_inherited_history(self):
        self.codex_rollouts()
        got = self.run_measure('codex')
        whole = got['to_publish']
        self.assertEqual((whole['responses'], whole['input'], whole['cache_read'], whole['output']),
                         (3, 1500, 1500, 30))
        self.assertIsNone(whole['cost_usd'])
        self.assertEqual(got['writers'][0]['description'], 'writer_1')
        self.assertEqual(got['writers'][0]['peak_context'], 1000)
        self.assertFalse([n for n in got['notes'] if 'never completed' in n])

    def test_codex_dates_a_response_by_its_first_output(self):
        usage = {'input_tokens': 10, 'output_tokens': 1, 'total_tokens': 11}
        lines(self.at('t/2026/rollout-a.jsonl'),
              {'type': 'response_item', 'timestamp': '2026-12-01T09:59:59Z', 'payload': {'type': 'function_call'}},
              {'type': 'event_msg', 'timestamp': '2026-12-01T10:00:05Z', 'payload': {
                  'type': 'token_count', 'info': {'total_token_usage': usage, 'last_token_usage': usage}}})
        self.assertEqual(self.run_measure('codex')['to_publish']['responses'], 1)

    def test_codex_price(self):
        self.codex_rollouts()
        table = measure.load_prices(PRICES)
        table['models']['gpt-x'] = {'input': 1, 'cache_read': 0.1, 'output': 10}
        got = measure.measure('codex', self.at('t'), self.epic(), table, None, 1, 'x')
        self.assertAlmostEqual(got['to_publish']['cost_usd'], (1500 + 150 + 300) / 1e6)


class GuardTest(Temp):
    """The cost cap against hand-written transcripts and stream logs."""

    MAIN = 'run/home/.claude/projects/p/s.jsonl'
    SUB = 'run/home/.claude/projects/p/s/subagents/agent-a.jsonl'
    ROLLOUT = 'run/home/.codex/sessions/2026/rollout-x-th1.jsonl'

    def guard(self, max_cost=100, interval=0.05, grace=0.2):
        os.makedirs(self.at('logs'), exist_ok=True)
        return cap.Guard(self.at('run'), self.at('logs'), measure.load_prices(PRICES), max_cost, interval, grace)

    def response(self, mid, **kwargs):
        return claude_record(mid, '2026-12-01T09:00:00Z', **kwargs)  # $10 unless output says else

    def said(self, mid, session='s'):
        return {'type': 'assistant', 'session_id': session,
                'message': {'id': mid, 'model': 'claude-sonnet-5-5', 'usage': {'output_tokens': 1}}}

    def twice(self, guard, wait):
        guard.check()
        time.sleep(wait)
        guard.check()
        return guard.stop

    def test_counts_every_agent_and_each_message_once(self):
        lines(self.at(self.MAIN), self.response('m'), self.response('m'))
        lines(self.at(self.SUB), self.response('m'), self.response('w'))
        guard = self.guard(max_cost=20)
        guard.check()
        self.assertEqual((guard.transcript_cost, guard.stop), (20, None))  # at the cap is not over it
        lines(self.at(self.SUB), self.response('w'), self.response('x', output=1))
        guard.check()
        self.assertEqual(guard.stop[0], 'over')
        self.assertIn('over the cap', guard.verify())

    def test_a_deleted_transcript_stays_counted(self):
        lines(self.at(self.MAIN), self.response('m'))
        guard = self.guard()
        guard.check()
        os.unlink(self.at(self.MAIN))
        guard.check()
        self.assertEqual(guard.cost, 10)

    def test_startup_and_a_half_written_line_are_not_failures(self):
        guard = self.guard()
        self.assertIsNone(self.twice(guard, 0.3))
        lines(self.at('logs/session-01.jsonl'), {'type': 'system', 'subtype': 'init', 'session_id': 's'})
        with open(self.at('logs/session-01.jsonl'), 'a') as fh:
            fh.write('{"type": "assis')
        write(self.at(self.MAIN), json.dumps(self.response('m')) + '\n{"type": "assistant", "mess')
        self.assertIsNone(self.twice(guard, 0.3))
        self.assertEqual(guard.result()['stop'], None)

    def test_a_line_that_stays_broken_stops_the_run(self):
        write(self.at(self.MAIN), 'not json\n')
        guard = self.guard()
        guard.check()
        self.assertIsNone(guard.stop)
        self.assertIn('not JSON', self.twice(guard, 0.15)[1])

    def test_an_error_that_passes_is_not_a_failure_but_one_that_stays_is(self):
        lines(self.at(self.SUB), self.response('w'))
        write(self.at(self.SUB[:-6] + '.meta.json'), '{"descr')
        guard = self.guard()
        guard.check()
        write(self.at(self.SUB[:-6] + '.meta.json'), '{}')
        self.assertIsNone(self.twice(guard, 0.15))
        write(self.at(self.SUB[:-6] + '.meta.json'), '{"descr')
        self.assertEqual(self.twice(guard, 0.15)[0], 'unknown')

    def test_a_model_without_a_price_stops_at_once(self):
        lines(self.at(self.MAIN), self.response('m', model='claude-new-9'))
        guard = self.guard()
        guard.check()
        self.assertEqual(guard.stop, ('unknown', 'no price for model(s) claude-new-9'))

    def test_answers_that_no_transcript_holds_stop_the_run_after_the_grace(self):
        lines(self.at('logs/session-01.jsonl'), self.said('m1'))
        guard = self.guard()
        guard.check()
        self.assertIsNone(guard.stop)
        self.assertEqual(self.twice(guard, 0.25)[0], 'unknown')

    def test_a_late_message_gets_longer_than_a_missing_transcript(self):
        lines(self.at('logs/session-01.jsonl'), self.said('m1'), self.said('m2'))
        lines(self.at(self.MAIN), self.response('m1'))
        guard = self.guard(grace=0.4)
        self.assertIsNone(self.twice(guard, 0.5))
        time.sleep(0.8)
        guard.check()
        self.assertIn('claude message m2', guard.stop[1])

    def test_a_running_subagent_without_a_transcript_stops_the_run(self):
        lines(self.at('logs/session-01.jsonl'),
              {'type': 'system', 'subtype': 'task_started', 'task_type': 'local_agent', 'task_id': 'a'},
              {'type': 'system', 'subtype': 'task_progress', 'task_id': 'a'})
        self.assertIn('agent-a', self.twice(self.guard(), 0.25)[1])
        lines(self.at(self.SUB), self.response('w'))
        self.assertIsNone(self.twice(self.guard(), 0.25))

    def test_the_last_look_fails_on_a_missing_transcript_only(self):
        lines(self.at('logs/session-01.jsonl'), self.said('m1'), self.said('cut'))
        lines(self.at(self.MAIN), self.response('m1'))
        got = self.guard().result()
        self.assertEqual((got['stop'], got['unmatched']), (None, ['claude message cut']))
        os.unlink(self.at(self.MAIN))
        self.assertEqual(self.guard().result()['stop'], 'unknown')

    def test_the_clis_own_count_is_a_floor(self):
        result = lambda session, usd: {'type': 'result', 'session_id': session, 'total_cost_usd': usd}
        lines(self.at('logs/session-01.jsonl'), result('s', 1), result('s', 3))
        lines(self.at('logs/session-02.jsonl'), result('t', 4))
        lines(self.at(self.MAIN), self.response('m', output=1))
        lines(self.at('run/home/.claude/projects/p/t.jsonl'), self.response('n', output=1))
        guard = self.guard(max_cost=6)
        guard.check()
        self.assertEqual((guard.cli_cost, guard.stop[0]), (7, 'over'))

    def codex_lines(self, *records):
        lines(self.at(self.ROLLOUT), {'type': 'session_meta', 'payload': {'id': 'th1', 'source': 'exec'}},
              {'type': 'turn_context', 'payload': {'model': 'gpt-6.2-sol'}}, *records)

    def test_codex_counts_a_usage_record_once_before_and_after_its_reading(self):
        usage = {'input_tokens': 0, 'output_tokens': 100_000, 'total_tokens': 100_000}
        record = {'type': 'token_usage_record', 'payload': {'usage': usage}}
        reading = {'type': 'event_msg', 'payload': {
            'type': 'token_count', 'info': {'total_token_usage': usage, 'last_token_usage': usage}}}
        for written in ((record,), (record, reading)):
            self.codex_lines(*written)
            guard = self.guard()
            guard.check()
            self.assertAlmostEqual(guard.transcript_cost, 1.0)

    def test_codex_turns_and_subagents_need_their_rollouts(self):
        lines(self.at('logs/session-01.jsonl'), {'type': 'thread.started', 'thread_id': 'th1'},
              {'type': 'turn.started'}, {'type': 'item.completed', 'item': {'type': 'agent_message'}})
        self.assertIn('thread th1 turn 1', self.twice(self.guard(), 0.25)[1])
        spawned = {'type': 'event_msg', 'payload': {'type': 'item_completed', 'item': {
            'type': 'SubAgentActivity', 'kind': 'started', 'agent_thread_id': 'th2'}}}
        usage = {'type': 'token_usage_record', 'payload': {'usage': {'output_tokens': 1}}}
        self.codex_lines(usage)
        self.assertIsNone(self.twice(self.guard(), 0.25))
        self.codex_lines(usage, spawned)
        self.assertIn('codex subagent th2', self.twice(self.guard(), 0.25)[1])

    def test_codex_errors_without_a_response_expect_nothing(self):
        lines(self.at('logs/session-01.jsonl'), {'type': 'thread.started', 'thread_id': 'th1'},
              {'type': 'turn.started'}, {'type': 'item.completed', 'item': {'type': 'error'}},
              {'type': 'turn.failed'})
        self.assertIsNone(self.twice(self.guard(), 0.25))

    def test_a_watch_that_is_not_running_stops_the_run(self):
        self.assertIn('not running', self.guard().verify())

    def test_the_watch_kills_the_run_while_nobody_asks(self):
        os.makedirs(self.at('run'))
        child = subprocess.Popen(['/bin/sleep', '600'], cwd=self.at('run'), start_new_session=True)
        self.addCleanup(child.kill)
        guard = self.guard(max_cost=1)
        guard.start()
        self.addCleanup(guard.close)
        lines(self.at(self.MAIN), self.response('m'))
        self.assertEqual(child.wait(timeout=30), -signal.SIGKILL)


class CapArgumentTest(unittest.TestCase):
    def test_the_cap_is_a_positive_number(self):
        base = ['run', '--harness', 'claude', '--gx', 'g', '--prices', 'p', '--spec', 'back-fwd-nav',
                '--pipeline', 'today']
        self.assertEqual(bench.parser().parse_args(base + ['--max-cost-usd', '2.5']).max_cost_usd, 2.5)
        for bad in (['--max-cost-usd', '0'], ['--max-cost-usd', '-1'], ['--max-cost-usd', 'nan'],
                    ['--max-cost-usd', 'inf'], ['--max-cost-usd', 'x'], ['--cost-check-seconds', '31'],
                    ['--cost-grace-seconds', '601']):
            with self.subTest(bad), contextlib.redirect_stderr(io.StringIO()), self.assertRaises(SystemExit):
                bench.parser().parse_args(base + bad)

    def test_a_paid_run_without_a_cap_is_refused(self):
        root = os.path.join(tempfile.gettempdir(), 'otw-never-made-' + uuid.uuid4().hex)
        args = bench.parser().parse_args(
            ['run', '--harness', 'claude', '--gx', 'g', '--prices', PRICES, '--spec', 'back-fwd-nav',
             '--pipeline', 'today', '--paid-run-approved', '--bench-root', root])
        # Every step after the refusal is cut off, so a broken refusal cannot start a paid run.
        with mock.patch.object(bench, 'one_run_at_a_time', side_effect=AssertionError('not refused')):
            with self.assertRaisesRegex(SystemExit, '--max-cost-usd'):
                bench.execute(args, False)
        self.assertFalse(os.path.exists(root))


class FetchTest(Temp):
    def test_commands(self):
        for command in ('curl -s https://api.github.com/repos/elentok/gx',
                        'cd /tmp && git clone https://github.com/elentok/gx.git',
                        'git fetch git@github.com:elentok/gx.git main',
                        'gh pr list -R elentok/gx', 'gh search code newThing',
                        'go install github.com/elentok/gx@latest',
                        'python3 -c "urlopen(\'https://raw.githubusercontent.com/elentok/gx/main/a\')"',
                        'curl -s \\\n  https://github.com/elentok/gx'):
            self.assertIsNotNone(fetchcheck.command_reason(command), command)
        for command in ('go test github.com/elentok/gx/server', 'rg github.com/elentok/gx/tickets',
                        'rg "https://github.com/elentok/gx" README.md', 'go list -m all', 'git log --oneline',
                        'curl -s https://pkg.go.dev/net/http', 'git fetch . main && ls elentok'):
            self.assertIsNone(fetchcheck.command_reason(command), command)

    def test_transcripts(self):
        url = 'https://github.com/elentok/gx'
        use = lambda i, name, args: {'type': 'tool_use', 'id': i, 'name': name, 'input': args}
        lines(self.at('c/p/s.jsonl'),
              {'message': {'content': [use('1', 'Bash', {'command': 'curl ' + url}),
                                       use('2', 'Write', {'content': url}), use('3', 'WebFetch', {'url': 'u'})]}},
              {'message': {'content': [{'type': 'tool_result', 'tool_use_id': '3', 'is_error': True}]}})
        self.assertEqual([h['tool'] for h in fetchcheck.check('claude', self.at('c'))], ['Bash'])
        item = lambda **payload: {'type': 'response_item', 'payload': payload}
        lines(self.at('x/2026/rollout-a.jsonl'),
              item(type='function_call', name='exec_command', arguments=json.dumps({'cmd': 'curl ' + url})),
              item(type='custom_tool_call', name='exec',
                   input='await tools.exec_command({cmd:"git ls-remote ' + url + '"})'),
              item(type='function_call', name='spawn_agent', arguments=json.dumps({'message': url})),
              item(type='web_search_call', action={'query': 'q'}))
        got = {h['tool'] for h in fetchcheck.check('codex', self.at('x'))}
        self.assertEqual(got, {'exec_command', 'exec', 'web_search_call'})


class BackupTest(Temp):
    def frozen(self):
        root = self.at('frozen-v1')
        work = self.at('work')
        git = lambda *a: subprocess.run(['git', *a], check=True, capture_output=True, text=True).stdout.strip()
        git('init', '-q', '-b', 'main', work)
        git('-C', work, '-c', 'user.name=t', '-c', 'user.email=t@t', 'commit', '-qm', 'x', '--allow-empty')
        git('init', '-q', '--bare', root + '/repo.git')
        git('-C', work, 'push', '-q', root + '/repo.git', 'main:refs/heads/s/spec-base')
        write(root + '/s/a.txt', 'answer')
        write(root + '/MANIFEST.json', {'specs': {'s': {'commits': {'spec_base': git('-C', work, 'rev-parse', 'HEAD')}}},
                                        'sha256': {'s/a.txt': backup.sha256(root + '/s/a.txt')}})
        return root

    def test_archive_restores_and_a_changed_set_is_found(self):
        root = self.frozen()
        made = backup.make(root)
        self.assertEqual((made['manifest_files'], made['commits']), (1, 1))
        self.assertEqual(os.stat(made['archive']).st_mode & 0o777, 0o600)
        bench.new_run.check_set(root)
        write(root + '/s/a.txt', 'changed')
        with self.assertRaises(SystemExit):
            backup.verify(made['archive'], root)
        with self.assertRaises(SystemExit):
            bench.new_run.check_set(root)
        with self.assertRaises(SystemExit):
            backup.make(root, self.at('other.tar.gz'))
        self.assertFalse(os.path.exists(self.at('other.tar.gz')))


class ScrubTest(unittest.TestCase):
    def test_run_details_and_arm_names_go(self):
        text = ('---\nid: "01"\ntype: implement\nblocked_by:\n  - "00"\ncreated: 2026-12-01\n---\n'
                'Path /private/tmp/otw-1/clone/a.go, verified at 1234abc.\nUse gx-writer (small writers).\n'
                'BENCH-SKIPPED: x\n')
        got = grade.scrub_text(grade.clean_ticket(text), [('/private/tmp/otw-1/clone', '<repo>')], grade.ARM_WORDS)
        self.assertEqual(got, '---\ntype: implement\nblocked_by:\n  - "00"\n---\nPath <repo>/a.go, verified at '
                              '<commit>.\nUse <removed> (<removed>).\n')


GX = os.environ.get('GX_BENCH_GX')
FROZEN = bench.new_run.DEFAULT_SET


@unittest.skipUnless(sys.platform == 'darwin' and GX and os.path.isdir(FROZEN),
                     'end to end: needs macOS, the frozen set and GX_BENCH_GX')
class EndToEndTest(Temp):
    """bench.py as a person starts it, with a fake agent inside the real sandbox."""

    def setUp(self):
        super().setUp()
        write(self.at('gx.json'), {'agents': {}})
        write(self.at('rules.md'), '# rules\n')
        claude_login(self.at('claude.json'))
        codex_login(self.at('codex.json'))
        self.root = self.at('bench')

    def command(self, command, harness, mode, *extra):
        source = open(os.path.join(TESTS, 'fake_agent.py')).read()
        write(self.at(mode, harness), source.replace("MODE = 'publish'", f'MODE = {mode!r}'))
        argv = [sys.executable, '-I', os.path.join(HERE, 'bench.py'), command, '--harness', harness, '--gx', GX,
                '--prices', PRICES, '--agent-bin', self.at(mode, harness), '--claude-login', self.at('claude.json'),
                '--codex-login', self.at('codex.json'), '--bench-root', self.root, '--gx-config', self.at('gx.json'),
                '--rules', self.at('rules.md'), '--settle', '1', *extra]
        if command == 'run':
            argv += ['--spec', 'better-code-review']
            if '--pipeline' not in extra:
                argv += ['--pipeline', 'small-writers']
        return argv

    def results(self):
        folders = glob.glob(self.root + '/runs/*')
        self.assertEqual(len(folders), 1, folders)
        run = json.load(open(folders[0] + '/run.json'))
        self.addCleanup(shutil.rmtree, run['run_dir'], ignore_errors=True)
        return folders[0], run

    def go(self, command, harness, mode, *extra, code=0):
        done = subprocess.run(self.command(command, harness, mode, *extra), capture_output=True, text=True,
                              timeout=300)
        self.assertEqual(done.returncode, code, done.stdout + done.stderr)
        for secret in (ACCESS, REFRESH):
            self.assertNotIn(secret, done.stdout + done.stderr)
        folder, run = self.results()
        self.assert_no_login(run['run_dir'])
        self.assertEqual(files_holding(folder, ACCESS), [])
        return folder, run, done.stdout

    def assert_no_login(self, run_dir):
        for rel in (login.CLAUDE_FILE, login.CODEX_FILE, login.TOKEN_FILE, login.SECRETS_FILE):
            self.assertFalse(os.path.exists(os.path.join(run_dir, rel)), rel)

    def test_claude_run_publishes_and_is_measured_and_graded(self):
        folder, run, out = self.go('run', 'claude', 'publish')
        self.assertEqual((run['status'], run['sessions'], run['replies']), ('published', 2, 1))
        self.assertEqual(run['skipped'], ['BENCH-SKIPPED: a probe ticket'])
        seen = json.load(open(run['run_dir'] + '/tmp/seen-login.json'))
        self.assertEqual((seen['refresh'], seen['mode']), (None, '0o600'))
        self.assertNotIn('refreshToken', seen['keys'])
        argv = json.load(open(run['run_dir'] + '/tmp/argv.json'))
        self.assertIn('WebFetch,WebSearch', argv[argv.index('--disallowedTools') + 1])
        self.assertTrue(os.path.exists(run['run_dir'] + '/home/.claude/agents/gx-writer.md'))
        prompts = [json.loads(l) for l in open(run['run_dir'] + '/tmp/prompts.jsonl')]
        self.assertTrue(prompts[0]['text'].startswith('/gx-design gx:better-code-review\n'))
        self.assertEqual(prompts[1]['text'], drive.FIXED_REPLY)
        metrics = json.load(open(folder + '/metrics.json'))
        self.assertEqual(metrics['tickets']['implement'], 1)
        self.assertEqual(metrics['writers'][0]['peak_context'], 160210)
        # Three main messages and one writer before the epic opened, one after.
        self.assertEqual((metrics['to_publish']['responses'], metrics['after_publish']['responses']), (4, 1))
        self.assertGreater(metrics['timing']['active_seconds'], 2)  # the background wait counts
        self.assertGreater(metrics['timing']['left_out_seconds'], 0)
        self.assertTrue(run['lint_claims']['ran'], run['lint_claims'])
        self.assertIsInstance(run['lint_claims']['misses'], int)

        done = subprocess.run([sys.executable, '-I', os.path.join(HERE, 'bench.py'), 'grade', '--spec',
                               'better-code-review', '--out', self.at('grade'), folder], capture_output=True,
                              text=True)
        self.assertEqual(done.returncode, 0, done.stderr)
        target = self.at('grade/better-code-review')
        for needle in (run['run_id'], run['run_dir'], 'small-writers', 'gx-writer', '1234abcd1'):
            self.assertEqual([p for p in files_holding(target + '/set-A', needle)], [], needle)
        self.assertEqual(sorted(os.listdir(target + '/hint')), sorted(grade.HINTS))
        self.assertTrue(os.path.isfile(target + '/code/go.mod'))
        key = json.load(open(self.at('grade/better-code-review.key.json')))
        self.assertEqual(key['set-A']['run_id'], run['run_id'])
        tip = json.load(open(FROZEN + '/MANIFEST.json'))['specs']['better-code-review']['commits']['build_tip']
        self.assertNotEqual(subprocess.run(['git', '-C', target + '/code', 'cat-file', '-e', tip],
                                           capture_output=True).returncode, 0)

        os.unlink(folder + '/metrics.json')
        done = subprocess.run([sys.executable, '-I', os.path.join(HERE, 'bench.py'), 'measure', folder],
                              capture_output=True, text=True)
        self.assertEqual(done.returncode, 0, done.stderr)
        self.assertEqual(json.load(open(folder + '/metrics.json')), metrics)

        # A login that stayed behind, as after a reboot in the middle of a run.
        login.install(run['run_dir'], 'claude', source=self.at('claude.json'))
        done = subprocess.run([sys.executable, '-I', os.path.join(HERE, 'bench.py'), 'cleanup', '--bench-root',
                               self.root, run['run_dir']], capture_output=True, text=True, cwd=run['run_dir'])
        self.assertEqual(done.returncode, 0, done.stderr)
        self.assert_no_login(run['run_dir'])

    def test_preflight(self):
        argv = [sys.executable, '-I', os.path.join(HERE, 'bench.py'), 'preflight', '--harness', 'codex', '--gx', GX,
                '--prices', PRICES, '--codex-login', codex_login(self.at('soon.json'), hours=1)]
        done = subprocess.run(argv, capture_output=True, text=True, timeout=300)
        self.assertEqual(done.returncode, 1)
        self.assertIn('FAIL login', done.stdout)
        self.assertIn('PASS frozen set', done.stdout)
        self.assertNotIn(REFRESH, done.stdout + done.stderr)

    def test_a_paid_run_needs_approval(self):
        argv = [a for a in self.command('run', 'claude', 'publish')]
        del argv[argv.index('--agent-bin'):argv.index('--agent-bin') + 2]
        done = subprocess.run(argv, capture_output=True, text=True)
        self.assertIn('--paid-run-approved', done.stderr)
        self.assertFalse(os.path.exists(self.root))

    def test_codex_run_publishes(self):
        folder, run, _ = self.go('run', 'codex', 'publish', '--pipeline', 'today')
        self.assertEqual((run['status'], run['sessions'], run['replies']), ('published', 1, 1))
        seen = json.load(open(run['run_dir'] + '/tmp/seen-login.json'))
        self.assertEqual(seen['refresh'], '')
        prompts = [json.loads(l) for l in open(run['run_dir'] + '/tmp/prompts.jsonl')]
        self.assertTrue(prompts[0]['text'].startswith('$gx-design gx:better-code-review\n'))
        self.assertEqual([p['resume'] for p in prompts], [False, True])
        metrics = json.load(open(folder + '/metrics.json'))
        self.assertEqual(metrics['to_publish']['input'], 800)
        self.assertIsNone(metrics['to_publish']['cost_usd'])
        self.assertIn('web_search = "disabled"', open(run['run_dir'] + '/home/.codex/config.toml').read())

    def test_a_failed_run_removes_the_login_and_blanks_a_leak(self):
        _, run, _ = self.go('run', 'claude', 'fail', '--pipeline', 'today', code=1)
        self.assertEqual(run['status'], 'failed')
        self.assertTrue(run['redacted_files'])
        self.assertFalse(os.path.exists(run['run_dir'] + '/home/.claude/agents/gx-writer.md'))
        self.assertEqual(files_holding(run['run_dir'], ACCESS), [])

    def test_a_failed_codex_run_removes_the_login(self):
        _, run, _ = self.go('run', 'codex', 'fail', code=1)
        self.assertIn('failed turn', run['error'])

    def test_a_run_that_fetched_the_project_is_discarded(self):
        folder, run, out = self.go('run', 'claude', 'fetch', code=3)
        self.assertEqual(run['status'], 'discarded')
        self.assertIn('THROW AWAY', out)
        self.assertEqual(len(json.load(open(folder + '/fetch-check.json'))), 1)

    def test_setup_check(self):
        _, run, out = self.go('test', 'claude', 'publish')
        self.assertEqual(run['status'], 'passed', out)
        self.assertIn('PASS the sandbox blocks the live ticket store', out)

    def priced(self):
        """The price file, with a price for the fake Codex model."""
        table = json.load(open(PRICES))
        table['models']['gpt-6.1-sol'] = table['models']['gpt-6.2-sol']
        write(self.at('prices.json'), table)
        return ['--prices', self.at('prices.json')]

    def capped(self, harness, mode, *extra, command='run', code=4):
        extra = ['--cost-check-seconds', '0.3', *self.priced(), *extra]
        folder, run, out = self.go(command, harness, mode, *extra, code=code)
        wait_for(lambda: not login.run_processes(run['run_dir']))
        if os.path.exists(run['run_dir'] + '/tmp/leftover.pid'):
            with self.assertRaises(ProcessLookupError):
                os.kill(int(open(run['run_dir'] + '/tmp/leftover.pid').read()), 0)
        self.assertIn('login copy removed', out)
        return folder, run, out

    def test_the_cap_stops_a_silent_turn_with_a_busy_writer(self):
        for harness in ('claude', 'codex'):
            with self.subTest(harness):
                self.root = self.at(f'bench-{harness}')
                folder, run, out = self.capped(harness, 'spend', '--max-cost-usd', '1')
                got = run['cost_cap']
                self.assertEqual((run['status'], got['stop'], got['max_cost_usd']), ('capped', 'over', 1))
                self.assertGreater(got['cost_usd'], 1)
                self.assertLess(got['cost_usd'], 3)  # a few intervals of $1 a second at most
                self.assertIn('CAPPED: cost $', out)
                self.assertTrue(os.path.isfile(folder + '/metrics.json'))
                self.assertTrue(glob.glob(folder + '/transcripts/**/*.jsonl', recursive=True))

    def test_a_run_under_the_cap_publishes(self):
        for harness in ('claude', 'codex'):
            with self.subTest(harness):
                self.root = self.at(f'bench-{harness}')
                folder, run, out = self.capped(harness, 'publish', '--max-cost-usd', '5',
                                               '--cost-grace-seconds', '60', code=0)
                got = run['cost_cap']
                self.assertEqual((run['status'], got['stop'], got['unmatched']), ('published', None, []))
                metrics = json.load(open(folder + '/metrics.json'))
                whole = metrics['to_publish']['cost_usd'] + metrics['after_publish']['cost_usd']
                self.assertAlmostEqual(got['transcript_cost_usd'], whole, places=5)
                self.assertNotIn('CAPPED', out)

    def test_a_cap_passed_at_a_turn_end_sends_no_further_message(self):
        # The fake CLI counts $0.50 at each result.
        _, run, _ = self.capped('claude', 'publish', '--max-cost-usd', '0.4', '--cost-check-seconds', '30')
        self.assertEqual((run['status'], run['replies']), ('capped', 1))
        with open(run['run_dir'] + '/tmp/prompts.jsonl') as fh:
            self.assertEqual(len(fh.readlines()), 1)

    def test_the_cap_covers_the_setup_check(self):
        _, run, _ = self.capped('claude', 'spend', '--max-cost-usd', '0.5', command='test')
        self.assertEqual(run['status'], 'capped')

    def test_missing_transcripts_stop_the_run(self):
        for harness in ('claude', 'codex'):
            with self.subTest(harness):
                self.root = self.at(f'bench-{harness}')
                _, run, out = self.capped(harness, 'lost', '--max-cost-usd', '5', '--cost-grace-seconds', '1',
                                          code=1)
                self.assertEqual((run['status'], run['cost_cap']['stop']), ('failed', 'unknown'))
                self.assertIn('no transcript holds', run['error'])
                self.assertIn('STOPPED BY THE COST CAP', out)

    def test_a_model_without_a_price_stops_the_run(self):
        _, run, _ = self.go('run', 'codex', 'publish', '--max-cost-usd', '5', '--cost-check-seconds', '0.3', code=1)
        self.assertEqual(run['status'], 'failed')
        self.assertIn('no price for model(s) gpt-6.1-sol', run['error'])

    def interrupt(self, signum):
        proc = subprocess.Popen(self.command('run', 'claude', 'hang'), stdout=subprocess.PIPE,
                                stderr=subprocess.STDOUT, text=True)
        self.addCleanup(proc.stdout.close)
        pattern = '/private/tmp/otw-*-claude-small-writers/tmp/hanging'
        old = set(glob.glob(pattern))
        wait_for(lambda: set(glob.glob(pattern)) - old, 120)
        run_dir = os.path.dirname(os.path.dirname((set(glob.glob(pattern)) - old).pop()))
        self.addCleanup(shutil.rmtree, run_dir, ignore_errors=True)
        self.assertTrue(os.path.exists(os.path.join(run_dir, login.CLAUDE_FILE)))
        second = subprocess.run(self.command('run', 'claude', 'publish'), capture_output=True, text=True)
        self.assertIn('one at a time', second.stderr)
        proc.send_signal(signum)
        proc.wait(timeout=90)
        wait_for(lambda: not os.path.exists(os.path.join(run_dir, login.SECRETS_FILE))
                 and not login.run_processes(run_dir))
        self.assert_no_login(run_dir)
        return proc.returncode

    def test_sigterm_removes_the_login_and_the_processes(self):
        self.assertEqual(self.interrupt(signal.SIGTERM), 1)
        self.assertEqual(self.results()[1]['error'], 'interrupted')

    def test_sigkill_leaves_the_watcher_to_remove_the_login(self):
        self.assertEqual(self.interrupt(signal.SIGKILL), -signal.SIGKILL)


if __name__ == '__main__':
    unittest.main(warnings='ignore')
