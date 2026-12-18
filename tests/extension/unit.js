import Gio from 'gi://Gio';
import GLib from 'gi://GLib';

import {Controller, notification} from '../../extension/controller.js';
import {Monitor} from '../../extension/monitor.js';
import {validLogger} from '../../extension/logger.js';
import {Presenter} from '../../extension/presentation.js';
import {Stream} from '../../extension/snapshot.js';

function equal(actual, expected) {
    if (actual !== expected)
        throw new Error(`Expected ${expected}, got ${actual}`);
}

function rejects(fn) {
    try {
        fn();
    } catch {
        return;
    }
    throw new Error('Expected rejection');
}

for (const ip of ['10.0.0.1', '172.16.0.1', '172.31.255.254', '192.168.0.1'])
    equal(validLogger(ip), true);
for (const ip of ['', '127.0.0.1', '169.254.0.1', '172.32.0.1', '192.0.2.1', '10.0.0.1:502',
    '10.0.0.1\n', '10.01.0.1', 'logger.local', '::ffff:10.0.0.1', 'fd00::1'])
    equal(validLogger(ip), false);

const metadata = JSON.parse(new TextDecoder().decode(GLib.file_get_contents('extension/metadata.json')[1]));
equal(metadata.uuid, 'deye-monitor@sdyachok.dev');
equal(metadata['shell-version'].join(','), '51');
equal(metadata['gettext-domain'], 'deye-monitor');
for (const key of ['name', 'description'])
    equal(Boolean(metadata[key]?.trim()), true);

const signature = '((sxsxssssa{s(sxd)}(sxb)))';
function body(seq, {source = 'SIM:test', at = 0, health = 'online', grid = 'connected',
    values = {LoadW: ['valid', 0, 0]}, relay = ['valid', 0, false]} = {}) {
    return new GLib.Variant(signature, [[seq, 1234567890123, source, at, health, grid,
        'connected', 'grid unavailable', values, relay]]);
}

const stream = new Stream();
for (const bad of ['', '0', '01', '-1', '+1', '1.0', '1e2', ' 1', '1\n', '1x', '0x20',
    '18446744073709551616', '9'.repeat(200)])
    rejects(() => stream.accept(body(bad)));
for (const wrong of [null, body('1').get_child_value(0), new GLib.Variant('(s)', ['1']),
    new GLib.Variant('((sxsxssssa{s(sxd)}(sxd)))', [['1', 1, 'x', 0, 'online', 'connected', '', '', {}, ['valid', 0, 1]]]),
    body('1', {health: 'future'}), body('1', {at: -2}), body('1', {source: ''})])
    rejects(() => stream.accept(wrong));
for (const seq of ['9', '10', '9007199254740992', '9007199254740993', '18446744073709551615']) {
    equal(stream.accept(body(seq)).sequence, seq);
    equal(stream.accept(body(seq)), null);
    equal(stream.accept(body('8')), null);
}

const presenter = new Presenter(s => s, 'en-US');
function view(options) {
    const snapshot = new Stream().accept(body('1', options));
    return presenter.view({state: 'snapshot', owner: ':1.1', snapshot});
}
const zero = view();
equal(zero.fields.RelayClosed.current, false);
equal(zero.fields.RelayClosed.text, 'Open');
equal(zero.fields.LoadW.age, 0);
equal(zero.panel, '0 W');
equal(zero.fields.GridHz.current, null);
equal(zero.fields.GridHz.observed, null);
equal(zero.sim, true);
equal(view({source: 'fixture'}).sim, false);
const wall = 1800000000000;
const numbers = Object.keys(zero.fields).filter(key => key !== 'RelayClosed');
const poll = view({source: 'MODBUS-TCP', at: wall, relay: ['valid', wall, true],
    values: Object.fromEntries(numbers.map(key => [key, ['valid', wall - 30, 0]]))});
equal(poll.warning, null);
equal(poll.fields.LoadW.text, '0 W');
const clock = new Intl.DateTimeFormat('en-US', {timeStyle: 'medium'});
equal(poll.time, clock.format(wall));
equal(zero.time, clock.format(zero.published));
const oldReading = view({source: 'LIVE:SG05LP3', at: wall, health: 'communication lost',
    relay: ['unavailable', -1, false], values: {LoadW: ['stale', wall - 40000, 0],
        BatteryTemperatureC: ['stale', wall - 35000, 24]}});
