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
import argparse, glob, hashlib, json, os, shutil, subprocess, sys

HOME = os.path.expanduser('~')
LIVE_STORE = os.path.join(HOME, '.local/share/gx/tickets')
OAUTH_TOKEN_FILE = 'claude-oauth-token'
DEFAULT_SET = os.path.join(HOME, '.local/share/gx-bench/optimize-ticket-writing/frozen-v1')
# What a run may still read under the real home: tool binaries and Go caches.
# A run writes only inside its own folder; its Go build cache is a clone of the live one.
ALLOW_READ = ['go/bin', 'go/pkg/mod', 'Library/Caches/go-build', 'Library/Caches/gopls',
              'Library/Caches/ms-playwright', '.local/bin', '.local/share/claude',
              '.local/share/fnm', '.local/share/nvim/mason', '.local/share/pnpm', 'Library/pnpm']
# Inside the allowed folders, but they hold the project as it was built later.
DENY_INSIDE = ['go/pkg/mod/github.com/elentok', 'go/pkg/mod/cache/download/github.com/elentok', 'go/bin/gx']
DEFAULT_GX_CONFIG = os.path.join(HOME, '.config/gx/config.json')
DEFAULT_RULES = os.path.join(HOME, '.dotfiles/core/ai/AGENTS.md')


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
        '(deny file-write*)',
        '(allow file-write* (subpath "/dev"))',
        f'(deny file-read-data file-write* (subpath "{HOME}") (subpath "/private/tmp"))',
        # An allow must name the same operations as the deny, or the deny wins.
        f'(allow file-read-data {paths(ALLOW_READ)})',
        f'(allow file-read-data file-write* (subpath "{run_dir}") (subpath "{scratch}/{slug}"))',
        f'(deny file-read-data file-write* {paths(DENY_INSIDE)})',
        # File rules do not cover socket connects: the live gx server answers on one.
        f'(deny network-outbound (remote unix-socket (subpath "{HOME}")))',
        f'(deny network-outbound (remote unix-socket (subpath "/private/tmp")))',
        f'(allow network-outbound (remote unix-socket (subpath "{run_dir}")))',
        f'(allow file-read-data (literal "/private/tmp") (literal "{scratch}"))',
        f'(allow file-write-create (literal "{scratch}"))',
        # Claude Code tracks each Bash call's folder in this file. Without it every call exits 1.
        '(allow file-read-data file-write* (regex #"^/private/tmp/claude-[0-9a-f]+-cwd$"))',
        '',
    ])


def check_set(frozen):
    """Fails unless every file of the frozen set matches MANIFEST.json."""
    manifest = json.load(open(os.path.join(frozen, 'MANIFEST.json')))
    for rel, want in manifest['sha256'].items():
        with open(os.path.join(frozen, rel), 'rb') as fh:
            if hashlib.sha256(fh.read()).hexdigest() != want:
                raise SystemExit(f'frozen set changed: {rel}')
    for slug, spec in manifest['specs'].items():
        for role, sha in spec['commits'].items():
            ref = f'refs/heads/{slug}/{role.replace("_", "-")}'
            if run('git', '-C', os.path.join(frozen, 'repo.git'), 'rev-parse', ref) != sha:
                raise SystemExit(f'frozen set changed: {ref}')
    return manifest


