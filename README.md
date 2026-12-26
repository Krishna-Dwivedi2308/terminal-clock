# terminal-clock

A full-screen terminal timer and clock with a modern, animated interface — plus a
GNOME Shell overlay extension that mirrors the timer state as a small floating pill
at the bottom-right of every monitor.

The project has two halves that communicate through one atomic JSON file:

1. **`terminal-clock` (Go + Bubble Tea)** — the interactive TUI that owns the timer
   state, handles input, animates the screen, plays alarms, and writes a snapshot of
   its state to disk.
2. **`terminal-clock@local` (GNOME Shell extension, GJS)** — a read-only consumer that
   polls that state file once per second and renders the pill on every monitor.

The terminal app never talks to the extension directly. The state file is the entire
contract between them, which makes either half independently replaceable.

---

## Table of contents

- [Features](#features)
- [Mental model](#mental-model)
- [Architecture at a glance](#architecture-at-a-glance)
- [End-to-end flow](#end-to-end-flow)
- [Repository map](#repository-map)
- [How to read the codebase](#how-to-read-the-codebase)
- [The timer domain model](#the-timer-domain-model)
- [The TUI (Bubble Tea)](#the-tui-bubble-tea)
- [State publication contract](#state-publication-contract)
- [Alarm and sound subsystem](#alarm-and-sound-subsystem)
- [GNOME Shell overlay extension](#gnome-shell-overlay-extension)
- [Keyboard controls](#keyboard-controls)
- [Build, run, test](#build-run-test)
- [Prerequisites and environment](#prerequisites-and-environment)
- [Development guide: where to change things](#development-guide-where-to-change-things)
- [OpenSpec behavior specs and workflow](#openspec-behavior-specs-and-workflow)
- [Testing overview](#testing-overview)
- [Troubleshooting and notes](#troubleshooting-and-notes)

---

## Features

- **Three modes**: Pomodoro, standalone countdown timer, and live clock, switchable at
  any time.
- **Pomodoro cycle**: 25 min focus / 5 min short break / 15 min long break, with a long
  break after every 4 focus phases. Phases advance automatically at zero.
- **Arrow-key duration picker**: HH:MM:SS edited with left/right (field) and up/down
  (value), with clamped non-negative values. No typed input required.
- **Animated modern-minimal interface**: large 5-line pixel digits, a gradient progress
  bar tracking elapsed time, smooth purple-to-cyan color interpolation, a warm low-time
  pulse in the final 10% of a running timer, and a 2-second "TIME'S UP" completion
  animation.
- **Looping system-sound alarm** from the freedesktop sound set, with a player fallback
  chain (`pw-play` → `canberra-gtk-play` → `gst-launch-1.0`) and further fallbacks to
  the terminal bell and an optional desktop notification.
- **Mute toggle** that silences alarms and stops a sounding alarm immediately.
- **GNOME Shell overlay pill**: bottom-right on every monitor with a 24 px bottom and
  right margin, visible above normal and fullscreen windows across workspaces, with no
  keyboard focus or pointer capture. Shows the live countdown while a timer runs, a
  paused indicator while paused, and the live clock when idle or when the state file is
  absent/unreadable/stale.
- **Atomic state file** written via temp file + `fsync` + `rename`, so readers never
  observe a partial JSON document.

---

## Mental model

If you remember one thing, remember this:

> **`timer.Model` is the single source of truth.** Every tick and every keypress mutates
> it. The TUI renders a projection of it, the state file exports a projection of it,
> and the GNOME extension paints that exported projection on the desktop.

Consequences of that design:

- Timer logic is pure and testable in `internal/timer` with no terminal, audio, or file
  I/O.
- The TUI (`internal/tui`) is the event loop that binds keys, wall-clock ticks,
  rendering, file publishing, and sound side effects around the timer model.
- The extension (`extension/terminal-clock@local`) never imports or calls Go code. It
  only reads JSON written by `internal/state`.
- Anything in the terminal UI can be killed/crashed without affecting GNOME Shell; the
  overlay simply sees an idle/absent state and shows the live clock.

---

## Architecture at a glance

```
+------------------------------------------------------------------+
|                        terminal-clock (Go)                       |
|                                                                  |
|  cmd/terminal-clock/main.go -> tui.Run()                         |
|                                                                  |
|  +----------------+     keys           +----------------------+  |
|  | Bubble Tea     |<-------------------|  tui.Model           |  |
|  | event loop     |  tickMsg (100 ms)  |  - timer.Model       |  |
|  +-------+--------+                    |  - Picker            |  |
|          |                             |  - now / completion  |  |
|          |                             |  - lastPublish       |  |
|          |                             +----+-----------+-----+  |
|          |                                  |           |        |
|          |                                  v           v        |
|          |                       +--------------+  +-----------+ |
|          |                       | internal/tui |  | internal/ | |
|          |                       | view.go      |  | state     | |
|          |                       | rendering,   |  | atomically| |
|          |                       | colors, bars |  | writes    | |
|          |                       +--------------+  +-----+-----+ |
|          |                                            |         |
|          |                       +------------------+  |         |
|          +---------------------> | internal/sound   |  |         |
|            completion event     | looping alarm    |  |         |
|                                 | + fallbacks      |  |         |
|                                 +------------------+  |         |
+-----------------------------------------------------|----------+
                                                       |
                                                       v
                         $XDG_RUNTIME_DIR/terminal-clock/state.json
                         (fallback: /tmp/terminal-clock-<uid>/state.json)
                                                       |
                                                       | polled every 1000 ms
                                                       v
+------------------------------------------------------------------+
|              terminal-clock@local (GNOME Shell, GJS)             |
|                                                                  |
|  extension.js  enable(): register monitors-changed, build pills, |
|                poll state file every 1 s, update labels          |
|  util.js       statePath(), readState(), computeText()           |
|  stylesheet.css pill appearance                                  |
|                                                                  |
|  One St.Bin wrapper per monitor -> St.BoxLayout pill -> St.Label  |
|  bottom-right, 24 px margins, above windows, pointer-transparent  |
+------------------------------------------------------------------+
```

---

## End-to-end flow

### 1. Startup

1. `cmd/terminal-clock/main.go` calls `tui.Run()`.
2. `tui.New()`:
   - creates `timer.New()` (default mode: Pomodoro, focus phase, cycle 1, idle, 25 min),
   - creates `sound.NewAlarm()` and `state.NewDefaultWriter()`,
   - builds the duration picker from the current phase duration,
   - detects truecolor vs 256-color support from `$COLORTERM`,
   - immediately publishes the initial state file with `publishNow()`.
3. `tui.Run()` starts Bubble Tea with `tea.WithAltScreen()`, so the app takes over the
   alternate screen and restores the previous terminal on exit.
4. `Model.Init()` schedules the first tick command and hides the cursor.
5. Bubble Tea sends `WindowSizeMsg` so views can use the full terminal dimensions.

### 2. Tick loop (every 100 ms)

Each `tickMsg` updates `m.now`, then:

1. `timer.Model.Tick(now)` advances the timer:
   - while running and before the deadline, updates `Remaining = EndsAt - now`;
   - at/after the deadline, sets `Remaining = 0` and either finishes a countdown or
     advances the Pomodoro phase (auto-starting the next phase);
   - returns `true` if the current phase completed.
2. If completed:
   - sets `completedAt` so the completion animation runs for 2 seconds;
   - starts the alarm if sound is not muted.
3. Clears `completedAt` once 2 seconds have elapsed.
4. `maybePublish()` writes a new state snapshot if anything changed, or at least once per
   second while running.
5. Schedules the next 100 ms tick.

### 3. Key events

Keys mutate `timer.Model` / alarm / picker, then usually call `publishNow()` so the
overlay responds immediately (rather than waiting for the next tick):

- mode switch resets status/phase and publishes;
- start/pause/reset publish;
- picker edits update the configured duration and publish;
- mute publishes;
- quit calls `cleanup()` (stops alarm, writes an **idle** state snapshot) and quits.

### 4. Rendering

`Model.View()` picks the content for the current mode:

- Clock mode → big `HH:MM:SS` plus a date line.
- Countdown/Pomodoro idle → big editable picker digits with the active field
  highlighted.
- Just-completed timer → big digits plus pulsing `✦ TIME'S UP ✦` for 2 seconds.
- Running/paused timer → big digits, progress bar + percentage, optional `paused`
  label and header chips.

Everything is centered with `lipgloss.Place` inside the current terminal size.

### 5. Overlay consumption

While the app runs (and after it exits), the GNOME extension:

1. Every 1000 ms reads `$XDG_RUNTIME_DIR/terminal-clock/state.json`.
2. Computes display text with `computeText(state, Date.now())`:
   - running → `Label · MM:SS` (or `HH:MM:SS`), derived live from `ends_at` with a 3 s
     stale grace period;
   - paused → `Label · remaining · paused`;
   - idle / clock / missing / invalid / stale → local `HH:MM:SS`.
3. Sets that text on the label of every monitor's pill.

When the terminal app exits normally, `cleanup()` writes an idle snapshot, so the pill
immediately switches back to the live clock.

---

## Repository map

```
.
├── cmd/terminal-clock/main.go        # tiny main: call tui.Run(), exit non-zero on error
├── internal/
│   ├── timer/                        # pure timer domain model (no I/O)
│   │   ├── timer.go                  # modes, statuses, phases, Pomodoro, picker, formatting
│   │   └── timer_test.go             # transition, picker, Pomodoro, formatting tests
│   ├── state/                        # state file contract and atomic writer
│   │   ├── state.go                  # Payload, Path(), Writer.Write()
│   │   └── state_test.go             # round-trip, atomic-no-partial-read, path tests
│   ├── sound/                        # alarm playback and fallbacks
│   │   ├── sound.go                  # player chain, looping Alarm, mute, bell/notify
│   │   └── sound_test.go             # player order, loop/stop, mute, fallback tests
│   └── tui/                          # Bubble Tea integration layer
│       ├── tui.go                    # Model, Update, key handling, ticking, publishing
│       ├── view.go                   # rendering: big font, colors, progress bar, layouts
│       └── tui_test.go               # interaction, rendering, publication tests
├── extension/terminal-clock@local/   # GNOME Shell extension companion (GJS, ESM)
│   ├── metadata.json                 # UUID, name, shell-version 45–50
│   ├── extension.js                  # enable/disable, pill creation, 1 s refresh loop
│   ├── util.js                       # state path/read and display-text computation
│   └── stylesheet.css                # pill wrapper/pill/label styling
├── openspec/
│   ├── config.yaml                   # OpenSpec schema: spec-driven
│   ├── specs/                        # behavioral contracts (source of truth for "what")
│   │   ├── terminal-tui/spec.md      # TUI requirements and scenarios
│   │   └── desktop-overlay/spec.md   # overlay and state-contract requirements
│   └── changes/archive/              # completed changes with proposal/specs/tasks
├── Makefile                          # build, test, vet, install/uninstall extension
├── go.mod / go.sum                   # Go module deps (Bubble Tea, Lip Gloss)
├── .gitignore                        # ignores /bin and /terminal-clock build artifacts
└── README.md
```

---

## How to read the codebase

A good reading order for understanding the project deeply:

1. **`openspec/specs/terminal-tui/spec.md` and `openspec/specs/desktop-overlay/spec.md`** —
   the externally observable behavior contracts, written as requirements and scenarios.
2. **`internal/timer/timer.go`** — the pure state machine. Everything else reacts to this.
   Read `Model.Start/Pause/Tick/advancePomodoro` and the `Picker` methods.
3. **`internal/state/state.go`** — the 8-field JSON contract and the atomic write
   mechanism. This is the bridge to the extension.
4. **`internal/sound/sound.go`** — the side-effect subsystem that runs only on
   completion. Notice how all external dependencies are injectable for tests.
5. **`internal/tui/tui.go`** — the orchestration layer: maps keys, ticks, and timer
   events to mutations, rendering, alarm calls, and state writes.
6. **`internal/tui/view.go`** — how the model becomes the screen: big-digit font,
   color interpolation, pulse, progress bar, picker highlighting, layout.
7. **`extension/terminal-clock@local/util.js`** then **`extension.js`** — the read-only
   overlay consumer. `computeText` is the key display rule; `extension.js` is mostly
   GNOME Shell actor lifecycle and monitor handling.
8. **Tests** in each package — they double as precise, executable examples of edge
   behavior.

---

## The timer domain model

Package: `internal/timer`

### Modes, statuses, phases

- `Mode`: `pomodoro`, `countdown`, `clock` (with `String()` display labels
  `Pomodoro`, `Countdown`, `Clock`).
- `Status`: `idle`, `running`, `paused`.
- `Phase` (Pomodoro only): `focus` (`Focus`), `short-break` (`Short Break`),
  `long-break` (`Long Break`). Empty in countdown/clock.

### Defaults

- Pomodoro: focus 25m, short break 5m, long break 15m, long break after 4 focus phases.
- Countdown: 5m.
- Initial model: Pomodoro, focus, cycle 1, idle, duration/remaining = 25m.

### State transitions

- **`SetMode(mode)`** — resets to idle and clears `EndsAt`; Pomodoro starts at focus /
  cycle 1 with focus duration; countdown uses the remembered countdown duration; clock
  has time duration 0. `Remaining` is synced to `Duration`.
- **`Start(now)`** — ignored for clock mode, if already running, or when
  `Remaining <= 0`. Sets `EndsAt = now + Remaining` and status running.
- **`Pause(now)`** — computes remaining from `EndsAt - now` (clamped at 0), clears
  `EndsAt`, sets paused.
- **`Toggle(now)`** — pause if running, else start.
- **`Reset()`** — idle, `Remaining = Duration`.
- **`Tick(now)`** — only meaningful while running. Before `EndsAt`, keeps `Remaining`
  updated; at/after `EndsAt`, zeroes remaining, clears `EndsAt`, returns `true`:
  - countdown → status becomes idle;
  - Pomodoro → `advancePomodoro(now)` sets the next phase and **auto-starts** it.
- **`RemainingAt(now)`** — live remaining computed from `EndsAt` if running, else the
  stored `Remaining` (clamped at 0).

### Pomodoro progression

| Current phase | Cycles | Next phase | Cycle after |
| --- | --- | --- | --- |
| focus | cycle < 4 | short-break | unchanged |
| focus | cycle ≥ 4 | long-break | unchanged |
| short-break | — | focus | cycle + 1 |
| long-break | — | focus | reset to 1 |

Each phase change sets `Duration`/`Remaining` to that phase's configured length and
`EndsAt = now + Duration`, so the next phase begins running immediately.

### Duration picker

`Picker` is an HH:MM:SS value with three fields (`FieldHours`, `FieldMinutes`,
`FieldSeconds`). `PrevField`/`NextField` clamp at the first/last field;
`Increase`/`Decrease` clamp at `[0, 99]` hours and `[0, 59]` minutes/seconds.
`Duration()` converts back to `time.Duration`. `NewPicker(d)` initializes from an
existing duration.

### Formatting and progress helpers

- `FormatRemaining(d)`: rounds up to whole seconds; `HH:MM:SS` when `d >= 1h`,
  otherwise `MM:SS`.
- `FormatClock(t)`: `15:04:05`.
- `ProgressFraction(duration, remaining)`: elapsed fraction `(duration - remaining) /
  duration`, clamped to `[0, 1]`; returns `1` when duration ≤ 0.
- `CurrentPhaseDuration()` / `SetCurrentPhaseDuration(d)` update the active phase's
  configured Pomodoro duration; changing the duration while idle also resets
  `Duration`/`Remaining`.

---

## The TUI (Bubble Tea)

Package: `internal/tui`

### `Model`

`Model` wraps:

- `tm timer.Model` — the domain state;
- `alarm Alarm` — interface `{ Start, Stop, ToggleMute, Muted, Playing }`, backed by
  `sound.Alarm` (easily faked in tests);
- `writer StateWriter` — interface `{ Write(state.Payload) error }`, backed by
  `state.Writer`;
- `width, height int` — terminal dimensions from `WindowSizeMsg`;
- `now time.Time` — time of the last tick or key event;
- `picker timer.Picker` — editable duration state;
- `completedAt time.Time` — start timestamp of the current completion animation;
- `colorMode` — truecolor or 256-color;
- `lastKey` / `lastPublish` — deduplication and once-per-second publishing control.

### Update loop

- `WindowSizeMsg` — store dimensions, re-render on next view.
- `tickMsg` — update time, advance timer, start alarm and completion animation on
  completion, clear animation after 2 seconds, `maybePublish()`, schedule next 100 ms
  tick.
- `KeyMsg` — `handleKey`, which updates `m.now = time.Now()` first.

### Key handling details

- `q`, `esc`, `ctrl+c` → `cleanup()` then `tea.Quit`.
- `m` → `m.tm.Muted = alarm.ToggleMute()` (or flips `tm.Muted` if alarm is nil),
  `publishNow()`. Muting while an alarm plays stops it.
- `tab` cycles Pomodoro → Countdown → Clock → Pomodoro; `1`/`2`/`3` select directly.
  Switching stops any alarm, resets the timer model for the mode, resets the
  completion animation, syncs the picker, and publishes.
- `r` → stop alarm, `tm.Reset()`, sync picker, clear completion animation, publish.
- `space` → if an alarm is currently playing, dismisses it and returns; otherwise
  ignored in clock mode; otherwise `tm.Toggle(now)` and publish.
- Arrow keys → only when `pickerEditable()` (status idle and mode countdown or
  pomodoro). Left/right move fields; up/down adjust the value; `applyPicker()` writes
  the new duration into the timer model (`SetCountdownDuration` or
  `SetCurrentPhaseDuration`) and publishes.

### Publishing policy

- `publishNow()` writes immediately (startup, keys affecting state, cleanup).
- `maybePublish()` runs every tick: it builds the payload, computes a comparison key
  over `mode|status|phase|duration|remaining|ends_at|muted`, and writes when the key
  changed or when running and at least one second has passed since the last successful
  write.
- Failed writes leave `lastKey`/`lastPublish` untouched, so the next tick retries.
- `cleanup()` stops the alarm and writes an idle payload (`status: "idle"`), ensuring
  the overlay switches back to the clock when the app exits. Called from the quit key
  handler and again after the Bubble Tea program returns.

### Rendering (`view.go`)

- **Layout**: header, blank line, mode content, blank line, hints, all vertically and
  horizontally centered with `lipgloss.Place`; falls back to 80×24 before the first
  resize event.
- **Big font**: 5-row × 3-column block glyphs for digits 0–9, `:`, and space.
- **Color modes**: truecolor when `$COLORTERM` contains `truecolor` or `24bit`,
  otherwise ANSI 256-color approximation. Palette: purple `{124,92,255}` → cyan
  `{57,211,255}` for progress; warm `{255,120,80}` for low-time/pulse; white for
  completion flashes; dim/muted grays for secondary text.
- **Timer screen**:
  - idle editable → picker digits; the active field (hours = chars 0–1, minutes =
    2–4 including colon, seconds = 5–7) is colored with the purple/cyan accent, others
    dim; hint `← → select field · ↑ ↓ adjust`.
  - completion animation → big remaining time colored by a fast warm/white sine pulse,
    plus `✦ TIME'S UP ✦`; lasts 2 seconds.
  - running/paused → big remaining time colored by `timerColor`, progress bar
    `[████░...] NN%` whose width adapts to terminal width (clamped 10–50, default 40),
    plus `paused` label when paused (header also shows `paused`).
- **Low-time pulse**: applies only while running, when `remaining > 0` and
  `remaining <= 10%` of total duration. Digits/bar blend toward warm and pulse via
  `0.5 + 0.5 * sin(seconds * 6)`.
- **Clock screen**: big `HH:MM:SS` colored by a gradient based on the current second
  (`second / 60`), plus `Mon, 02 Jan 2006`.
- **Header**: `◆ <Mode>` joined with `·` chips for `paused` (non-clock), Pomodoro phase
  and `Cycle X/Y`, and `muted`.
- **Hints**: context-sensitive — alarm playing vs clock mode vs editable picker vs
  default timer controls.

---

## State publication contract

Package: `internal/state`

### Location

- If `XDG_RUNTIME_DIR` is set: `$XDG_RUNTIME_DIR/terminal-clock/state.json`
- Otherwise: `/tmp/terminal-clock-<uid>/state.json` (the extension mirrors this
  resolution, using `GLib.getenv('XDG_RUNTIME_DIR')` with an `id -u` fallback).

The parent directory is created with mode `0755` on write.

### Payload

`state.Payload` is marshaled as indented JSON with all keys always present:

```json
{
  "mode": "pomodoro",
  "status": "running",
  "phase": "focus",
  "duration_seconds": 1500,
  "remaining_seconds": 1487,
  "ends_at": 1798291200,
  "muted": false,
  "updated_at": 1798289700
}
```

| Field | Type | Meaning |
| --- | --- | --- |
| `mode` | string | `pomodoro`, `countdown`, or `clock` |
| `status` | string | `idle`, `running`, or `paused` |
| `phase` | string | Pomodoro phase (`focus`, `short-break`, `long-break`), empty otherwise |
| `duration_seconds` | int | Total configured duration of the current phase, rounded up |
| `remaining_seconds` | int | Remaining time at publication, rounded up |
| `ends_at` | int64 | Unix seconds deadline; non-zero only while running |
| `muted` | bool | Whether sound is muted |
| `updated_at` | int64 | Unix seconds when this snapshot was generated |

### Atomic writes

`Writer.Write`:

1. `json.MarshalIndent`
2. `os.MkdirAll(dir, 0755)`
3. `os.CreateTemp(dir, "state-*.tmp")` (same directory, so rename is atomic on the same
   filesystem)
4. write, `Sync()`, close
5. `os.Rename(tmp, state.json)`

On any failure the temp file is cleaned up. Concurrent readers therefore see either the
complete old document or the complete new document — never a half-written file.

---

## Alarm and sound subsystem

Package: `internal/sound`

### Sound selection

`SoundFile(name)`:

- empty → `/usr/share/sounds/freedesktop/stereo/alarm-clock-elapsed.oga`
- absolute path → used as-is
- relative name with no extension → appends `.oga` and joins under the freedesktop
  stereo directory
- relative name with extension → joined under that directory

### Player selection order

`FindPlayer` walks this fixed chain and takes the first executable found via
`exec.LookPath`:

1. `pw-play <file>` (PipeWire)
2. `canberra-gtk-play -f <file>`
3. `gst-launch-1.0 -q playbin uri=file://<file>`

If none exists, the alarm falls back.

### Looping behavior

`Alarm.Start()`:

- does nothing when muted or already active;
- starts a goroutine that selects a player once, then repeatedly spawns it;
- after each playback process exits, waits 400 ms (`retryDelay`) and spawns again,
  looping until stopped;
- during the wait/playback, listens on a stop channel; `Stop()` closes it, kills the
  current player process (if any), waits for the goroutine to finish, and clears active
  state.

`ToggleMute()` flips mute and calls `Stop()` when muting. `SetMuted(true)` also stops.
`Playing()` reports whether the alarm loop is active.

### Fallbacks

When no player is available, or spawning a player fails:

- writes the terminal bell character `\a` to stdout (`bell` writer);
- runs `notify-send "Timer finished" "Your timer has reached zero"` if `notify-send` is
  installed (ignored otherwise).

All external touchpoints (`lookPath`, `spawn`, `notify`, `bell`, `retryDelay`) are
fields on `Alarm`, which makes the whole subsystem deterministic and testable without
real audio hardware.

### How the TUI drives it

- Timer completion starts the alarm only if `!m.tm.Muted`.
- Pressing `Space` while `alarm.Playing()` dismisses (stops) the alarm instead of
  toggling the timer.
- Reset, mode switch, mute, and quit all stop the alarm.
- Muting is session-local (starts unmuted each launch) but is included in the published
  state.

---

## GNOME Shell overlay extension

Directory: `extension/terminal-clock@local`

A GNOME Shell 45–50 extension (ESM modules, UUID `terminal-clock@local`) with four
files:

| File | Purpose |
| --- | --- |
| `metadata.json` | UUID, display name/description, `shell-version` `45`–`50`, version 1 |
| `extension.js` | Extension lifecycle, pill actors per monitor, refresh timer |
| `util.js` | State path/read helpers and pure display-text computation |
| `stylesheet.css` | Pill background, border, radius, padding, label typography |

### Lifecycle (`extension.js`)

`enable()`:

- connects `Main.layoutManager`'s `monitors-changed` signal to `_rebuildPills` (so
  hot-plugging a monitor rebuilds every pill);
- calls `_rebuildPills()`;
- starts a `GLib.timeout_add` refresh loop at `POLL_INTERVAL_MS = 1000` ms.

`disable()`:

- removes the timeout, disconnects the signal, and removes/destroys every pill wrapper
  via `Main.layoutManager.removeChrome`.

`_rebuildPills()` destroys existing pills and creates one per entry in
`Main.layoutManager.monitors`:

- **Wrapper**: `St.Bin`, non-reactive, non-focusable, `track_hover: false`, centered
  vertically inside its 64 px height; width is `monitor.width - PILL_RIGHT_MARGIN`,
  positioned at `x = monitor.x`,
  `y = monitor.y + monitor.height - PILL_HEIGHT - PILL_BOTTOM_MARGIN`.
- **Placement**: `PILL_BOTTOM_MARGIN = 24`, `PILL_RIGHT_MARGIN = 24`, `PILL_HEIGHT = 64`.
  The inner `St.BoxLayout` has `x_expand: true` and `x_align: Clutter.ActorAlign.END` —
  necessary because `St.Bin` uses `ClutterBinLayout`, which only honors a child's
  `x_align` when the child expands; otherwise it centers the child.
- **Pill**: `St.BoxLayout` with style class `terminal-clock-pill`, containing a single
  non-reactive `St.Label`.
- **Chrome**: added with `Main.layoutManager.addTopChrome(wrapper)`, which keeps it
  above normal and fullscreen windows, on all workspaces, while not taking focus or
  blocking input.

### Display text rules (`util.js`)

`computeText(state, nowMs)` is the heart of the overlay:

1. **Running or paused** (`state.status` is `running`/`paused`):
   - label = phase label if `phase` is `focus`/`short-break`/`long-break`, else mode
     label `Countdown`/`Pomodoro`/`Clock`;
   - **running** with `ends_at > 0`: if `now <= ends_at + STALE_GRACE_SECONDS` (3 s),
     compute remaining live from `ends_at` and display `Label · MM:SS` (or `HH:MM:SS`);
     if stale beyond that grace window, fall through to the clock;
   - **paused**: display `Label · remaining_seconds · paused`.
2. **Everything else** — idle, clock mode, absent file, invalid JSON, stale state — show
   the local clock `HH:MM:SS`.

`formatRemaining` uses ceiling seconds and switches to `HH:MM:SS` when hours > 0.
`readState` returns `null` on any read/parse error, which naturally produces the clock.
`statePath` mirrors the Go path logic.

When the terminal app is running, the state updates at least every second while the
timer runs; the extension polls every second and derives exact remaining time from
`ends_at`, so the displayed countdown stays smooth between writes.

### Install and activate

```sh
make install-extension
```

This copies `extension/terminal-clock@local` to
`~/.local/share/gnome-shell/extensions/terminal-clock@local`.

On GNOME Wayland, log out and back in once so the Shell discovers a newly installed
extension, then enable it:

```sh
gnome-extensions enable terminal-clock@local
```

After it has been discovered once, enabling/disabling takes effect without a relogin
(after editing extension files, reinstall and re-enable or relogin). To remove:

```sh
make uninstall-extension   # disables if possible, then deletes the installed copy
```

The extension only reads state; the terminal app does not need to be running for the
pill to be visible (it will show the live clock when no state exists).

---

## Keyboard controls

| Key | Action |
| --- | --- |
| `Space` | Start / pause the timer. If an alarm is playing, dismisses the alarm instead. Ignored in clock mode |
| `Tab` | Cycle modes: Pomodoro → Countdown → Clock → Pomodoro |
| `1` / `2` / `3` | Switch directly to Pomodoro / Countdown / Clock |
| `←` / `→` | Select the previous/next HH:MM:SS field (hours, minutes, seconds) — only while idle in countdown/Pomodoro |
| `↑` / `↓` | Increment/decrement the selected field (clamped: 0–99 h, 0–59 m/s) |
| `r` | Reset the current timer/phase to its configured duration and stop any alarm |
| `m` | Toggle mute; muting stops a sounding alarm |
| `q` / `Esc` / `Ctrl+C` | Quit, restoring the terminal and publishing an idle state |

On-screen hints at the bottom always reflect the currently available controls.

---

## Build, run, test

Requirements: Go 1.27+ (`go.mod` declares `go 1.27.0`).

```sh
make build        # go build -o bin/terminal-clock ./cmd/terminal-clock
make test         # go test ./...
make vet          # go vet ./...
make install-extension
make uninstall-extension
```

Run the app:

```sh
./bin/terminal-clock
# or
go run ./cmd/terminal-clock
```

`bin/` and the root `terminal-clock` binary are gitignored; build outputs stay out of
version control.

---

## Prerequisites and environment

- **Terminal app**: Go 1.27+ to build. A truecolor terminal is recommended
  (`COLORTERM=truecolor` or `24bit`); otherwise the UI falls back to 256-color ANSI.
- **Overlay**: GNOME Shell 45–50 (tested through GNOME Shell 50.1 on Ubuntu/Wayland).
  The extension manifest declares `shell-version`: `45`–`50`.
- **Audio** (at least one player for real sound): `pw-play` (PipeWire),
  `canberra-gtk-play`, or `gst-launch-1.0`. Without any of them, completion falls back
  to the terminal bell.
- **System sounds**: freedesktop stereo sound set under
  `/usr/share/sounds/freedesktop/stereo/`; default file is `alarm-clock-elapsed.oga`.
- **Optional**: `notify-send` for completion desktop notifications.
- **Runtime state directory**: `XDG_RUNTIME_DIR` when available; otherwise
  `/tmp/terminal-clock-<uid>/` is used.

---

## Development guide: where to change things

| Goal | Where to change |
| --- | --- |
| Pomodoro durations / long-break interval | `internal/timer/timer.go` → `DefaultPomodoroConfig()` |
| Default countdown duration | `internal/timer/timer.go` → `DefaultCountdownDuration` |
| Picker bounds (max hours/minutes/seconds) | `internal/timer/timer.go` → `maxHours`, `maxMinutes`, `maxSeconds` |
| Add a keyboard shortcut | `internal/tui/tui.go` → `handleKey` (and maybe `hints`/`pickerEditable` in `view.go`) |
| Change a mode or add one | `internal/timer/timer.go` (constants + `SetMode`), `internal/tui/tui.go` (`nextMode`, `switchMode`, key mapping), `internal/tui/view.go` (`View`, `headerText`, content), `extension/terminal-clock@local/util.js` (`modeLabel`) — then update `openspec/specs/*` |
| Change tick / state refresh rate | `internal/tui/tui.go` → `tickInterval` (100 ms), publishing threshold (1 s); `extension.js` → `POLL_INTERVAL_MS` (1000 ms) and `util.js` → `STALE_GRACE_SECONDS` (3 s) |
| Change completion animation duration | `internal/tui/tui.go` → `completionAnimationDuration` (2 s) |
| Change progress bar width range / percentages | `internal/tui/view.go` → `timerContent`, `progressBar` |
| Change colors or pulse behavior | `internal/tui/view.go` → palette vars, `lerp`, `pulseFactor`, `timerColor`, `progressBar`, `completionColor` |
| Add a sound player | `internal/sound/sound.go` → `playerChain` |
| Change default sound file | `internal/sound/sound.go` → `DefaultSoundName` / `FreedesktopSoundDir` |
| Change state JSON fields or path | `internal/state/state.go` and mirror on the consumer side in `extension/terminal-clock@local/util.js` (and `openspec/specs/desktop-overlay/spec.md`) |
| Move or resize the overlay pill | `extension/terminal-clock@local/extension.js` → `PILL_BOTTOM_MARGIN`, `PILL_RIGHT_MARGIN`, `PILL_HEIGHT`, wrapper sizing/position; `stylesheet.css` for pill visuals; sync `openspec/specs/desktop-overlay/spec.md` |
| Overlay display text rules | `extension/terminal-clock@local/util.js` → `modeLabel`, `formatRemaining`, `computeText` |

When modifying behavior that users can observe, keep the matching OpenSpec spec in sync
(see next section). In this repo, behavior changes have been driven through OpenSpec
changes with deltas that get synced into `openspec/specs/` and archived under
`openspec/changes/archive/`.

---

## OpenSpec behavior specs and workflow

`openspec/` holds the behavioral contracts and change history:

- `openspec/config.yaml` — `schema: spec-driven`.
- `openspec/specs/terminal-tui/spec.md` — requirements for terminal takeover, modes,
  duration picker, Pomodoro progression, countdown controls, animated UI, alarms, and
  keyboard controls, each with testable scenarios.
- `openspec/specs/desktop-overlay/spec.md` — requirements for the state-file contract,
  floating pill on every monitor (bottom-right with margins, above windows/workspaces,
  input passthrough), overlay content reflecting timer state, and extension installation
  and activation.
- `openspec/changes/archive/` — completed changes. See
  `2026-12-26-terminal-clock` (initial feature build) and
  `2026-12-26-move-overlay-pill-bottom-right` (pill placement change), each with its
  `proposal.md`, delta specs, `tasks.md`, and (when relevant) `design.md`.

How a change flows:

1. **Propose** — a change directory gets a proposal, delta spec(s) under
   `specs/<capability>/spec.md`, optional design notes, and a task checklist.
2. **Apply** — implementation follows the specs/tasks; tasks are checked off as they
   complete.
3. **Sync specs** — delta operations (`ADDED` / `MODIFIED` / `REMOVED` / `RENAMED`) are
   merged intelligently into the main specs under `openspec/specs/<capability>/spec.md`,
   then validated (`openspec validate --specs`).
4. **Archive** — the change directory moves to `openspec/changes/archive/<date>-<name>`.

When you change behavior, treat the specs as the requirement source of truth alongside
the tests.

---

## Testing overview

Run everything with `make test` (`go test ./...`). Tests are standard Go tests, fully
offline, using temp dirs and injectable fakes:

- **`internal/timer/timer_test.go`**
  start/pause preserves remaining; reset returns to configured duration; start ignored
  at zero or clock; tick before deadline; countdown completion; picker field navigation
  and clamping; Pomodoro defaults and focus→short-break→focus/long-break transitions,
  including 4th-focus long break; remaining/clock formatting boundaries; progress
  fraction.
- **`internal/state/state_test.go`**
  JSON round-trip and expected keys; concurrent reads never observe partial writes;
  path resolution with and without `XDG_RUNTIME_DIR`.
- **`internal/sound/sound_test.go`**
  player selection order; sound file resolution; looping until stopped; stop kills the
  active process; bell + notification fallback; mute suppresses and stops; spawn
  failure falls back.
- **`internal/tui/tui_test.go`**
  mode switching and screen content; picker arrow edits; arrows ignored while running;
  space start/pause/reset; space dismisses an alarm; mute toggle; quit cleanup; completion
  starts alarm and animation; Pomodoro completion alarm + advance; state published on
  changes and at least once per second while running; color modes/fallback; progress bar
  reflects elapsed fraction; low-time pulse boundary; big digits rendering; view fills
  and resizes; hints always visible; picker field-to-character index mapping.

The TUI tests use fake alarms and fake state writers so no audio or real filesystem
state is required.

---

## Troubleshooting and notes

- **Overlay pill not appearing**: install with `make install-extension`, log out and back
  in once (required on Wayland for a newly installed extension), then enable with
  `gnome-extensions enable terminal-clock@local`. Check its state with
  `gnome-extensions info terminal-clock@local` (should report `State: ACTIVE`). If it
  reports `INACTIVE` right after enabling, re-enable or log out/back in.
- **Pill shows the clock instead of the countdown**: the terminal app writes state only
  while it runs. Verify the state file exists at
  `$XDG_RUNTIME_DIR/terminal-clock/state.json` (or `/tmp/terminal-clock-<uid>/state.json`)
  and contains `"status": "running"` or `"paused"`. An absent, unreadable, invalid, or
  stale (past `ends_at` + 3 s) file intentionally falls back to the clock.
- **Pill is centered instead of bottom-right** (for extension developers): `St.Bin`
  uses `ClutterBinLayout`, which centers children unless the child itself has
  `x_expand: true` and `x_align: Clutter.ActorAlign.END`. Keep `x_expand: true` on the
  pill `St.BoxLayout`.
- **No alarm sound**: check for one of `pw-play`, `canberra-gtk-play`, or
  `gst-launch-1.0`, that the sound file exists under the freedesktop stereo directory,
  and that mute is off (`m` toggles). If no player exists, the app emits a terminal bell
  and tries `notify-send`.
- **Colors look plain/wrong**: the UI uses truecolor only when `COLORTERM` includes
  `truecolor` or `24bit`; otherwise it maps the palette to 256-color ANSI codes.
- **Timer finished in terminal but overlay still shows old state**: on normal exit the
  TUI writes an idle snapshot in `cleanup()`. If the process is force-killed, the last
  written snapshot remains until `ends_at` passes plus the 3-second stale grace, after
  which the extension shows the live clock.
- **State directory permissions**: writes create the parent directory (0755) and use an
  atomic temp-file rename; a failed write is retried on subsequent ticks.
- **Working on the overlay**: extension changes are copied by `make install-extension`;
  reinstall and re-enable (or relogin) to pick up edits. `extension.js` is ESM (GNOME 45+)
  and targets GNOME Shell 45–50.
