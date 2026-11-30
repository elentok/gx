#!/usr/bin/env python3
# pyright: basic
"""Makes one isolated run folder from the frozen spec set. Starts no agent.

Run: python3 -I new_run.py --spec <slug> --stage spec|tickets --run /private/tmp/<name>

--stage spec    repo before the spec existed, map as the spec step saw it.
--stage tickets repo with the reviewed spec, map as create-tickets saw it.

The run folder holds clone/, home/ (HOME), store/ (ticket store), input/,
bin/gx, sandbox.sb and run.sh. Start every command of the run as
`<run>/run.sh <command>`. macOS only (sandbox-exec).
"""
import argparse, glob, json, os, shutil, subprocess, sys

HOME = os.path.expanduser('~')
LIVE_STORE = os.path.join(HOME, '.local/share/gx/tickets')
DEFAULT_SET = os.path.join(HOME, '.local/share/gx-bench/optimize-ticket-writing/frozen-v1')
# What a run may still read under the real home: tool binaries and Go caches.
ALLOW_READ = ['go/bin', 'go/pkg/mod', 'Library/Caches/go-build', 'Library/Caches/gopls',
              'Library/Caches/ms-playwright', '.local/bin', '.local/share/claude',
              '.local/share/fnm', '.local/share/nvim/mason', '.local/share/pnpm', 'Library/pnpm']
ALLOW_WRITE = ['go/pkg/mod', 'Library/Caches/go-build', 'Library/Caches/gopls']


def run(*args, cwd=None, env=None):
    return subprocess.run(args, cwd=cwd, env=env, check=True, capture_output=True, text=True).stdout.strip()


def write(path, data, mode=0o600):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, 'w') as fh:
        fh.write(data)
    os.chmod(path, mode)


def rewrite(path, pairs):
    try:
        text = open(path, encoding='utf-8').read()
    except UnicodeDecodeError:
        return
    new = text
    for old, repl in pairs:
        new = new.replace(old, repl)
    if new != text:
        with open(path, 'w', encoding='utf-8') as fh:
            fh.write(new)


def sandbox_profile(run_dir):
    def paths(rel):
        return ' '.join(f'(subpath "{os.path.join(HOME, r)}")' for r in rel)
    # Claude Code keeps tool output under /private/tmp/claude-<uid>/<cwd slug>.
    slug = ''.join(c if c.isalnum() else '-' for c in os.path.join(run_dir, 'clone'))
    scratch = f'/private/tmp/claude-{os.getuid()}'
    return '\n'.join([
        '(version 1)',
        '(allow default)',
        f'(deny file-read-data file-write* (subpath "{HOME}") (subpath "/private/tmp"))',
        # An allow must name the same operations as the deny, or the deny wins.
        f'(allow file-read-data {paths(ALLOW_READ)})',
        f'(allow file-write* {paths(ALLOW_WRITE)})',
        f'(allow file-read-data file-write* (subpath "{run_dir}") (subpath "{scratch}/{slug}"))',
        # File rules do not cover socket connects: the live gx server answers on one.
        f'(deny network-outbound (remote unix-socket (subpath "{HOME}")))',
        f'(deny network-outbound (remote unix-socket (subpath "/private/tmp")))',
        f'(allow network-outbound (remote unix-socket (subpath "{run_dir}")))',
        f'(allow file-read-data (literal "/private/tmp") (literal "{scratch}"))',
        f'(allow file-write-create (literal "{scratch}"))',
        '',
    ])


