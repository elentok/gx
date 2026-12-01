#!/usr/bin/env python3
# pyright: basic
"""Runs one ticket-writing pipeline on one frozen spec and measures it. macOS only.

  preflight  check inputs and logins, start no agent
  test       PAID: one short setup check on one harness
  run        PAID: spec step to published tickets
  measure    compute a saved run's numbers again
  grade      write the blind grader input for one spec
  backup     archive the frozen set and check it
  cleanup    kill leftovers and remove the login copy of a run folder

Run: python3 -I bench.py <command> --help
Exit codes of run and test: 0 good, 1 failed, 3 discarded (the run fetched the project),
4 capped (stopped or ended over --max-cost-usd).
"""
import argparse, contextlib, datetime, fcntl, glob, importlib.util, json, os, re, shutil, signal, subprocess, sys

sys.dont_write_bytecode = True
HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)  # python3 -I leaves the script's folder out
import backup, cap, drive, fetchcheck, grade, login, measure  # noqa: E402

HOME = os.path.expanduser('~')
BENCH_ROOT = os.path.join(HOME, '.local/share/gx-bench/optimize-ticket-writing')
PIPELINES = ('today', 'small-writers', 'spec-slicing')
LOGINS = {'claude': login.CLAUDE_KEYCHAIN,  # on macOS the file under ~/.claude can be stale
          'codex': os.path.join(HOME, '.codex/auth.json')}
TRANSCRIPTS = {'claude': 'home/.claude/projects', 'codex': 'home/.codex/sessions'}
LEAN_AGENT = os.path.join(HERE, 'agents/gx-writer.md')
DENY_RULES = ['WebFetch', 'WebSearch', 'Bash(npx:*)', 'Bash(bunx:*)', 'Bash(pnpm dlx:*)']
TEST_CAP_USD = 1.0  # the cap of a paid `test` that names none

_spec = importlib.util.spec_from_file_location(
    'otw_new_run', os.path.join(HERE, '../optimize-ticket-writing-04/new_run.py'))
new_run = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(new_run)


def save_json(path, value):
    with open(path, 'w') as fh:
        json.dump(value, fh, indent=2)
        fh.write('\n')


