import Adw from 'gi://Adw';
import Gio from 'gi://Gio';
import GObject from 'gi://GObject';
import Gtk from 'gi://Gtk';

import {ExtensionPreferences} from 'resource:///org/gnome/Shell/Extensions/js/extensions/prefs.js';

export default class Preferences extends ExtensionPreferences {
    async fillPreferencesWindow(window) {
        const _ = this.gettext.bind(this);
        const settings = this.getSettings();
        const page = new Adw.PreferencesPage();
        window.add(page);
        const rows = window._rows = {};
        function group(title, description) {
            const section = new Adw.PreferencesGroup({title, description});
            page.add(section);
            return section;
        }
        function add(section, key, row, parent = null) {
            rows[key] = row;
            section.add(row);
            settings.bind(key, row, row instanceof Adw.SpinRow ? 'value' : 'active',
                Gio.SettingsBindFlags.NO_SENSITIVITY);
            if (parent)
                parent.bind_property('active', row, 'sensitive', GObject.BindingFlags.SYNC_CREATE);
            return row;
        }
        const panel = group(_('Top Bar'), _('Show battery charge to use arrows and the low battery indicator.'));
        const battery = add(panel, 'show-battery', new Adw.SwitchRow({title: _('Show battery charge')}));
        add(panel, 'show-direction', new Adw.SwitchRow({title: _('Show charging and discharging arrows')}), battery);
        const threshold = Adw.SpinRow.new_with_range(0, 100, 1);
        threshold.title = _('Low battery threshold (%)');
        threshold.subtitle = _('Show a warning at or below this charge unless charging.');
        add(panel, 'low-battery-threshold', threshold, battery);

        const alerts = group(_('Notifications'), _('Enable notifications to choose which confirmed changes to report.'));
        const enabled = add(alerts, 'notifications', new Adw.SwitchRow({title: _('Enable grid notifications')}));
        add(alerts, 'notify-outage', new Adw.SwitchRow({title: _('Grid unavailable')}), enabled);
        add(alerts, 'notify-voltage', new Adw.SwitchRow({title: _('Voltage present, disconnected')}), enabled);
        add(alerts, 'notify-reconnected', new Adw.SwitchRow({title: _('Grid reconnected')}), enabled);
        add(alerts, 'notify-simulation', new Adw.SwitchRow({title: _('Allow SIM notifications'),
            subtitle: _('Include simulated changes, marked SIM.')}), enabled);

        const reset = window._reset = new Gtk.Button({label: _('Reset to Defaults'), halign: Gtk.Align.CENTER});
        reset.connect('clicked', () => {
            for (const key of Object.keys(rows))
                settings.reset(key);
        });
        const actions = new Adw.PreferencesGroup();
        actions.add(reset);
        page.add(actions);
    }
}
