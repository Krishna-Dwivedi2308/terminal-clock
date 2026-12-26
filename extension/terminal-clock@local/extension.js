import Clutter from 'gi://Clutter';
import GLib from 'gi://GLib';
import St from 'gi://St';
import * as Main from 'resource:///org/gnome/shell/ui/main.js';
import {Extension} from 'resource:///org/gnome/shell/extensions/extension.js';

import {computeText, readState, statePath} from './util.js';

const POLL_INTERVAL_MS = 1000;
const PILL_HEIGHT = 64;
const PILL_BOTTOM_MARGIN = 24;
const PILL_RIGHT_MARGIN = 24;

export default class TerminalClockExtension extends Extension {
    enable() {
        this._pills = [];
        this._timeoutId = 0;

        this._monitorsChangedId = Main.layoutManager.connect('monitors-changed', () => {
            this._rebuildPills();
        });

        this._rebuildPills();
        this._refresh();

        this._timeoutId = GLib.timeout_add(GLib.PRIORITY_DEFAULT, POLL_INTERVAL_MS, () => {
            this._refresh();
            return GLib.SOURCE_CONTINUE;
        });
    }

    disable() {
        if (this._timeoutId) {
            GLib.source_remove(this._timeoutId);
            this._timeoutId = 0;
        }
        if (this._monitorsChangedId) {
            Main.layoutManager.disconnect(this._monitorsChangedId);
            this._monitorsChangedId = 0;
        }
        this._destroyPills();
    }

    _destroyPills() {
        for (const pill of this._pills) {
            Main.layoutManager.removeChrome(pill.wrapper);
            pill.wrapper.destroy();
        }
        this._pills = [];
    }

    _rebuildPills() {
        this._destroyPills();

        for (const monitor of Main.layoutManager.monitors) {
            const wrapper = new St.Bin({
                reactive: false,
                can_focus: false,
                track_hover: false,
                x_align: Clutter.ActorAlign.END,
                y_align: Clutter.ActorAlign.CENTER,
                style_class: 'terminal-clock-wrapper',
            });
            const box = new St.BoxLayout({
                reactive: false,
                can_focus: false,
                track_hover: false,
                x_expand: true,
                x_align: Clutter.ActorAlign.END,
                style_class: 'terminal-clock-pill',
            });
            const label = new St.Label({
                reactive: false,
                style_class: 'terminal-clock-label',
                text: '',
                y_align: Clutter.ActorAlign.CENTER,
            });
            box.add_child(label);
            wrapper.set_child(box);
            wrapper.set_size(monitor.width - PILL_RIGHT_MARGIN, PILL_HEIGHT);
            wrapper.set_position(monitor.x, monitor.y + monitor.height - PILL_HEIGHT - PILL_BOTTOM_MARGIN);
            Main.layoutManager.addTopChrome(wrapper);
            this._pills.push({wrapper, box, label});
        }

        this._refresh();
    }

    _refresh() {
        const text = computeText(readState(statePath()), Date.now());
        for (const pill of this._pills)
            pill.label.text = text;
    }
}
