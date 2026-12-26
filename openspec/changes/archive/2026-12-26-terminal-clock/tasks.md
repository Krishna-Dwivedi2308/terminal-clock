# Tasks

## 1. Project scaffold

- [x] 1.1 Initialize the Go module at the repo root and add Bubble Tea and Lipgloss dependencies; verify `go mod tidy` succeeds and `go build ./...` compiles an empty program.
- [x] 1.2 Create the package layout (`cmd/terminal-clock`, `internal/timer`, `internal/state`, `internal/sound`, `internal/tui`, `extension/terminal-clock@local`) with minimal compiling stubs; verify `go build ./...` and `go vet ./...` pass.
- [x] 1.3 Add a `Makefile` with `build`, `test`, and `install-extension` targets; verify `make build` produces the binary and `make test` runs the test suite.
- [x] 1.4 Add a `README.md` describing prerequisites, build, run, and extension install/enable steps; verify the documented commands match the Makefile targets.

## 2. Timer state machine

- [x] 2.1 Implement the deadline-based model (`mode`, `status`, `duration`, `ends_at`, `remaining`, `muted`, Pomodoro phase/cycle) with start/pause/resume/reset; verify unit tests cover pause preserving remaining time and reset returning to configured duration.
- [x] 2.2 Implement the HH:MM:SS picker field state (field selection, increment/decrement, zero clamping) as pure logic; verify unit tests cover field navigation and boundary clamping.
- [x] 2.3 Implement Pomodoro phase progression with defaults (25m focus / 5m short break / 15m long break, long break after 4 focus phases); verify unit tests cover focus->short break, fourth focus->long break, and break->focus.
- [x] 2.4 Implement remaining-time formatting (MM:SS, and HH:MM:SS at >= 1 hour) and progress-fraction calculation; verify unit tests cover format boundaries and elapsed fraction.
- [x] 2.5 Implement clock mode time formatting (local time, 24-hour) as pure logic; verify unit tests cover formatting.

## 3. Shared state publication

- [x] 3.1 Implement atomic JSON state writer targeting `$XDG_RUNTIME_DIR/terminal-clock/state.json` (temp file in same dir, fsync, rename) with the documented fields; verify unit tests confirm the file content and that concurrent reads never observe a partial document.
- [x] 3.2 Wire the TUI model to publish state on every state change and at least once per second while running; verify a manual run shows `state.json` updating while a timer runs and on pause/reset.
- [x] 3.3 Make the state path fall back to `/tmp/terminal-clock-$UID/state.json` when `XDG_RUNTIME_DIR` is unset; verify with an env-unset test/run.

## 4. Sound subsystem

- [x] 4.1 Implement the player chain (`pw-play` -> `canberra-gtk-play` -> `gst-launch-1.0`) with detection of available players; verify unit tests cover selection order.
- [x] 4.2 Implement looping alarm playback until stop/mute, defaulting to `/usr/share/sounds/freedesktop/stereo/alarm-clock-elapsed.oga`; verify on this machine that starting the alarm plays sound and stopping silences it.
- [x] 4.3 Implement fallbacks (terminal bell when no player exists, `notify-send` when available) and mute suppression; verify unit tests cover fallback selection and mute behavior.

## 5. Terminal UI

- [x] 5.1 Build the Bubble Tea model/update/view on the alternate screen with hidden cursor and deferred + signal-based restore; verify launching fills the terminal and `q`/Escape/SIGINT restore the shell.
- [x] 5.2 Implement mode switching (Pomodoro / countdown / clock) with on-screen mode, phase, and cycle display; verify each mode renders its expected screen and `Tab`/number keys switch between them.
- [x] 5.3 Implement the arrow-key picker screen and the keyboard controls (Space, `r`, `m`, `q`/Escape) with visible control hints; verify each key produces the specified behavior manually.
- [x] 5.4 Implement the modern-minimal visuals: large digits, gradient progress bar tied to elapsed fraction, smooth color transitions, <=10% pulse, and completion animation; verify visually that the bar tracks progress, the pulse starts at 10% remaining, and the completion animation plays.
- [x] 5.5 Implement truecolor output with 256-color fallback when `COLORTERM` is not `truecolor`; verify both paths render without errors.
- [x] 5.6 Integrate alarm start on timer/phase completion, dismissal, and mute toggle into the TUI; verify a short timer loops sound at zero and `m`/dismiss stops it.

## 6. GNOME Shell overlay extension

- [x] 6.1 Create `metadata.json` (uuid `terminal-clock@local`, GNOME 50 compatibility) and `extension.js`/`stylesheet.css` skeleton with enable/disable; verify `gnome-extensions pack`/lint accepts it and it loads in a nested shell.
- [ ] 6.2 Implement the floating pill actor rendered top-center on each monitor, above windows across all workspaces, non-focusable and pointer-transparent; verify on the two-monitor setup that a pill appears on both monitors and clicks pass through.
- [x] 6.3 Implement state polling (~1 Hz) that renders countdown + phase when running, a paused indicator when paused, and live clock when idle/absent/invalid; verify each state renders correctly and a state change shows within ~1 second.
- [ ] 6.4 Handle monitor add/remove and shell version incompatibility without breaking; verify hot-plug rebuilds pills and an out-of-range shell version simply leaves the overlay unavailable.
- [x] 6.5 Document the install, enable, and one-time logout/login step in `README.md` and the install target; verify the documented steps install and enable the extension.

## 7. Integration and end-to-end verification

- [x] 7.1 Run `make test`, `go vet ./...`, and `make build`; verify all pass with no failures.
- [ ] 7.2 Perform an end-to-end check: start a short countdown, observe the terminal takeover, animation, looping system sound at zero, and the overlay pill on both monitors switching from clock to countdown and back; confirm terminal restore on quit.
- [x] 7.3 Run `openspec validate terminal-clock --strict` and verify the change validates cleanly.

## Workflow follow-up

- Archive the change after review requirements are satisfied.
- Verify the archived result.
