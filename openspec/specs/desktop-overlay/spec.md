# desktop-overlay Specification

## Purpose

A GNOME Shell extension companion that renders a lightweight always-on-top pill on every monitor, showing the running timer's countdown or the live clock by reading state published by the terminal application.

## Requirements

### Requirement: Shared timer state contract
The terminal application SHALL publish its timer state to `$XDG_RUNTIME_DIR/terminal-clock/state.json` as a JSON object containing mode, status (`idle`, `running`, or `paused`), phase/label, duration in seconds, remaining in seconds, an end timestamp, muted flag, and last-updated timestamp. It MUST write atomically at every state change and at least once per second while running. The extension MUST treat an absent or unreadable file as idle.

#### Scenario: State is published on change
- **WHEN** the timer starts, pauses, resumes, resets, or changes mode
- **THEN** the state file is rewritten with the new values

#### Scenario: State refreshes while running
- **GIVEN** a timer is running
- **THEN** the state file is updated at least once per second

#### Scenario: Missing state yields idle behavior
- **GIVEN** the state file is absent, deleted, or invalid JSON
- **WHEN** the extension reads state
- **THEN** the extension treats the timer as idle and displays the live clock

#### Scenario: Readers never observe a partial write
- **WHEN** the state file is being updated
- **THEN** the write is atomic so readers see either the old or the new complete document

### Requirement: Floating pill on every monitor
The extension SHALL render a rounded floating pill anchored at the bottom-right corner of each connected monitor, inset from the bottom and right edges by a margin. It MUST stay above normal and fullscreen windows, MUST remain visible across all workspaces, and MUST NOT take keyboard focus or block pointer input to windows beneath it.

#### Scenario: Pill appears on every monitor
- **GIVEN** multiple monitors are connected
- **WHEN** the extension is active
- **THEN** one pill is rendered anchored at the bottom-right of each monitor with a margin from the bottom and right edges

#### Scenario: Visible over windows and workspaces
- **GIVEN** the extension is active
- **WHEN** the user switches workspace or opens a fullscreen window
- **THEN** the pill remains visible above it

#### Scenario: Does not interfere with input
- **GIVEN** the pill is visible
- **WHEN** the user clicks or types through its area
- **THEN** the pill does not receive keyboard focus and underlying windows receive the input

### Requirement: Overlay content reflects timer state
While a timer is running or paused, the pill SHALL display the remaining time together with the active mode or phase. When the timer is idle, it MUST display the live local clock. The pill MUST reflect a newly published state within approximately one second.

#### Scenario: Running timer shows countdown and phase
- **GIVEN** the state file reports a running timer in focus phase
- **WHEN** the extension renders the pill
- **THEN** the pill shows the remaining time and the focus phase label

#### Scenario: Paused timer is distinguishable
- **GIVEN** the state file reports a paused timer
- **THEN** the pill displays the frozen remaining time with a paused indicator

#### Scenario: Idle shows live clock
- **GIVEN** the state file is idle or absent
- **THEN** the pill displays the current local time, updating each second

#### Scenario: State change reflected promptly
- **GIVEN** the pill is showing idle clock
- **WHEN** the terminal app begins a timer and publishes running state
- **THEN** the pill switches to the countdown within approximately one second

### Requirement: Extension installation and activation
The extension SHALL be packaged so it can be installed under `~/.local/share/gnome-shell/extensions/terminal-clock@local` and enabled with `gnome-extensions enable terminal-clock@local`. It MUST declare compatibility with the installed GNOME Shell version. On GNOME Wayland, a newly installed extension becomes active only after the user logs out and back in once.

#### Scenario: Enable on a compatible shell
- **GIVEN** the extension is installed and GNOME Shell compatibility is declared
- **WHEN** the user runs `gnome-extensions enable terminal-clock@local` and logs out and back in
- **THEN** the extension loads and the pill becomes visible

#### Scenario: Incompatible shell version
- **GIVEN** the installed GNOME Shell version is outside the extension's declared compatibility range
- **WHEN** the extension is disabled by the shell
- **THEN** the terminal application still works normally and the overlay is simply unavailable
