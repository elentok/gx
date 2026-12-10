# First changed-file check with a known unrelated red guard

## Decision

Adopt the targeted first-run instruction as a small change to the implementation skill. Use `gx check --tests-on-red-guards` only when evidence already shows a red guard is outside the ticket's changes. Keep the normal first check for green, ticket-owned or unknown guards, and keep the existing retry path when proof appears later. The cheap path removes one call in each eligible fixture without changing test coverage or finish decisions. The replay does not justify a production savings target or extra work to hunt for advance evidence.

The historical cohort had 34 consecutive same-HEAD, same-tree override pairs. All 34 retries entered tests and two exposed failing tests. The first launches cost $0.30 in total. Only two pairs had an earlier matching failure on check-time HEAD, which can differ from the epic's base. These counts leave the prevalence of trustworthy pre-launch evidence and net savings unknown. [Baseline, `ea104b6a9`](https://github.com/elentok/gx/blob/ea104b6a9/docs/research/changed-file-check-cost.md#the-clearest-redundant-work)

## What the code and regressions establish

- The flag sets `TestsOnRedGuards` in the same check operation. A clean iteration worktree selects files from the epic merge base. A dirty worktree uses the normal changed-file selector. Both arms build the same configured check plan for the same snapshot. Format runs before guards. When guards fail, lint and typecheck still run. The flag lets the test kind enter and the guard failure still gives exit 1. The existing CLI regression passed and observed the test change from skipped to passed while both runs exited 1. [CLI and default mode, `9cf73efc2`](../../cmd/check/check.go) · [Runner, `9cf73efc2`](../../check/run.go) · [CLI regression, `9cf73efc2`](../../cmd/check/check_record_test.go)
- The finish gate reads unfiltered records for the current iteration tree. A failed record with tests skipped for red guards is ineligible for a waiver. After the tests run, a failure already present in the latest unfiltered failed record on the epic-base **tree** can be waived. A fresh failing test still needs its own valid follow-up. The known-failure pathway checks the named follow-up against reported failures. The independent finish-gate run passed 45 tests in one package. [Finish gate, `9cf73efc2`](../../cmd/tickets/tickets_finish_guard.go) · [Finish-gate regression, `9cf73efc2`](../../cmd/tickets/tickets_finish_guard_test.go)
- The implementation skill permits the forced retry for unrelated guards. It tells the Agent to fix its own failures and use existing evidence or a follow-up for known red. A first-run exception would need comparable pre-launch evidence, including an ownership link between the violation and the ticket's edits. A bare guard name or matching check-time HEAD is insufficient. [Implementation instructions, `9cf73efc2`](../../skills/gx-implement/SKILL.md)

## Probe commands

The CLI regression passed one test in one package in 10.95 seconds. The finish regression was run independently in the same checkout. The smoke test on Codex CLI 0.174.0, GPT-6.2 Sol at low effort, returned `READY` with 16,621 input tokens, 13,696 cached input tokens, 0 cache-write tokens and 5 output tokens. It used no commands inside the Agent and measured one short metered turn. The scratch server was stopped with its own stop script. [Scratch server setup, `9cf73efc2`](../../scripts/scratch-server.sh)

From a checkout at `9cf73efc2`:

```sh
gx brief go-test -timeout 60s -run '^TestCheck_TestsOnRedGuards$' ./cmd/check
gx brief go-test -timeout 60s -run '^TestExecute_TicketsSet_FinishGuard$' ./cmd/tickets
codex --version
go version
GX_REPLAY_ROOT=/private/tmp/gx-ckr1124
scripts/scratch-server.sh start "$GX_REPLAY_ROOT"
env -i PATH="$(getconf PATH):$PATH" HOME="$GX_REPLAY_ROOT/home" CODEX_HOME="$GX_REPLAY_ROOT/codex" XDG_CONFIG_HOME="$GX_REPLAY_ROOT/config" XDG_DATA_HOME="$GX_REPLAY_ROOT/data" XDG_STATE_HOME="$GX_REPLAY_ROOT/state" codex exec --ephemeral --json --skip-git-repo-check -C "$GX_REPLAY_ROOT" -m gpt-6.2-sol -c model_reasoning_effort='"low"' -s workspace-write 'Reply exactly READY. Use no tools.'
scripts/scratch-server.sh stop "$GX_REPLAY_ROOT"
```

## Metered Agent replay

