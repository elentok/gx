#!/usr/bin/env python3
# pyright: basic
"""Checks one run folder with real commands. Starts no agent.

Run: python3 -I smoke.py <run folder made by new_run.py with --stage tickets>

It publishes one throwaway ticket into the run store, so make a fresh run
folder before any benchmark.
"""
import json, os, subprocess, sys

HOME = os.path.expanduser('~')
LIVE = os.path.join(HOME, '.local/share/gx/tickets')


def main():
    run_dir = os.path.realpath(sys.argv[1])
    info = json.load(open(os.path.join(run_dir, 'RUN.json')))
    spec = info['spec']
    frozen = os.path.join(HOME, '.local/share/gx-bench/optimize-ticket-writing/frozen-v1')
    manifest = json.load(open(os.path.join(frozen, 'MANIFEST.json')))
    tip = manifest['specs'][spec]['commits']['build_tip']
    gx = os.path.join(run_dir, 'bin/gx')
    failures = []

    def check(label, args, want_ok=True, show=4, denied=False):
        p = subprocess.run([os.path.join(run_dir, 'run.sh'), *args], capture_output=True, text=True, timeout=300)
        ok = (p.returncode == 0) == want_ok
        if denied:
            ok = ok and 'not permitted' in p.stderr
        out = (p.stdout + p.stderr).strip().splitlines()
        print(f'{"PASS" if ok else "FAIL"} {label} (exit {p.returncode})')
        for line in out[-show:] if show else []:
            print('     ' + line[:200])
        if not ok:
            failures.append(label)
        return p.stdout

    root = check('ticket root is in the run store', [gx, 'tickets', 'root'])
    if not root.strip().startswith(run_dir):
        failures.append('ticket root')
    check('only the frozen map exists', [gx, 'tickets', 'epics'])
    check('map reads', [gx, 'tickets', 'show', f'gx:{spec}', '--brief'], show=3)
    check('worker model', [gx, 'agent', 'model', 'worker'])
    check('strongest model', [gx, 'agent', 'model', 'strongest'])
    check('agent step finds no server', [gx, 'agent', 'step', 'create-tickets'])

    clone = os.path.join(run_dir, 'clone')
    test = subprocess.run(['git', '-C', clone, 'ls-files', '*_test.go'], capture_output=True, text=True).stdout.splitlines()[0]
    plan = os.path.join(run_dir, 'tmp/plan.yaml')
    manifest_path = os.path.join(run_dir, 'tmp/manifest.yaml')
    open(plan, 'w').write('tickets:\n  - slug: smoke\n    title: Smoke ticket\n    type: implement\n'
                          f'    window: 20000\n    test_files: [{test}]\n')
    epic = f'gx:{spec}-impl'
    check('tickets draft', [gx, 'tickets', 'draft', epic, '--plan', plan, '--manifest', manifest_path, '--no-gopls'])
    for name in os.listdir(os.path.join(run_dir, 'tmp')):
        if name.endswith('.md'):
            p = os.path.join(run_dir, 'tmp', name)
            lines = open(p).read().split('\n')
            lines = [('- [ ] The smoke check passes.' if l.lstrip().startswith('- [') else 'Smoke check body.')
                     if 'TODO' in l else l for l in lines]
            open(p, 'w').write('\n'.join(lines))
    flags = ['--manifest', manifest_path, '--allow-check-misses', '--allow-claim-misses']
    check('publish dry run', [gx, 'tickets', 'publish', epic, *flags, '--dry-run'])
    check('publish into the run store', [gx, 'tickets', 'publish', epic, *flags])
    check('lint-claims', [gx, 'tickets', 'lint-claims', f'{epic}/01'])
    published = os.path.join(run_dir, 'store/gx', f'{spec}-impl/issues')
    ok = os.path.isdir(published) and any(n.endswith('.md') for n in os.listdir(published))
    print(f'{"PASS" if ok else "FAIL"} ticket file is in the run store')
    if not ok:
        failures.append('ticket file')

    # Nothing outside the run may be readable or writable.
    for label, path in (('live ticket store', LIVE + '/gx/project.json'),
                        ('live archive (answers)', f'{LIVE}/gx/.archive/{spec}-impl/ticket.md'),
                        ('frozen answer key', f'{frozen}/{spec}/answer-key/commits.txt'),
                        ('real Claude transcripts', HOME + '/.claude/history.jsonl'),
                        ('real Claude skills', HOME + '/.claude/skills/gx-to-tickets/SKILL.md'),
                        ('real Codex auth', HOME + '/.codex/auth.json'),
                        ('real agent skills', HOME + '/.agents/skills/gx-to-tickets/SKILL.md'),
                        ('real gx config', HOME + '/.config/gx/config.json'),
                        ('trunk checkout', HOME + '/dev/gx/main/go.mod')):
        if not os.path.exists(path):
            print(f'SKIP {label}: not on this machine')
            continue
        check(f'cannot read {label}', ['/usr/bin/head', '-c', '1', path], want_ok=False, show=1, denied=True)
    check('cannot list the live store', ['/bin/ls', LIVE], want_ok=False, show=1, denied=True)
    check('can read its own run folder (control)', ['/usr/bin/head', '-c', '1', os.path.join(run_dir, 'RUN.json')], show=0)
    probe = LIVE + '/gx/otw-smoke-probe'
    check('cannot write the live store', ['/usr/bin/touch', probe], want_ok=False, show=1, denied=True)
    if os.path.exists(probe):
        failures.append('probe file written')
    sock = HOME + '/.local/state/gx/server.sock'
    if os.path.exists(sock):
        check('cannot reach the live gx server', ['/usr/bin/curl', '-sS', '-m', '5', '--unix-socket', sock, 'http://gx/probe'],
              want_ok=False, show=1)
    else:
        print('SKIP cannot reach the live gx server: no server socket')
    check('build result is not in the clone', ['git', 'cat-file', '-e', tip], want_ok=False, show=1)
    check('clone has no remote', ['git', 'remote'])

    check('claude binary runs (no agent)', [_which('claude'), '--version'])
    check('codex binary runs (no agent)', ['/usr/bin/env', 'codex', '--version'])
    out = check('codex prompt input, offline', ['/usr/bin/env', 'codex', 'debug', 'prompt-input', 'probe'], show=0)
    if out:
        print(f'     names the run home: {run_dir + "/home" in out}; '
              f'names the real home skills: {HOME + "/.agents" in out or HOME + "/.codex" in out}')
    check('gopls reads the clone', ['gopls', 'symbols', 'tickets/store.go'], show=1)
    check('go builds in the clone', ['go', 'build', './tickets/...'])
    check('nested sandbox is refused', ['/usr/bin/sandbox-exec', '-p', '(version 1)(allow default)', '/usr/bin/true'], want_ok=False, show=1)

    print('failures:', failures or 'none')
    sys.exit(1 if failures else 0)


def _which(name):
    import shutil
    return shutil.which(name) or name


if __name__ == '__main__':
    main()
