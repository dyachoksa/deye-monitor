"""Build a per-user Linux amd64 bundle from explicit inputs, never an installed tree."""

import gzip
import hashlib
import io
import json
import os
from pathlib import Path
import re
import subprocess
import tarfile
import tempfile
import zipfile


ROOT = Path(__file__).resolve().parents[1]
DIST = ROOT / '.build/dist'
GO = os.environ.get('GO', 'go')
UUID = 'deye-monitor@sdyachok.dev'
ZIP = f'extension/{UUID}.shell-extension.zip'
UNIT = 'systemd/user/deye-monitord.service'
BIN = ('bin/deye-monitor', 'bin/deye-monitord')
SCHEMA = 'schemas/org.gnome.shell.extensions.deye-monitor.gschema.xml'
CATALOG = 'locale/uk/LC_MESSAGES/deye-monitor.mo'
ICONS = ('charging', 'discharging', 'grid-connected', 'grid-unavailable', 'grid-unknown',
         'grid-waiting', 'initializing', 'load', 'logger-offline', 'low', 'phase-loss',
         'relay-open', 'service-unavailable')
EXTENSION = {'metadata.json', 'extension.js', 'prefs.js', 'controller.js', 'monitor.js', 'logger.js',
             'presentation.js', 'snapshot.js', 'stylesheet.css', SCHEMA, CATALOG,
             *(f'icons/deye-{name}-symbolic.svg' for name in ICONS)}
EXAMPLES = ('simulation.conf.example', 'live-sg05lp3.conf.example')
PAYLOAD = {*BIN, ZIP, UNIT, *(f'examples/{name}' for name in EXAMPLES),
           'BUILD.txt', 'INSTALL.md', 'install.py', 'LICENSE',
           'extension/gschemas.compiled',
           'licenses/Go.txt', 'licenses/godbus.txt'}


def require(condition, message):
    if not condition:
        raise ValueError(message)


def source(name):
    path = ROOT / name
    require(path.resolve() == path and path.is_file(), f'expected regular file: {name}')
    return path.read_bytes()


def build_commands(tmp):
    env = dict(os.environ, CGO_ENABLED='0', GOOS='linux', GOARCH='amd64', GOAMD64='v1')
    subprocess.run([GO, 'build', '-trimpath', '-o', str(tmp), './cmd/deye-monitor',
                    './cmd/deye-monitord'], cwd=ROOT, env=env, check=True)
    files = {}
    builds = []
    for name in BIN:
        exe = tmp / Path(name).name
        output = subprocess.check_output([exe, '--version'], env={}, text=True, timeout=5)
        require(output.startswith(exe.name + ' '), f'invalid version output: {name}')
        builds.append(output.split(' ', 1)[1].strip())
        files[name] = exe.read_bytes()
    require(builds[0] == builds[1], 'CLI and daemon builds differ')
    match = re.fullmatch(r'(\d+\.\d+\.\d+-dev) \(linux/amd64, ([0-9a-f]{12}(?:-dirty)?|unknown)\)', builds[0])
    require(match, 'expected a development build for linux/amd64')
    files['BUILD.txt'] = (builds[0] + '\n').encode()
    return files, *match.groups()


def extension(tmp, version, revision):
    files = {name: source('extension/' + name) for name in EXTENSION - {CATALOG}}
    metadata = json.loads(files['metadata.json'])
    require(metadata['uuid'] == UUID and metadata['shell-version'] == ['51'] and
            metadata['version-name'] == version, 'unexpected Shell target, UUID or version')
    metadata['revision'] = revision
    files['metadata.json'] = (json.dumps(metadata, ensure_ascii=False, indent=2) + '\n').encode()
    (tmp / Path(SCHEMA).name).write_bytes(files[SCHEMA])
    subprocess.run(['glib-compile-schemas', '--strict', tmp], check=True)
    files[CATALOG] = subprocess.check_output(['msgfmt', '--check', '-o', '-', '-'],
                                             input=source('extension/po/uk.po'))
    out = io.BytesIO()
    with zipfile.ZipFile(out, 'w') as z:
        for name in sorted(files):
            entry = zipfile.ZipInfo(name)
            entry.external_attr = 0o100644 << 16
            z.writestr(entry, files[name], compress_type=zipfile.ZIP_DEFLATED)
    return out.getvalue()


