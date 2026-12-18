// Import is positive-only. Frequency first appears on the exchange poll.
const liveReadings = new Set(['LoadW', 'PhaseLoadW1', 'PhaseLoadW2', 'PhaseLoadW3',
    'BatteryPercent', 'BatteryTemperatureC', 'BatteryV', 'BatteryA', 'ChargeW', 'DischargeW',
        'GridV1', 'GridV2', 'GridV3']);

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
        this._kw = numbers({minimumFractionDigits: 2, maximumFractionDigits: 2});
        this._small = numbers({maximumSignificantDigits: 2, notation: 'scientific'});
        this._clock = new Intl.DateTimeFormat(locale, {timeStyle: 'medium'});
        this._units = {W: _('W'), kW: _('kW'), V: _('V'), Hz: _('Hz'), A: _('A'), '°C': '°C'};
        this._grids = new Map([
            ['connected', [_('Connected'), 'grid-connected']],
            ['grid unavailable', [_('Grid unavailable'), 'grid-unavailable']],
            ['voltage present, disconnected', [_('Voltage present, disconnected'), 'grid-waiting']],
            ['disconnected, cause unknown', [_('Disconnected, cause unknown'), 'relay-open']],
            ['unknown', [_('Connection unknown'), 'grid-unknown']],
        ]);
        this._status = {
            connecting: _('Connecting…'),
            absent: _('Monitoring service unavailable. Start deye-monitord in this session.'),
            bus: _('Session bus unavailable. Check your login session. Retrying…'),
            retry: _('Cannot read the monitoring service. Retrying…'),
            incompatible: _('Incompatible readings. Check the deye-monitord version.'),
        };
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

    _field(field) {
        const _ = this._;
        const {value, unit, quality} = field;
        const current = quality === 'valid' ? value : null;
        let text;
        if (quality === 'stale')
            text = _('Expired');
        else if (quality === 'invalid')
            text = _('Rejected');
        else if (current === null)
            text = '—';
        else
            text = this._value(current, unit, unit === 'A' ? this._amps : this._number);
        return {...field, current, text};
    }

    _battery(fields, threshold, direction) {
        const _ = this._;
        const soc = fields.BatteryPercent.current;
        const charge = fields.ChargeW.current;
        const discharge = fields.DischargeW.current;
        let marker = null;
        let batteryState = '';
        if (soc !== null) {
            if (charge > 0 && discharge === 0) {
                if (direction) {
                    marker = 'charging';
                    batteryState = _('Battery charging');
                }
            } else if (soc <= threshold) {
                marker = 'low';
                batteryState = _('Low battery');
            } else if (direction && discharge > 0 && charge === 0) {
                marker = 'discharging';
                batteryState = _('Battery discharging');
            }
        }
        return {soc, marker, batteryState, percent: soc === null ? '—' : this._value(soc, '%')};
    }

    view({state, snapshot, owner}, threshold = 15, showBattery = true, direction = true) {
        const _ = this._;
        if (state !== 'snapshot') {
            const message = this._status[state];
            const icon = state === 'connecting' ? 'initializing' : 'service-unavailable';
            return {state, message, icon, showBattery, panel: '—', accessible: message, sim: false, load: null,
                soc: null, percent: '—', marker: null};
        }
        const {source, sequence, evaluated, published, health, grid} = snapshot;
        const sim = source.startsWith('SIM:');
        const fields = {};
        let partial = false;
        let latest = null;
        for (const [key, field] of Object.entries(snapshot.fields)) {
            fields[key] = this._field(field);
            if (field.value !== null && (latest === null || field.observed > latest))
                latest = field.observed;
            // A wall-clock observation can predate evaluation within the same poll.
            if (source === 'LIVE:SG05LP3')
                partial ||= field.quality === 'stale' || ((key === 'GridHz' || key === 'RelayClosed') && field.quality === 'invalid') ||
                                    (liveReadings.has(key) && field.quality !== 'valid');
            else
                partial ||= field.quality !== 'valid' || (sim && field.age > 0);
        }
        let [gridText, icon] = this._grids.get(grid) ?? this._grids.get('unknown');
        if (!health)
            icon = 'initializing';
        else if (health === 'communication lost')
            icon = 'logger-offline';
        else if (snapshot.missingPhases.length) {
            icon = 'phase-loss';
            gridText = format(_('Phase loss: {phases}'), {phases: snapshot.missingPhases.join(', ')});
        }
        const load = fields.LoadW.current;
        const panel = this.power(load);
        const warning = health === 'communication lost' ? 'lost' :
            health && partial ? 'partial' : null;
        const battery = this._battery(fields, threshold, direction);
        const status = !health ? _('Waiting for data') : warning === 'lost' ? _('Communication lost') :
            partial ? _('Online, partial data') : _('Online');
        // SIM observation times are virtual offsets, not Unix timestamps.
        const updated = latest !== null && sim ? published : latest;
        const time = updated === null || updated > 8640000000000000 ? '—' : this._clock.format(updated);
        const description = format(showBattery ?
            _('Deye Monitor, {source}, {status}, {grid}, load {load}, battery {battery}') :
            _('Deye Monitor, {source}, {status}, {grid}, load {load}'),
            {source, status, grid: gridText, load: fields.LoadW.text, battery: fields.BatteryPercent.text});
        const accessible = showBattery && battery.batteryState ? format(_('{description}, {batteryState}'),
            {description, batteryState: battery.batteryState}) : description;
        return {state, owner, source, sequence, evaluated, published, health, grid, fields,
            sim, icon, gridText, load, panel, warning, status, time, accessible, showBattery, ...battery};
    }
}
