# pyright: basic
"""Copies a login into a run folder without its refresh token, and removes it.

No function here prints or returns a credential value to the console. Run as a
script it is the watcher that removes the copy when the benchmark process dies:
python3 -I login.py watch <parent pid> <run folder>
"""
import base64, json, os, signal, subprocess, sys, time

CLAUDE_FILE = 'home/.claude/.credentials.json'
CODEX_FILE = 'home/.codex/auth.json'
TOKEN_FILE = 'claude-oauth-token'  # same name as new_run.OAUTH_TOKEN_FILE
SECRETS_FILE = 'secrets.list'      # values to blank out of the run folder afterwards
MIN_SECRET = 16
# A source with this prefix names a macOS keychain item. It is only ever read.
KEYCHAIN_PREFIX = 'keychain:'
CLAUDE_KEYCHAIN = KEYCHAIN_PREFIX + 'Claude Code-credentials'
SECURITY = '/usr/bin/security'


class LoginError(Exception):
    pass


def _keychain(service):
    try:
        found = subprocess.run([SECURITY, 'find-generic-password', '-s', service, '-w'], capture_output=True,
                               timeout=60)
    except (OSError, subprocess.TimeoutExpired):
        # The exception can carry the output, so it is not passed on.
        raise LoginError(f'could not read the keychain item {service}') from None
    if found.returncode:
        raise LoginError(f'could not read the keychain item {service} (security exit {found.returncode})')
    return found.stdout


def _load(source):
    try:
        if source.startswith(KEYCHAIN_PREFIX):
            return json.loads(_keychain(source[len(KEYCHAIN_PREFIX):]))
        with open(source) as fh:
            return json.load(fh)
    except FileNotFoundError:
        raise LoginError(f'no login file: {source}')
    except ValueError:
        # The parser's message can quote the login, so it is not passed on.
        raise LoginError(f'login is not JSON: {source}') from None


def _jwt_expiry(token):
    try:
        part = token.split('.')[1]
        return float(json.loads(base64.urlsafe_b64decode(part + '=' * (-len(part) % 4)))['exp'])
    except Exception:
        return None


def claude_copy(source):
    """(copy to write, secret values, expiry as epoch seconds or None)."""
    oauth = _load(source).get('claudeAiOauth')
    if not isinstance(oauth, dict) or not oauth.get('accessToken'):
        raise LoginError(f'no claudeAiOauth.accessToken in {source}')
    # Only this section: the file can hold refresh tokens of MCP servers too.
    kept = {k: v for k, v in oauth.items() if 'refresh' not in k.lower()}
    expires = oauth.get('expiresAt')
    return {'claudeAiOauth': kept}, [oauth['accessToken']], expires / 1000 if expires else None


def codex_copy(source):
    data = _load(source)
    tokens = data.get('tokens')
    if not isinstance(tokens, dict) or not tokens.get('access_token'):
        raise LoginError(f'no tokens.access_token in {source} (an API key login is not supported)')
    # Codex requires the field, and accepts it empty (map ticket 15).
    copy = dict(data, tokens=dict(tokens, refresh_token=''))
    if copy.get('OPENAI_API_KEY'):
        copy['OPENAI_API_KEY'] = None
    secrets = [tokens[k] for k in ('access_token', 'id_token') if tokens.get(k)]
    return copy, secrets, _jwt_expiry(tokens['access_token'])


def check_expiry(expires, min_hours, source):
    """Hours left, or None when the login names no expiry."""
    if expires is None:
        return None
    hours = (expires - time.time()) / 3600
    if hours < min_hours:
        raise LoginError(f'login in {source} has {hours:.1f} hours left, need {min_hours}. '
                         'Use the live tool once to renew it, then start again')
    return hours


def _write_private(path, text):
    os.makedirs(os.path.dirname(path), mode=0o700, exist_ok=True)
    fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    with os.fdopen(fd, 'w') as fh:
        fh.write(text)


def install(run_dir, harness, source=None, token_file=None, min_hours=2.0):
    """Writes the copy into run_dir and returns the hours left (None if unknown)."""
    if token_file:
        if harness != 'claude':
            raise LoginError('a setup token only works for Claude')
        with open(token_file) as fh:
            token = fh.read().strip()
        if not token:
            raise LoginError(f'empty token file: {token_file}')
        _write_private(os.path.join(run_dir, SECRETS_FILE), token + '\n')
        _write_private(os.path.join(run_dir, TOKEN_FILE), token)
        return None
    copy, secrets, expires = (claude_copy if harness == 'claude' else codex_copy)(source)
    hours = check_expiry(expires, min_hours, source)
    # The secrets list comes first, so a crash right after the copy is still cleaned.
    _write_private(os.path.join(run_dir, SECRETS_FILE), '\n'.join(secrets) + '\n')
    _write_private(os.path.join(run_dir, CLAUDE_FILE if harness == 'claude' else CODEX_FILE), json.dumps(copy))
    return hours