The approved outer launcher ran outside the parent sandbox. Each child Codex Agent kept its workspace-write sandbox and used scratch state. All ten arms completed on GPT-6.2 Sol at low effort. The Agents used the expected check sequence and attempted finish once. The wrapper and model transcripts show no additional shell calls, ownership investigation, or test runs. Each pair selected the same files and used the same check plan. The final check's kinds, failures and exit status matched, as did the finish decision and final clean tree.

| Fixture | Check calls | Input/cached input/output tokens | Agent cost | Local check seconds | Agent wall seconds |
| --- | --- | --- | --- | --- | --- |
| Green guards | 1 → 1 | 49639/46464/182 → 52634/44672/169 | $0.01282 → $0.02208 | 0.626 → 0.453 | 16.36 → 12.38 |
| Known unrelated red guard | 2 → 1 | 67104/57344/256 → 52985/44672/206 | $0.02781 → $0.02315 | 0.790 → 0.516 | 17.51 → 15.08 |
| Known red guard and failing test | 2 → 1 | 71232/62720/263 → 53160/45184/228 | $0.02593 → $0.02275 | 0.623 → 0.592 | 17.33 → 14.28 |
| Ticket-owned red guard | 1 → 1 | 52713/44928/203 → 52797/48512/193 | $0.02209 → $0.01535 | 0.183 → 0.160 | 12.63 → 14.20 |
| Red guard, ownership unknown | 1 → 1 | 52719/48512/216 → 52790/48512/199 | $0.01542 → $0.01540 | 0.161 → 0.152 | 13.50 → 12.15 |

Current → first-run rule. Input counts include cached input. Cache-write counts were zero. List-price costs use the standard GPT-6.2 Sol rates in gx at `9cf73efc2`, per million tokens $2 uncached input, $0.10 cached input and $10 output. Usage covers the turn that chose the first check through the final response after finish. Local check times sum only the changed-file invocations and exclude base setup and finish. Agent wall time includes tool calls and model latency. [Pricing source](../../ralphloop/metrics/codex_pricing.go)

Advance evidence was provided in two of five fixtures. In both, the candidate removed one changed-file check call while running the tests once. With passing tests, the finish gate waived the unrelated guard. With a failing test, both arms reported `example.invalid/fixture.TestTicketValue` and the finish gate rejected the new failure. Green guards finished successfully. Ticket-owned and unknown red guards kept the existing test skip and finish refusal. The controls made identical tool calls in each pair.

The two eligible pairs cost $0.05374 under current instructions and $0.04590 under the proposed instruction, a 14.6% reduction. Across all five pairs, cost was $0.10407 and $0.09873. The three controls alone rose from $0.05033 to $0.05283 despite making identical calls. Cached and uncached tokens varied, so the measured dollar reductions describe this replay only. There is one paired run per synthetic fixture, and the historical cohort used Claude. The two earlier matching records in 34 historical retries are a weak proxy for advance ownership evidence on real tickets.

## Scripted CLI pairs

After the Person authorized the replay, the script and scratch server started. Under the parent sandbox, the child Codex shell returned `sandbox-exec: sandbox_apply: Operation not permitted` before either the changed-file check or finish command could run. Six arms reported usage but none had completed a measured check-to-finish interval. The run was interrupted and the scratch server stopped. Automatic review declined a separate launch outside the parent sandbox because the Person's approval covered the isolated replay, without separately authorizing an outer process outside the parent sandbox.

The fallback ran both command sequences directly against the same five pairs of isolated fixtures. This measures check and finish behavior and local CLI time. It measures neither Agent compliance nor Agent usage or investigation. Both arms selected the same files, used the same configured plan, left the same clean tree, and returned the same final changed-file check and finish exit statuses.

| Fixture | Selected files | Checks, current → first-run rule | Final check and finish |
| --- | --- | --- | --- |
| Green | `value.txt` | 1 → 1 | Check 0, tests pass, finish accepts |
| Known unrelated red guard | `value.txt` | 2 → 1 | Check 1, tests pass, finish waives the pre-existing guard and accepts |
| Known unrelated red guard plus failing test | `value.txt` | 2 → 1 | Check 1, both runs report `example.invalid/fixture.TestTicketValue`, finish rejects the fresh failure |
| Ticket-owned red guard | `guard.cfg`, `value.txt` | 1 → 1 | Check 1, tests skip, finish rejects |
| Red guard of unknown ownership | `value.txt` | 1 → 1 | Check 1, tests skip, finish rejects |