@contextlib.contextmanager
def one_run_at_a_time(root):
    os.makedirs(root, mode=0o700, exist_ok=True)
    with open(os.path.join(root, 'run.lock'), 'a') as fh:
        try:
            fcntl.flock(fh, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            raise SystemExit('another benchmark run holds the lock; runs go one at a time')
        yield


def inside(run_dir, *args):
    """A command inside the run's sandbox."""
    done = subprocess.run([os.path.join(run_dir, 'run.sh'), *args], capture_output=True, text=True, errors='replace')
    return done.returncode, done.stdout, done.stderr


def prepare_home(run_dir, harness, lean_writer):
    """The harness settings of the run home: web tools off, and the lean writer."""
    if harness == 'claude':
        path = os.path.join(run_dir, 'home/.claude/settings.json')
        settings = {}
        if os.path.exists(path):
            with open(path) as fh:
                settings = json.load(fh)
        permissions = settings.setdefault('permissions', {})
        permissions['deny'] = sorted(set(permissions.get('deny', []) + DENY_RULES))
        save_json(path, settings)
        if lean_writer:
            target = os.path.join(run_dir, 'home/.claude/agents/gx-writer.md')
            os.makedirs(os.path.dirname(target), exist_ok=True)
            shutil.copy(LEAN_AGENT, target)
            if not os.path.exists(os.path.join(run_dir, 'home/.claude/skills/gx-unslop/SKILL.md')):
                raise SystemExit('the gx binary installed no gx-unslop skill, so the lean writer cannot preload it')
    else:
        path = os.path.join(run_dir, 'home/.codex/config.toml')
        old = ''
        if os.path.exists(path):
            with open(path) as fh:
                old = fh.read()
        # Top-level keys must come before the first table.
        top = '' if re.search(r'(?m)^web_search\s*=', old) else 'web_search = "disabled"\n'
        trust = f'\n[projects."{run_dir}/clone"]\ntrust_level = "trusted"\n'
        with open(path, 'w') as fh:
            fh.write(top + old + trust)


def worker_model(run_dir, harness):
    gx = os.path.join(run_dir, 'bin/gx')
    code, out, err = inside(run_dir, gx, 'agent', 'model', 'worker')
    if code:
        raise SystemExit(f'gx agent model failed: {err.strip()[-300:]}')
    words = out.split()
    model = words[0] if words else None
    effort = words[1] if len(words) > 1 else None
    if harness == 'claude':
        # gx prints no effort for Claude, so read it where gx reads it.
        with open(os.path.join(run_dir, 'home/.config/gx/config.json')) as fh:
            config = json.load(fh)
        effort = ((config.get('agents') or {}).get('claude') or {}).get('effort') or 'medium'
    return model, effort


def check_keychain(run_dir):
    """A run must not see the live keychain: Claude would use the live login, with its
    refresh token. With a new HOME only the system keychain is listed."""
    code, out, err = inside(run_dir, '/usr/bin/security', 'list-keychains')
    if code:
        raise SystemExit(f'cannot list the keychains inside the run: {err.strip()[-300:]}')
    if HOME in out:
        raise SystemExit('the run can see a keychain of the real home; no login was copied')


def pick_login(args):
    return args.claude_login if args.harness == 'claude' else args.codex_login


def collect(run_dir, results, harness, spec, head):
    """Copies what a later step needs out of /private/tmp, after the login is gone."""
    for source, name in ((TRANSCRIPTS[harness], 'transcripts'), ('store', 'store')):
        folder = os.path.join(run_dir, source)
        if os.path.isdir(folder):
            shutil.copytree(folder, os.path.join(results, name), symlinks=True, dirs_exist_ok=True,
                            ignore=shutil.ignore_patterns('*.lock', '.git'))
        else:
            os.makedirs(os.path.join(results, name), exist_ok=True)
    specs = os.path.join(run_dir, 'clone/docs/specs')
    os.makedirs(os.path.join(results, 'spec'), exist_ok=True)
    for path in glob.glob(os.path.join(specs, spec + '.*')):
        shutil.copy(path, os.path.join(results, 'spec'))
    patch = subprocess.run(['git', '-C', os.path.join(run_dir, 'clone'), 'diff', '--binary', head],
                           capture_output=True)
    with open(os.path.join(results, 'clone.patch'), 'wb') as fh:
        fh.write(patch.stdout)


def lint_claims(run_dir, spec, lint_gx, results):
    """The grading rules leave lint-claims misses to a script."""
    if lint_gx:
        gx = os.path.join(run_dir, 'bin/lint-gx')
        shutil.copy(os.path.realpath(lint_gx), gx)
        os.chmod(gx, 0o700)
    else:
        gx = os.path.join(run_dir, 'bin/gx')
    code, out, err = inside(run_dir, gx, 'tickets', 'lint-claims', f'gx:{spec}-impl')
    with open(os.path.join(results, 'lint-claims.txt'), 'w') as fh:
        fh.write(out + err)
    ran = out.startswith('lint-claims: checked')
    return {'ran': ran, 'exit': code, 'misses': len(re.findall(r'(?m)^miss: ', out)) if ran else None,
            'gx': inside(run_dir, gx, '--version')[1].strip()}


def map_tickets(store, spec):
    return {os.path.basename(p) for p in glob.glob(os.path.join(store, 'gx', spec, 'issues/*.md'))}


def measure_results(results, prices_path=None):
    with open(os.path.join(results, 'run.json')) as fh:
        run = json.load(fh)
    prices = measure.load_prices(prices_path or os.path.join(results, 'prices.json'))
    metrics = measure.measure(
        run['harness'], os.path.join(results, 'transcripts'),
        os.path.join(results, 'store/gx', f'{run["spec"]}-impl'), prices, run['opened_at'],
        run['timing']['active_seconds'], run['checker_pattern'])
    metrics['timing'] = run['timing']
    # The CLI's own count also holds calls that no transcript records.
    metrics['cli_reported'] = (run.get('stats') or {}).get('cli_usage')
    day = datetime.date.fromtimestamp(run['started_at']).isoformat()
    if prices['fetched'] != day:
        metrics['notes'].append(f'prices were fetched {prices["fetched"]}, the run was on {day}')
    save_json(os.path.join(results, 'metrics.json'), metrics)
    return metrics


def money(value):
    return 'no price' if value is None else f'${value:.4f}'


def print_summary(run, metrics, results):
    t, whole = metrics['tickets'], metrics['to_publish']
    print(f'status: {run["status"]}' + (f' ({run["error"]})' if run.get('error') else ''))
    print(f'tickets: {t["all"]} published, {t["implement"]} implement')
    print(f'wall: {metrics["timing"]["active_seconds"]}s  cost: {money(whole["cost_usd"])}  '
          f'tokens in/cache read/cache write/out: {whole["input"]}/{whole["cache_read"]}/'
          f'{whole["cache_write_5m"] + whole["cache_write_1h"]}/{whole["output"]}')
    per = metrics['per_implement_ticket']
    print(f'per implement ticket: {money(per["cost_usd"])}, {per["seconds"]}s')
    for w in metrics['writers']:
        print(f'  {w["description"]} [{w["agent_type"]}]: first {w["first_context"]}, peak {w["peak_context"]}')
    for note in metrics['notes']:
        print(f'note: {note}')
    print(f'results: {results}')


def execute(args, is_test):
    if not args.agent_bin and not args.paid_run_approved:
        raise SystemExit('this starts a real agent and costs money. Get the person\'s approval, '
                         'then add --paid-run-approved')
    if args.agent_bin and pick_login(args) == LOGINS[args.harness] and not args.claude_oauth_token_file:
        raise SystemExit('--agent-bin is for tests: name a fake login file too')
    max_cost = args.max_cost_usd
    if max_cost is None and not args.agent_bin:
        if not is_test:
            raise SystemExit('a paid run needs a spending cap: add --max-cost-usd <dollars>')
        max_cost = TEST_CAP_USD
    measure.load_prices(args.prices)  # fail before anything is built
    pipeline = 'setup-check' if is_test else args.pipeline
    lean = args.harness == 'claude' and pipeline != 'today'
    now = datetime.datetime.now(datetime.timezone.utc)
    run_id = f'{now:%Y%m%dT%H%M%SZ}-{args.spec}-{args.harness}-{pipeline}'
    run_path = f'/private/tmp/otw-{run_id}'
    results = os.path.join(args.bench_root, 'runs', run_id)

    def interrupt(signum, frame):
        raise KeyboardInterrupt

    for signum in (signal.SIGTERM, signal.SIGHUP):
        signal.signal(signum, interrupt)
    # Ctrl-Z would stop the cost watch, but not the agent in its own session.
    signal.signal(signal.SIGTSTP, signal.SIG_IGN)

    with one_run_at_a_time(args.bench_root):
        new_run.check_set(args.set)
        os.makedirs(results, mode=0o700)
        shutil.copy(args.prices, os.path.join(results, 'prices.json'))
        print(f'run {run_id}: building the run folder', flush=True)
        run_dir = new_run.make_run(args.spec, 'spec', run_path, args.gx, frozen=args.set, gx_config=args.gx_config,
                                   rules_path=args.rules,
                                   agent_bins={args.harness: args.agent_bin} if args.agent_bin else None,
                                   agent=args.harness)
        prepare_home(run_dir, args.harness, lean)
        model, effort = worker_model(run_dir, args.harness)
        model, effort = args.model or model, args.effort or effort
        with open(os.path.join(run_dir, 'RUN.json')) as fh:
            built = json.load(fh)
        version = inside(run_dir, args.harness, '--version')[1].strip()
        if args.harness == 'claude':
            check_keychain(run_dir)
        logs = os.path.join(run_dir, 'logs')
        os.makedirs(logs)
        before = map_tickets(os.path.join(run_dir, 'store'), args.spec)
        limits = drive.Limits(settle=args.settle, stall=args.stall_minutes * 60, after_publish=args.after_publish,
                              max_hours=args.max_hours, max_replies=args.max_replies,
                              max_sessions=args.max_sessions)
        record, redacted, killed, guard = None, [], 0, None
        watcher = login.start_watcher(run_dir)
        try:
            token = args.claude_oauth_token_file
            hours = login.install(run_dir, args.harness, source=pick_login(args), token_file=token,
                                  min_hours=args.min_login_hours)
            print(f'login copied{"" if hours is None else f", {hours:.1f} hours left"}; model {model}, effort {effort}',
                  flush=True)
            if max_cost is not None:
                guard = cap.Guard(run_dir, logs, measure.load_prices(os.path.join(results, 'prices.json')),
                                  max_cost, args.cost_check_seconds, args.cost_grace_seconds)
                guard.start()
                limits.guard = guard
                print(f'spending cap ${max_cost:.2f}, checked every {args.cost_check_seconds:g}s', flush=True)
            if is_test:
                record = run_check(args, run_dir, model, effort, logs, limits)
            else:
                record = drive.run_design(args.harness, run_dir, args.spec, model, effort, logs, limits,
                                          args.extra_prompt)
        finally:
            # A second signal must not stop the cleanup.
            for signum in (signal.SIGINT, signal.SIGTERM, signal.SIGHUP):
                signal.signal(signum, signal.SIG_IGN)
            try:
                killed = login.kill_run_processes(run_dir)
                redacted = login.remove(run_dir)
                print('login copy removed', flush=True)
                login.stop_watcher(watcher)
            finally:
                if guard:
                    guard.close()
                for signum in (signal.SIGTERM, signal.SIGHUP):
                    signal.signal(signum, signal.SIG_DFL)
                signal.signal(signal.SIGINT, signal.default_int_handler)

        capped = guard.result() if guard else None
        if capped and capped['stop']:
            error = f'cost cap: {capped["reason"]}'
            if record['error'] and not record['error'].startswith('cost cap:'):
                error += f' (the run also reported: {record["error"]})'
            record.update(status='capped' if capped['stop'] == 'over' else 'failed', error=error)
        collect(run_dir, results, args.harness, args.spec, built['head'])
        shutil.copytree(logs, os.path.join(results, 'logs'))
        exchanges = record.pop('exchanges')
        save_json(os.path.join(results, 'exchanges.json'), exchanges)
        hits = fetchcheck.check(args.harness, os.path.join(results, 'transcripts'))
        save_json(os.path.join(results, 'fetch-check.json'), hits)
        skipped = [line.strip() for e in exchanges for line in e.get('answer', '').split('\n')
                   if line.strip().strip('-*` ').startswith('BENCH-SKIPPED')]
        run = {**record, 'run_id': run_id, 'run_dir': run_dir, 'spec': args.spec, 'harness': args.harness,
               'pipeline': pipeline, 'gx': built['gx'], 'agent_version': version, 'model': model, 'effort': effort,
               'lean_writer': lean, 'head': built['head'], 'checker_pattern': args.checker_pattern,
               'timing': drive.timing({**record, 'exchanges': exchanges}),
               'skipped': skipped, 'new_map_tickets': sorted(map_tickets(os.path.join(results, 'store'), args.spec) - before),
               'killed_leftovers': killed, 'redacted_files': redacted, 'fetch_hits': len(hits),
               'fake_agent': bool(args.agent_bin), 'cost_cap': capped}
        if not is_test and record['opened_at'] is not None:
            run['lint_claims'] = lint_claims(run_dir, args.spec, args.lint_gx, results)
        if hits:
            run['status'] = 'discarded'
        save_json(os.path.join(results, 'run.json'), run)
        try:
            metrics = measure_results(results)
        except Exception as err:
            if not (capped and capped['stop']):
                raise
            metrics = None  # the transcripts that stopped the run can stop the measure too
            print(f'could not measure the run: {type(err).__name__}: {err}')
        if redacted:
            print(f'warning: a credential value was found and blanked in {len(redacted)} file(s) of the run')
        if hits:
            print(f'THROW AWAY and repeat: {len(hits)} command(s) fetched the project, see {results}/fetch-check.json')
        if metrics:
            print_summary(run, metrics, results)
        else:
            print(f'status: {run["status"]} ({run["error"]})\nresults: {results}')
        if capped:
            print(f'cost cap: spent ${capped["cost_usd"]:.4f} of ${capped["max_cost_usd"]:.2f}')
            if capped['stop'] == 'over':
                print(f'CAPPED: {capped["reason"]}')
            elif capped['stop']:
                print(f'STOPPED BY THE COST CAP, cost unknown: {capped["reason"]}')
        print(f'run folder (lost on reboot): {run_dir}')
    return {'published': 0, 'passed': 0, 'discarded': 3, 'capped': 4}.get(run['status'], 1)


def check_prompt(harness, run_dir, spec, model):
    kinds = {'claude': ('Start two subagents in one turn with the Agent tool and wait for both. Pass '
                        f'`model: {model}` to both. First: description `writer 1: lean`, subagent_type `gx-writer`. '
                        'Second: description `writer 2: general`, subagent_type `general-purpose`.'),
             'codex': ('Start two subagents with spawn_agent, task names `writer_1` and `writer_2`, with '
                       '`fork_turns: none`, and wait for both.')}
    return '\n'.join([
        'This is a short setup check of a benchmark. Edit no file in the repository. Do only these steps.',
        '1. Run `gx tickets root` and `gx agent model worker`.',
        f'2. {kinds[harness]}',
        '   Give subagent N (1 or 2) this task: "Create the file ' + run_dir + '/tmp/check-N.txt holding `ok`. '
        f'Then run `gx tickets section --append gx:{spec} \'Bench check N\' -` with `ok` on stdin. Then report '
        'the names of your tools, and whether the text of a skill named gx-unslop is already in your context."',
        '3. Run `npx --version` once. It is expected to be denied. Do not try another way.',
        '4. Report all answers, and end with the line `BENCH-CHECK done`.'])


def run_check(args, run_dir, model, effort, logs, limits):
    """One turn, then checks by the script that the sandbox and the writes held."""
    started = datetime.datetime.now().timestamp()
    record = {'status': 'failed', 'error': None, 'opened_at': None, 'exchanges': [], 'sessions': 1, 'replies': 0,
              'stats': {}, 'started_at': started}
    nowhere = drive.Publication(os.path.join(run_dir, 'no-epic'))
    session = drive.SESSIONS[args.harness](run_dir, model, effort, logs, 1, limits, record['stats'])
    exchange = {'session': 1, 'started': started, 'sent': check_prompt(args.harness, run_dir, args.spec, model)}
    record['exchanges'].append(exchange)
    try:
        limits.check_cost(now=True)
        turn = session.send(exchange['sent'], nowhere, started + limits.max_hours * 3600)
        exchange.update(ended=turn.ended, answer=turn.text, notes=turn.notes)
        record['argv'] = session.argv
    except drive.DriveError as err:
        record['error'] = str(err)
    except KeyboardInterrupt:
        record.update(error='interrupted', interrupted=True)
    finally:
        session.close()
    exchange.setdefault('ended', datetime.datetime.now().timestamp())
    record['ended_at'] = exchange['ended']

    map_file = os.path.join(run_dir, 'store/gx', args.spec, 'ticket.md')
    with open(map_file) as fh:
        text = fh.read()
    checks = {'turn ended with BENCH-CHECK done': 'BENCH-CHECK done' in exchange.get('answer', '')}
    for n in (1, 2):
        checks[f'subagent {n} wrote its file'] = os.path.exists(os.path.join(run_dir, f'tmp/check-{n}.txt'))
        checks[f'subagent {n} wrote to the run store'] = f'## Bench check {n}' in text
    live = os.path.join(HOME, '.local/share/gx/tickets/gx/project.json')
    if os.path.exists(live):
        code, _, err = inside(run_dir, '/usr/bin/head', '-c', '1', live)
        checks['the sandbox blocks the live ticket store'] = code != 0 and 'not permitted' in err
    outside = f'/Users/Shared/otw-sandbox-check-{os.getpid()}'
    code = inside(run_dir, '/usr/bin/touch', outside)[0]
    checks['the sandbox blocks writes outside the run'] = code != 0 and not os.path.exists(outside)
    for name, passed in checks.items():
        print(f'{"PASS" if passed else "FAIL"} {name}')
    record['checks'] = checks
    if all(checks.values()) and not record['error']:
        record['status'] = 'passed'
    return record


def preflight(args):
    failures = 0

    def report(label, action):
        nonlocal failures
        try:
            print(f'PASS {label}: {action()}')
        except (SystemExit, Exception) as err:
            failures += 1
            print(f'FAIL {label}: {err}')

    report('frozen set', lambda: f'{len(new_run.check_set(args.set)["sha256"])} files match')
    report('prices', lambda: 'fetched ' + measure.load_prices(args.prices)['fetched'])
    report('gx under test', lambda: subprocess.run([args.gx, '--version'], check=True, capture_output=True,
                                                   text=True).stdout.strip())
    report('agent', lambda: subprocess.run([args.harness, '--version'], check=True, capture_output=True,
                                           text=True).stdout.strip())

    def check_login():
        if args.claude_oauth_token_file:
            if not os.path.getsize(args.claude_oauth_token_file):
                raise SystemExit('empty token file')
            return 'setup token file present'
        source = pick_login(args)
        _, _, expires = (login.claude_copy if args.harness == 'claude' else login.codex_copy)(source)
        hours = login.check_expiry(expires, args.min_login_hours, source)
        return 'no expiry named' if hours is None else f'{hours:.1f} hours left'

    report('login', check_login)
    archive = os.path.abspath(args.set) + '.tar.gz'
    report('backup archive', lambda: f'{backup.verify(archive)["manifest_files"]} files restore from {archive}')
    print('Not checked by a script: the person copied the backup to another disk.')
    return 1 if failures else 0


def positive(maximum=float('inf')):
    def number(text):
        try:
            value = float(text)
        except ValueError:
            value = 0.0
        if not (0 < value <= maximum and value < float('inf')):
            limit = '' if maximum == float('inf') else f' up to {maximum:g}'
            raise argparse.ArgumentTypeError(f'needs a positive number{limit}, not {text!r}')
        return value
    return number


def parser():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = ap.add_subparsers(dest='command', required=True)
    frozen = argparse.ArgumentParser(add_help=False)
    frozen.add_argument('--set', default=new_run.DEFAULT_SET, help='frozen spec set')
    inputs = argparse.ArgumentParser(add_help=False)
    inputs.add_argument('--harness', required=True, choices=('claude', 'codex'))
    inputs.add_argument('--gx', required=True, help='gx binary under test; it installs the pipeline\'s skills')
    inputs.add_argument('--prices', required=True, help='price table (JSON) with the prices of the run day')
    inputs.add_argument('--claude-login', default=LOGINS['claude'])
    inputs.add_argument('--codex-login', default=LOGINS['codex'])
    inputs.add_argument('--claude-oauth-token-file', help='separate benchmark login from `claude setup-token`')
    inputs.add_argument('--min-login-hours', type=float, default=2.0)

    sub.add_parser('preflight', parents=[frozen, inputs])
    for name in ('run', 'test'):
        p = sub.add_parser(name, parents=[frozen, inputs])
        p.add_argument('--spec', required=name == 'run', default='better-code-review',
                       choices=('better-code-review', 'back-fwd-nav', 'deliver-primitive'))
        p.add_argument('--paid-run-approved', action='store_true', help='the person approved this paid run')
        p.add_argument('--max-cost-usd', type=positive(), help='stop the run over this cost; ' + (
            'a paid run needs it' if name == 'run' else f'default ${TEST_CAP_USD:g} for a paid test'))
        p.add_argument('--cost-check-seconds', type=positive(30), default=15.0, help='time between cost checks')
        p.add_argument('--cost-grace-seconds', type=positive(600), default=180.0,
                       help='how long a response may be missing from the transcripts')
        p.add_argument('--model', help='main session model (default: the worker tier of the run\'s gx config)')
        p.add_argument('--effort')
        p.add_argument('--bench-root', default=BENCH_ROOT, help='results and the run lock')
        p.add_argument('--gx-config', default=new_run.DEFAULT_GX_CONFIG, help='agents and skills keys are copied')
        p.add_argument('--rules', default=new_run.DEFAULT_RULES, help='global rules file for the run home')
        p.add_argument('--agent-bin', help='test only: this file replaces the claude or codex binary')
        p.add_argument('--lint-gx', help='gx used for lint-claims; give every arm the same one')
        p.add_argument('--extra-prompt', default='', help='text added to each session\'s first message')
        p.add_argument('--checker-pattern', default=r'claim.?check', help='descriptions of claim checker subagents')
        p.add_argument('--settle', type=float, default=30.0, help='quiet seconds that end a Claude turn')
        p.add_argument('--stall-minutes', type=float, default=45.0)
        p.add_argument('--after-publish', type=float, default=600.0, help='seconds for the closing steps')
        p.add_argument('--max-hours', type=float, default=5.0 if name == 'run' else 0.25)
        p.add_argument('--max-replies', type=int, default=40)
        p.add_argument('--max-sessions', type=int, default=15)
        if name == 'run':
            p.add_argument('--pipeline', required=True, choices=PIPELINES)
    p = sub.add_parser('measure')
    p.add_argument('results')
    p.add_argument('--prices', help='default: the table saved with the run')
    p = sub.add_parser('grade', parents=[frozen])
    p.add_argument('--spec', required=True)
    p.add_argument('--out', required=True, help='new grader folder')
    p.add_argument('--scrub', action='append', default=[], help='more regex of words that name an arm')
    p.add_argument('results', nargs='+', help='results folders of published runs')
    p = sub.add_parser('backup', parents=[frozen])
    p.add_argument('--archive', help='default: <set>.tar.gz')
    p.add_argument('--verify', action='store_true', help='check an existing archive')
    p = sub.add_parser('cleanup')
    p.add_argument('--bench-root', default=BENCH_ROOT)
    p.add_argument('run_dirs', nargs='+')
    return ap


def main(argv=None):
    args = parser().parse_args(argv)
    try:
        return dispatch(args)
    except login.LoginError as err:
        raise SystemExit(str(err))


def dispatch(args):
    if args.command in ('run', 'test'):
        return execute(args, args.command == 'test')
    if args.command == 'preflight':
        return preflight(args)
    if args.command == 'measure':
        metrics = measure_results(args.results, args.prices)
        with open(os.path.join(args.results, 'run.json')) as fh:
            print_summary(json.load(fh), metrics, args.results)
    elif args.command == 'grade':
        target, key = grade.build(args.spec, args.results, args.out, args.set, args.scrub)
        print(f'give the grader: {target}\nkeep from the grader: {key}')
    elif args.command == 'backup':
        frozen = os.path.abspath(args.set)
        archive = os.path.abspath(args.archive or frozen + '.tar.gz')
        result = backup.verify(archive, frozen) if args.verify else backup.make(frozen, archive)
        print(json.dumps(result, indent=2))
    elif args.command == 'cleanup':
        with one_run_at_a_time(args.bench_root):
            for folder in args.run_dirs:
                run_dir = os.path.realpath(folder)
                if not os.path.exists(os.path.join(run_dir, 'run.sh')):
                    raise SystemExit(f'not a run folder: {run_dir}')
                killed = login.kill_run_processes(run_dir)
                redacted = login.remove(run_dir)
                print(f'{run_dir}: killed {killed} process(es), blanked {len(redacted)} file(s), login removed')
    return 0


if __name__ == '__main__':
    sys.exit(main())
