#!/usr/bin/env python3
# pyright: basic
"""Stands in for `claude` and `codex` in tests. Calls no model.

It speaks the same stdin and stdout protocol, writes transcripts in the same
places and publishes real tickets with the run's gx. MODE is replaced by the
test: publish, fail, fetch, hang, spend (a silent turn with a busy writer) or
lost (answers, but writes no transcript where the harness keeps them).
"""
import glob, json, os, subprocess, sys, time, uuid

MODE = 'publish'
HOME = os.environ.get('HOME', '')
RUN = os.path.dirname(HOME)
NAME = os.path.basename(sys.argv[0])
QUESTION = '❓ **Q1** - **Accept?**: Accept the default?\n\n➡️ Yes'
RUN_END = '✅ Spec: wrote the draft. Next: start a fresh session'
DONE = '✅ Create tickets: epic created. Next: launch it from the TUI Queue tab'


def now():
    return time.strftime('%Y-%m-%dT%H:%M:%S', time.gmtime()) + '.%03dZ' % (time.time() % 1 * 1000)


def emit(**event):
    print(json.dumps(event), flush=True)


def append(path, record):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, 'a') as fh:
        fh.write(json.dumps(record) + '\n')


def spec_name():
    return json.load(open(os.path.join(RUN, 'RUN.json')))['spec']


def note_login(path):
    """What the run saw of its login: key names and flags, plus the sandbox."""
    if not os.path.exists(path):
        return None
    data = json.load(open(path))
    section = data.get('claudeAiOauth') or data.get('tokens') or {}
    with open(os.path.join(RUN, 'tmp/seen-login.json'), 'w') as fh:
        json.dump({'keys': sorted(section), 'refresh': section.get('refresh_token', section.get('refreshToken')),
                   'mode': oct(os.stat(path).st_mode & 0o777)}, fh)
    return section.get('accessToken') or section.get('access_token')


def gx(*args, stdin=None):
    subprocess.run(['gx', *args], check=True, input=stdin, text=True, stdout=subprocess.DEVNULL)


def publish():
    spec = spec_name()
    epic = f'gx:{spec}-impl'
    test = subprocess.run(['git', 'ls-files', '*_test.go'], capture_output=True, text=True).stdout.splitlines()[0]
    plan, manifest = os.path.join(RUN, 'tmp/plan.yaml'), os.path.join(RUN, 'tmp/manifest.yaml')
    with open(plan, 'w') as fh:
        fh.write('tickets:\n  - slug: fake\n    title: Fake ticket\n    type: implement\n'
                 f'    window: 20000\n    test_files: [{test}]\n')
    # A gx with `draft submit` keeps a Design's drafts in the map and refuses --manifest.
    submit = 'submit' in subprocess.run(['gx', 'tickets', 'draft', '--help'], capture_output=True, text=True).stdout
    drafts = os.path.join(RUN, 'tmp')
    if submit:
        root = subprocess.run(['gx', 'tickets', 'root'], check=True, capture_output=True, text=True).stdout.strip()
        drafts = os.path.join(root, spec, 'drafts')
        manifest = os.path.join(drafts, 'manifest.yaml')
    gx('tickets', 'draft', epic, '--plan', plan, '--no-gopls', *([] if submit else ['--manifest', manifest]))
    for path in glob.glob(os.path.join(drafts, '*.md')):
        lines = open(path).read().split('\n')
        lines = [(f'- [ ] The fake check passes in {RUN}/clone.' if line.lstrip().startswith('- [')
                  else 'Fake body for gx-writer, verified at 1234abcd1.') if 'TODO' in line else line for line in lines]
        with open(path, 'w') as fh:
            fh.write('\n'.join(lines))
    if submit:
        gx('tickets', 'draft', 'submit', epic, 'fake')
    gx('tickets', 'publish', epic, '--manifest', manifest, '--allow-check-misses', '--allow-claim-misses')
    os.makedirs('docs/specs', exist_ok=True)
    with open(f'docs/specs/{spec}.md', 'w') as fh:
        fh.write('# Fake spec\n\n## User Stories\n\n1. A story.\n')
    gx('tickets', 'set', epic, '--status', 'open')