def remove(run_dir):
    """Deletes the login copy and blanks its values in every file of the run.

    Safe to call twice. Returns the files that held a value."""
    secrets = []
    listing = os.path.join(run_dir, SECRETS_FILE)
    if os.path.exists(listing):
        with open(listing, 'rb') as fh:
            secrets = [s for s in fh.read().split() if len(s) >= MIN_SECRET]
    for rel in (CLAUDE_FILE, CODEX_FILE, TOKEN_FILE):
        folder, name = os.path.split(os.path.join(run_dir, rel))
        if os.path.isdir(folder):
            # Also temporary and backup files a tool wrote next to the login.
            for entry in os.listdir(folder):
                if entry.startswith(name):
                    os.unlink(os.path.join(folder, entry))
    redacted = []
    if secrets:
        for base, _, files in os.walk(run_dir):
            for entry in files:
                path = os.path.join(base, entry)
                if path == listing or os.path.islink(path) or not os.path.isfile(path):
                    continue
                try:
                    with open(path, 'rb') as fh:
                        data = fh.read()
                    new = data
                    for secret in secrets:
                        new = new.replace(secret, b'REDACTED')
                    if new == data:
                        continue
                    os.chmod(path, 0o600)
                    with open(path, 'wb') as fh:
                        fh.write(new)
                    redacted.append(os.path.relpath(path, run_dir))
                except OSError as err:
                    print(f'could not check {path} for credentials: {err.strerror}', file=sys.stderr)
    if os.path.exists(listing):
        os.unlink(listing)
    return redacted


def run_processes(run_dir):
    """Pids whose command line names the run folder or whose cwd is inside it."""
    run_dir = os.path.realpath(run_dir)
    pids = set()
    table = subprocess.run(['/bin/ps', '-axww', '-o', 'pid=,ppid=,command='], capture_output=True, text=True,
                           errors='replace').stdout
    parents = {}
    for line in table.splitlines():
        pid, parent, command = (line.split(None, 2) + [''])[:3]
        parents[int(pid)] = int(parent)
        # The watcher and a cleanup call name the run folder as an argument.
        if run_dir + '/' in command and 'login.py watch' not in command and 'bench.py' not in command:
            pids.add(int(pid))
    cwds = subprocess.run(['/usr/sbin/lsof', '-w', '-a', '-u', str(os.getuid()), '-d', 'cwd', '-F', 'pn'],
                          capture_output=True, text=True, errors='replace').stdout
    pid = 0
    for line in cwds.splitlines():
        if line.startswith('p'):
            pid = int(line[1:])
        elif line.startswith('n') and (line[1:] == run_dir or line[1:].startswith(run_dir + '/')):
            pids.add(pid)
    # Never this process or what started it, such as a shell standing in the run folder.
    own = os.getpid()
    while own > 1:
        pids.discard(own)
        own = parents.get(own, 0)
    return pids


def kill_run_processes(run_dir):
    killed = 0
    for _ in range(3):
        pids = run_processes(run_dir)
        if not pids:
            break
        for pid in pids:
            try:
                os.kill(pid, signal.SIGKILL)
                killed += 1
            except ProcessLookupError:
                pass
        time.sleep(0.2)
    return killed


def start_watcher(run_dir):
    """A detached process that cleans the run if this one dies without cleaning,
    as after SIGKILL. Call stop() on the result after a normal cleanup."""
    return subprocess.Popen([sys.executable, '-I', os.path.abspath(__file__), 'watch', str(os.getpid()), run_dir],
                            start_new_session=True, stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL,
                            stderr=subprocess.DEVNULL, cwd='/')


def stop_watcher(watcher):
    watcher.kill()
    watcher.wait()


def watch(parent, run_dir):
    while os.getppid() == parent:
        time.sleep(1)
    kill_run_processes(run_dir)
    remove(run_dir)


if __name__ == '__main__':
    if len(sys.argv) != 4 or sys.argv[1] != 'watch':
        sys.exit(__doc__)
    watch(int(sys.argv[2]), sys.argv[3])
