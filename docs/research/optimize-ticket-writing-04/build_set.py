#!/usr/bin/env python3
# pyright: basic
"""Builds the frozen spec set for map ticket gx:optimize-ticket-writing/04.

Run: python3 -I build_set.py --repo <gx checkout> [--out <dir>]

Reads the gx repo, the ticket store's git history, the store's local .archive
folders and the saved Claude transcripts. Writes only under --out. It never
prints transcript text.

Three sources can disappear: pre-rebase commits (git gc), .archive folders
(local only, never pushed) and transcripts (Claude Code cleanup). A rebuild
after that fails with the missing source named, so keep the built folder.
"""
import argparse, glob, hashlib, io, json, os, re, shutil, subprocess, sys, tarfile

HOME = os.path.expanduser('~')
STORE = os.path.join(HOME, '.local/share/gx/tickets')
PROJECTS = os.path.join(HOME, '.claude/projects')
DEFAULT_OUT = os.path.join(HOME, '.local/share/gx-bench/optimize-ticket-writing/frozen-v1')

SPECS = {
    'better-code-review': dict(
        size='small', kind='skills, with a little Go',
        session='6c00021e', spec_agent='a783cd731ef600fb4',
        # repo commits
        spec_base='5f8f5ce75', reviewed='6a4800fe1',
        build_base='79f57fcf2', build_tip='3c0de65c7', draft_commit=None,
        # ticket-store commits
        map_spec='f298ddd51', map_tickets='f4571f22f', publish='59770df16',
        branches=[]),
    'back-fwd-nav': dict(
        size='medium', kind='web',
        session='9c2486e3', spec_agent='aed3a15659968ce8b',
        spec_base='fc0977ead', reviewed='030d2c7be',
        build_base='01299c448', build_tip='29f5dd5c9', draft_commit='17863273c',
        map_spec='14bbbe4e1', map_tickets='932d00680', publish='f3e710125',
        branches=['research/back-fwd-nav-history-state']),
    'deliver-primitive': dict(
        size='large', kind='Go, with a little web',
        session='49b74ffb', spec_agent='ab6c5392818e3f98f',
        spec_base='8e272ad75', reviewed='08700eb40',
        build_base='5e1778f39', build_tip='709c53422', draft_commit=None,
        map_spec='6c6d9538c', map_tickets='fafbdce7b', publish='e4c6d5da7',
        branches=[]),
}


def run(*args, cwd=None):
    return subprocess.run(args, cwd=cwd, check=True, capture_output=True).stdout


def write(path, data):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, 'wb') as fh:
        fh.write(data if isinstance(data, bytes) else data.encode())


def export_store(commit, folder, dest):
    """Copies one ticket-store folder as it was at commit. Read-only on the store."""
    data = run('git', '--no-optional-locks', '-C', STORE, 'archive', commit, folder)
    with tarfile.open(fileobj=io.BytesIO(data)) as tar:
        for m in tar.getmembers():
            if not m.isfile() or m.name.endswith('.lock'):
                continue
            rel = os.path.relpath(m.name, folder)
            if rel.startswith('..'):
                raise SystemExit(f'unexpected path in store archive: {m.name}')
            member = tar.extractfile(m)
            assert member is not None
            write(os.path.join(dest, rel), member.read())


def transcript_calls(path):
    """Yields (timestamp, tool name, input, tool id, failed) in file order."""
    if not os.path.exists(path):
        raise SystemExit(f'transcript is gone: {path}')
    calls, failed = [], set()
    for line in open(path, errors='replace'):
        try:
            rec = json.loads(line)
        except ValueError:
            continue
        content = (rec.get('message') or {}).get('content')
        if not isinstance(content, list):
            continue
        for b in content:
            if not isinstance(b, dict):
                continue
            if b.get('type') == 'tool_use':
                calls.append((rec.get('timestamp') or '', b['name'], b.get('input') or {}, b['id']))
            elif b.get('type') == 'tool_result' and b.get('is_error'):
                failed.add(b.get('tool_use_id'))
    seen = set()
    for ts, name, inp, tid in calls:
        if tid in seen:
            continue
        seen.add(tid)
        yield ts, name, inp, tid, tid in failed