def licenses():
    goroot = Path(subprocess.check_output([GO, 'env', 'GOROOT'], text=True).strip())
    go_license = goroot / 'LICENSE'
    if not go_license.exists():  # Some distributions split out the toolchain license.
        go_license = Path('/usr/share/licenses/go/LICENSE')
    godbus = subprocess.check_output([GO, 'list', '-m', '-f', '{{.Dir}}',
                                      'github.com/godbus/dbus/v5'], cwd=ROOT, text=True).strip()
    require(godbus, 'godbus module not found')
    return {'LICENSE': source('LICENSE'), 'licenses/Go.txt': go_license.read_bytes(),
            'licenses/godbus.txt': (Path(godbus) / 'LICENSE').read_bytes()}


def check_unit(data):
    # Configuration belongs in user-owned drop-ins, never in the distributed unit.
    lines = [line.strip() for line in data.decode().splitlines()]
    require([line for line in lines if line.startswith('Exec')] ==
            ['ExecStart=%h/.local/bin/deye-monitord'], 'expected unconfigured user ExecStart')
    require('WantedBy=default.target' in lines and not any(
        line.startswith(('Environment', 'PassEnvironment')) for line in lines),
        'unexpected user unit configuration')


def checksums(files):
    return ''.join(f'{hashlib.sha256(files[name]).hexdigest()}  {name}\n'
                   for name in sorted(files)).encode()


def archive(path, prefix, files):
    require(files.keys() == PAYLOAD and all(files.values()), 'unexpected or empty bundle payload')
    contents = dict(files, SHA256SUMS=checksums(files))
    with path.open('wb') as raw, gzip.GzipFile(filename='', mode='wb', fileobj=raw, mtime=0) as gz:
        with tarfile.open(fileobj=gz, mode='w') as tar:
            for name in sorted(contents):
                entry = tarfile.TarInfo(f'{prefix}/{name}')
                entry.size = len(contents[name])
                entry.mode = 0o755 if name in BIN else 0o644
                tar.addfile(entry, io.BytesIO(contents[name]))


def verify(path, prefix, files):
    expected = dict(files, SHA256SUMS=checksums(files))
    with tarfile.open(path, 'r:gz') as tar:
        require(tar.getnames() == [f'{prefix}/{n}' for n in sorted(expected)], 'unexpected archive paths')
        for entry in tar:
            name = entry.name.split('/', 1)[1]
            require(entry.isfile() and entry.mode == (0o755 if name in BIN else 0o644), name)
            require(tar.extractfile(entry).read() == expected[name], f'content mismatch: {name}')
    with zipfile.ZipFile(io.BytesIO(files[ZIP])) as z:
        require(z.namelist() == sorted(EXTENSION) and z.testzip() is None, 'invalid Shell ZIP')
        require(all(i.file_size for i in z.infolist()), 'empty Shell resource')


def main():
    DIST.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=DIST) as work:
        tmp = Path(work)
        files, version, revision = build_commands(tmp)
        files.update(licenses())
        files[UNIT] = source('systemd/deye-monitord.service')
        check_unit(files[UNIT])
        for name in EXAMPLES:
            files[f'examples/{name}'] = source('systemd/' + name)
        files['INSTALL.md'] = source('docs/user-bundle.md')
        files['install.py'] = source('tools/install.py')
        files[ZIP] = extension(tmp, version, revision)
        files['extension/gschemas.compiled'] = (tmp / 'gschemas.compiled').read_bytes()
        prefix = f'deye-monitor-{version}-linux-amd64'
        path = tmp / (prefix + '.tar.gz')
        archive(path, prefix, files)
        verify(path, prefix, files)
        digest = tmp / (path.name + '.sha256')
        digest.write_bytes(checksums({path.name: path.read_bytes()}))
        for artifact in (path, digest):
            print(artifact.replace(DIST / artifact.name).relative_to(ROOT))


if __name__ == '__main__':
    main()
