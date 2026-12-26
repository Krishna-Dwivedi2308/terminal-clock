# Design

## Context

The project is an empty repository with a fresh OpenSpec root. The target machine runs Ubuntu 26.04 with GNOME Shell 50.1 on Wayland (two monitors: 3072x1728 + 3840x2160), inside Zed's terminal (`TERM_PROGRAM=zed`, truecolor). Available tooling: Go 1.27, Node 24 / Bun, Python 3.14, PipeWire (`pw-play`, `canberra-gtk-play`, `gst-launch-1.0`), freedesktop sounds in `/usr/share/sounds/freedesktop/stereo/`, `notify-send`, and `gjs 1.88`. No tmux, no `rustc`, no `gtk-layer-shell`, and GNOME's mutter does not implement `wlr-layer-shell`, so a normal app cannot pin a window above everything. See `proposal.md` for motivation; `specs/terminal-tui/spec.md` and `specs/desktop-overlay/spec.md` define observable behavior.

## Goals / Non-Goals

**Goals:**
- Single self-contained Go binary with fast startup and low CPU use.
- Smooth, modern-minimal full-screen TUI with clean terminal restore under every exit path.
- Reliable alarm playback through the system's existing audio stack with graceful fallbacks.
- Always-on-top overlay on all monitors via the one mechanism GNOME actually supports: a shell extension.
- Loose coupling between TUI and overlay through a simple, language-agnostic state file.

**Non-Goals:**
- No desktop GUI framework, web view, or Electron.
- No network access, accounts, sync, or persistent history database.
- No Windows/macOS support for the overlay (the TUI itself stays portable Go).
- No mouse-driven interaction or custom color themes in v1.

## Decisions

### TUI stack: Go + Bubble Tea + Lipgloss
- **Why**: static single binary, real-time render loop that fits tick-driven animations, built-in alt-screen/cursor management, truecolor styling, trivial `os/exec` for sound playback. Go 1.27 is already installed; Rust is absent.
- **Alternatives**: TypeScript + Ink (ships a runtime, slower cold start), Python + Textual (pip dependencies, slower startup).

### Full-screen lifecycle
- Enter the alternate screen and hide the cursor at startup; use a deferred restore plus a signal handler for `SIGINT`/`SIGTERM` so the terminal is restored on normal quit, panic, and interrupts. Bubble Tea's `tea.WithAltScreen()` covers the frame lifecycle; restore must still run on signals.
- **Why**: meets the "occupy the entire terminal and clear everything else" requirement while guaranteeing the user's shell is untouched on exit (spec: Full-screen terminal takeover).

### Mode and timer state machine
- A single model struct holds: active mode (`pomodoro` / `countdown` / `clock`), status (`idle`/`running`/`paused`), duration, remaining, `endsAt` timestamp, mute flag, and Pomodoro phase/cycle counters.
- Timekeeping is **deadline-based**: when running, store `endsAt = now + remaining` and derive remaining from `endsAt - now` on each tick, rather than decrementing a counter. This avoids drift from delayed ticks and lets the overlay compute the same value from the shared `ends_at`.
- Pomodoro defaults: 25m focus / 5m short break / 15m long break, long break after 4 focus phases. Completion plays the alarm and auto-advances to the next phase.
- Picker edits HH:MM:SS fields (left/right selects, up/down adjusts with clamping at zero) and is used for standalone countdown and Pomodoro durations.

### Animation approach
- A tick-driven renderer at a bounded cadence (~10-15 fps for visual updates, 1 Hz for the seconds digit) to keep CPU use low.
- Large digits drawn from a compact block/figlet-style glyph set (modern-minimal), a gradient progress bar composed from truecolor ANSI cells reflecting elapsed fraction, smooth color interpolation per tick, a time-based pulse when remaining <= 10% of duration, and a completion animation at zero.
- **Why**: stays "lightweight" while still reading as animated; all state-derived so it degrades naturally if the terminal is resized (recompute layout each frame).