def spec_step(slug, spec, out):
    """Saves the spec subagent's prompt, the answers sent before its first draft,
    the review prompt, and the first draft replayed from Write and Edit calls."""
    pattern = os.path.join(PROJECTS, f'-Users-david-dev-gx-{slug}-design', spec['session'] + '*')
    mains = glob.glob(pattern + '.jsonl')
    if len(mains) != 1:
        raise SystemExit(f'{slug}: want one main transcript for {spec["session"]}, got {len(mains)}')
    main = mains[0]
    sub = os.path.join(main[:-len('.jsonl')], 'subagents', f'agent-{spec["spec_agent"]}.jsonl')
    sub_calls = list(transcript_calls(sub))
    spec_path = f'docs/specs/{slug}.md'
    first_write = next(ts for ts, n, i, _, bad in sub_calls
                       if n == 'Write' and not bad and i.get('file_path', '').endswith(spec_path))

    prompt, answers, review = None, [], None
    for ts, name, inp, _, bad in transcript_calls(main):
        if bad:
            continue
        if name in ('Agent', 'Task'):
            if ts < first_write and 'gx-to-spec' in inp.get('prompt', ''):
                prompt = inp['prompt']
            elif ts > first_write and review is None and 'review' in inp.get('description', '').lower():
                review = (ts, inp['prompt'])
        elif name == 'SendMessage' and ts < first_write and inp.get('to') == spec['spec_agent']:
            answers.append(inp.get('message') or inp.get('content') or '')
    if prompt is None or review is None or not all(answers):
        raise SystemExit(f'{slug}: spec prompt, review prompt or answer text not found')

    text, skipped = None, 0
    for ts, name, inp, _, bad in sub_calls:
        if bad or ts >= review[0] or not inp.get('file_path', '').endswith(spec_path):
            continue
        if name == 'Write':
            text = inp['content']
        elif name == 'Edit' and text is not None:
            if inp['old_string'] not in text:
                skipped += 1
                continue
            count = -1 if inp.get('replace_all') else 1
            text = text.replace(inp['old_string'], inp['new_string'], count)

    write(os.path.join(out, 'input/spec-prompt.md'), prompt)
    for n, a in enumerate(answers, 1):
        write(os.path.join(out, f'input/spec-answers-{n}.md'), a)
    write(os.path.join(out, 'reference/review-prompt.md'), review[1])
    return text, skipped, len(answers)


def story_count(text):
    inside, n = False, 0
    for line in text.splitlines():
        if line.startswith('## '):
            inside = line.strip() == '## User Stories'
        elif inside and re.match(r'\d+[a-z]?\. ', line):
            n += 1
    return n


def front(text, key):
    head = text.split('\n---', 1)[0]
    m = re.search(rf'^{key}:\s*(.*)$', head, re.M)
    return m.group(1).strip() if m else ''


def ticket_counts(folder):
    counts = {}
    for p in glob.glob(os.path.join(folder, 'issues/*.md')):
        t = open(p).read()
        kind = 'child' if front(t, 'parent') else front(t, 'type')
        counts[kind] = counts.get(kind, 0) + 1
    return dict(sorted(counts.items()))


def section(text, heading):
    m = re.search(rf'^## {re.escape(heading)}[ \t]*\n(.*?)(?=^## |\Z)', text, re.M | re.S)
    return m.group(1).strip() if m else ''