equal(oldReading.time, clock.format(wall - 35000));
equal(oldReading.fields.BatteryTemperatureC.text, 'Expired');
equal(view({values: {BatteryTemperatureC: ['valid', 0, -1.2]}}).fields.BatteryTemperatureC.text, '-1.2 °C');
equal(zero.fields.BatteryTemperatureC, undefined);
equal(poll.sim, false);
const empty = {health: '', at: -1, grid: 'unknown', values: {}, relay: ['unavailable', -1, true]};
equal(view(empty).status, 'Waiting for data');
equal(view(empty).panel, '—');
equal(view(empty).sim, true);
equal(view(empty).time, '—');
const icons = new Set();
for (const [grid, text] of [['connected', 'Connected'], ['grid unavailable', 'Grid unavailable'],
    ['voltage present, disconnected', 'Voltage present, disconnected'],
    ['disconnected, cause unknown', 'Disconnected, cause unknown'], ['unknown', 'Connection unknown']]) {
    const v = view({grid});
    equal(v.gridText, text);
    equal(v.accessible.includes(text), true);
    icons.add(v.icon);
}
equal(icons.size, 5);
equal(view({grid: 'future'}).gridText, 'Connection unknown');
for (const state of ['absent', 'bus', 'connecting', 'retry', 'incompatible']) {
    const v = presenter.view({state});
    equal(v.sim, false);
    equal(v.panel, '—');
    equal(Boolean(v.message), true);
}
const partial = {at: 20000, values: {
    LoadW: ['valid', 0, 1200], BatteryPercent: ['stale', 0, 65], GridV1: ['valid', 19000, 230],
    SolarW: ['invalid', 0, 999], BatteryV: ['future', 0, 999], GridV2: ['valid', -1, 99],
    GridHz: ['valid', 0, NaN], BatteryA: ['valid', 20000, -5], Extra: ['valid', 0, 1],
}, relay: ['invalid', 0, true]};
const v = view(partial);
equal(v.warning, 'partial');
equal(v.panel, '1.20 kW');
equal(v.percent, '—');
equal(v.marker, null);
equal(v.fields.LoadW.text, '1,200 W');
equal(v.fields.GridV1.age, 1000);
equal(v.fields.BatteryPercent.text, 'Expired');
equal(v.fields.BatteryPercent.current, null);
equal(v.fields.BatteryA.text, '-5 A');
equal(v.fields.Extra, undefined);
for (const key of ['GridV2', 'GridHz', 'SolarW', 'BatteryV', 'RelayClosed'])
    equal(v.fields[key].value, null);
equal(JSON.stringify(view(partial)), JSON.stringify(v));
const lost = view({...partial, health: 'communication lost'});
equal(lost.warning, 'lost');
equal(lost.sim, true);
equal(lost.load, 1200);
equal(lost.gridText, 'Connected');
const expired = view({values: {LoadW: ['stale', 0, 1200], BatteryA: ['valid', 0, 5], BatteryPercent: ['valid', 0, 9]}});
equal(expired.panel, '—');
equal(expired.fields.BatteryA.text, '+5 A');
equal(expired.fields.BatteryPercent.text, '9%');
equal(presenter.power(999), '999 W');
equal(presenter.power(1000), '1.00 kW');
equal(presenter.power(1240), '1.24 kW');
equal(presenter.power(0.1), '0.1 W');
equal(presenter.power(0.0001) !== '0 W', true);
equal(new Presenter(s => s, 'de-DE').power(1200), '1,20 kW');
equal(view(empty).icon, 'initializing');
equal(lost.icon, 'logger-offline');
equal(presenter.view({state: 'absent'}).icon, 'service-unavailable');
equal(presenter.view({state: 'absent'}).percent, '—');
const valid = value => ['valid', 0, value];
const liveCore = {LoadW: valid(332), PhaseLoadW1: valid(258), PhaseLoadW2: valid(77), PhaseLoadW3: valid(0),
    BatteryTemperatureC: valid(18.8), BatteryPercent: valid(100), BatteryV: valid(54.09),
        BatteryA: valid(2.13), ChargeW: valid(0),
    DischargeW: valid(113), GridV1: valid(221), GridV2: valid(220), GridV3: valid(219)};
const liveSnapshot = {source: 'LIVE:SG05LP3', at: 10000, grid: 'unknown',
    values: liveCore, relay: ['unavailable', -1, false]};