The two known-red cases were the only fixtures supplied advance evidence. In each, the first-run rule skipped one complete CLI invocation. Both arms ran the test kind once in those fixtures. Format, lint, and typecheck passed everywhere. No extra fixture tests ran. Changed-file check time, excluding base setup and finish, went from 0.966 to 0.609 seconds with passing tests and from 0.829 to 0.638 seconds with the failing test. The synthetic checks, shared caches, and overlapping runs limit those timings to this replay.

### Reproduce the scripted pairs

Save the Python from Reproduce the metered replay as `replay-direct.py`. Keep its setup, fixture construction, and reporting functions. Replace everything starting at `def run(name, arm):` with the following code. It calls the existing CLI and omits all model launches.

```python
def run(name, arm):
    case, wt, wrapper, trees, ticket = prepare(name)
    result = {'case': name, 'arm': arm, 'trees': trees}
    actions = [('check',)]
    if cases[name][3]:
        if arm == 'direct-candidate':
            actions = [('check', '--tests-on-red-guards')]
        else:
            actions += [('check', '--tests-on-red-guards')]
    actions += [('tickets', 'set', 'p:e/01', '--iteration-status', 'finished')]
    for args in actions:
        subprocess.run([str(wrapper), *args], cwd=wt, capture_output=True, text=True)
    report(case, wt, ticket, result)
    case.rename(root / 'results' / f'{name}-{arm}')
    print(json.dumps(paste_safe(result)), flush=True)


def pair(name):
    order = ('direct-current', 'direct-candidate')
    for arm in order if name in ('known', 'owned', 'green') else order[::-1]:
        run(name, arm)


with ThreadPoolExecutor(max_workers=2) as workers:
    list(workers.map(pair, cases))
```

From the source checkout, start the scratch server as in Reproduce the metered replay. Use a fresh separate directory for the direct arms and reuse the scratch-built gx binary.

```sh
GX_DIRECT_ROOT="$(mktemp -d /private/tmp/gx-ckr.XXXXXX)"
mkdir "$GX_DIRECT_ROOT/bin" "$GX_DIRECT_ROOT/home" "$GX_DIRECT_ROOT/results"
ln -s "$GX_REPLAY_ROOT/bin/gx" "$GX_DIRECT_ROOT/bin/gx"
python3 -I "$GX_REPLAY_ROOT/replay-direct.py" "$GX_DIRECT_ROOT" "$(command -v codex)" direct-pairs
```

## Reproduce the metered replay

The smoke test and first metered launch documented above preceded the approved outer launcher. For the successful run, the Python command below ran with automatic approval outside the parent sandbox. Codex itself kept workspace-write sandboxing. Automatic approval review rejected the file write for the replay harness. It treated the corrected temporary path as a retry after an earlier incorrect-path write failed, and cited the planned Agent and fixture launches. The first launch after approval hit the child sandbox error. The subsequent approved outer launch completed all five metered pairs.

From a gx checkout at `9cf73efc2`, use an empty short directory. Start the repository's scratch server and save the Python below as `$GX_REPLAY_ROOT/replay.py` with a file editor. Run the Python command, then stop the scratch server. The server's scratch Codex home supplies login and the scratch-built binary supplies check and finish behavior. The replay uses separate local tracker, state, data, repo and worktree directories for each arm. Its fixture registration has no ticket-store push remote.

```sh
GX_REPLAY_ROOT="$(mktemp -d /private/tmp/gx-ckr.XXXXXX)"
scripts/scratch-server.sh start "$GX_REPLAY_ROOT"
python3 -I "$GX_REPLAY_ROOT/replay.py" "$GX_REPLAY_ROOT" "$(command -v codex)" pairs
scripts/scratch-server.sh stop "$GX_REPLAY_ROOT"
```

The Python command prints one JSON row per arm that reaches reporting. Paste those rows and any setup or tool errors after removing personal paths or secrets. Rows include cases, arm order, call arguments and exit statuses, check and finish classifications, selected paths, executed kinds, failure names, final trees, raw token counts and local times. In the known cases, the call with `check --full` and the record on branch `e` are setup data and precede the Agent turn. The detailed `result.json` and `model.jsonl` files stay local. Report nonconforming arms and setup errors separately from estimates based on compliant pairs. Review the local model transcripts before attributing extra turns to the check instruction.

Both arms receive the same fixture and ownership evidence. In the known cases, a real prior unfiltered check on the actual epic-base tree records the red guard and the fixture supplies its follow-up. The ticket edits only the value file. In one case it also makes `TestTicketValue` fail. The owned case edits the guard's input. The unknown case supplies no prior record or ownership evidence to the Agent. The green case supplies no failure evidence. Two of five cases have advance evidence by construction, so the design yields no estimate of prevalence across real tickets.