def problems(slug, epic, out):
    """Collects what the build's agents reported into one file for the grader."""
    parts = [f'# Reported problems: {slug}-impl', '',
             'Hints for the grader. A difference from the real build is not a fault.', '']
    tickets = [(os.path.basename(p), open(p).read()) for p in sorted(glob.glob(os.path.join(epic, 'issues/*.md')))]
    parts.append('## What went wrong (iteration summaries)')
    for name, t in tickets:
        wrong = [l for l in section(t, 'Iteration summaries').splitlines()
                 if re.match(r'- Went wrong:', l) and not re.match(r'- Went wrong:\s*(none|nothing)\.?\s*$', l, re.I)]
        if wrong:
            parts += ['', f'### {name}', ''] + wrong
    parts.append('')
    for heading in ('Spec deviations', 'Findings', 'Review results', 'Results'):
        parts.append(f'## {heading}')
        for name, t in tickets:
            body = section(t, heading)
            if body:
                parts += ['', f'### {name}', '', body]
        parts.append('')
    parts += ['## Fix, conflict and investigate tickets', '']
    for name, t in tickets:
        if front(t, 'parent') or front(t, 'type') in ('conflict-resolution', 'investigate'):
            parts.append(f'- {name} (type {front(t, "type")}, parent {front(t, "parent") or "none"})')
    parts += ['', '## Run log pauses and questions', '']
    log = os.path.join(epic, 'run-log.jsonl')
    if os.path.exists(log):
        for line in open(log):
            if re.search(r'"[a-z-]*(paused|waiting-for-answer|verify-cap-stopped|recovery-escalated|conflict-hit)"', line):
                parts.append('    ' + line.strip())
    write(os.path.join(out, 'problems.md'), '\n'.join(parts) + '\n')


def follow_ups(slug, out):
    n = 0
    for root in glob.glob(os.path.join(STORE, 'gx/follow-ups*')) + glob.glob(os.path.join(STORE, 'gx/.archive/follow-ups*')):
        for p in glob.glob(os.path.join(root, '**/*.md'), recursive=True):
            if f'{slug}-impl' in open(p, errors='replace').read():
                dest = os.path.join(out, 'follow-ups', os.path.basename(root) + '__' + os.path.basename(p))
                os.makedirs(os.path.dirname(dest), exist_ok=True)
                shutil.copyfile(p, dest)
                n += 1
    return n


