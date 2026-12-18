// Run only as a synchronous guest of review.sh, before starting the daemon.
import Gio from 'gi://Gio';
import GLib from 'gi://GLib';

if (GLib.getenv('DEYE_ISOLATED_REVIEW') !== '1' || GLib.getenv('HOME') !== '/tmp/home' ||
    GLib.getenv('GSETTINGS_BACKEND') !== 'keyfile' || GLib.getenv('GDK_BACKEND') !== 'wayland' ||
    GLib.getenv('XDG_RUNTIME_DIR') !== '/tmp/runtime' || !GLib.getenv('WAYLAND_DISPLAY') ||
    !GLib.getenv('DBUS_SESSION_BUS_ADDRESS')?.startsWith('unix:path=/tmp/runtime/bus'))
    throw new Error('Use tests/shell/review.sh with its private bus and compositor');

const [uuid, phase, appearance] = ARGV;
const path = `${GLib.get_home_dir()}/.local/share/gnome-shell/extensions/${uuid}`;
const dir = Gio.File.new_for_path(path);
const metadata = JSON.parse(new TextDecoder().decode(dir.get_child('metadata.json').load_contents(null)[1]));
// Match the installed Extensions host's private Shew typelib and library setup.
imports.package.init({name: 'gnome-shell', prefix: '/usr', libdir: '/usr/lib'});
Gio.resources_register(Gio.Resource.load(GLib.getenv('prefs_resource')));
const {default: Gtk} = await import('gi://Gtk?version=4.0');
const {default: Adw} = await import('gi://Adw?version=1');
Adw.init();
// The private bus has no desktop portal to convey appearance preferences.
const style = Adw.StyleManager.get_default();
style.color_scheme = appearance === 'dark' ? Adw.ColorScheme.FORCE_DARK : Adw.ColorScheme.FORCE_LIGHT;
if (style.high_contrast !== (appearance === 'contrast'))
    throw new Error('Unexpected GTK contrast mode');
const scale = appearance === 'light' ? 1.4 : appearance === 'contrast' ? 1.25 : 1;
Gtk.Settings.get_default().gtk_xft_dpi = Math.round(96 * 1024 * scale);
const {ExtensionPreferences} = await import('resource:///org/gnome/Shell/Extensions/js/extensions/prefs.js');
const {default: Preferences} = await import(dir.get_child('prefs.js').get_uri());
const prefs = new Preferences({...metadata, dir, path});
if (!(prefs instanceof ExtensionPreferences))
    throw new Error('prefs.js must export an ExtensionPreferences subclass');
const settings = prefs.getSettings();
const defaults = {
    'show-battery': true,
    'show-solar-generation': false,
    'show-grid-export': false,
    'show-direction': true,
    'low-battery-threshold': 15,
    notifications: false,
    'notify-outage': true,
    'notify-voltage': true,
    'notify-reconnected': true,
    'notify-simulation': false,
};
const edited = {
    'show-battery': false,
    'show-solar-generation': true,
    'show-grid-export': true,
    'show-direction': false,
    'low-battery-threshold': 65,
    notifications: true,
    'notify-outage': false,
    'notify-voltage': false,
    'notify-reconnected': false,
    'notify-simulation': true,
};
for (const key of Object.keys(defaults)) {
    if (!settings.settings_schema.has_key(key))
        throw new Error(`Missing ${key}; rebuild extension schemas`);
}
const window = new Adw.PreferencesWindow({title: metadata.name});
await prefs.fillPreferencesWindow(window);
if (!window.get_visible_page() || !(window._reset instanceof Gtk.Button))
    throw new Error('Expected preferences page and window._reset Gtk.Button');
const rows = window._rows;
const logger = window._logger;
const addressFile = Gio.File.new_for_path(`${GLib.get_user_config_dir()}/deye-monitor/logger.ipv4`);
const testAddress = '172.16.0.1';
if (!(logger instanceof Adw.EntryRow) || !logger.sensitive)
    throw new Error('Missing logger preference');
if (appearance === 'contrast')
    window.set_default_size(420, 560);
window.present();

