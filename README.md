# terminal-clock

A lightweight full-screen terminal timer and clock with a modern-minimal animated UI,
plus a GNOME Shell overlay pill that keeps the countdown visible at the top of every
monitor.

## Features

- **Pomodoro** (25m focus / 5m short break / 15m long break, long break every 4 focus phases),
  **standalone countdown timer**, and **live clock** modes.
- Arrow-key HH:MM:SS duration picker (no typing required).
- Animated modern-minimal interface: large digits, gradient progress bar, smooth color
  transitions, low-time pulse, and a completion animation.
- Looping system-sound alarm with mute, terminal-bell and desktop-notification fallbacks.
- GNOME Shell extension companion: a floating pill top-center on each monitor showing the
  countdown while a timer runs and the live clock when idle.

## Prerequisites

- Go 1.27+ (build only)
- GNOME Shell 45+ (50.x tested) for the desktop overlay
- An audio player: `pw-play` (PipeWire), `canberra-gtk-play`, or `gst-launch-1.0`
- Freedesktop system sounds (default: `/usr/share/sounds/freedesktop/stereo/alarm-clock-elapsed.oga`)
- Optional: `notify-send` for completion notifications

## Build

```sh
make build        # builds bin/terminal-clock
make test         # runs the test suite
make vet          # runs go vet
```

## Run

```sh
./bin/terminal-clock
```

Controls:

| Key | Action |
| --- | --- |
| `Space` | Start / pause |
| `Tab` or `1`/`2`/`3` | Switch mode (Pomodoro / countdown / clock) |
| Left / Right arrows | Select HH:MM:SS field |
| Up / Down arrows | Adjust selected field |
| `r` | Reset |
| `m` | Toggle mute |
| `q` or `Esc` | Quit |

The timer state is published to `$XDG_RUNTIME_DIR/terminal-clock/state.json`
(falling back to `/tmp/terminal-clock-$UID/state.json` when `XDG_RUNTIME_DIR` is unset).

## GNOME Shell overlay extension

Install, then discover and enable:

```sh
make install-extension
```

**Log out and back in once** so GNOME Shell discovers the newly installed extension
(required on GNOME Wayland), then enable it:

```sh
gnome-extensions enable terminal-clock@local
```

Enabling after the shell has discovered it takes effect immediately. After that the
overlay updates live from the state file.

To remove it:

```sh
make uninstall-extension
```
