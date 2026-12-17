import {Presenter} from './presentation.js';
import {knownGrid} from './snapshot.js';

const categories = new Map([
    ['grid unavailable', 'outage'],
    ['voltage present, disconnected', 'voltage'],
    ['connected', 'reconnected'],
]);

export function notification({live, snapshot}, settings, _) {
    if (!live || !settings.get_boolean('notifications'))
        return null;
    const {source, health, grid, from, to} = snapshot;
    const category = categories.get(to);
    if (health !== 'online' || !category || to !== grid || from === to || !knownGrid(from) ||
        !settings.get_boolean(`notify-${category}`))
        return null;
    const sim = source.startsWith('SIM:');
    if (sim && !settings.get_boolean('notify-simulation'))
        return null;
    const message = (title, body) => ({category, title: sim ? `SIM · ${title}` : title, body});
    switch (category) {
    case 'outage':
        return message(_('Grid unavailable'), _('The relay is open. No input phase has voltage.'));
    case 'voltage':
        return message(_('Voltage present, disconnected'), _('At least one input phase has voltage. The relay is open.'));
    case 'reconnected':
        return message(_('Grid reconnected'), _('The grid relay has closed.'));
    }
}

export class Controller {
    constructor(settings, render, send, gettext) {
        this._settings = settings;
        this._render = render;
        this._send = send;
        this._gettext = gettext;
        this._presenter = new Presenter(gettext);
        this._handler = settings.connect('changed', (_settings, key) => {
            if (this._latest && ['show-battery', 'show-direction', 'low-battery-threshold'].includes(key))
                this._redraw();
        });
    }

    _redraw() {
        const settings = this._settings;
        this._render(this._presenter.view(this._latest, settings.get_int('low-battery-threshold'),
            settings.get_boolean('show-battery'), settings.get_boolean('show-direction')));
    }

    accept(event) {
        this._latest = event;
        this._redraw();
        try {
            const alert = notification(event, this._settings, this._gettext);
            if (alert)
                this._send(alert);
        } catch {
            // Already consumed. Never retry or expose transport details in the log.
            console.warn('Deye Monitor: notification delivery failed');
        }
    }

    destroy() {
        this._settings.disconnect(this._handler);
        this._latest = null;
    }
}
