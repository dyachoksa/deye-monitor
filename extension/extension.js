import Clutter from 'gi://Clutter';
import Pango from 'gi://Pango';
import St from 'gi://St';

import {Extension, gettext as _} from 'resource:///org/gnome/shell/extensions/extension.js';
import * as Main from 'resource:///org/gnome/shell/ui/main.js';
import * as PanelMenu from 'resource:///org/gnome/shell/ui/panelMenu.js';
import * as PopupMenu from 'resource:///org/gnome/shell/ui/popupMenu.js';

import {Monitor} from './monitor.js';
import {Presenter} from './presentation.js';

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

function buildMenu(menu) {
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
    }
    function group(title) {
        content.add_child(label(title, 'deye-group'));
    }
    row('source', _('Source'), true);
    row('status', _('Telemetry'));
    row('gridText', _('Grid'), true);
    row('LoadW', _('Total load'), true);
    row('BatteryPercent', _('Battery charge'), true);
    row('SolarW', _('Solar generation'));
    group(_('Load by phase'));
    row('PhaseLoadW1', _('L1'));
    row('PhaseLoadW2', _('L2'));
    row('PhaseLoadW3', _('L3'));
    group(_('Grid'));
    row('GridImportW', _('Import'));
    row('GridExportW', _('Export'));
    row('RelayClosed', _('Relay'));
    row('GridV1', _('L1 input'));
    row('GridV2', _('L2 input'));
    row('GridV3', _('L3 input'));
    row('GridHz', _('Frequency'));
    group(_('Battery'));
    row('BatteryV', _('Voltage'));
    row('BatteryA', _('Current (+ discharge)'));
    row('ChargeW', _('Charging'));
    row('DischargeW', _('Discharging'));
    group(_('Snapshot'));
    row('time', _('Evaluation time'));
    row('sequence', _('Sequence'));

    return view => {
        content.visible = view.state === 'snapshot';
        message.visible = !content.visible;
        message.text = view.message ?? '';
        if (content.visible) {
            for (const [key, actor] of Object.entries(rows))
                actor.text = view.fields[key]?.text ?? view[key];
        }
    };
}

export default class DeyeMonitor extends Extension {
    enable() {
        try {
            const button = new PanelMenu.Button(0.5, _('Deye Monitor'));
            this._button = button;
            const box = new St.BoxLayout({style_class: 'panel-status-indicators-box'});
            button.add_child(box);
            const icon = new St.Icon({style_class: 'system-status-icon',
                fallback_icon_name: 'dialog-question-symbolic'});
            const sim = new St.Label({text: _('SIM'), y_align: Clutter.ActorAlign.CENTER});
            const load = new St.Label({y_align: Clutter.ActorAlign.CENTER});
            const badge = new St.Label({y_align: Clutter.ActorAlign.CENTER});
            for (const child of [icon, sim, load, badge])
                box.add_child(child);
            const update = buildMenu(button.menu);
            const presenter = new Presenter(_);
            this._monitor = new Monitor(event => {
                const view = presenter.view(event);
                icon.icon_name = view.icon;
                sim.visible = view.sim;
                load.text = view.panel;
                badge.text = view.badge ?? '';
                badge.visible = Boolean(view.badge);
                button.accessible_name = view.accessible;
                update(view);
            });
            Main.panel.addToStatusArea(this.uuid, button, 0, 'right');
            this._monitor.start();
        } catch (error) {
            this.disable();
            throw error;
        }
    }

    disable() {
        this._monitor?.stop();
        this._monitor = null;
        this._button?.destroy();
        this._button = null;
    }
}