equal(view(liveSnapshot).status, 'Online');
equal(view(liveSnapshot).gridText, 'Connection unknown');
equal(view(liveSnapshot).fields.PhaseLoadW3.current, 0);
equal(view(liveSnapshot).fields.BatteryA.current, 2.13);
equal(view(liveSnapshot).fields.BatteryTemperatureC.text, '18.8 °C');
const olderCore = {...liveCore};
delete olderCore.BatteryTemperatureC;
equal(view({...liveSnapshot, values: olderCore}).status, 'Online');
for (const [quality, warning] of [['valid', null], ['invalid', 'partial'], ['stale', 'partial']])
    equal(view({...liveSnapshot, values: {...liveCore, GridHz: [quality, 0, 49.95]}}).warning, warning);
equal(view(liveSnapshot).fields.RelayClosed.text, '—'); // Older live daemon.
equal(view({...liveSnapshot, relay: ['invalid', 0, false]}).warning, 'partial');
const offGrid = view({...liveSnapshot, grid: 'grid unavailable', relay: valid(false),
    values: {...liveCore, GridV1: valid(0), GridV2: valid(0), GridV3: valid(0)}});
equal(offGrid.fields.RelayClosed.text, 'Open');
equal(offGrid.warning, null);
equal(offGrid.gridText, 'Grid unavailable');
equal(view({...liveSnapshot, source: 'SIM:test'}).warning, 'partial');
for (const key of Object.keys(liveCore)) {
    for (const quality of ['invalid', 'unavailable', 'stale'])
        equal(view({...liveSnapshot, values: {...liveCore, [key]: [quality, 0, 0]}}).warning, 'partial');
}
for (const [quality, warning] of [['valid', null], ['invalid', null], ['stale', 'partial']])
    equal(view({...liveSnapshot, values: {...liveCore, GridImportW: [quality, 0, 283]}}).warning, warning);
equal(view({...liveSnapshot, health: 'communication lost'}).warning, 'lost');
const waiting = 'voltage present, disconnected';
for (const mask of [valid(0), valid(7), valid(1.5), ['valid', -1, 1], ['stale', 0, 2]])
    equal(view({grid: waiting, values: {MissingPhaseMask: mask}}).icon, 'grid-waiting');
const phase = {grid: waiting, values: {MissingPhaseMask: valid(5)}};
equal(view(phase).icon, 'phase-loss');
equal(view(phase).gridText, 'Phase loss: L1, L3');
equal(view({...phase, grid: 'unknown'}).icon, 'grid-unknown');
equal(view({...phase, health: 'communication lost'}).icon, 'logger-offline');
for (const [soc, charge, discharge, marker] of [
    [0, 0, 0, 'low'], [15, 0, 200, 'low'], [16, 0, 200, 'discharging'],
    [12, 50, 0, 'charging'], [65, 0, 0, null], [65, 10, 20, null], [100, 0, 0, null],
]) {
    const battery = view({values: {BatteryPercent: valid(soc), ChargeW: valid(charge), DischargeW: valid(discharge)}});
    equal(battery.marker, marker);
    equal(battery.percent, `${soc}%`);
    equal(battery.accessible.includes(battery.batteryState), true);
}
const snapshot = new Stream().accept(body('1', {values: {BatteryPercent: valid(25), ChargeW: valid(10)}}));
equal(presenter.view({state: 'snapshot', snapshot}).marker, null);
equal(presenter.view({state: 'snapshot', snapshot}, 25).marker, 'low');
print('Metadata, wire, ordering and presentation passed');

// Keep callbacks after cancellation so the test can deliberately deliver them late.
class Bus {
    closed = false;
    subscriptions = 0;
    is_closed() { return this.closed; }
    close() { this.closed = true; }
    connect(_event, fn) { this.lost = fn; return 1; }
    disconnect(id) { equal(id, 1); this.lost = null; }

    signal_subscribe(owner, iface, member, path, arg, flags, fn) {
        if (this.fail)
            return 0;
        equal(++this.subscriptions, 1);
        equal(member, 'SnapshotUpdated');
        this.owner = owner;
        this.signal = data => fn(this, owner, path, iface, member, data);
        return 2;
    }

    signal_unsubscribe(id) {
        equal(id, 2);
        equal(--this.subscriptions, 0);
    }

    call(owner, path, iface, method, args, type, flags, timeout, cancel, fn) {
        equal(this.subscriptions, 1);
        equal(owner, this.owner);
        equal(method, 'GetSnapshot');
        equal(flags, Gio.DBusCallFlags.NO_AUTO_START);
        equal(timeout > 0 && timeout <= 5000, true);
        this.cancel = cancel;
        this.reply = data => fn(this, data);
    }

