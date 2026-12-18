"""Install or remove only exact copies of this trusted, extracted user bundle."""

import argparse
import hashlib
import io
import os
from pathlib import Path
import stat
import tempfile
import zipfile


ROOT = Path(__file__).resolve().parent
UUID = 'deye-monitor@sdyachok.dev'
UNIT = 'systemd/user/deye-monitord.service'


def require(condition, message):
    if not condition:
        raise ValueError(message)


def directory(path):
    require(path.is_absolute() and path.anchor == '/' and path != Path('/') and '..' not in path.parts,
            f'unsafe user directory: {path}')
    for parent in (*reversed(path.parents), path):
        try:
            info = parent.lstat()
        except FileNotFoundError:
            break
        require(stat.S_ISDIR(info.st_mode), f'not a real directory: {parent}')
        require(info.st_uid in (0, os.geteuid()) and
                (not info.st_mode & 0o022 or info.st_mode & stat.S_ISVTX),
                f'unsafe directory permissions: {parent}')
    return path


def user_root(value):
    path = directory(Path(value))
    existing = next(p for p in (path, *path.parents) if p.exists())
    require(existing.stat().st_uid == os.geteuid() and not existing.stat().st_mode & 0o022,
            f'expected a private user-owned location: {existing}')
    return path


def payload(args):
    home = user_root(os.environ.get('HOME', ''))
    require(home.is_dir(), 'HOME must exist')
    sums = {line[66:]: line[:64] for line in (ROOT / 'SHA256SUMS').read_text().splitlines()}

    def read(name):
        source = ROOT / name
        require(source.resolve() == source and source.is_file(), f'unsafe bundle input: {name}')
        data = source.read_bytes()
        require(hashlib.sha256(data).hexdigest() == sums.get(name), f'checksum mismatch: {name}')
        return data

    files = {home / '.local/bin' / name: (read('bin/' + name), 0o755)
             for name in ('deye-monitor', 'deye-monitord')}
    if args.unit:
        config = user_root(os.environ.get('XDG_CONFIG_HOME') or home / '.config')
        files[config / UNIT] = read(UNIT), 0o644
    target = None
    if args.extension:
        data = user_root(os.environ.get('XDG_DATA_HOME') or home / '.local/share')
        target = data / 'gnome-shell/extensions' / UUID
        files[target / 'schemas/gschemas.compiled'] = read('extension/gschemas.compiled'), 0o644
        with zipfile.ZipFile(io.BytesIO(read(f'extension/{UUID}.shell-extension.zip'))) as z:
            for name in z.namelist():
                path = target / name
                require(path.is_relative_to(target) and '..' not in path.parts and
                        name == str(path.relative_to(target)) and path not in files,
                        f'unsafe extension entry: {name}')
                files[path] = z.read(name), 0o644
        directory(target)
        # Never mix an older or locally customized extension with packaged code.
        allowed = set(files) | {p for f in files for p in f.parents}
        if target.exists():
            for base, dirs, names in os.walk(target, onerror=raise_walk_error):
                for name in dirs + names:
                    path = Path(base) / name
                    require(path in allowed, f'unexpected extension entry: {path}')
    return files, target


def raise_walk_error(error):
    raise error


def matches(path, data, mode):
    directory(path.parent)
    try:
        info = path.lstat()
    except FileNotFoundError:
        return False
    require(stat.S_ISREG(info.st_mode) and info.st_uid == os.geteuid() and info.st_nlink == 1
            and stat.S_IMODE(info.st_mode) == mode and path.read_bytes() == data,
            f'not an unchanged bundle file: {path}')
    return True


def install(path, data, mode):
    path.parent.mkdir(parents=True, exist_ok=True)
    # Publish complete files without replacing a destination that appeared after preflight.
    with tempfile.NamedTemporaryFile(dir=path.parent) as tmp:
        tmp.write(data)
        tmp.flush()
        os.fchmod(tmp.fileno(), mode)
        os.link(tmp.name, path)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('action', choices=['install', 'remove'])
    parser.add_argument('--unit', action='store_true', help='include the unconfigured user unit')
    parser.add_argument('--extension', action='store_true', help='include the GNOME Shell extension')
    args = parser.parse_args()
    require(os.geteuid() != 0, 'run as your own user, never as root')
    os.umask(0o077)
    files, target = payload(args)
    removing = args.action == 'remove'
    pending = [path for path, value in files.items() if matches(path, *value) == removing]
    for path in pending:
        if removing:
            if matches(path, *files[path]):
                path.unlink()
        else:
            install(path, *files[path])
        print(args.action, path)
    if removing and args.extension:
        directories = {p for f in files for p in f.parents if p.is_relative_to(target)}
        for path in sorted(directories, key=lambda p: len(p.parts), reverse=True):
            if path.exists():
                path.rmdir()
    print(f'{len(pending)} files changed; service and desktop state not changed.')


if __name__ == '__main__':
    try:
        main()
    except (OSError, ValueError, zipfile.BadZipFile) as error:
        raise SystemExit(f'Cannot complete operation: {error}') from None