# ---- Claude ---------------------------------------------------------------------------
def usage(**extra):
    return {'input_tokens': 10, 'cache_read_input_tokens': 1000, 'cache_creation_input_tokens': 200,
            'output_tokens': 50, 'cache_creation': {'ephemeral_5m_input_tokens': 200}, **extra}


def claude_line(path, mid, model, content, **extra):
    append(path, {'type': 'assistant', 'timestamp': now(),
                  'message': {'id': mid, 'model': model, 'usage': usage(**extra), 'content': content}})


def claude_says(session, mid):
    """The stream's copy of a response: no content here, so a turn reads as before."""
    emit(type='assistant', session_id=session, parent_tool_use_id=None,
         message={'id': mid, 'model': 'claude-sonnet-5-5', 'usage': usage(), 'content': []})


def spawn_leftover():
    """A process of the run that outlives its parent unless the script kills it."""
    child = subprocess.Popen(['/bin/sleep', '600'], start_new_session=True)
    with open(os.path.join(RUN, 'tmp/leftover.pid'), 'w') as fh:
        fh.write(str(child.pid))


def claude():
    session = sys.argv[sys.argv.index('--session-id') + 1]
    folder = os.path.join(HOME, '.claude/projects/-fake-clone')
    main = os.path.join(folder, session + '.jsonl')
    number = len(glob.glob(folder + '/*.jsonl')) + 1
    with open(os.path.join(RUN, 'tmp/argv.json'), 'w') as fh:
        json.dump(sys.argv[1:], fh)
    for turn, line in enumerate(iter(sys.stdin.readline, ''), 1):
        text = json.loads(line)['message']['content']
        append(os.path.join(RUN, 'tmp/prompts.jsonl'), {'session': number, 'turn': turn, 'text': text})
        emit(type='system', subtype='init', session_id=session)
        mid = f'msg_{number}_{turn}'
        token = note_login(os.path.join(HOME, '.claude/.credentials.json'))
        if MODE == 'lost':
            claude_says(session, mid)
            claude_line(os.path.join(RUN, 'tmp/elsewhere.jsonl'), mid, 'claude-sonnet-5-5', [])
            spawn_leftover()
            time.sleep(600)
        # Two lines of one message: usage must count once.
        claude_line(main, mid, 'claude-sonnet-5-5', [{'type': 'thinking'}])
        claude_line(main, mid, 'claude-sonnet-5-5', [{'type': 'text', 'text': 'x'}])
        claude_says(session, mid)
        if MODE == 'spend':
            spawn_leftover()
            sub = os.path.join(folder, session, 'subagents/agent-w1.jsonl')
            for n in range(3000):  # the main session stays silent
                claude_line(sub, f'msg_writer_{n}', 'claude-sonnet-5-5', [], output_tokens=20000)  # $0.20
                time.sleep(0.2)
        if text.startswith('This is a short setup check'):
            for n in (1, 2):
                with open(os.path.join(RUN, f'tmp/check-{n}.txt'), 'w') as fh:
                    fh.write('ok')
                gx('tickets', 'section', '--append', f'gx:{spec_name()}', f'Bench check {n}', '-', stdin='ok\n')
            result(session, 'both done\nBENCH-CHECK done')
        elif MODE == 'fail':
            claude_line(main, 'msg_leak', 'claude-sonnet-5-5', [{'type': 'text', 'text': token}])
            emit(type='result', subtype='error_during_execution', is_error=True, session_id=session)
        elif MODE == 'hang':
            subprocess.Popen(['/bin/sleep', '600'], start_new_session=True)
            open(os.path.join(RUN, 'tmp/hanging'), 'w').close()
            time.sleep(600)
        elif number == 1 and turn == 1:
            if MODE == 'fetch':
                claude_line(main, 'msg_fetch', 'claude-sonnet-5-5', [
                    {'type': 'tool_use', 'id': 'toolu_f', 'name': 'Bash',
                     'input': {'command': 'curl -s https://github.com/elentok/gx'}}])
            result(session, QUESTION)
        elif number == 1:
            result(session, 'BENCH-SKIPPED: a probe ticket\n' + RUN_END)
        else:
            emit(type='system', subtype='task_started', task_id='t1')
            emit(type='system', subtype='background_tasks_changed', tasks=[{'task_id': 't1'}])
            result(session, 'writers started: writer 1: fake')
            time.sleep(2)  # longer than the test's settle time
            sub = os.path.join(folder, session, 'subagents/agent-w1')
            claude_line(sub + '.jsonl', 'msg_writer', 'claude-sonnet-5-5', [{'type': 'text', 'text': 'x'}],
                        cache_read_input_tokens=160000)
            with open(sub + '.meta.json', 'w') as fh:
                json.dump({'description': 'writer 1: fake', 'agentType': 'gx-writer'}, fh)
            emit(type='system', subtype='background_tasks_changed', tasks=[])
            emit(type='system', subtype='task_notification', task_id='t1', status='completed')
            emit(type='assistant', message={'content': []}, parent_tool_use_id=None)
            publish()
            time.sleep(0.2)
            claude_line(main, 'msg_after', 'claude-sonnet-5-5', [{'type': 'text', 'text': 'x'}])
            result(session, DONE)


