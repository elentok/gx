# pyright: basic
"""Writes the grader's input for one spec: every ticket set under a random label.

Follows map ticket "Ticket grading checklist". The key that maps labels to runs
is written beside the grader folder, never inside it.
"""
import glob, json, os, random, re, shutil, subprocess

# Words that name an arm. --scrub adds more.
ARM_WORDS = [r'gx-writer', r'writer\.md', r'small[- ]writers?', r'spec[- ](?:does[- ]the[- ])?slicing',
             r'claim[- ]checker', r'[\w./-]*\.tickets\.ya?ml', r'tickets draft submit']
KEPT_FIELDS = ('type', 'blocked_by', 'expected_context_window', 'parent')
HINTS = ('final.diff', 'diffstat.txt', 'commits.txt', 'problems.md')

INSTRUCTIONS = """# Grade the ticket sets of one spec

Each `set-*` folder holds the tickets that one pipeline wrote from the same frozen inputs, and the
spec those tickets cover. `code/` is the repository before the real build. Grade every set.

Write a fault list per set. A fault is one of:

- A wrong claim about the code or the test fixtures.
- A rule that contradicts the code, the spec or the ticket's own acceptance criteria.
- A test seam that is missing or cannot be reached.
- A missing file, symbol or caller in "Where to look".
- Bad slicing: a wrong or missing blocker, two open tickets on the same lines, several jobs in one
  ticket, or a ticket with nothing to build.
- A spec user story or Verification entry that no ticket of that set covers.

Mark each fault **serious** (the agent would build the wrong thing, stop to ask, or miss a
requirement) or **minor** (extra searching only). Prove each fault with the code or the spec. A fault
without proof does not count. There is no weighted score.

Do not grade estimates, and do not count `lint-claims` misses: a script counts those.

`hint/` holds the final diff of the real build and the problems its agents reported. It is a hint
only. "Different from the real build" is not a fault.

For each set, also give the number of user stories in its spec.
"""


def scrub_text(text, replacements, words):
    for old, new in replacements:
        text = text.replace(old, new)
    # Publish stamps caller lists with the run's own commit.
    text = re.sub(r'(verified at )`?[0-9a-f]{7,40}`?', r'\1<commit>', text)
    text = re.sub(r'(?m)^.*BENCH-SKIPPED.*\n?', '', text)
    # Label lines that only one pipeline writes. The facts under them stay, to be graded.
    text = re.sub(r'(?m)^\s*(?:- )?(?:Verified facts \(|Spec user stories:|Creates:).*\n', '', text)
    for word in words:
        text = re.sub(word, '<removed>', text, flags=re.I)
    return text


def clean_ticket(text, keep_frontmatter=True):
    """Drops the frontmatter fields that tell when and by which run a ticket was made."""
    if not text.startswith('---\n') or '\n---\n' not in text[3:]:
        return text
    head, body = text[4:].split('\n---\n', 1)
    kept, keeping = [], False
    for line in head.split('\n'):
        if re.match(r'^\S', line):
            keeping = line.split(':', 1)[0] in KEPT_FIELDS
        if keeping:
            kept.append(line)
    if keep_frontmatter and kept:
        return '---\n' + '\n'.join(kept) + '\n---\n' + body
    return body.lstrip('\n')


def _save(path, text):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, 'w') as fh:
        fh.write(text)


def build(spec, result_dirs, out, frozen, scrub=(), rng=None):
    runs = []
    for folder in result_dirs:
        with open(os.path.join(folder, 'run.json')) as fh:
            run = json.load(fh)
        if run['spec'] != spec:
            raise SystemExit(f'{folder}: a run of {run["spec"]}, not {spec}')
        if run['status'] != 'published':
            raise SystemExit(f'{folder}: status is "{run["status"]}", only a published run is graded')
        runs.append((os.path.abspath(folder), run))
    target = os.path.join(os.path.abspath(out), spec)
    key_path = os.path.join(os.path.abspath(out), f'{spec}.key.json')
    if os.path.exists(target) or os.path.exists(key_path):
        raise SystemExit(f'{target} or its key exists')
    os.umask(0o077)
    (rng or random.SystemRandom()).shuffle(runs)

    words = ARM_WORDS + list(scrub)
    key = {}
    for number, (folder, run) in enumerate(runs):
        label = 'set-' + chr(ord('A') + number)
        # Longest first, so the run folder is not replaced before its subfolders.
        run_dir = run['run_dir']
        replacements = [(os.path.join(run_dir, 'clone'), '<repo>'), (os.path.join(run_dir, 'store'), '<store>'),
                        (os.path.join(run_dir, 'home'), '<home>'), (run_dir, '<run>'), (run['run_id'], '<run>')]
        epic = os.path.join(folder, 'store/gx', f'{spec}-impl')
        dest = os.path.join(target, label)
        count = 0
        for path in sorted(glob.glob(os.path.join(epic, 'issues/*.md'))):
            with open(path) as fh:
                text = scrub_text(clean_ticket(fh.read()), replacements, words)
            _save(os.path.join(dest, 'tickets', os.path.basename(path)), text)
            count += 1
        if not count:
            raise SystemExit(f'{folder}: no published tickets')
        for source, name, frontmatter in ((os.path.join(epic, 'ticket.md'), 'epic.md', False),
                                          (os.path.join(folder, 'spec', f'{spec}.md'), 'spec.md', False)):
            with open(source) as fh:
                _save(os.path.join(dest, name), scrub_text(clean_ticket(fh.read(), frontmatter), replacements, words))
        key[label] = {k: run.get(k) for k in ('run_id', 'harness', 'pipeline', 'gx', 'lint_claims')}
        key[label]['results'] = folder

    hint = os.path.join(target, 'hint')
    os.makedirs(hint)
    for name in HINTS:
        shutil.copy(os.path.join(frozen, spec, 'answer-key', name), hint)
    code = os.path.join(target, 'code')
    # --no-local copies only what the branch reaches, so no commit of the build comes along.
    subprocess.run(['git', 'clone', '-q', '--no-local', '--single-branch', '--no-tags', '--branch', f'{spec}/spec-base',
                    os.path.join(frozen, 'repo.git'), code], check=True, capture_output=True)
    subprocess.run(['git', '-C', code, 'remote', 'remove', 'origin'], check=True, capture_output=True)
    _save(os.path.join(target, 'INSTRUCTIONS.md'), INSTRUCTIONS)
    _save(key_path, json.dumps(key, indent=2) + '\n')
    return target, key_path
