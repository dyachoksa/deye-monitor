import Gio from 'gi://Gio';
import GioUnix from 'gi://GioUnix';
import GLib from 'gi://GLib';

import {Monitor} from '../../extension/monitor.js';
import {Presenter} from '../../extension/presentation.js';

const address = GLib.getenv('DBUS_SESSION_BUS_ADDRESS');
if (!address?.startsWith('unix:path=') || address !== ARGV[0])
    throw new Error('Expected the harness private bus');

const loop = new GLib.MainLoop(null, false);
const input = new Gio.DataInputStream({base_stream: new GioUnix.InputStream({fd: 0})});
const presenter = new Presenter(s => s, 'en-US');
let monitor;

function attach() {
    monitor = new Monitor(event => print(JSON.stringify(presenter.view(event))));
    monitor.start();
}

function command(stream, result) {
    const [line] = stream.read_line_finish_utf8(result);
    if (line === 'stop') {
        monitor.stop();
        monitor = null;
        print('{"state":"stopped"}');
    } else if (line === 'start') {
        attach();
    } else {
        monitor?.stop();
        loop.quit();
        return;
    }
    stream.read_line_async(GLib.PRIORITY_DEFAULT, null, command);
}

input.read_line_async(GLib.PRIORITY_DEFAULT, null, command);
attach();
loop.run();
