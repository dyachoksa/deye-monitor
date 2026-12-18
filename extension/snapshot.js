const signature = '((sxsxssssa{s(sxd)}(sxb)))';

const units = {
    LoadW: 'W', PhaseLoadW1: 'W', PhaseLoadW2: 'W', PhaseLoadW3: 'W',
    GridImportW: 'W', GridExportW: 'W', GridV1: 'V', GridV2: 'V', GridV3: 'V',
    GridHz: 'Hz', RelayClosed: 'bool', BatteryPercent: '%', BatteryV: 'V',
    BatteryA: 'A', ChargeW: 'W', DischargeW: 'W', SolarW: 'W',
};

export function knownGrid(grid) {
    return ['connected', 'grid unavailable', 'voltage present, disconnected',
        'disconnected, cause unknown'].includes(grid);
}

function time(ms) {
    if (!Number.isSafeInteger(ms) || ms < -1)
        throw new Error('Invalid timestamp');
    return ms === -1 ? null : ms;
}

function reading([quality, ms, payload], unit, evaluated) {
    const observed = time(ms);
    const age = observed === null || evaluated === null ? null : evaluated - observed;
    if (!['valid', 'stale', 'unavailable', 'invalid'].includes(quality))
        quality = 'unavailable';
    let value = null;
    if (quality === 'valid' || quality === 'stale') {
        if (age === null || age < 0 || (unit !== 'bool' && !Number.isFinite(payload)))
            quality = 'invalid';
        else
            value = payload;
    }
    return {unit, quality, observed, age, value};
}

// One stream per owner, shared by the getter and signals. Check ordering before
// touching the rest of an obsolete reply. Neither clock is a publication ID.
export class Stream {
    last = 0n;

    accept(body) {
        if (body.get_type_string() !== signature)
            throw new Error('Expected one Monitor1 snapshot');
        const [[sequence, publishedMS, source, at, health, grid, from, to, values, relay]] = body.deepUnpack();
        if (!/^[1-9][0-9]{0,19}$/.test(sequence) || BigInt(sequence) > 0xffffffffffffffffn)
            throw new Error('Invalid publication sequence');
        const next = BigInt(sequence);
        if (next <= this.last)
            return null;
        if (!source || source.length > 512 || /[\u0000-\u001f\u007f]/u.test(source) ||
            !['', 'online', 'communication lost'].includes(health))
            throw new Error('Unsupported source or health');
        const published = time(publishedMS);
        const evaluated = time(at);
        if (published === null || (evaluated === null) !== (health === ''))
            throw new Error('Inconsistent snapshot time');
        const fields = {};
        for (const [key, unit] of Object.entries(units)) {
            const tuple = unit === 'bool' ? relay : values[key] ?? ['unavailable', -1, 0];
            fields[key] = reading(tuple, unit, evaluated);
        }
        if (values.BatteryTemperatureC)
            fields.BatteryTemperatureC = reading(values.BatteryTemperatureC, '°C', evaluated);
        // Optional daemon evidence, not a measurement or a new primary grid state.
        const [quality, stamp, mask] = values.MissingPhaseMask ?? [];
        const missingPhases = health === 'online' && grid === 'voltage present, disconnected' &&
            quality === 'valid' && stamp === at && Number.isInteger(mask) && mask > 0 && mask < 7
            ? ['L1', 'L2', 'L3'].filter((_, i) => mask & (1 << i)) : [];
        this.last = next;
        return {sequence, published, source, evaluated, health, grid, from, to, fields, missingPhases};
    }
}
