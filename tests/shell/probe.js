// Test extension staged only inside review.sh's private virtual compositor.
import Clutter from 'gi://Clutter';
import Gio from 'gi://Gio';
import GLib from 'gi://GLib';
import Shell from 'gi://Shell';
import {Stream} from './snapshot.js';
import {Extension} from 'resource:///org/gnome/shell/extensions/extension.js';
import * as Main from 'resource:///org/gnome/shell/ui/main.js';

const uuid = 'deye-monitor@sdyachok.dev';

export default class Probe extends Extension {
    enable() {
        if (GLib.getenv('DEYE_ISOLATED_REVIEW') !== '1' || GLib.getenv('HOME') !== '/tmp/home')
            throw new Error('Use tests/shell/review.sh');
        this._timer = GLib.timeout_add(GLib.PRIORITY_DEFAULT, 100, () => {
            if (GLib.file_test('/tmp/request', GLib.FileTest.EXISTS)) {
                const message = new TextDecoder().decode(GLib.file_get_contents('/tmp/request')[1]);
                const [action, sequence] = message.trim().split(' ');
                if (this._ready(action, sequence)) {
                    GLib.unlink('/tmp/request');
                    this._run(action).catch(logError);
                }
            }
            return GLib.SOURCE_CONTINUE;
        });
    }

    _ready(action, sequence) {
        if (Main.layoutManager._startingUp)
            return false;
        const button = Main.panel.statusArea[uuid];
        if (action.startsWith('off'))
            return !button;
        if (!button)
            return false;
        if (action === 'absent' || action === 'gone')
            return button.accessible_name.includes(GLib.getenv('LANGUAGE') === 'uk'
                ? 'Служба моніторингу недоступна' : 'service unavailable');
        if (!sequence)
            return true;
        const monitor = Main.extensionManager.lookup(uuid).stateObj._monitor;
        const link = monitor?._connection;
        if (link?.owner?.stream.last !== BigInt(sequence) || !button.accessible_name.includes('SIM:'))
            return false;
        if (action === 'threshold' || action === 'restored') {
            const low = button.accessible_name.includes(GLib.getenv('LANGUAGE') === 'uk'
                ? 'Низький заряд акумулятора' : 'Low battery');
            if (low !== (action === 'threshold'))
                return false;
        }
        if (action === 'bottom' || action === 'top') {
            const adjustment = global.stage.key_focus?.vadjustment;
            if (!adjustment)
                return false;
            const {value, lower, upper, page_size: page} = adjustment;
            const target = action === 'top' ? lower : Math.max(lower, upper - page);
            if (Math.abs(value - target) > 1)
                return false;
        }
        GLib.file_set_contents('/tmp/connection', link.bus.get_unique_name());
        const open = !['closed', 'startup'].includes(action) && !action.startsWith('on');
        return button.menu.isOpen === open;
    }

    async _run(action) {
        const button = Main.panel.statusArea[uuid];
        if (action === 'hide') {
            Main.overview.hide();
        } else if (action === 'open') {
            button.menu.open(false);
        } else if (action === 'focus') {
            button.grab_key_focus();
        } else if (action.startsWith('key:')) {
            const seat = global.stage.context.get_backend().get_default_seat();
            this._keyboard ??= seat.create_virtual_device(Clutter.InputDeviceType.KEYBOARD_DEVICE);
            const key = Clutter[`KEY_${action.slice(4)}`];
            for (const state of [Clutter.KeyState.PRESSED, Clutter.KeyState.RELEASED])
                this._keyboard.notify_keyval(GLib.get_monotonic_time(), key, state);
        } else if (action.startsWith('fixture:')) {
            // No playback scenario has these grid states. Use a separate synthetic
            // stream, then request the screenshot in a subsequent probe cycle.
            const open = action === 'fixture:relay-open';
            const snapshot = new Stream().accept(new GLib.Variant('((sxsxssssa{s(sxd)}(sxb)))', [[
                '1', 0, 'SIM:panel-fixture', 0, 'online',
                open ? 'disconnected, cause unknown' : 'unknown', '', '',
                {LoadW: ['valid', 0, 724], BatteryPercent: ['valid', 0, 80]},
                open ? ['valid', 0, false] : ['unavailable', -1, false],
            ]]));
            Main.extensionManager.lookup(uuid).stateObj._monitor._emit({state: 'snapshot', snapshot});
        } else {
            // A new icon name can precede its texture by a paint cycle.
            for (let i = 0; i < 2; i++) {
                await new Promise(resolve => {
                    const id = global.stage.connect('after-paint', () => {
                        global.stage.disconnect(id);
                        resolve();
                    });
                    global.stage.queue_redraw();
                });
            }
            const checkLabels = actor => {
                if (!actor.visible)
                    return;
                if (actor.clutter_text?.get_layout().is_ellipsized())
                    console.error(`Deye truncated panel label: ${action}: ${actor.text}`);
                for (const child of actor.get_children())
                    checkLabels(child);
            };
            if (button)
                checkLabels(button);
            const file = Gio.File.new_for_path(`/out/${action}.png`);
            const stream = file.replace(null, false, Gio.FileCreateFlags.NONE, null);
            await new Shell.Screenshot().screenshot(false, stream);
            stream.close(null);
            console.log('Deye review', action, button?.accessible_name, button?.menu.isOpen);
        }
        GLib.file_set_contents('/tmp/done', action);
    }

    disable() {
        GLib.Source.remove(this._timer);
        this._keyboard = null;
    }
}