### Sound strategy
- Playback chain, first available wins: `pw-play` -> `canberra-gtk-play` -> `gst-launch-1.0`.
- Default file: `/usr/share/sounds/freedesktop/stereo/alarm-clock-elapsed.oga`; the user can pick another freedesktop sound by name.
- Looping: a managed child process that is restarted on file end / at a fixed interval until dismissed or muted; killing the child stops playback immediately. Mute toggles suppress new and active playback.
- Fallbacks: terminal bell (`\a`) when no player exists, plus `notify-send` when available.
- **Alternatives**: raw `ioctl`/OSS (not portable), embedding audio and writing to a device (fragile under PipeWire).

### TUI ↔ overlay sync: JSON state file
- Path: `$XDG_RUNTIME_DIR/terminal-clock/state.json` (fallback `/tmp/terminal-clock-$UID/state.json`).
- Payload: `mode`, `status`, `phase`, `duration_seconds`, `remaining_seconds`, `ends_at` (epoch seconds), `muted`, `updated_at`.
- The TUI writes atomically (write to a temp file in the same directory, `fsync`, `rename`) on every state change and at least once per second while running.
- **Why**: language-agnostic, no D-Bus session plumbing or schema registration, trivial to inspect/debug, and works even if the extension is absent. The extension polls ~1 Hz (and reads once on startup); computing remaining from `ends_at` keeps the overlay smooth without a fast write rate.
- **Alternatives**: D-Bus (more machinery, name activation, harder debugging), sockets (lifecycle/connection handling), OS pipe (extension can't open TUI-owned fd).

### GNOME Shell extension companion
- Modern ESM extension (GNOME 45+ layout): `metadata.json`, `extension.js`, `stylesheet.css`; compatible with GNOME 50.
- Rendering: add an actor per monitor via `Main.layoutManager` / monitor chrome, positioned top-center using `Main.layoutManager.monitors`, above normal and fullscreen windows, visible on all workspaces. Set the actor to not take focus and to ignore pointer input so clicks pass through to windows beneath.
- Install path: `~/.local/share/gnome-shell/extensions/terminal-clock@local/`; enable with `gnome-extensions enable terminal-clock@local`.
- State source: poll the JSON file ~1 Hz; render countdown + phase while running/paused, live clock when idle or absent.
- **Why**: the only supported way to place window chrome above everything on GNOME Wayland. `gtk-layer-shell`/`wlr-layer-shell` is unavailable on mutter.
- **Alternatives considered**: XWayland override-redirect always-on-top window (best-effort, unreliable over native Wayland fullscreen), terminal title bar only (no overlay).

### Packaging / layout
- Go module at repo root: `cmd/terminal-clock` (entry), `internal/tui` (model/update/view, animation, picker), `internal/timer` (state machine, deadlines), `internal/sound` (player chain), `internal/state` (atomic state writer).
- Extension lives in `extension/terminal-clock@local/` with a small install helper/Makefile target that copies it into the extensions directory and prints the enable + re-login step.
- A `Makefile` builds the binary (`go build ./cmd/terminal-clock`) and installs the extension.

## Risks / Trade-offs

- [GNOME Wayland cannot hot-reload a newly installed extension] -> Document the one-time logout/login; iterate on extension code with `gnome-shell --nested --wayland` during development.
- [Overlay polling adds a small constant cost and up to ~1s display lag] -> 1 Hz poll is negligible; compute smooth remaining locally from `ends_at`; acceptable per spec.
- [Terminal restore fails on crash/force-kill] -> Deferred restore + signal handlers; `reset` helps if a hard kill leaves the terminal in alt-screen.
- [Audio player missing or PipeWire unavailable] -> Player chain with bell + `notify-send` fallbacks; mute key always available.
- [Multi-monitor layout changes / monitor hot-plug] -> Rebuild pill actors on monitor add/remove signals rather than assuming a fixed monitor list at startup.
- [24-bit color unsupported in some terminals] -> Detect `COLORTERM=truecolor`; fall back to 256-color palette approximation.
- [CPU use from animation] -> Bounded tick rate, only re-render on state change or animation tick; pause heavy visual updates when idle in clock mode.

## Migration Plan

- Greenfield: no existing code or specs to migrate.
- Deploy: build the Go binary, install the extension into `~/.local/share/gnome-shell/extensions/terminal-clock@local/`, run `gnome-extensions enable terminal-clock@local`, then log out and back in once for the overlay to load.
- Rollback: disable the extension with `gnome-extensions disable terminal-clock@local` (or delete its directory) and remove the binary; the terminal app runs independently of the extension and the state file is disposable.
