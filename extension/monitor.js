import Gio from 'gi://Gio';
import GLib from 'gi://GLib';

import {knownGrid, Stream} from './snapshot.js';

const name = 'dev.sdyachok.DeyeMonitor';
const path = '/dev/sdyachok/DeyeMonitor';
const iface = `${name}.Monitor1`;
const deadline = 5000;

// Own a private session connection. Never autolaunch a bus or change Shell's
// shared connection (in particular its exit-on-close policy).
const session = {
    open(cancel, done) {
        const address = GLib.getenv('DBUS_SESSION_BUS_ADDRESS');
        if (!/^unix:(path|abstract)=[^;]+$/.test(address ?? ''))
            throw new Error('No local session bus');
        const flags = Gio.DBusConnectionFlags;
        Gio.DBusConnection.new_for_address(address,
            flags.AUTHENTICATION_CLIENT | flags.MESSAGE_BUS_CONNECTION, null, cancel,
            (_source, result) => {
                let bus;
                try {
                    bus = Gio.DBusConnection.new_for_address_finish(result);
                } catch {
                    done(null);
                    return;
                }
                done(bus);
            });
    },
    watch(bus, appeared, vanished) {
        return Gio.bus_watch_name_on_connection(bus, name, Gio.BusNameWatcherFlags.NONE,
            (_bus, _name, owner) => appeared(owner), vanished);
    },
    unwatch(id) {
        Gio.bus_unwatch_name(id);
    },
};

function close(bus) {
    if (bus && !bus.is_closed())
        bus.close(null, null);
}

export class Monitor {
    constructor(emit, transport = session) {
        this._emit = emit;
        this._transport = transport;
        this._delay = 250;
    }

    start() {
        if (this._connection || this._timer)
            return;
        this._connect(true);
    }

    _clearTimer() {
        if (this._timer)
            GLib.Source.remove(this._timer);
        this._timer = 0;
    }

    _schedule(ms, run) {
        this._clearTimer();
        this._timer = GLib.timeout_add(GLib.PRIORITY_DEFAULT, ms, () => {
            this._timer = 0;
            run();
            return GLib.SOURCE_REMOVE;
        });
    }

    _connect(initial = false) {
        const link = {cancel: new Gio.Cancellable()};
        this._connection = link;
        if (initial)
            this._emit({state: 'connecting'});
        if (link !== this._connection)
            return;
        this._schedule(deadline, () => this._retry(link, 'bus'));
        try {
            this._transport.open(link.cancel, bus => {
                if (link !== this._connection) {
                    close(bus);
                    return;
                }
                link.bus = bus;
                if (!bus || bus.is_closed()) {
                    this._retry(link, 'bus');
                    return;
                }
                try {
                    link.closed = bus.connect('closed', () => this._retry(link, 'bus'));
                    link.watch = this._transport.watch(bus,
                        owner => this._appeared(link, owner), () => this._absent(link));
                    if (!link.watch)
                        this._retry(link, 'bus');
                } catch {
                    this._retry(link, 'bus');
                }
            });
        } catch {
            this._retry(link, 'bus');
        }
    }

    _absent(link) {
        if (link !== this._connection || link.bus.is_closed())
            return;
        this._clearTimer();
        this._dropOwner(link);
        this._emit({state: 'absent'});
    }

    _appeared(link, owner) {
        if (link !== this._connection || link.bus.is_closed())
            return;
        this._clearTimer();
        this._dropOwner(link);
        const current = {cancel: new Gio.Cancellable(), stream: new Stream()};
        link.owner = current;
        this._emit({state: 'connecting'});
        if (link.owner !== current)
            return;
        const receive = (body, getter) => {
            if (link.owner !== current || link.bus.is_closed())
                return;
            const previous = current.stream.last;
            let snapshot;
            try {
                snapshot = current.stream.accept(body);
            } catch {
                if (!getter || !current.stream.last) {
                    current.readySource = null;
                    this._emit({state: 'incompatible'});
                }
                return;
            }
            if (snapshot) {
                this._delay = 250;
                // A signal may win the initial race. Neither it nor a getter is live.
                const live = !getter && current.stream.last === previous + 1n &&
                    current.readySource === snapshot.source;
                current.readySource = snapshot.health === 'online' && knownGrid(snapshot.grid)
                    ? snapshot.source : null;
                this._emit({state: 'snapshot', owner, snapshot, live});
            }
        };
        try {
            current.subscription = link.bus.signal_subscribe(owner, iface, 'SnapshotUpdated',
                path, null, Gio.DBusSignalFlags.NONE,
                (_bus, _sender, _path, _iface, _signal, body) => receive(body, false));
            if (!current.subscription)
                throw new Error('Subscription failed');
            link.bus.call(owner, path, iface, 'GetSnapshot', null, null,
                Gio.DBusCallFlags.NO_AUTO_START, deadline, current.cancel, (bus, result) => {
                    let body;
                    try {
                        body = bus.call_finish(result);
                    } catch (e) {
                        if (link.owner === current && !current.stream.last) {
                            if (e.matches?.(Gio.DBusError, Gio.DBusError.UNKNOWN_METHOD) ||
                                e.matches?.(Gio.DBusError, Gio.DBusError.UNKNOWN_INTERFACE))
                                this._emit({state: 'incompatible'});
                            else
                                this._retry(link, 'retry');
                        }
                        return;
                    }
                    receive(body, true);
                });
        } catch {
            this._retry(link, 'retry');
        }
    }

    _dropOwner(link) {
        const old = link.owner;
        link.owner = null;
        if (!old)
            return;
        old.cancel.cancel();
        if (old.subscription)
            link.bus.signal_unsubscribe(old.subscription);
    }

    _retry(link, state) {
        if (link !== this._connection)
            return;
        this.stop();
        this._schedule(this._delay, () => this._connect());
        this._delay = Math.min(this._delay * 2, 5000);
        this._emit({state});
    }

    stop() {
        const link = this._connection;
        this._connection = null;
        this._clearTimer();
        if (!link)
            return;
        this._dropOwner(link);
        link.cancel.cancel();
        if (link.watch)
            this._transport.unwatch(link.watch);
        if (link.closed)
            link.bus.disconnect(link.closed);
        close(link.bus);
    }
}
