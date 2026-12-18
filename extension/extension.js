import Clutter from 'gi://Clutter';
import Gio from 'gi://Gio';
import Pango from 'gi://Pango';
import St from 'gi://St';

import {Extension, gettext as _} from 'resource:///org/gnome/shell/extensions/extension.js';
import * as Main from 'resource:///org/gnome/shell/ui/main.js';
import * as MessageTray from 'resource:///org/gnome/shell/ui/messageTray.js';
import * as PanelMenu from 'resource:///org/gnome/shell/ui/panelMenu.js';
import * as PopupMenu from 'resource:///org/gnome/shell/ui/popupMenu.js';

import {Monitor} from './monitor.js';
import {Controller} from './controller.js';

function label(text, style = '') {
    const actor = new St.Label({text, style_class: style});
    actor.clutter_text.set({line_wrap: true, line_wrap_mode: Pango.WrapMode.WORD_CHAR,
        ellipsize: Pango.EllipsizeMode.NONE});
    return actor;
}

function scrollKey(controller, adjustment) {
    const [, key] = controller.get_key();
    const {upper, page_size: page, value} = adjustment;
    switch (key) {
    case Clutter.KEY_Home: adjustment.value = 0; break;
    case Clutter.KEY_End: adjustment.value = upper; break;
    case Clutter.KEY_Up: adjustment.value = value - page / 6; break;
    case Clutter.KEY_Down: adjustment.value = value + page / 6; break;
    case Clutter.KEY_Page_Up: adjustment.value = value - page * 0.9; break;
    case Clutter.KEY_Page_Down: adjustment.value = value + page * 0.9; break;
    default: return Clutter.EVENT_PROPAGATE;
    }
    return Clutter.EVENT_STOP;
}

function buildMenu(menu, settings) {
    const item = new PopupMenu.PopupBaseMenuItem({reactive: false, can_focus: false});
    // Non-reactive popup-menu-item styling dims everything as a disabled action.
    item.style_class = 'deye-information';
    menu.addMenuItem(item);
    const box = new St.BoxLayout({orientation: Clutter.Orientation.VERTICAL,
        style_class: 'deye-readings'});
    const scroll = new St.ScrollView({child: box, x_expand: true, can_focus: true,
        hscrollbar_policy: St.PolicyType.NEVER, vscrollbar_policy: St.PolicyType.AUTOMATIC});
    item.add_child(scroll);
    const keys = new Clutter.KeyController();
    keys.connect('key-press', controller => scrollKey(controller, scroll.vadjustment));
    menu.actor.add_action(keys);

    const message = label('');
    box.add_child(message);
    const content = new St.BoxLayout({orientation: Clutter.Orientation.VERTICAL,
        style_class: 'deye-details'});
    box.add_child(content);
    const rows = {};
    function row(key, title, emphasis = false) {
        const line = new St.BoxLayout({style_class: 'deye-row'});
        const caption = label(title);
        caption.x_expand = true;
        const value = label('', emphasis ? 'deye-emphasis' : '');
        value.x_align = Clutter.ActorAlign.END;
        line.add_child(caption);
        line.add_child(value);
        content.add_child(line);
        rows[key] = value;
        return line;
    }
    function group(title) {
        content.add_child(label(title, 'deye-group'));
    }
    row('source', _('Source'), true);
    row('status', _('Telemetry'));
    row('gridText', _('Grid'), true);
    row('LoadW', _('Total load'), true);
    row('BatteryPercent', _('Battery charge'), true);
    settings.bind('show-solar-generation', row('SolarW', _('Solar generation')), 'visible', Gio.SettingsBindFlags.GET);
    group(_('Load by phase'));
    row('PhaseLoadW1', _('L1'));
    row('PhaseLoadW2', _('L2'));
    row('PhaseLoadW3', _('L3'));
    group(_('Grid'));
    row('GridImportW', _('Import'));
    settings.bind('show-grid-export', row('GridExportW', _('Export')), 'visible', Gio.SettingsBindFlags.GET);
    row('RelayClosed', _('Relay'));
    row('GridV1', _('L1 input'));
    row('GridV2', _('L2 input'));
    row('GridV3', _('L3 input'));
    row('GridHz', _('Frequency'));
    group(_('Battery'));
    row('BatteryV', _('Voltage'));
    row('BatteryA', _('Current (+ discharge)'));
    const temperature = row('BatteryTemperatureC', _('Temperature'));
    row('ChargeW', _('Charging'));
    row('DischargeW', _('Discharging'));
    row('time', _('Last updated at')).add_style_class_name('deye-updated');

    return view => {
        content.visible = view.state === 'snapshot';
        message.visible = !content.visible;
        message.text = view.message ?? '';
        if (content.visible) {
            temperature.visible = Boolean(view.fields.BatteryTemperatureC);
            for (const [key, actor] of Object.entries(rows))
                actor.text = view.fields[key]?.text ?? view[key] ?? '';
        }
    };
}

