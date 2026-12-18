"""Offline checks for the archive produced by make bundle. No user installation."""

import gettext
import io
import json
import os
from pathlib import Path
import select
import shutil
import socket
import subprocess
import sys
import tarfile
import tempfile
import unittest
import zipfile

import bundle


class BundleCase(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.tmp = Path(tmp.name)

    def unpack(self):
        version = json.loads(bundle.source('extension/metadata.json'))['version-name']
        prefix = f'deye-monitor-{version}-linux-amd64'
        archive = bundle.DIST / (prefix + '.tar.gz')
        subprocess.run(['sha256sum', '--check', archive.name + '.sha256'],
                       cwd=bundle.DIST, check=True)
        with tarfile.open(archive) as tar:
            expected = {f'{prefix}/{name}' for name in bundle.PAYLOAD | {'SHA256SUMS'}}
            self.assertCountEqual(tar.getnames(), expected)
            for member in tar:
                self.assertTrue(member.isfile())
                mode = 0o755 if member.name.startswith(prefix + '/bin/') else 0o644
                self.assertEqual(member.mode, mode)
            tar.extractall(self.tmp, filter='data')

        root = self.tmp / prefix
        subprocess.run(['sha256sum', '--check', 'SHA256SUMS'], cwd=root, check=True)
        manifest = (root / 'SHA256SUMS').read_text().splitlines()
        self.assertCountEqual([line[66:] for line in manifest], bundle.PAYLOAD)
        return root


class BundleTest(BundleCase):
    def test_archive(self):
        root = self.unpack()
        version = json.loads(bundle.source('extension/metadata.json'))['version-name']
        build = (root / 'BUILD.txt').read_text().strip()
        self.assertTrue(build.startswith(version + ' (linux/amd64, '))
        for name in bundle.BIN:
            exe = root / name
            line = subprocess.check_output([exe, '--version'], env={}, text=True, timeout=5)
            self.assertEqual(line, f'{exe.name} {build}\n')
        unit = (root / bundle.UNIT).read_text().splitlines()
        self.assertEqual([s for s in unit if s.startswith('Exec')],
                         ['ExecStart=%h/.local/bin/deye-monitord'])
        self.assertIn('WantedBy=default.target', unit)
        self.assertFalse(any(s.startswith('Environment') for s in unit))
        self.assertIn(root.name + '.tar.gz', (root / 'INSTALL.md').read_text())
        self.assertIn('RestartPreventExitStatus=2', unit)
        expected = {
            'simulation.conf.example': ['--simulate reference', 'UnsetEnvironment=DEYE_LOGGER_IPV4'],
            'live-sg05lp3.conf.example': ['--live-sg05lp3', 'Environment=DEYE_LOGGER_IPV4=',
                                          'EnvironmentFile=-%E/deye-monitor/logger.env'],
        }
        self.assertCountEqual(bundle.EXAMPLES, expected)
        for name, (args, *environment) in expected.items():
            lines = (root / 'examples' / name).read_text().splitlines()
            self.assertEqual([line for line in lines if not line.startswith('#')], [
                '[Service]', 'ExecStart=', 'ExecStart=%h/.local/bin/deye-monitord ' + args,
                *environment,
            ])

        with zipfile.ZipFile(root / bundle.ZIP) as z:
            self.assertCountEqual(z.namelist(), bundle.EXTENSION)
            metadata = json.loads(z.read('metadata.json'))
            self.assertEqual(metadata['version-name'], version)
            self.assertEqual(build, f"{version} (linux/amd64, {metadata['revision']})")
            for name in bundle.EXTENSION - {'metadata.json', bundle.CATALOG}:
                self.assertEqual(z.read(name), bundle.source('extension/' + name))
            uk = gettext.GNUTranslations(io.BytesIO(z.read(bundle.CATALOG)))
            self.assertEqual(uk.gettext('Source'), 'Джерело')

    def test_reject_configured_service(self):
        unit = bundle.source('systemd/deye-monitord.service')
        for modified in (unit.replace(b'%h/.local/bin', b'/usr/bin'),
                         unit.replace(b'/deye-monitord\n', b'/deye-monitord --live-sg05lp3\n'),
                         unit + b'\n[Service]\n EnvironmentFile=private.env\n'):
            with self.assertRaises(ValueError):
                bundle.check_unit(modified)

    def test_reject_missing_and_extra_files(self):
        payload = dict.fromkeys(bundle.PAYLOAD, b'fixture')
        for name in ('deye-monitor.env', 'bin/old-preview', 'systemd/user/override.conf'):
            with self.assertRaises(ValueError):
                bundle.archive(self.tmp / 'bad.tar.gz', 'fixture', payload | {name: b'extra'})
        del payload[bundle.UNIT]
        with self.assertRaises(ValueError):
            bundle.archive(self.tmp / 'bad.tar.gz', 'fixture', payload)

    def test_reject_stale_payload(self):
        payload = dict.fromkeys(bundle.PAYLOAD, b'fixture')
        archive = self.tmp / 'stale.tar.gz'
        bundle.archive(archive, 'fixture', payload)
        payload['BUILD.txt'] = b'new version'
        with self.assertRaisesRegex(ValueError, 'content mismatch'):
            bundle.verify(archive, 'fixture', payload)


class LifecycleTest(BundleCase):
    options = ('--unit', '--extension')
    schema = 'org.gnome.shell.extensions.deye-monitor'

    def setUp(self):
        super().setUp()
        self.root = self.unpack()
        self.home = self.tmp / 'user home'
        self.home.mkdir(mode=0o700)
        self.config = self.tmp / 'config'
        self.data = self.tmp / 'data'
        self.env = dict(HOME=str(self.home), XDG_CONFIG_HOME=str(self.config),
                        XDG_DATA_HOME=str(self.data), GSETTINGS_BACKEND='keyfile',
                        PATH=os.defpath, DBUS_SESSION_BUS_ADDRESS='unix:path=/nonexistent')
        self.cli, self.daemon = [self.home / '.local' / name for name in bundle.BIN]
        self.unit = self.config / bundle.UNIT
        self.ext = self.data / 'gnome-shell/extensions' / bundle.UUID

    def invoke(self, action, *flags, fail=False):
        result = subprocess.run([sys.executable, '-I', 'install.py', action, *flags],
                                cwd=self.root, env=self.env, capture_output=True, text=True, timeout=10)
        self.assertEqual(result.returncode, int(fail), result.stderr)
        if fail:
            self.assertIn('Cannot complete operation:', result.stderr)
        return result.stdout

    def preference(self, action, *value):
        return subprocess.check_output(['gsettings', '--schemadir', self.ext / 'schemas', action,
                                        self.schema, 'low-battery-threshold', *value],
                                       env=self.env, text=True, timeout=5).strip()

    def test_defaults_and_optional_components(self):
        del self.env['XDG_DATA_HOME'], self.env['XDG_CONFIG_HOME']
        self.invoke('install')
        for exe in (self.cli, self.daemon):
            version = subprocess.check_output([exe, '--version'], env=self.env, text=True, timeout=5)
            self.assertEqual(version, exe.name + ' ' + (self.root / 'BUILD.txt').read_text())
        self.assertFalse((self.home / '.config').exists())
        self.assertFalse((self.home / '.local/share').exists())
        self.invoke('install', *self.options)
        self.assertTrue((self.home / '.config' / bundle.UNIT).is_file())
        self.assertTrue((self.home / '.local/share/gnome-shell/extensions' / bundle.UUID / 'prefs.js').is_file())
        self.assertIn('0 files changed', self.invoke('install', *self.options))
        self.invoke('remove', *self.options)
        self.assertIn('0 files changed', self.invoke('remove', *self.options))
        self.assertFalse(any(p.is_file() or p.is_symlink() for p in self.home.rglob('*')))

    def test_manual_upgrade_interruption_and_rollback(self):
        # Model the untracked 0.8.0 source-copy layout, not a versioned release.
        self.invoke('install', *self.options)
        self.cli.write_bytes(b'old client')
        self.daemon.write_bytes(b'old daemon')
        metadata = self.ext / 'metadata.json'
        old = json.loads(metadata.read_text())
        del old['version-name'], old['revision']
        metadata.write_text(json.dumps(old))
        (self.ext / 'po').mkdir()
        shutil.copyfile(bundle.ROOT / 'extension/po/uk.po', self.ext / 'po/uk.po')
        self.preference('set', '27')
        private = [self.config / 'deye-monitor/logger.env', self.config / 'deye-monitor/logger.ipv4',
                   self.unit.parent / (self.unit.name + '.d/simulation.conf'),
                   self.cli.parent / 'unrelated']
        for path in private:
            path.parent.mkdir(exist_ok=True)
            path.write_text('keep me')
            path.chmod(0o600)
        self.invoke('install', *self.options, fail=True)
        paths = (self.cli, self.daemon, self.unit, self.ext)
        for path in paths:
            path.rename(path.with_name(path.name + '.old') if path != self.ext else self.data / 'old-extension')

        # Interrupt the extracted script after publishing part of the new extension.
        interrupt = '''
import os, runpy
link = os.link
def publish(src, dest):
    link(src, dest)
    if dest.name == 'extension.js':
        raise KeyboardInterrupt
os.link = publish
runpy.run_path('install.py', run_name='__main__')
'''
        result = subprocess.run([sys.executable, '-I', '-c', interrupt, 'install', *self.options],
                                cwd=self.root, env=self.env, capture_output=True, text=True, timeout=10)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn('KeyboardInterrupt', result.stderr)
        self.assertTrue((self.ext / 'extension.js').exists())
        self.assertFalse((self.ext / 'prefs.js').exists())
        self.invoke('install', *self.options)
        new = json.loads(metadata.read_text())
        for key in ('uuid', 'settings-schema'):
            self.assertEqual(old[key], new[key])
        self.assertEqual(self.preference('get'), '27')
        self.invoke('remove', *self.options)
        for path in paths:
            self.assertFalse(path.exists())
            backup = path.with_name(path.name + '.old') if path != self.ext else self.data / 'old-extension'
            backup.rename(path)
        self.assertEqual(self.cli.read_bytes(), b'old client')
        self.assertEqual(self.daemon.read_bytes(), b'old daemon')
        self.assertEqual(json.loads(metadata.read_text()), old)
        self.assertEqual(self.preference('get'), '27')
        for path in private:
            self.assertEqual(path.read_text(), 'keep me')
            self.assertEqual(path.stat().st_mode & 0o777, 0o600)

    def test_unsafe_paths_and_conflicts(self):
        for invalid in ('relative', '/', str(self.tmp / '../outside')):
            self.env['XDG_DATA_HOME'] = invalid
            self.invoke('install', *self.options, fail=True)
        self.env['XDG_DATA_HOME'] = str(self.data)
        self.data.symlink_to(self.home)
        self.invoke('install', *self.options, fail=True)
        self.data.unlink()
        self.unit.parent.mkdir(parents=True)
        self.unit.symlink_to(self.tmp / 'missing')
        self.invoke('install', *self.options, fail=True)
        self.unit.unlink()
        self.unit.write_text('custom')
        self.invoke('install', *self.options, fail=True)
        self.assertFalse(self.cli.exists())
        self.assertEqual(self.unit.read_text(), 'custom')
        self.unit.unlink()
        self.invoke('install', *self.options)
        extra = self.ext / 'notes'
        extra.write_text('personal')
        self.invoke('remove', *self.options, fail=True)
        self.assertEqual(extra.read_text(), 'personal')
        extra.unlink()
        (self.ext / 'prefs.js').write_bytes(b'custom')
        self.invoke('remove', *self.options, fail=True)
        self.assertTrue(self.cli.exists())
        self.assertEqual((self.ext / 'prefs.js').read_bytes(), b'custom')

    def test_user_service_examples(self):
        self.invoke('install', '--unit')
        dropins = self.unit.with_name(self.unit.name + '.d')
        self.assertFalse(dropins.exists())
        dropins.mkdir()
        source = dropins / 'source.conf'
        env = dict(self.env, XDG_RUNTIME_DIR=str(self.tmp),
                   SYSTEMD_UNIT_PATH=f'{self.unit.parent}:/usr/lib/systemd/user')
        verify = ['systemd-analyze', '--user', '--generators=no', '--man=no', 'verify', self.unit]
        for name in bundle.EXAMPLES:
            shutil.copyfile(self.root / 'examples' / name, source)
            subprocess.run(verify, env=env, check=True, timeout=10)
        # Prove verify actually loaded the disposable drop-in, not just the base unit.
        source.write_text('[Service]\nExecStart=\n')
        result = subprocess.run(verify, env=env, capture_output=True, timeout=10)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn(b'ExecStart', result.stderr)

    def test_corrupt_source(self):
        (self.root / bundle.ZIP).write_bytes(b'bad ZIP')
        self.invoke('install', *self.options, fail=True)
        self.assertFalse(self.cli.exists())


class BundleRuntimeTest(BundleCase):
    def test_configuration_before_bus_access(self):
        root = self.unpack()
        live = ['--live-sg05lp3']
        sim = ['--simulate', 'reference']
        invalid = '192.0.2.7'
        # No bus owner can be acquired here, even if argument validation regresses.
        with socket.socket(socket.AF_UNIX) as probe:
            path = str(self.tmp / 'probe')
            probe.bind(path)
            probe.listen()
            for args, address, error in [
                ([], None, 'select --simulate'), ([], invalid, 'select --simulate'),
                (live, None, 'invalid DEYE_LOGGER_IPV4'), (live, '', 'invalid DEYE_LOGGER_IPV4'),
                (live, invalid, 'invalid DEYE_LOGGER_IPV4'),
                (live + sim, invalid, 'invalid daemon arguments'),
                (sim + live, invalid, 'invalid daemon arguments'),
                (sim + ['--record-relays', str(self.tmp / 'relay.jsonl')], None, 'requires --live-sg05lp3'),
                (live + ['--record-relays', 'relative'], invalid, 'invalid daemon arguments'),
            ]:
                env = dict(HOME=str(self.tmp), DBUS_SESSION_BUS_ADDRESS='unix:path=' + path)
                if address is not None:
                    env['DEYE_LOGGER_IPV4'] = address
                result = subprocess.run([root / 'bin/deye-monitord', *args], cwd=root, timeout=5,
                                        env=env, capture_output=True, text=True)
                self.assertEqual(result.returncode, 2, result.stderr)
                self.assertIn(error, result.stderr)
                self.assertNotIn(invalid, result.stdout + result.stderr)
                self.assertFalse(select.select([probe], [], [], 0)[0], 'invalid config dialed bus')

            directory = self.tmp / 'config/deye-monitor'
            directory.mkdir(mode=0o700, parents=True)
            saved = directory / 'logger.ipv4'
            saved.write_text(invalid + '\n')
            saved.chmod(0o600)
            env.update(XDG_CONFIG_HOME=str(directory.parent), DEYE_LOGGER_IPV4='10.0.0.1')
            result = subprocess.run([root / 'bin/deye-monitord', *live], cwd=root, timeout=5,
                                    env=env, capture_output=True, text=True)
            self.assertEqual(result.returncode, 2)
            self.assertIn('saved logger address', result.stderr)
            for address in (invalid, env['DEYE_LOGGER_IPV4']):
                self.assertNotIn(address, result.stdout + result.stderr)
            self.assertFalse(select.select([probe], [], [], 0)[0], 'invalid preference dialed bus')

    def test_packaged_reference(self):
        root = self.unpack()
        # Mirror only the recorder's relative imports, not the source extension.
        with zipfile.ZipFile(root / bundle.ZIP) as z:
            self.assertCountEqual(z.namelist(), bundle.EXTENSION)
            z.extractall(root / 'extension')
        work = root / 'tests/extension'
        work.mkdir(parents=True)
        shutil.copyfile(bundle.ROOT / 'tests/extension/consumer.js', work / 'consumer.js')

        # Compile the assertions separately. Run them outside the checkout with no
        # inherited logger configuration, session bus, display or desktop settings.
        runner = self.tmp / 'bundle.test'
        subprocess.run([bundle.GO, 'test', '-c', '-tags=integration,extension,bundle',
                        '-o', runner, './tests/extension'], cwd=bundle.ROOT, check=True, timeout=60)
        env = {'PATH': os.defpath, 'TMPDIR': str(self.tmp)}
        for key in ('HOME', 'XDG_CONFIG_HOME', 'XDG_DATA_HOME', 'XDG_CACHE_HOME',
                    'XDG_STATE_HOME', 'XDG_RUNTIME_DIR'):
            directory = self.tmp / key
            directory.mkdir(mode=0o700)
            env[key] = str(directory)


        result = subprocess.run([runner, '-test.run=^TestPackagedReference$', '-test.timeout=45s',
                                 '-test.v'], cwd=work, env=env, stdout=subprocess.PIPE,
                                stderr=subprocess.STDOUT, text=True, timeout=50)
        self.assertEqual(result.returncode, 0, result.stdout)
        # Go also exits zero when the filter matches no tests or a test skips.
        self.assertIn('--- PASS: TestPackagedReference ', result.stdout)
        print('Packaged SIM:reference: two owners, 30 matching snapshots, clean shutdown')


if __name__ == '__main__':
    unittest.main()
