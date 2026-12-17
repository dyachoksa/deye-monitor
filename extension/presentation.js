// Named placeholders let translations move units, ages and entire clauses.
function format(pattern, values) {
    return pattern.replace(/\{(\w+)\}/g, (_, key) => values[key]);
}

export class Presenter {
    constructor(_, locale) {
        this._ = _;
        const numbers = options => new Intl.NumberFormat(locale, options);
        this._number = numbers({maximumFractionDigits: 3});
        this._amps = numbers({maximumFractionDigits: 3, signDisplay: 'exceptZero'});
        this._watts = numbers({maximumFractionDigits: 0});
        this._kw = numbers({minimumFractionDigits: 1, maximumFractionDigits: 1});
        this._small = numbers({maximumSignificantDigits: 2, notation: 'scientific'});
        this._units = {W: _('W'), kW: _('kW'), V: _('V'), Hz: _('Hz'), A: _('A')};
        this._grids = new Map([
            ['connected', [_('Connected'), 'ac-adapter-symbolic']],
            ['grid unavailable', [_('Grid unavailable'), 'action-unavailable-symbolic']],
            ['voltage present, disconnected', [_('Voltage present, disconnected'), 'thunderbolt-symbolic']],
            ['disconnected, cause unknown', [_('Disconnected, cause unknown'), 'media-playback-stop-symbolic']],
            ['unknown', [_('Connection unknown'), 'dialog-question-symbolic']],
        ]);
        this._status = {
            connecting: [_('Connecting…'), 'content-loading-symbolic'],
            absent: [_('Monitoring service unavailable. Start deye-monitord in this session.'), 'network-offline-symbolic'],
            bus: [_('Session bus unavailable. Check your login session. Retrying…'), 'network-error-symbolic'],
            retry: [_('Cannot read the monitoring service. Retrying…'), 'dialog-warning-symbolic'],
            incompatible: [_('Incompatible readings. Check the deye-monitord version.'), 'dialog-error-symbolic'],
        };
    }

    _seconds(ms) {
        const _ = this._;
        return format(_('{number} s'), {number: this._number.format(ms / 1000)});
    }

    _value(value, unit, formatter = this._number) {
        const _ = this._;
        if (unit === 'bool')
            return value ? _('Closed') : _('Open');
        if (value !== 0 && Math.abs(value) < 0.001)
            formatter = this._small;
        const number = formatter.format(value === 0 ? 0 : value);
        return unit === '%' ? format(_('{number}%'), {number}) :
            format(_('{number} {unit}'), {number, unit: this._units[unit]});
    }

    power(watts) {
        if (watts === null)
            return '—';
        if (watts >= 1000)
            return this._value(watts / 1000, 'kW', this._kw);
        return this._value(watts, 'W', watts < 1 ? this._number : this._watts);
    }

    _field(field, sim) {
        const _ = this._;
        const {value, unit, quality, age} = field;
        const current = quality === 'valid' ? value : null;
        let text;
        if (quality === 'stale')
            text = _('Expired');
        else if (quality === 'invalid')
            text = _('Rejected');
        else if (current === null)
            text = '—';
        else {
            text = this._value(current, unit, unit === 'A' ? this._amps : this._number);
            if (age > 0)
                text = format(sim ? _('{value} · retained {age}') : _('{value} · age {age}'),
                                    {value: text, age: this._seconds(age)});
        }
        return {...field, current, text};
    }

    view({state, snapshot, owner}) {
        const _ = this._;
        if (state !== 'snapshot') {
            const [message, icon] = this._status[state];
            return {state, message, icon, panel: '—', accessible: message, sim: false, load: null};
        }
        const {source, sequence, evaluated, published, health, grid} = snapshot;
        const sim = source.startsWith('SIM:');
        const fields = {};
        let partial = false;
        for (const [key, field] of Object.entries(snapshot.fields)) {
            fields[key] = this._field(field, sim);
            // A wall-clock observation can predate evaluation within the same poll.
            partial ||= field.quality !== 'valid' || (sim && field.age > 0);
        }
        const [gridText, icon] = this._grids.get(grid) ?? this._grids.get('unknown');
        const load = fields.LoadW.current;
        const panel = this.power(load);
        const warning = health === 'communication lost' ? 'lost' :
            health && partial ? 'partial' : null;
        const badge = warning === 'lost' ? _('Link lost') : warning === 'partial' ? _('Partial') : '';
        const status = !health ? _('Waiting for data') : warning === 'lost' ? _('Communication lost') :
            partial ? _('Online, partial data') : _('Online');
        const time = evaluated === null ? '—' : sim ? this._seconds(evaluated) : this._number.format(evaluated);
        const accessible = format(_('Deye Monitor, {source}, {status}, {grid}, load {load}, battery {battery}'),
            {source, status, grid: gridText, load: fields.LoadW.text, battery: fields.BatteryPercent.text});
        return {state, owner, source, sequence, evaluated, published, health, grid, fields,
            sim, icon, gridText, load, panel, warning, badge, status, time, accessible};
    }
}