function buildPanel(button, directory) {
    const center = Clutter.ActorAlign.CENTER;
    const icons = new Map();
    function symbol(name) {
        if (!icons.has(name)) {
            const file = directory.get_child(`deye-${name}-symbolic.svg`);
            icons.set(name, new Gio.FileIcon({file}));
        }
        return icons.get(name);
    }
    const box = new St.BoxLayout({style_class: 'deye-panel'});
    button.add_child(box);
    const sim = new St.Label({text: _('SIM'), style_class: 'deye-sim', y_align: center});
    const state = new St.Icon({fallback_icon_name: 'dialog-question-symbolic', y_align: center});
    const fitPanel = () => {
        const narrow = Main.layoutManager.primaryMonitor?.width <= 1100;
        box.style_class = narrow ? 'deye-panel deye-compact' : 'deye-panel';
    };
    Main.layoutManager.connectObject('monitors-changed', fitPanel, button);
    fitPanel();
    box.connect('style-changed', () => {
        // The panel can change foreground independently of the desktop preference.
        const {red, green, blue} = box.get_theme_node().get_foreground_color();
        if (0.2126 * red + 0.7152 * green + 0.0722 * blue < 128)
            state.add_style_pseudo_class('light-panel');
        else
            state.remove_style_pseudo_class('light-panel');
    });
    const power = new St.BoxLayout({style_class: 'deye-measure'});
    const load = new St.Label({y_align: center});
    power.add_child(new St.Icon({gicon: symbol('load'), style_class: 'deye-symbol', y_align: center}));
    power.add_child(load);
    const storage = new St.BoxLayout({style_class: 'deye-measure'});
    const marker = new St.Icon({style_class: 'deye-marker', y_align: center});
    const battery = new St.DrawingArea({name: 'deye-battery', style_class: 'deye-battery', y_align: center});
    const percent = new St.Label({y_align: center});
    for (const child of [marker, battery, percent])
        storage.add_child(child);
    for (const child of [sim, state, power, storage])
        box.add_child(child);

    let soc = null;
    battery.connect('repaint', area => {
        const cr = area.get_context();
        const [width, height] = area.get_surface_size();
        const color = area.get_theme_node().get_foreground_color();
        cr.scale(width / 22, height / 14);
        cr.setSourceRGBA(color.red / 255, color.green / 255, color.blue / 255, color.alpha / 255);
        cr.setLineWidth(1.8);
        cr.arc(16.8, 2.2, 1.2, -Math.PI / 2, 0);
        cr.arc(16.8, 11.8, 1.2, 0, Math.PI / 2);
        cr.arc(2.2, 11.8, 1.2, Math.PI / 2, Math.PI);
        cr.arc(2.2, 2.2, 1.2, Math.PI, Math.PI * 1.5);
        cr.closePath();
        cr.stroke();
        cr.rectangle(20, 4.5, 2, 5);
        if (soc > 0)
            cr.rectangle(3.2, 3.2, 12.6 * soc / 100, 7.6);
        cr.fill();
        cr.$dispose();
    });
    return view => {
        sim.visible = view.sim;
        storage.visible = view.showBattery;
        state.style_class = `deye-symbol deye-${view.icon}`;
        state.gicon = symbol(view.icon);
        load.text = view.panel;
        // Reserve the marker slot so charging changes don't shift the grid icon.
        marker.gicon = view.marker ? symbol(view.marker) : null;
        if (soc !== view.soc) {
            soc = view.soc;
            battery.queue_repaint();
        }
        percent.text = view.percent;
        button.accessible_name = view.accessible;
    };
}

export default class DeyeMonitor extends Extension {
    enable() {
        try {
            const button = new PanelMenu.Button(0.5, _('Deye Monitor'));
            this._button = button;
            const panel = buildPanel(button, this.dir.get_child('icons'));
            const settings = this.getSettings();
            const menu = buildMenu(button.menu, settings);
            this._controller = new Controller(settings, view => {
                panel(view);
                menu(view);
            }, alert => this._notify(alert), _);
            this._monitor = new Monitor(event => this._controller.accept(event));
            Main.panel.addToStatusArea(this.uuid, button, 0, 'right');
            this._monitor.start();
        } catch (error) {
            this.disable();
            throw error;
        }
    }

    _notify({title, body}) {
        if (!this._source) {
            const source = new MessageTray.Source({title: _('Deye Monitor'), iconName: 'battery-symbolic'});
            source.connect('destroy', () => {
                this._source = null;
            });
            Main.messageTray.add(source);
            this._source = source;
        }
        this._source.addNotification(new MessageTray.Notification({
            source: this._source, title, body, urgency: MessageTray.Urgency.NORMAL,
        }));
    }

    disable() {
        this._monitor?.stop();
        this._monitor = null;
        this._controller?.destroy();
        this._controller = null;
        this._source?.destroy();
        this._button?.destroy();
        this._button = null;
    }
}
