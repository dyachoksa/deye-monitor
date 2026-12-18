import Adw from 'gi://Adw';
import Gio from 'gi://Gio';
import GObject from 'gi://GObject';
import Gtk from 'gi://Gtk';

import {ExtensionPreferences} from 'resource:///org/gnome/Shell/Extensions/js/extensions/prefs.js';

import {LoggerPreference, validLogger} from './logger.js';

function loggerRow(section, _) {
    const row = new Adw.EntryRow({title: _('Logger IPv4 address'), input_purpose: Gtk.InputPurpose.NUMBER});
    const save = new Gtk.Button({label: _('Save'), valign: Gtk.Align.CENTER, sensitive: false});
    row.add_suffix(save);
    section.add(row);
    let preference;
    try {
        preference = new LoggerPreference();
        row.text = preference.value;
    } catch {
        row.sensitive = false;
        section.description = _('Cannot read logger.ipv4. Check the file and its permissions.');
        return row;
    }
    const hint = section.description;
    row.connect('changed', () => {
        const invalid = row.text !== '' && !validLogger(row.text);
        save.sensitive = !invalid && row.text !== preference.value;
        if (invalid) {
            row.add_css_class('error');
            section.description = _('Enter a private IPv4 address without a port.');
        } else {
            row.remove_css_class('error');
            section.description = hint;
        }
    });
    function apply() {
        if (!save.sensitive)
            return;
        try {
            preference.save(row.text);
            save.sensitive = false;
            section.description = row.text ? _('Saved for the next live start.') :
                _('Cleared. The next live start will use the environment variable.');
        } catch {
            section.description = _('Could not save. Check permissions and reopen Preferences.');
        }
    }
    row.connect('entry-activated', apply);
    save.connect('clicked', apply);
    return row;
}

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
        window._logger = loggerRow(group(_('Live Monitoring'),
            _('Used at the next live start. Leave blank to use DEYE_LOGGER_IPV4.')), _);

        const panel = group(_('Top Bar'), _('Show battery charge to use arrows and the low battery indicator.'));
        const battery = add(panel, 'show-battery', new Adw.SwitchRow({title: _('Show battery charge')}));
        add(panel, 'show-direction', new Adw.SwitchRow({title: _('Show charging and discharging arrows')}), battery);
        const threshold = Adw.SpinRow.new_with_range(0, 100, 1);
        threshold.title = _('Low battery threshold (%)');
        threshold.subtitle = _('Show a warning at or below this charge unless charging.');
        add(panel, 'low-battery-threshold', threshold, battery);

        const menu = group(_('Menu'), _('Choose which additional readings to display.'));
        add(menu, 'show-solar-generation', new Adw.SwitchRow({title: _('Show solar generation')}));
        add(menu, 'show-grid-export', new Adw.SwitchRow({title: _('Show grid export')}));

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