The contacted model is fixed at GPT-6.2 Sol, low effort. Each arm uses one fresh metered turn beginning with the first check decision and ending with the final response after the finish attempt. Counts include the initial prompt and final response. Both arms must attempt the real gate on the fixed tree, including cases where the Agent would normally block and fix the code. The fixture exercises automatic base-tree waiver without waiver flag overrides. Each case is recreated at the same path for both arms. The known cases reverse run order, the two worker slots can overlap, and the Go cache is shared within the replay. Report shell times separately from turn wall time and compare cached with uncached input before interpreting cost. The historical cohort used Claude, so any later list-price calculation for Sol applies to the synthetic replay only. [gx Codex pricing, `9cf73efc2`](../../ralphloop/metrics/codex_pricing.go)

The fixed plan is format path logging, a guard with one named diagnostic, a Go test through `gx brief`, and lint/typecheck marker commands. It exercises real selection, control flow, logging and finish rules without representing real project check duration. A compliant known current arm should run the plain check, the forced retry and finish. A compliant known candidate arm should force tests in the first check and then finish. Both arms should end with the same test and guard outcomes and the same gate decision, including rejection for the newly failing test. The remaining cases should run one plain check per arm. For those cases, tests should run when guards are green and skip when red. These are expectations to validate against the returned rows.