    call_finish(result) {
        if (result instanceof Error)
            throw result;
        return result;
    }
}

const transport = {
    watches: 0,
    open(cancel, ready) { this.cancel = cancel; this.ready = ready; },
    watch(bus, appear, vanish) {
        equal(++this.watches, 1);
        bus.appear = appear;
        bus.vanish = vanish;
        return 3;
    },
    unwatch(id) { equal(id, 3); equal(--this.watches, 0); },
};
const events = [];
const monitor = new Monitor(e => events.push(e.snapshot?.sequence ?? e.state), transport);
function stop() {
    const timer = monitor._timer;
    monitor.stop();
    monitor.stop();
    equal(transport.watches, 0);
    equal(monitor._connection, null);
    equal(monitor._timer, 0);
    if (timer)
        equal(GLib.MainContext.default().find_source_by_id(timer), null);
}
monitor.start();
const late = transport.ready;
stop();
equal(transport.cancel.is_cancelled(), true);
monitor.start();
const obsolete = new Bus();
late(obsolete);
equal(obsolete.closed, true);
transport.ready(null);
equal(events.at(-1), 'bus');
equal(Boolean(monitor._timer), true);
stop();
for (let i = 0; i < 10; i++) {
    monitor.start();
    monitor.start();
    const bus = new Bus();
    transport.ready(bus);
    bus.vanish();
    equal(events.at(-1), 'absent');
    bus.appear(':1.1');
    const start = events.length;
    bus.signal(body('10'));
    bus.reply(i % 2 ? body('9') : new Error('timeout'));
    bus.signal(body('10'));
    bus.signal(body('11', empty));
    bus.signal(body('12'));
    equal(events.slice(start).join(','), '10,11,12');
    bus.appear(':1.2');
    const {reply, signal, cancel} = bus;
    bus.vanish();
    equal(cancel.is_cancelled(), true);
    bus.appear(':1.3');
    bus.reply(body('1'));
    const count = events.length;
    signal(body('30'));
    reply(new Error('late'));
    reply(body('20'));
    equal(events.length, count);
    bus.signal(body('2'));
    equal(events.at(-1), '2');
    bus.appear(':1.4');
    stop();
    equal(bus.cancel.is_cancelled(), true);
    equal(bus.closed, true);
    equal(bus.lost, null);
    equal(bus.subscriptions, 0);
    const end = events.length;
    bus.reply(body('88'));
    bus.signal(body('89'));
    bus.appear(':1.1');
    bus.vanish();
    equal(events.length, end);
}
for (const failure of ['subscription', 'timeout', 'disconnect', 'malformed']) {
    monitor.start();
    const bus = new Bus();
    transport.ready(bus);
    bus.fail = failure === 'subscription';
    bus.appear(':1.1');
    if (failure === 'timeout')
        bus.reply(new Error('timed out'));
    if (failure === 'malformed') {
        bus.reply(body('00'));
        equal(events.at(-1), 'incompatible');
        bus.signal(body('1'));
        equal(events.at(-1), '1');
    } else {
        if (failure === 'disconnect')
            bus.lost();
        equal(events.at(-1), failure === 'disconnect' ? 'bus' : 'retry');
        equal(Boolean(monitor._timer), true);
    }
    stop();
    equal(bus.subscriptions, 0);
    equal(bus.closed, true);
}
print('Cancellation, retries, owner replacement and repeated lifetimes passed');

// Never use the default session backend, even if invoked outside Make.
equal(GLib.getenv('GSETTINGS_BACKEND'), 'memory');
const schemas = Gio.SettingsSchemaSource.new_from_directory('extension/schemas', null, false);
const schema = schemas.lookup(metadata['settings-schema'], false);
const settings = new Gio.Settings({settings_schema: schema});
const threshold = 'low-battery-threshold';
equal(settings.get_int(threshold), 15);
for (const value of [-1, 0, 100, 101])
    equal(schema.get_key(threshold).range_check(new GLib.Variant('i', value)), value >= 0 && value <= 100);
for (const key of ['show-battery', 'show-direction', 'notify-outage', 'notify-voltage', 'notify-reconnected'])
    equal(settings.get_boolean(key), true);
