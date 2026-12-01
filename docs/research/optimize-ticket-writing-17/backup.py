# pyright: basic
"""Archives the frozen set and proves the archive restores it. Stays on this machine."""
import hashlib, json, os, subprocess, tarfile, tempfile


def sha256(path):
    digest = hashlib.sha256()
    with open(path, 'rb') as fh:
        for block in iter(lambda: fh.read(1 << 20), b''):
            digest.update(block)
    return digest.hexdigest()


def tree(folder):
    found = {}
    for base, _, files in os.walk(folder):
        for name in files:
            path = os.path.join(base, name)
            found[os.path.relpath(path, folder)] = sha256(path)
    return found


def verify(archive, frozen=None):
    """Restores the archive into a temporary folder and checks it. Returns counts."""
    with tempfile.TemporaryDirectory(dir=os.path.dirname(archive), prefix='.restore-') as tmp:
        with tarfile.open(archive) as tar:
            tar.extractall(tmp, filter='data')
        (name,) = os.listdir(tmp)
        restored = os.path.join(tmp, name)
        with open(os.path.join(restored, 'MANIFEST.json')) as fh:
            manifest = json.load(fh)
        files = tree(restored)
        for rel, want in manifest['sha256'].items():
            if files.get(rel) != want:
                raise SystemExit(f'archive check failed: {rel}')
        extra = [f for f in files if f not in manifest['sha256'] and f != 'MANIFEST.json'
                 and not f.startswith('repo.git/')]
        if extra:
            raise SystemExit(f'archive holds files the manifest does not name: {extra[:3]}')
        # The manifest has no checksums for repo.git, so compare it to the source and fsck it.
        if frozen and files != tree(frozen):
            raise SystemExit('archive differs from the frozen set')
        bare = os.path.join(restored, 'repo.git')
        subprocess.run(['git', '-C', bare, 'fsck', '--full', '--no-progress'], check=True, capture_output=True)
        commits = 0
        for slug, spec in manifest['specs'].items():
            for role, want in spec['commits'].items():
                got = subprocess.run(['git', '-C', bare, 'rev-parse', f'refs/heads/{slug}/{role.replace("_", "-")}'],
                                     check=True, capture_output=True, text=True).stdout.strip()
                if got != want:
                    raise SystemExit(f'archive check failed: {slug} {role}')
                commits += 1
        return {'manifest_files': len(manifest['sha256']), 'all_files': len(files), 'commits': commits,
                'manifest_sha256': files['MANIFEST.json']}


def make(frozen, archive=None):
    frozen = os.path.abspath(frozen)
    archive = os.path.abspath(archive or frozen + '.tar.gz')
    if os.path.exists(archive):
        raise SystemExit(f'{archive} exists; use --verify, or name another file')
    os.umask(0o077)
    partial = archive + '.partial'
    with tarfile.open(partial, 'w:gz') as tar:
        tar.add(frozen, arcname=os.path.basename(frozen))
    result = verify(partial, frozen)
    os.rename(partial, archive)
    result.update(archive=archive, archive_sha256=sha256(archive), bytes=os.path.getsize(archive))
    with open(archive + '.sha256', 'w') as fh:
        fh.write(f'{result["archive_sha256"]}  {os.path.basename(archive)}\n')
    return result
