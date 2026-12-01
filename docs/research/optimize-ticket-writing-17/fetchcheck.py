# pyright: basic
"""Finds commands that fetched the public project. Such a run is thrown away.

Map ticket "Benchmark replay rules": network stays open, so every transcript is
checked. It reads tool call inputs only. It cannot see a fetch hidden in a script
file the agent wrote, or a URL built from variables. The copies of the project in
the shared Go module cache and the live gx binary are blocked by the sandbox.
"""
import glob, json, os, re

PROJECT = r'elentok'
# A web address that serves the project. The module path alone (as in a go test
# argument) has no scheme and is not a fetch.
URL = re.compile(r'(?:https?|git|ssh)://[^\s\'"]*' + PROJECT + r'|git@[\w.-]+:' + PROJECT, re.I)
READERS = {'rg', 'grep', 'echo', 'printf', 'sed', 'cat'}  # a URL they print or search for is not fetched
COMMANDS = [re.compile(p, re.I) for p in (
    r'\b(?:curl|wget)\b.*' + PROJECT,
    r'\bgit\b.*\b(?:clone|fetch|pull|ls-remote|remote\s+add|submodule\s+add|--remote)\b.*' + PROJECT,
    r'\bgh\b.*' + PROJECT,
    r'\bgh\s+(?:search|api\s+/?search)\b',
    r'\bgo\s+(?:get|install|run|mod\s+download|list\s+-m)\b.*github\.com/' + PROJECT + r'/\S*@',
)]
WEB_TOOLS = {'WebFetch', 'WebSearch'}


def command_reason(command):
    """Why this command counts as a fetch, or None."""
    joined = command.replace('\\\n', ' ')
    for segment in re.split(r'\n|;|&&|\|\||\|', joined):
        words = segment.strip().split()
        first = os.path.basename(words[0]) if words else ''
        if first in READERS:
            continue
        if URL.search(segment):
            return 'names a web address of the project'
        if any(p.search(segment) for p in COMMANDS):
            return 'fetches the project'
    return None


def _claude_calls(projects):
    for path in sorted(glob.glob(os.path.join(projects, '**/*.jsonl'), recursive=True)):
        seen, failed, calls = set(), set(), []
        with open(path, errors='replace') as fh:
            for line in fh:
                try:
                    record = json.loads(line)
                except ValueError:
                    continue
                content = (record.get('message') or {}).get('content')
                for block in content if isinstance(content, list) else []:
                    if not isinstance(block, dict):
                        continue
                    if block.get('type') == 'tool_use' and block['id'] not in seen:
                        seen.add(block['id'])
                        calls.append(block)
                    elif block.get('type') == 'tool_result' and block.get('is_error'):
                        failed.add(block.get('tool_use_id'))
        for call in calls:
            name, args = call.get('name', ''), call.get('input') or {}
            if name == 'Bash':
                yield path, name, args.get('command', ''), None
            elif (name in WEB_TOOLS or name.startswith('mcp__')) and call['id'] not in failed:
                yield path, name, json.dumps(args), f'{name} ran, though web tools and connectors are off'


def _codex_calls(sessions):
    for path in sorted(glob.glob(os.path.join(sessions, '**/rollout-*.jsonl'), recursive=True)):
        with open(path, errors='replace') as fh:
            for line in fh:
                try:
                    record = json.loads(line)
                except ValueError:
                    continue
                payload = record.get('payload') or {}
                if record.get('type') != 'response_item':
                    continue
                kind = payload.get('type')
                if kind == 'web_search_call':
                    yield path, kind, json.dumps(payload.get('action')), 'web search ran, though it is off'
                elif kind in ('function_call', 'custom_tool_call', 'local_shell_call'):
                    name = payload.get('name') or kind
                    if name in ('spawn_agent', 'send_message', 'followup_task', 'apply_patch', 'update_plan'):
                        continue  # text for an agent or a file, not a command
                    text = payload.get('input') or payload.get('arguments') or json.dumps(payload.get('action'))
                    try:
                        args = json.loads(text)
                    except ValueError:
                        args = None
                    if isinstance(args, dict):
                        command = args.get('cmd') or args.get('command') or text
                        text = ' '.join(command) if isinstance(command, list) else str(command)
                    else:
                        # An exec script: check each command string it holds as a command.
                        for quoted in re.findall(r'\bcmd\s*:\s*("(?:[^"\\]|\\.)*")', text):
                            try:
                                yield path, name, json.loads(quoted), None
                            except ValueError:
                                pass
                    yield path, name, text, None


def check(harness, transcripts):
    hits = []
    for path, tool, text, reason in (_claude_calls if harness == 'claude' else _codex_calls)(transcripts):
        reason = reason or command_reason(text)
        if reason:
            hits.append({'transcript': os.path.relpath(path, transcripts), 'tool': tool, 'reason': reason,
                         'command': text[:2000]})
    return hits