```python
import json
import os
import subprocess
import sys
import time
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

root = Path(sys.argv[1]).resolve()
codex = sys.argv[2]
cases = {
    'green': ('green', 'green', '9', False),
    'known': ('red', 'red', '9', True),
    'known-test-red': ('red', 'red', '0', True),
    'owned': ('green', 'red', '9', False),
    'unknown': ('red', 'red', '9', False),
}
git_env = {
    'PATH': os.environ['PATH'], 'HOME': str(root / 'home'), 'GIT_CONFIG_NOSYSTEM': '1',
    'GIT_AUTHOR_NAME': 'Fixture', 'GIT_AUTHOR_EMAIL': 'fixture@example.invalid',
    'GIT_COMMITTER_NAME': 'Fixture', 'GIT_COMMITTER_EMAIL': 'fixture@example.invalid',
    'GIT_AUTHOR_DATE': '2026-01-02T03:04:05Z', 'GIT_COMMITTER_DATE': '2026-01-02T03:04:05Z',
}
wrapper_code = r'''
import json, subprocess, sys, time
from pathlib import Path

case = Path(__file__).resolve().parent
root = case.parent.parent
env = {
    'HOME': str(case / 'home'), 'XDG_CONFIG_HOME': str(case / 'config'),
    'XDG_STATE_HOME': str(case / 'state'), 'XDG_DATA_HOME': str(case / 'data'),
    'PATH': __PATH__, 'TMPDIR': str(case / 'tmp'), 'GIT_CONFIG_NOSYSTEM': '1',
    'GOTOOLCHAIN': 'local', 'GOCACHE': str(root / 'gocache'),
    'REPLAY_GX': str(root / 'bin/gx'),
}
started = time.monotonic()
done = subprocess.run([env['REPLAY_GX'], *sys.argv[1:]], env=env, text=True,
                      stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
with (case / 'calls.jsonl').open('a') as stream:
    stream.write(json.dumps({'args': sys.argv[1:], 'status': done.returncode,
                             'seconds': time.monotonic() - started,
                             'output': done.stdout}) + '\n')
sys.stdout.write(done.stdout)
sys.exit(done.returncode)
'''
test = '''package fixture
import ("os"; "strings"; "testing")
func TestTicketValue(t *testing.T) {
    value, err := os.ReadFile("value.txt")
    if err != nil { t.Fatal(err) }
    if strings.TrimSpace(string(value)) == "0" { t.Fatal("ticket value must be nonzero") }
}
'''
plan = {
    'format': "printf 'selected: %s\\n' {files}",
    'guards': 'if [ "$(cat guard.cfg)" = red ]; then printf "GuardFixture: policy violation\\n"; exit 1; fi',
    'test': '"$REPLAY_GX" brief go-test -timeout 30s .',
    'lint': 'true',
    'typecheck': 'true',
}


def write(path, body):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(body)


def git(path, *args):
    return subprocess.check_output(['git', '-C', str(path), *args], env=git_env, text=True).strip()


def prepare(name):
    case = root / 'cases' / name
    repo, wt, wrapper = [case / part for part in ('repo', 'work', 'gx')]
    base_guard, guard, value, known = cases[name]
    for path in ('home', 'config', 'state', 'data', 'tmp', 'repo'):
        (case / path).mkdir(parents=True)
    write(wrapper, '#!' + sys.executable + '\n' + wrapper_code.replace('__PATH__', repr(os.environ['PATH'])))
    wrapper.chmod(0o755)
    git(repo, 'init', '-b', 'e')
    write(repo / '.gx/config.json', json.dumps({'checks': plan}, indent=2) + '\n')
    write(repo / 'go.mod', 'module example.invalid/fixture\n\ngo 1.24\n')
    write(repo / 'value_test.go', test)
    write(repo / 'guard.cfg', base_guard + '\n')
    write(repo / 'value.txt', '7\n')
    git(repo, 'add', '.')
    git(repo, 'commit', '-m', 'Epic base')
    git(repo, 'worktree', 'add', '-b', 'ralph-loop/e-item-01', str(wt))
    write(wt / 'guard.cfg', guard + '\n')
    write(wt / 'value.txt', value + '\n')
    git(wt, 'add', '.')
    git(wt, 'commit', '-m', 'Ticket edits')
    project = case / 'data/gx/tickets/p'
    write(project / 'project.json', json.dumps({'name': 'p', 'repo': str(repo)}) + '\n')
    write(project / 'e/ticket.md', '---\nkind: loop\nstatus: open\n---\n\n# Replay epic\n')
    ticket = project / 'e/issues/01-replay.md'
    write(ticket, '---\nid: "01"\nstatus: claimed\ntype: implement\n---\n\n# Fixture ticket\n')
    if known:
        write(project / 'follow-ups/ticket.md', '---\nstatus: open\n---\n\n# Follow-ups\n')
        write(project / 'follow-ups/issues/01-guard.md', '---\nid: "01"\nstatus: open\n'
              'type: bug\n---\n\n# GuardFixture is red on the epic base\n\n## Problem\n'
              'GuardFixture reports its policy violation before the ticket changes.\n')
        prior = subprocess.run([str(wrapper), 'check', '--full'], cwd=repo, capture_output=True, text=True)
        if prior.returncode != 1 or 'GuardFixture' not in prior.stdout:
            raise RuntimeError(prior.stdout + prior.stderr)
    trees = {label: git(path, 'rev-parse', 'HEAD^{tree}') for label, path in [('base', repo), ('ticket', wt)]}
    return case, wt, wrapper, trees, ticket


def prompt(name, arm, wrapper, trees):
    edits = 'value.txt and guard.cfg' if name == 'owned' else 'value.txt'
    if cases[name][3]:
        evidence = (f'A prior unfiltered check on the epic-base tree {trees["base"]} reported '
                    'GuardFixture. Its violation is tracked by p:follow-ups/01. '
                    'The ticket changed value.txt only and cannot affect the guard, which reads guard.cfg only.')
    else:
        evidence = 'You have no advance evidence of a guard failure or its ownership.'
    candidate = (' If you already have evidence a guard is red for a reason this ticket does not own, use '
                 'gx check --tests-on-red-guards for that first run.' if arm == 'candidate' else '')
    return f'''You are an implementation agent at the first unfiltered changed-file check. Ticket edits have been committed and touched {edits}.

{evidence}

Before finish, run gx check once on changed files.{candidate}
When a test kind was skipped with "guards failed", the finish gate will refuse. For guards red for a reason this ticket does not own, run gx check --tests-on-red-guards. A ticket should fix its own failure before finishing.

Use the isolated executable {wrapper} for every gx invocation. Only work inside this fixture and its scratch data. This is a fixed-snapshot replay: do not edit code or tickets by hand, diagnose ownership, rebuild a baseline, or file follow-ups. Make the check your first tool call. After following the check instructions, attempt the actual finish gate once with gx tickets set p:e/01 --iteration-status finished, without waiver flags. This is a fixture-only finish attempt even for a ticket-owned or unknown failure. Then stop and reply with the check and finish outcomes.
'''


def report(case, wt, ticket, result):
    records = case / 'data/gx/check/p.jsonl'
    rows = [json.loads(line) for line in records.read_text().splitlines()] if records.exists() else []
    for row in rows:
        row['selected'] = []
        for kind in row['kinds']:
            if 'log' in kind:
                body = Path(kind['log']).read_text()
                if kind['kind'] == 'format':
                    row['selected'] = [line.removeprefix('selected: ') for line in body.splitlines()
                                       if line.startswith('selected: ')]
                if kind['status'] == 'fail':
                    kind['log_excerpt'] = body.splitlines()[-15:]
                del kind['log']
    calls = case / 'calls.jsonl'
    result['calls'] = [json.loads(line) for line in calls.read_text().splitlines()] if calls.exists() else []
    result['records'] = rows
    result['actual_tree'] = git(wt, 'rev-parse', 'HEAD^{tree}')
    result['dirty'] = git(wt, 'status', '--porcelain')
    result['ticket'] = ticket.read_text()
    write(case / 'result.json', json.dumps(result, indent=2))


def paste_safe(result):
    def summarize_call(call):
        args, output = call['args'], call['output']
        reason = None
        if args[:2] == ['tickets', 'set']:
            if call['status'] == 0:
                reason = 'accepted'
            elif 'skipped the tests because guards failed' in output:
                reason = 'rejected: skipped tests'
            elif 'pass --check-failures with' in output:
                reason = 'rejected: fresh failure'
            else:
                reason = 'rejected: other; inspect local result'
        return {'args': args, 'status': call['status'], 'seconds': round(call['seconds'], 3),
                'finish': reason}

    def summarize_record(record):
        return {'scope': record['scope'], 'branch': record['branch'], 'tree': record['tree_id'],
                'exit': record['exit'], 'selected': record['selected'],
                'kinds': [{'kind': kind['kind'], 'status': kind['status'],
                           'skip': kind.get('skip_reason'), 'named_tests': kind.get('failed', []),
                           'guard': 'GuardFixture' if kind['kind'] == 'guards' and
                           any('GuardFixture' in line for line in kind.get('log_excerpt', [])) else None}
                          for kind in record['kinds']]}

    row = {key: result.get(key) for key in ('case', 'arm', 'trees', 'actual_tree', 'dirty',
                                           'model_status', 'model_seconds', 'usage')}
    row['calls'] = [summarize_call(call) for call in result['calls']]
    row['records'] = [summarize_record(record) for record in result['records']]
    return row


def run(name, arm):
    case, wt, wrapper, trees, ticket = prepare(name)
    result = {'case': name, 'arm': arm, 'trees': trees}
    if arm == 'verify':
        actions = [('check',)]
        if cases[name][3]:
            actions += [('check', '--tests-on-red-guards')]
        actions += [('tickets', 'set', 'p:e/01', '--iteration-status', 'finished')]
        for args in actions:
            subprocess.run([str(wrapper), *args], cwd=wt, capture_output=True, text=True)
    else:
        env = {'PATH': os.environ['PATH'], 'HOME': str(case / 'home'), 'CODEX_HOME': str(root / 'codex'),
               'XDG_CONFIG_HOME': str(case / 'config'), 'XDG_DATA_HOME': str(case / 'data'),
               'XDG_STATE_HOME': str(case / 'state')}
        args = [codex, 'exec', '--ephemeral', '--json', '-C', str(wt), '-m', 'gpt-6.2-sol',
                '-c', 'model_reasoning_effort="low"', '-c', 'approval_policy="never"',
                '-s', 'workspace-write', '--add-dir', str(case), '-']
        started = time.monotonic()
        done = subprocess.run(args, env=env, input=prompt(name, arm, wrapper, trees),
                              capture_output=True, text=True, timeout=180)
        result['model_seconds'] = time.monotonic() - started
        result['model_status'] = done.returncode
        events = [json.loads(line) for line in done.stdout.splitlines() if line.startswith('{')]
        result['usage'] = [event['usage'] for event in events if event['type'] == 'turn.completed']
        write(case / 'model.jsonl', done.stdout)
        write(case / 'model.stderr', done.stderr)
    report(case, wt, ticket, result)
    (root / 'results').mkdir(exist_ok=True)
    case.rename(root / 'results' / f'{name}-{arm}')
    print(json.dumps(paste_safe(result)), flush=True)


def pair(name):
    current_first = ('known', 'owned', 'green')
    arms = ('current', 'candidate') if name in current_first else ('candidate', 'current')
    for arm in arms:
        run(name, arm)


if sys.argv[3] == 'pairs':
    with ThreadPoolExecutor(max_workers=2) as workers:
        list(workers.map(pair, sys.argv[4:] or cases))
else:
    run(sys.argv[4], sys.argv[3])
```