def make_run(spec_slug, stage, run_path, gx_path, frozen=DEFAULT_SET,
             gx_config=DEFAULT_GX_CONFIG, rules_path=DEFAULT_RULES, agent_bins=None, agent=None):
    """Builds one run folder and returns its resolved path. Copies no credentials.

    agent_bins maps a tool name (claude, codex) to a file copied into the run's
    bin/, ahead of the installed tool. Tests use it to run a fake agent.
    agent (claude, codex) is set as GX_AGENT, which `gx agent model` reads.
    """
    frozen = os.path.abspath(frozen)
    manifest = json.load(open(os.path.join(frozen, 'MANIFEST.json')))
    spec = manifest['specs'].get(spec_slug) or sys.exit(f'unknown spec: {spec_slug}')
    run_dir = os.path.realpath(run_path)
    if not run_dir.startswith('/private/tmp/') or os.path.exists(run_dir):
        sys.exit('--run must be a new folder under /private/tmp (the sandbox denies the real home)')
    os.umask(0o077)
    clone, home, store = (os.path.join(run_dir, n) for n in ('clone', 'home', 'store'))
    for d in (home, os.path.join(run_dir, 'tmp'), os.path.join(run_dir, 'bin')):
        os.makedirs(d)

    # Repo: only the chosen commit and its ancestors, and no remote.
    ref = 'spec-base' if stage == 'spec' else 'reviewed'
    bare = os.path.join(frozen, 'repo.git')
    branch = f'{spec_slug}-design'
    run('git', 'init', '-q', '-b', branch, clone)
    refs = [f'refs/heads/{spec_slug}/{ref}:refs/heads/{branch}']
    refs += [f'refs/heads/{b}:refs/heads/{b}' for b in spec['branches']]
    run('git', '-C', clone, 'fetch', '-q', '--no-tags', '--no-write-fetch-head', '--update-head-ok', bare, *refs)
    run('git', '-C', clone, 'reset', '-q', '--hard')

    pairs = [(LIVE_STORE, store),
             ('~/.local/share/gx/tickets', store),
             (os.path.join(HOME, f'dev/gx/{spec_slug}-design'), clone),
             (os.path.join(HOME, 'dev/gx/main'), clone),
             (os.path.join(HOME, '.claude/skills'), os.path.join(home, '.claude/skills'))]

    # Store: one project named gx, holding only this spec's map.
    project = os.path.join(store, 'gx')
    write(os.path.join(project, 'project.json'), json.dumps({'name': 'gx', 'repo': clone}) + '\n')
    src = os.path.join(frozen, spec_slug, 'input' if stage == 'spec' else 'input-tickets', 'map')
    shutil.copytree(src, os.path.join(project, spec_slug))
    inputs = os.path.join(run_dir, 'input')
    os.makedirs(inputs)
    if stage == 'spec':
        for p in glob.glob(os.path.join(frozen, spec_slug, 'input/*.md')):
            shutil.copy(p, inputs)
    for p in glob.glob(os.path.join(project, spec_slug, '**'), recursive=True) + glob.glob(inputs + '/*'):
        if os.path.isfile(p):
            rewrite(p, pairs)
    map_file = os.path.join(project, spec_slug, 'ticket.md')
    step = 'resolve-tickets' if stage == 'spec' else 'create-tickets'
    lines = open(map_file).read().split('\n')
    lines = [f'design_step: {step}' if l.startswith('design_step:') else l for l in lines]
    write(map_file, '\n'.join(lines))

    git_id = ['-c', 'user.name=bench', '-c', 'user.email=bench@localhost']
    if stage == 'tickets':
        rewrite(os.path.join(clone, f'docs/specs/{spec_slug}.md'), pairs)
        if run('git', '-C', clone, 'status', '--porcelain'):
            run('git', '-C', clone, *git_id, 'commit', '-qam', f'{spec_slug}: point mock paths at the run store')

    # HOME: config, global rules and git identity. No credentials are copied.
    live = json.load(open(gx_config))
    config = {'ticket-store': {'path': store, 'push-remote': ''}}
    config.update({k: live[k] for k in ('agents', 'skills') if k in live})
    write(os.path.join(home, '.config/gx/config.json'), json.dumps(config, indent=2) + '\n')
    rules = open(rules_path).read()
    write(os.path.join(home, '.claude/CLAUDE.md'), rules)
    write(os.path.join(home, '.codex/AGENTS.md'), rules)
    write(os.path.join(home, '.gitconfig'), '[user]\n\tname = bench\n\temail = bench@localhost\n')

    gx = os.path.join(run_dir, 'bin/gx')
    shutil.copy(os.path.realpath(gx_path), gx)
    os.chmod(gx, 0o700)
    for name, source in (agent_bins or {}).items():
        target = os.path.join(run_dir, 'bin', name)
        shutil.copy(source, target)
        os.chmod(target, 0o700)
    write(os.path.join(run_dir, 'sandbox.sb'), sandbox_profile(run_dir))

    go_env = {k: run('go', 'env', k) for k in ('GOPATH', 'GOCACHE', 'GOMODCACHE')}
    cache = os.path.join(run_dir, 'gocache')
    # APFS clones share their blocks, so this is cheap and the run starts warm.
    # check=False: a live build may remove a cache entry while it is copied.
    subprocess.run(['/bin/cp', '-cR', go_env['GOCACHE'], cache], check=False, capture_output=True)
    os.makedirs(cache, exist_ok=True)
    go_env['GOCACHE'] = cache
    found = (shutil.which(t) for t in ('claude', 'codex', 'gopls', 'go', 'rg'))
    tools = [os.path.dirname(p) for p in found if p]
    # fnm resolves node through a per-shell link, so use its stable alias.
    tools.append(os.path.join(HOME, '.local/share/fnm/aliases/default/bin'))
    tools = [t for t in tools if 'fnm_multishells' not in t]
    path = ':'.join(dict.fromkeys([os.path.dirname(gx), *tools, '/opt/homebrew/bin', '/usr/bin', '/bin', '/usr/sbin', '/sbin']))
    env = {'HOME': home, 'CODEX_HOME': os.path.join(home, '.codex'), 'TMPDIR': os.path.join(run_dir, 'tmp'),
           'PATH': path, 'LANG': 'en_US.UTF-8', 'TERM': 'xterm-256color', 'SHELL': '/bin/zsh', **go_env}
    env.update({'DISABLE_AUTOUPDATER': '1', 'CLAUDE_CODE_PRINT_BG_WAIT_CEILING_MS': '0'})
    if agent:
        env['GX_AGENT'] = agent
    assigns = ' '.join(f"{k}='{v}'" for k, v in env.items())
    # A setup token reaches the agent from a file, so it never shows in a process list.
    token = os.path.join(run_dir, OAUTH_TOKEN_FILE)
    load_token = (f'if [ -r "{token}" ]; then CLAUDE_CODE_OAUTH_TOKEN=$(/bin/cat "{token}"); '
                  'export CLAUDE_CODE_OAUTH_TOKEN; fi; exec "$@"')
    write(os.path.join(run_dir, 'run.sh'),
          '#!/bin/sh\n# env -i drops GX_*, XDG_* and CLAUDE_* from the calling session.\n'
          f"cd '{clone}' || exit 1\n"
          f"exec /usr/bin/sandbox-exec -f '{run_dir}/sandbox.sb' /usr/bin/env -i {assigns} "
          f"/bin/sh -c '{load_token}' sh \"$@\"\n", 0o700)

    run(os.path.join(run_dir, 'run.sh'), gx, 'skills', 'install')
    write(os.path.join(run_dir, 'RUN.json'), json.dumps({
        'spec': spec_slug, 'stage': stage, 'head': run('git', '-C', clone, 'rev-parse', 'HEAD'),
        'gx': run(gx, '--version')}, indent=2) + '\n')
    return run_dir


def main():
    ap = argparse.ArgumentParser(description=(__doc__ or '').splitlines()[0])
    ap.add_argument('--set', default=DEFAULT_SET)
    ap.add_argument('--spec', required=True)
    ap.add_argument('--stage', required=True, choices=('spec', 'tickets'))
    ap.add_argument('--run', required=True)
    ap.add_argument('--gx', default=shutil.which('gx'), help='gx binary under test (default: on PATH)')
    args = ap.parse_args()
    run_dir = make_run(args.spec, args.stage, args.run, args.gx, frozen=args.set)
    print(f'ready: {run_dir}/run.sh')


if __name__ == '__main__':
    sys.exit(main())
