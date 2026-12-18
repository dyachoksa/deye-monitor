"""Bounded Linux resource review of the extracted daemon, never a desktop bus."""

import json
import os
from pathlib import Path
import re
import select
import subprocess
import time
import unittest

from test_bundle import BundleCase


class ResourceReview(BundleCase):
    def start(self, *args, output=None):
        proc = subprocess.Popen(args, cwd=self.tmp, env=self.env, stdout=output,
                                stderr=self.log, bufsize=0)
        self.addCleanup(self.stop, proc)
        return proc

    def stop(self, proc):
        if proc.poll() is None:
            proc.terminate()
            try:
                proc.wait(timeout=5)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait()
                raise
        if proc.stdout:
            proc.stdout.close()

    def command(self, *args):
        return subprocess.check_output(args, cwd=self.tmp, env=self.env, timeout=5, text=True)

    def clients(self):
        names = self.command('dbus-send', '--session', '--print-reply',
                             '--dest=org.freedesktop.DBus', '/org/freedesktop/DBus',
                             'org.freedesktop.DBus.ListNames')
        # Count unique peers only, excluding this short-lived probe.
        return len(re.findall(r'string ":\d+\.\d+"', names)) - 1

    def record(self, stream):
        self.assertTrue(select.select([stream], [], [], 5)[0], 'no publication')
        return json.loads(stream.readline())

    def sample(self):
        proc = Path('/proc') / str(self.daemon.pid)
        ticks = sum(map(int, (proc / 'stat').read_text().split()[13:15]))
        rss = next(int(line.split()[1]) for line in (proc / 'smaps_rollup').read_text().splitlines()
                   if line.startswith('Rss:'))
        return time.monotonic(), ticks, rss, len(list((proc / 'fd').iterdir()))

    def phase(self, name, count, work):
        samples = [self.sample()]
        for _ in range(count):
            work()
            samples.append(self.sample())
        elapsed = samples[-1][0] - samples[0][0]
        cpu = (samples[-1][1] - samples[0][1]) / os.sysconf('SC_CLK_TCK')
        rss, fds = zip(*(row[2:] for row in samples))
        peers = self.clients()
        print(f'{name}: {elapsed:.2f}s, CPU {cpu:.2f}s ({100 * cpu / elapsed:.2f}% of one core), '
              f'RSS KiB {rss[0]} -> {rss[-1]} (max {max(rss)}), FDs {min(fds)}-{max(fds)}, '
              f'peers {peers}', flush=True)
        self.assertEqual(peers, 2)
        self.assertEqual(fds[-1], self.baseline_fds)

    def test_resources(self):
        root = self.unpack()
        print((root / 'BUILD.txt').read_text().strip())
        cli = root / 'bin/deye-monitor'
        self.log = self.enterContext((self.tmp / 'process.log').open('wb'))
        self.env = dict(PATH=os.defpath, HOME=str(self.tmp), XDG_RUNTIME_DIR=str(self.tmp),
                        DBUS_SESSION_BUS_ADDRESS=f'unix:path={self.tmp}/bus')
        config = self.tmp / 'bus.conf'
        config.write_text('<busconfig><type>session</type><listen>unix:tmpdir=/tmp</listen>'
                          '<policy context="default"><allow own="*"/><allow send_destination="*"/>'
                          '<allow receive_sender="*"/></policy></busconfig>')
        bus = self.start('dbus-daemon', '--config-file=' + str(config), '--nofork',
                         '--address=' + self.env['DBUS_SESSION_BUS_ADDRESS'], '--print-address=1',
                         output=subprocess.PIPE)
        self.assertTrue(select.select([bus.stdout], [], [], 5)[0], 'bus not ready')
        self.assertTrue(bus.stdout.readline(), (self.tmp / 'process.log').read_text())
        watch = self.start(cli, 'watch', '--json', output=subprocess.PIPE)
        self.assertEqual(self.record(watch.stdout)['type'], 'service_unavailable')

        def launch():
            self.daemon = self.start(root / 'bin/deye-monitord', '--simulate', 'reference',
                                     '--paused', '--interval', '100ms')
            initial = self.record(watch.stdout)
            self.assertEqual((initial['source'], initial['sequence'], initial['baseline']),
                             ('SIM:reference', '1', True))
            self.sequence = 1
            self.baseline_fds = self.sample()[3]
            return initial['owner']

        def replay():
            self.command(cli, 'sim', 'play')
            for frame in range(1 if self.sequence == 1 else 0, 15):
                event = self.record(watch.stdout)
                self.sequence += 1
                self.assertEqual((event['owner'], event['sequence']), (owner, str(self.sequence)))
                if frame in (9, 11, 13):
                    self.assertEqual(event['health'], 'online' if frame == 13 else 'communication lost')
                    self.assertIsNone(event['transition'])
                if frame == 11:
                    self.assertEqual(event['measurements']['LoadW']['quality'], 'stale')

        def churn():
            item = json.loads(self.command(cli, 'watch', '--json', '--count', '1'))
            self.assertEqual((item['owner'], item['sequence'], item['baseline']),
                             (owner, str(self.sequence), True))

        owner = launch()
        self.phase('paused', 10, lambda: time.sleep(1))
        self.phase('active', 10, replay)
        for batch in range(10):
            self.phase(f'churn {batch + 1}', 200, churn)
        self.phase('recovery', 5, replay)
        self.phase('settled', 10, lambda: time.sleep(1))
        self.stop(self.daemon)
        self.assertEqual(self.daemon.returncode, 0)
        self.assertEqual(self.record(watch.stdout)['type'], 'service_unavailable')
        # Watch closes its old match connection, reports loss, then reconnects
        # after its retry delay to wait for the next owner.
        deadline = time.monotonic() + 3
        while self.clients() == 0 and time.monotonic() < deadline:
            time.sleep(0.05)
        self.assertEqual(self.clients(), 1)
        previous, owner = owner, launch()
        self.assertNotEqual(previous, owner)
        self.phase('replacement', 2, replay)
        self.stop(self.daemon)
        self.assertEqual(self.record(watch.stdout)['type'], 'service_unavailable')
        self.stop(watch)
        self.assertEqual(self.clients(), 0)


if __name__ == '__main__':
    unittest.main()