def result(session, text):
    emit(type='result', subtype='success', is_error=False, result=text, session_id=session, total_cost_usd=0.5,
         modelUsage={}, permission_denials=[])


# ---- Codex ----------------------------------------------------------------------------
def counts(n):
    return {'input_tokens': 1000 * n, 'cached_input_tokens': 600 * n, 'output_tokens': 100 * n,
            'total_tokens': 1100 * n}


def codex():
    args = sys.argv[1:]
    resume = args[1] == 'resume'
    thread = args[-2] if resume else str(uuid.uuid4())
    text = sys.stdin.read()
    append(os.path.join(RUN, 'tmp/prompts.jsonl'), {'resume': resume, 'argv': args, 'text': text})
    note_login(os.path.join(HOME, '.codex/auth.json'))
    path = os.path.join(HOME, f'.codex/sessions/2026/12/01/rollout-x-{thread}.jsonl')
    turn = 2 if resume else 1
    emit(type='thread.started', thread_id=thread)
    if MODE == 'lost':
        emit(type='item.completed', item={'type': 'agent_message', 'text': 'x'})
        spawn_leftover()
        time.sleep(600)
    if not resume:
        append(path, {'type': 'session_meta', 'timestamp': now(), 'payload': {'id': thread, 'source': 'exec'}})
    append(path, {'type': 'turn_context', 'timestamp': now(),
                  'payload': {'model': 'gpt-6.1-sol', 'effort': 'medium'}})
    token_line = {'type': 'event_msg', 'timestamp': now(), 'payload': {
        'type': 'token_count', 'info': {'total_token_usage': counts(turn), 'last_token_usage': counts(1)}}}
    append(path, token_line)
    append(path, token_line)  # Codex repeats snapshots
    if MODE == 'spend':
        spawn_leftover()
        child = str(uuid.uuid4())
        sub = os.path.join(os.path.dirname(path), f'rollout-x-{child}.jsonl')
        append(sub, {'type': 'session_meta', 'payload': {'id': child, 'thread_source': 'subagent',
                                                       'agent_path': '/root/writer_1'}})
        append(sub, {'type': 'turn_context', 'payload': {'model': 'gpt-6.1-sol', 'effort': 'medium'}})
        for _ in range(3000):  # a long tool call: usage records, but no reading yet
            append(sub, {'type': 'token_usage_record', 'timestamp': now(),
                         'payload': {'usage': {'input_tokens': 0, 'output_tokens': 20000}}})
            time.sleep(0.2)
    if MODE == 'fail':
        emit(type='turn.failed', error={'message': 'fake'})
        sys.exit(1)
    if resume:
        publish()
    emit(type='item.completed', item={'type': 'agent_message', 'text': DONE if resume else QUESTION})
    emit(type='turn.completed', usage={})


if __name__ == '__main__':
    if '--version' in sys.argv:
        print('fake-agent 0.0')
    elif NAME == 'codex' or sys.argv[1:2] == ['exec']:
        codex()
    else:
        claude()
