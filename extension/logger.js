// Preferences only. The panel never reads the address or opens a logger connection.
import Gio from 'gi://Gio';
import GLib from 'gi://GLib';

export function validLogger(text) {
    const ip = Gio.InetAddress.new_from_string(text);
    return ip?.get_family() === Gio.SocketFamily.IPV4 && ip.get_is_site_local() && ip.to_string() === text;
}

function inspect(file, directory) {
    let info;
    try {
        info = file.query_info('standard::type,standard::size,unix::uid,unix::mode,unix::nlink',
            Gio.FileQueryInfoFlags.NOFOLLOW_SYMLINKS, null);
    } catch (e) {
        if (e.matches(Gio.IOErrorEnum, Gio.IOErrorEnum.NOT_FOUND))
            return false;
        throw e;
    }
    const mode = info.get_attribute_uint32('unix::mode') & 0o777;
    const type = info.get_file_type();
    if (info.get_attribute_uint32('unix::uid') !== Gio.Credentials.new().get_unix_user() ||
        (directory ? type !== Gio.FileType.DIRECTORY || (mode & 0o022) !== 0 :
            type !== Gio.FileType.REGULAR || mode !== 0o600 || info.get_size() > 16 ||
            info.get_attribute_uint32('unix::nlink') !== 1))
        throw new Error('Unsafe logger preference');
    return true;
}

export class LoggerPreference {
    constructor() {
        const root = GLib.get_user_config_dir();
        if (!GLib.path_is_absolute(root))
            throw new Error('Expected absolute configuration root');
        this.dir = Gio.File.new_for_path(root).get_child('deye-monitor');
        this.file = this.dir.get_child('logger.ipv4');
        this.value = this._read();
    }

    _read() {
        if (!inspect(this.dir, true) || !inspect(this.file, false))
            return '';
        const [, bytes] = this.file.load_contents(null);
        const text = new TextDecoder().decode(bytes).replace(/\n$/, '');
        if (!validLogger(text))
            throw new Error('Invalid saved logger address');
        return text;
    }

    save(text) {
        if ((text && !validLogger(text)) || this._read() !== this.value)
            throw new Error('Invalid or changed logger preference');
        if (text === this.value)
            return;
        if (text) {
            if (GLib.mkdir_with_parents(this.dir.get_path(), 0o700) !== 0 || !inspect(this.dir, true))
                throw new Error('Cannot create logger configuration directory');
            this.file.replace_contents(new TextEncoder().encode(`${text}\n`), null, false,
                Gio.FileCreateFlags.PRIVATE | Gio.FileCreateFlags.REPLACE_DESTINATION, null);
        } else {
            this.file.delete(null);
        }
        this.value = text;
    }
}
