import GLib from 'gi://GLib';

export const STALE_GRACE_SECONDS = 3;

function pad2(n) {
    return String(n).padStart(2, '0');
}

export function formatRemaining(totalSeconds) {
    const s = Math.max(0, Math.ceil(totalSeconds));
    const h = Math.floor(s / 3600);
    const m = Math.floor((s % 3600) / 60);
    const sec = s % 60;
    if (h > 0)
        return `${pad2(h)}:${pad2(m)}:${pad2(sec)}`;
    return `${pad2(m)}:${pad2(sec)}`;
}

export function modeLabel(state) {
    switch (state.phase) {
    case 'focus':
        return 'Focus';
    case 'short-break':
        return 'Short Break';
    case 'long-break':
        return 'Long Break';
    }
    switch (state.mode) {
    case 'countdown':
        return 'Countdown';
    case 'pomodoro':
        return 'Pomodoro';
    case 'clock':
        return 'Clock';
    default:
        return '';
    }
}

export function statePath() {
    const runtime = GLib.getenv('XDG_RUNTIME_DIR');
    if (runtime)
        return GLib.build_filenamev([runtime, 'terminal-clock', 'state.json']);

    let uid = '0';
    try {
        const [, out] = GLib.spawn_command_line_sync('id -u');
        uid = new TextDecoder().decode(out).trim() || '0';
    } catch (e) {
        uid = '0';
    }
    return GLib.build_filenamev(['/tmp', `terminal-clock-${uid}`, 'state.json']);
}

export function readState(path) {
    try {
        const [ok, contents] = GLib.file_get_contents(path);
        if (!ok || !contents)
            return null;
        return JSON.parse(new TextDecoder().decode(contents));
    } catch (e) {
        return null;
    }
}

export function computeText(state, nowMs) {
    if (state && (state.status === 'running' || state.status === 'paused')) {
        const label = modeLabel(state);
        const now = nowMs / 1000;

        if (state.status === 'running' && state.ends_at > 0) {
            if (now <= state.ends_at + STALE_GRACE_SECONDS) {
                const rem = Math.max(0, state.ends_at - now);
                const text = formatRemaining(rem);
                return label ? `${label} · ${text}` : text;
            }
        } else if (state.status === 'paused') {
            const rem = Math.max(0, state.remaining_seconds || 0);
            const text = formatRemaining(rem);
            return label ? `${label} · ${text} · paused` : `${text} · paused`;
        }
    }

    const d = new Date(nowMs);
    return `${pad2(d.getHours())}:${pad2(d.getMinutes())}:${pad2(d.getSeconds())}`;
}