def build_one(slug, spec, repo, out):
    bare = os.path.join(out, 'repo.git')
    roles = {r: spec[r] for r in ('spec_base', 'reviewed', 'build_base', 'build_tip', 'draft_commit') if spec[r]}
    shas = {}
    for role, short in roles.items():
        sha = run('git', '-C', repo, 'rev-parse', '--verify', short + '^{commit}').decode().strip()
        shas[role] = sha
        run('git', '-C', bare, 'fetch', '-q', '--no-tags',
            '--upload-pack=git -c uploadpack.allowAnySHA1InWant=true upload-pack',
            repo, f'{sha}:refs/heads/{slug}/{role.replace("_", "-")}')
    for b in spec['branches']:
        run('git', '-C', bare, 'fetch', '-q', '--no-tags', repo, f'refs/heads/{b}:refs/heads/{b}')

    d = os.path.join(out, slug)
    export_store(spec['map_spec'], f'gx/{slug}', os.path.join(d, 'input/map'))
    export_store(spec['map_tickets'], f'gx/{slug}', os.path.join(d, 'input-tickets/map'))
    export_store(spec['publish'], f'gx/{slug}-impl', os.path.join(d, 'reference/original-tickets'))

    draft, skipped, rounds = spec_step(slug, spec, d)

    def at(role):
        return run('git', '-C', bare, 'show', f'{shas[role]}:docs/specs/{slug}.md')

    draft_source = 'transcript replay'
    draft_matches_commit = None
    if spec['draft_commit']:
        committed = at('draft_commit')
        draft_matches_commit = draft is not None and draft.encode() == committed
        draft, draft_source = committed.decode(), f'commit {spec["draft_commit"]}'
    elif draft is None or skipped:
        raise SystemExit(f'{slug}: first draft cannot be replayed ({skipped} edits did not apply)')
    write(os.path.join(d, 'spec/draft1.md'), draft)
    write(os.path.join(d, 'spec/reviewed.md'), at('reviewed'))
    write(os.path.join(d, 'spec/as-built.md'), at('build_base'))

    key = os.path.join(d, 'answer-key')
    rng = f'{shas["build_base"]}..{shas["build_tip"]}'
    write(os.path.join(key, 'final.diff'), run('git', '-C', bare, 'diff', '--binary', rng))
    write(os.path.join(key, 'diffstat.txt'), run('git', '-C', bare, 'diff', '--stat=200', rng))
    commits = run('git', '-C', bare, 'log', '--reverse', '--format=%H %s', rng)
    stray = [l for l in commits.decode().splitlines() if not re.match(rf'\w+ {slug}(-impl)?[/:]', l)]
    if stray:
        raise SystemExit(f'{slug}: build range holds other work: {stray[:3]}')
    write(os.path.join(key, 'commits.txt'), commits)

    # The final epic and map: .archive is local only, so copy them now.
    for name, dest in ((f'{slug}-impl', os.path.join(key, 'impl-epic')),
                       (slug, os.path.join(d, 'reference/map-final'))):
        src = os.path.join(STORE, 'gx/.archive', name)
        if not os.path.isdir(src):
            raise SystemExit(f'{slug}: archived epic is gone: {src}')
        shutil.copytree(src, dest, ignore=shutil.ignore_patterns('*.lock'))
    problems(slug, os.path.join(key, 'impl-epic'), key)
    nfollow = follow_ups(slug, key)

    return dict(
        size=spec['size'], kind=spec['kind'], commits=shas, branches=spec['branches'],
        ticket_store_commits={k: spec[k] for k in ('map_spec', 'map_tickets', 'publish')},
        user_stories={v: story_count(open(os.path.join(d, f'spec/{v}.md')).read())
                      for v in ('draft1', 'reviewed', 'as-built')},
        spec_answer_messages=rounds, draft1_source=draft_source,
        draft1_replay_matches_commit=draft_matches_commit,
        original_tickets=ticket_counts(os.path.join(d, 'reference/original-tickets')),
        final_tickets=ticket_counts(os.path.join(key, 'impl-epic')),
        build_commits=len(commits.splitlines()), follow_up_files=nfollow,
        diffstat=open(os.path.join(key, 'diffstat.txt')).read().strip().splitlines()[-1].strip())


def main():
    ap = argparse.ArgumentParser(description=(__doc__ or '').splitlines()[0])
    ap.add_argument('--repo', required=True, help='any gx checkout that still has the commits')
    ap.add_argument('--out', default=DEFAULT_OUT)
    args = ap.parse_args()
    out = os.path.abspath(args.out)
    if os.path.exists(out):
        raise SystemExit(f'{out} exists; the set is frozen, so build into a new folder')
    if os.path.commonpath([out, STORE]) == STORE:
        raise SystemExit('refusing to write inside the live ticket store')
    os.umask(0o077)
    tmp = out + '.partial'
    shutil.rmtree(tmp, ignore_errors=True)
    os.makedirs(tmp)
    run('git', 'init', '-q', '--bare', os.path.join(tmp, 'repo.git'))
    repo = os.path.abspath(args.repo)
    manifest = {'specs': {s: build_one(s, c, repo, tmp) for s, c in SPECS.items()}}
    sums = {}
    for base, dirs, files in os.walk(tmp):
        if base == tmp and 'repo.git' in dirs:
            dirs.remove('repo.git')
        for f in files:
            p = os.path.join(base, f)
            sums[os.path.relpath(p, tmp)] = hashlib.sha256(open(p, 'rb').read()).hexdigest()
    manifest['sha256'] = dict(sorted(sums.items()))
    write(os.path.join(tmp, 'MANIFEST.json'), json.dumps(manifest, indent=2) + '\n')
    os.rename(tmp, out)
    print(json.dumps(manifest['specs'], indent=2))
    print(f'files: {len(sums)}  set: {out}')


if __name__ == '__main__':
    sys.exit(main())
