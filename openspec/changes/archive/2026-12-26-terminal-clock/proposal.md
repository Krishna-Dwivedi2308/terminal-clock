# Proposal

## Why

There is no lightweight, attractive terminal timer/clock on this machine that is also glanceable while working elsewhere. Existing options are either heavy GUI apps or bare `sleep`-style tools. This change delivers a beautiful, interactive full-screen terminal timer (Pomodoro plus standalone timer and live clock) that plays system sounds, paired with a native GNOME Shell overlay so the running countdown stays visible at the top of every screen.

## What Changes

- New Go + Bubble Tea terminal application (`terminal-clock`) with a modern-minimal animated full-screen UI (alt-screen, hidden cursor, truecolor).
- Modes: Pomodoro (work / short break / long break cycles), standalone countdown timer, and live clock.
- Arrow-key HH:MM:SS duration picker; keyboard controls for start/pause, reset, mode switch, mute, and quit.
- Looping system-sound alarm on completion with mute and fallbacks (terminal bell, desktop notification).
- Shared state file written by the TUI on every change.
- New GNOME Shell extension (GJS) companion that renders a floating pill top-center on each monitor, above windows on all workspaces, showing the countdown while active and the live clock when idle.
- Durable OpenSpec capabilities for the terminal TUI and the desktop overlay.

## Capabilities

### New Capabilities
- `terminal-tui`: Interaction, full-screen lifecycle, animation, duration input, mode behavior (Pomodoro / countdown / clock), keyboard controls, and alarm sound behavior of the terminal application.
- `desktop-overlay`: The GNOME Shell extension companion, its always-on-top multi-monitor pill presentation, and the timer-state contract shared with the TUI.

### Modified Capabilities
- None (no existing capabilities).

## Impact

- New single-binary Go application at the repo root (`terminal-clock`), depending on Bubble Tea / Lipgloss.
- New GNOME Shell extension directory `terminal-clock@local` installed to `~/.local/share/gnome-shell/extensions/`; first load on GNOME Wayland requires a one-time re-login.
- Reads freedesktop system sounds from `/usr/share/sounds/freedesktop/stereo/` and plays via PipeWire/lower-level players already on the machine (`pw-play`, `canberra-gtk-play`, `gst-launch-1.0`, `notify-send`).
- Writes timer state to `$XDG_RUNTIME_DIR/terminal-clock/state.json`.
- No network access; no existing code modified (empty project).
