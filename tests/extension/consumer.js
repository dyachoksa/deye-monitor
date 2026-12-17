import Gio from 'gi://Gio';
import GioUnix from 'gi://GioUnix';
import GLib from 'gi://GLib';

import {Monitor} from '../../extension/monitor.js';
import {Controller} from '../../extension/controller.js';

const address = GLib.getenv('DBUS_SESSION_BUS_ADDRESS');
if (!address?.startsWith('unix:path=') || address !== ARGV[0])
    throw new Error('Expected the harness private bus');

const loop = new GLib.MainLoop(null, false);
const input = new Gio.DataInputStream({base_stream: new GioUnix.InputStream({fd: 0})});
const values = {
    'show-battery': true,
    'show-direction': true,
    notifications: true,
    'notify-outage': true,
    'notify-voltage': true,
    'notify-reconnected': true,
    'notify-simulation': true,
    'low-battery-threshold': 15,
};
const handlers = new Map();
let nextId = 0;
const settings = {
    get_boolean: key => values[key],
    get_int: key => values[key],
    connect(signal, callback) {
        if (signal !== 'changed')
            throw new Error(`Unexpected settings signal: ${signal}`);
        handlers.set(++nextId, callback);
        return nextId;
    },
    disconnect(id) {
        handlers.delete(id);
    },
    toggleBattery() {
        values['show-battery'] = !values['show-battery'];
        for (const callback of handlers.values())
            callback(this, 'show-battery');
    },
};

let monitor, controller, batch;

// Flush only after synchronous delivery, including an explicit empty alert list.
function record(action) {
    batch = {renders: [], alerts: []};
    action();
    const {renders, alerts} = batch;
    batch = null;
    if (renders.length !== 1) {
        print(JSON.stringify({state: 'unexpected-renders', renders, alerts}));
        return;
    }
    const link = monitor._connection;
    print(JSON.stringify({...renders[0], alerts, connection: link?.bus?.get_unique_name(),
        subscription: link?.owner?.subscription}));
}

function attach() {
    controller = new Controller(settings, view => batch.renders.push(view), alert => {
        if (batch?.renders.length !== 1)
            print('{"state":"unexpected-send"}');
        else
            batch.alerts.push(alert);
    }, s => s);
    monitor = new Monitor(event => record(() => controller.accept(event)));
    monitor.start();
}

function detach() {
    monitor?.stop();
    controller?.destroy();
    monitor = controller = null;
    if (handlers.size)
        print('{"state":"leaked-settings-handler"}');
}

function command(stream, result) {
    const [line] = stream.read_line_finish_utf8(result);
    if (line === 'stop') {
        detach();
        print('{"state":"stopped","alerts":[]}');
    } else if (line === 'toggle-battery') {
        record(() => settings.toggleBattery());
    } else if (line === 'start') {
        attach();
    } else {
        detach();
        loop.quit();
        return;
    }
    stream.read_line_async(GLib.PRIORITY_DEFAULT, null, command);
}

input.read_line_async(GLib.PRIORITY_DEFAULT, null, command);
attach();
loop.run();