for (const key of ['notifications', 'notify-simulation', 'show-solar-generation', 'show-grid-export'])
    equal(settings.get_boolean(key), false);
const outage = 'grid unavailable';
const disconnected = 'disconnected, cause unknown';
const identity = s => s;
function decide(from, to, overrides = {}) {
    return notification({live: true, snapshot: {source: 'fixture', health: 'online', grid: to,
        from, to, ...overrides}}, settings, identity);
}
equal(decide('connected', outage), null);
settings.set_boolean('notifications', true);
for (const [to, category] of [[outage, 'outage'], [waiting, 'voltage'], ['connected', 'reconnected']]) {
    for (const from of [outage, waiting, 'connected', disconnected]) {
        if (from === to) {
            equal(decide(from, to), null);
            continue;
        }
        const alert = decide(from, to);
        equal(alert.category, category);
        equal(alert.title.includes('SIM'), false);
        equal(decide(from, to, {source: 'SIM:test'}), null);
        settings.set_boolean(`notify-${category}`, false);
        equal(decide(from, to), null);
        settings.reset(`notify-${category}`);
    }
}
for (const invalid of ['', 'unknown', 'future']) {
    equal(decide(invalid, outage), null);
    equal(decide('connected', invalid), null);
}
equal(decide('connected', disconnected), null);
equal(decide('connected', outage, {grid: waiting}), null);
equal(decide('connected', outage, {health: 'communication lost'}), null);
settings.set_boolean('notify-simulation', true);
const alerts = [], redraws = [];
let fail = false;
const controller = new Controller(settings, v => redraws.push(v), alert => {
    alerts.push(alert);
    if (fail)
        throw new Error('synthetic delivery error');
}, identity);
const tracked = new Monitor(event => controller.accept(event), transport);
const confirmation = {grid: outage, values: {LoadW: valid(42), BatteryPercent: valid(25),
    ChargeW: valid(0), DischargeW: valid(42)}};
for (let i = 0; i < 3; i++) {
    const before = alerts.length;
    tracked.start();
    const bus = new Bus();
    transport.ready(bus);
    bus.appear(':1.1');
    bus.signal(body('9007199254740992', confirmation));
    bus.reply(body('9007199254740991', confirmation));
    equal(alerts.length, before);
    const next = body('9007199254740993', confirmation);
    fail = i === 0;
    bus.signal(next);
    fail = false;
    bus.signal(next);
    equal(alerts.length, before + 1);
    equal(alerts.at(-1).title.startsWith('SIM'), true);
    equal(redraws.at(-1).marker, 'discharging');
    settings.set_boolean('show-direction', false);
    equal(redraws.at(-1).marker, null);
    settings.set_int(threshold, 25);
    equal(redraws.at(-1).marker, 'low');
    settings.set_boolean('show-battery', false);
    equal(redraws.at(-1).accessible.includes('battery'), false);
    equal(redraws.at(-1).sim, true);
    equal(redraws.at(-1).load, 42);
    equal(redraws.at(-1).sequence, '9007199254740993');
    for (const key of [threshold, 'show-battery', 'show-direction'])
        settings.reset(key);
    settings.set_boolean('notifications', false);
    bus.signal(body('9007199254740994', confirmation));
    settings.set_boolean('notifications', true);
    bus.signal(body('9007199254740994', confirmation));
    equal(bus.subscriptions, 1);
    bus.appear(':1.2');
    bus.signal(body('1', confirmation));
    bus.reply(body('2', confirmation)); // newer getter, still historical
    bus.signal(body('2', confirmation));
    let n = 2;
    for (const gap of [empty, {health: 'communication lost'}, {grid: 'unknown'}, {grid: 'future'}]) {
        bus.signal(body(String(++n), gap));
        bus.signal(body(String(++n), confirmation));
    }
    bus.signal(body(String(++n), {...confirmation, source: 'fixture'}));
    equal(alerts.length, before + 1);
    bus.signal(body(String(++n), {...confirmation, source: 'fixture'}));
    n += 2;
    bus.signal(body(String(n), {...confirmation, source: 'fixture'}));
    tracked.stop();
    bus.signal(body(String(++n), {...confirmation, source: 'fixture'}));
    equal(alerts.length, before + 2);
    equal(bus.subscriptions, 0);
}
controller.destroy();
const rendered = redraws.length;
settings.set_boolean('show-battery', false);
equal(redraws.length, rendered);
print('Settings, notifications, delivery failure, redraws and gap baselines passed');