def main():
    ap = argparse.ArgumentParser(description=(__doc__ or '').splitlines()[0])
    ap.add_argument('--set', default=DEFAULT_SET)
    ap.add_argument('--spec', required=True)
    ap.add_argument('--stage', required=True, choices=('spec', 'tickets'))
    ap.add_argument('--run', required=True)
    ap.add_argument('--gx', default=shutil.which('gx'), help='gx binary under test (default: on PATH)')
    args = ap.parse_args()

    frozen = os.path.abspath(args.set)
    manifest = json.load(open(os.path.join(frozen, 'MANIFEST.json')))
    spec = manifest['specs'].get(args.spec) or sys.exit(f'unknown spec: {args.spec}')
    run_dir = os.path.realpath(args.run)
    if not run_dir.startswith('/private/tmp/') or os.path.exists(run_dir):
        sys.exit('--run must be a new folder under /private/tmp (the sandbox denies the real home)')
    os.umask(0o077)
    clone, home, store = (os.path.join(run_dir, n) for n in ('clone', 'home', 'store'))
    for d in (home, os.path.join(run_dir, 'tmp'), os.path.join(run_dir, 'bin')):
        os.makedirs(d)

    # Repo: only the chosen commit and its ancestors, and no remote.
    ref = 'spec-base' if args.stage == 'spec' else 'reviewed'
    bare = os.path.join(frozen, 'repo.git')
    branch = f'{args.spec}-design'
    run('git', 'init', '-q', '-b', branch, clone)
    refs = [f'refs/heads/{args.spec}/{ref}:refs/heads/{branch}']
    refs += [f'refs/heads/{b}:refs/heads/{b}' for b in spec['branches']]
    run('git', '-C', clone, 'fetch', '-q', '--no-tags', '--no-write-fetch-head', '--update-head-ok', bare, *refs)
    run('git', '-C', clone, 'reset', '-q', '--hard')

    pairs = [(LIVE_STORE, store),
             ('~/.local/share/gx/tickets', store),
             (os.path.join(HOME, f'dev/gx/{args.spec}-design'), clone),
             (os.path.join(HOME, 'dev/gx/main'), clone),
             (os.path.join(HOME, '.claude/skills'), os.path.join(home, '.claude/skills'))]

    # Store: one project named gx, holding only this spec's map.
    project = os.path.join(store, 'gx')
    write(os.path.join(project, 'project.json'), json.dumps({'name': 'gx', 'repo': clone}) + '\n')
    src = os.path.join(frozen, args.spec, 'input' if args.stage == 'spec' else 'input-tickets', 'map')
    shutil.copytree(src, os.path.join(project, args.spec))
    inputs = os.path.join(run_dir, 'input')
    os.makedirs(inputs)
    if args.stage == 'spec':
        for p in glob.glob(os.path.join(frozen, args.spec, 'input/*.md')):
            shutil.copy(p, inputs)
    for p in glob.glob(os.path.join(project, args.spec, '**'), recursive=True) + glob.glob(inputs + '/*'):
        if os.path.isfile(p):
            rewrite(p, pairs)
    map_file = os.path.join(project, args.spec, 'ticket.md')
    step = 'resolve-tickets' if args.stage == 'spec' else 'create-tickets'
    lines = open(map_file).read().split('\n')
    lines = [f'design_step: {step}' if l.startswith('design_step:') else l for l in lines]
    write(map_file, '\n'.join(lines))

    git_id = ['-c', 'user.name=bench', '-c', 'user.email=bench@localhost']
    if args.stage == 'tickets':
        rewrite(os.path.join(clone, f'docs/specs/{args.spec}.md'), pairs)
        if run('git', '-C', clone, 'status', '--porcelain'):
            run('git', '-C', clone, *git_id, 'commit', '-qam', f'{args.spec}: point mock paths at the run store')

    # HOME: config, global rules and git identity. No credentials are copied.
    live = json.load(open(os.path.join(HOME, '.config/gx/config.json')))
    config = {'ticket-store': {'path': store, 'push-remote': ''}}
    config.update({k: live[k] for k in ('agents', 'skills') if k in live})
    write(os.path.join(home, '.config/gx/config.json'), json.dumps(config, indent=2) + '\n')
    rules = open(os.path.join(HOME, '.dotfiles/core/ai/AGENTS.md')).read()
    write(os.path.join(home, '.claude/CLAUDE.md'), rules)
    write(os.path.join(home, '.codex/AGENTS.md'), rules)
    write(os.path.join(home, '.gitconfig'), '[user]\n\tname = bench\n\temail = bench@localhost\n')

    gx = os.path.join(run_dir, 'bin/gx')
    shutil.copy(os.path.realpath(args.gx), gx)
    os.chmod(gx, 0o700)
    write(os.path.join(run_dir, 'sandbox.sb'), sandbox_profile(run_dir))

    go_env = {k: run('go', 'env', k) for k in ('GOPATH', 'GOCACHE', 'GOMODCACHE')}
    found = (shutil.which(t) for t in ('claude', 'codex', 'gopls', 'go', 'rg'))
    tools = [os.path.dirname(p) for p in found if p]
    # fnm resolves node through a per-shell link, so use its stable alias.
    tools.append(os.path.join(HOME, '.local/share/fnm/aliases/default/bin'))
    tools = [t for t in tools if 'fnm_multishells' not in t]
    path = ':'.join(dict.fromkeys([os.path.dirname(gx), *tools, '/opt/homebrew/bin', '/usr/bin', '/bin', '/usr/sbin', '/sbin']))
    env = {'HOME': home, 'CODEX_HOME': os.path.join(home, '.codex'), 'TMPDIR': os.path.join(run_dir, 'tmp'),
           'PATH': path, 'LANG': 'en_US.UTF-8', 'TERM': 'xterm-256color', 'SHELL': '/bin/zsh', **go_env}
    assigns = ' '.join(f"{k}='{v}'" for k, v in env.items())
    write(os.path.join(run_dir, 'run.sh'),
          '#!/bin/sh\n# env -i drops GX_*, XDG_* and CLAUDE_* from the calling session.\n'
          f"cd '{clone}' || exit 1\n"
          f"exec /usr/bin/sandbox-exec -f '{run_dir}/sandbox.sb' /usr/bin/env -i {assigns} \"$@\"\n", 0o700)

    print(run(os.path.join(run_dir, 'run.sh'), gx, 'skills', 'install').splitlines()[-1])
    write(os.path.join(run_dir, 'RUN.json'), json.dumps({
        'spec': args.spec, 'stage': args.stage, 'head': run('git', '-C', clone, 'rev-parse', 'HEAD'),
        'gx': run(gx, '--version')}, indent=2) + '\n')
    print(f'ready: {run_dir}/run.sh')


if __name__ == '__main__':
    sys.exit(main())