function delay(ms) {
    return new Promise(resolve => GLib.timeout_add_once(GLib.PRIORITY_DEFAULT, ms, resolve));
}

// Reuse the Shell probe's atomic request protocol; no other caller runs in this phase.
async function probe(action) {
    GLib.unlink('/tmp/done');
    Gio.File.new_for_path('/tmp/request').replace_contents(new TextEncoder().encode(action),
        null, false, Gio.FileCreateFlags.NONE, null);
    for (let i = 0; i < 100; i++) {
        await delay(40);
        if (GLib.file_test('/tmp/done', GLib.FileTest.EXISTS))
            return;
    }
    throw new Error(`Preferences probe timeout: ${action}`);
}

function check(label, expected, reset = false) {
    for (const [key, value] of Object.entries(expected)) {
        const row = rows?.[key];
        if (!(row instanceof Gtk.Widget) || row.get_root() !== window)
            throw new Error(`Missing preferences row: ${key}`);
        const actual = typeof value === 'boolean' ? row.active : row.value;
        const stored = settings.get_value(key).deepUnpack();
        if (actual !== value || stored !== value)
            throw new Error(`${label}: ${key} expected ${value}, row=${actual}, settings=${stored}`);
        const sensitive = key.startsWith('notify-') ? expected.notifications :
            ['show-direction', 'low-battery-threshold'].includes(key) ? expected['show-battery'] : true;
        if (row.is_sensitive() !== sensitive)
            throw new Error(`${label}: ${key} expected sensitive=${sensitive}`);
        if (reset && settings.get_user_value(key) !== null)
            throw new Error(`${label}: ${key} still has a user override`);
    }
    console.log('Deye preferences', label, JSON.stringify(expected));
}

await delay(400);
await probe('activate-prefs');
for (let i = 0; i < 60 && !window.is_active; i++)
    await delay(50);
if (!window.is_active)
    throw new Error('Preferences window did not receive Wayland focus');
if (phase === 'edit') {
    check('defaults', defaults);
    await probe('prefs-defaults');
    if (logger.text || addressFile.query_exists(null))
        throw new Error('Unexpected initial logger preference');
    logger.text = '192.0.2.1';
    logger.emit('entry-activated');
    if (!logger.has_css_class('error') || addressFile.query_exists(null))
        throw new Error('Invalid logger address accepted');
    logger.text = testAddress;
    logger.emit('entry-activated');
    if (logger.has_css_class('error') || !addressFile.query_exists(null))
        throw new Error('Logger preference not saved');
    rows['show-direction'].active = false;
    rows['low-battery-threshold'].value = 65;
    rows['show-battery'].active = false;
    rows['show-solar-generation'].active = true;
    rows['show-grid-export'].active = true;
    rows['show-grid-export'].grab_focus();
    rows.notifications.active = true;
    for (const key of Object.keys(edited).filter(k => k.startsWith('notify-')))
        rows[key].active = edited[key];
    rows.notifications.active = false;
    check('muted choices retained', {...edited, notifications: false});
    rows.notifications.active = true;
    check('edited', edited);
    // Shell paint cycles alone can still capture the previous Wayland buffer.
    await new Promise(resolve => {
        let frames = 0;
        window.add_tick_callback(() => {
            if (++frames < 2)
                return GLib.SOURCE_CONTINUE;
            resolve();
            return GLib.SOURCE_REMOVE;
        });
    });
    await probe('prefs-edited');
} else {
    check('reopened', edited);
    if (logger.text !== testAddress)
        throw new Error('Logger preference did not persist');
    if (!window._reset.grab_focus())
        throw new Error('Cannot focus preferences reset button');
    await delay(300);
    await probe('prefs-reset-focus');
    await probe('key:space');
    await delay(300);
    check('reset', defaults, true);
    await probe('prefs-reset');
    if (!addressFile.query_exists(null))
        throw new Error('Display reset removed logger preference');
    logger.text = '';
    logger.emit('entry-activated');
    if (addressFile.query_exists(null))
        throw new Error('Logger preference not cleared');
}
Gio.Settings.sync();
window.destroy();
