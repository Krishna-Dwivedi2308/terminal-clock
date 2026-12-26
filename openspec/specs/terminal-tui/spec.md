# terminal-tui Specification

## Purpose

The terminal application is an interactive, full-screen timer and clock with a modern-minimal animated interface, offering Pomodoro, standalone countdown, and live clock modes with system-sound alarms.

## Requirements

### Requirement: Full-screen terminal takeover
On launch, the application SHALL enter the alternate screen buffer, hide the cursor, and render its UI across the full terminal. On exit it MUST restore the previous terminal contents, cursor visibility, and input mode so the shell returns unchanged.

#### Scenario: Launch takes over the terminal
- **WHEN** the application starts
- **THEN** it switches to the alternate screen buffer, hides the cursor, and renders across the entire terminal height and width

#### Scenario: Quit restores the terminal
- **WHEN** the user quits the application
- **THEN** the previous screen contents, cursor, and input mode are restored

#### Scenario: Interrupt restores the terminal
- **WHEN** the application receives SIGINT or SIGTERM
- **THEN** the terminal is restored before the process exits

### Requirement: Three selectable modes
The application SHALL provide Pomodoro, standalone countdown timer, and live clock modes. The user MUST be able to switch modes at any time, and the currently active mode MUST be visible on screen.

#### Scenario: Switch to countdown timer
- **GIVEN** the application is running
- **WHEN** the user selects countdown mode
- **THEN** the countdown timer screen with its duration picker and controls is displayed

#### Scenario: Switch to live clock
- **GIVEN** the application is running
- **WHEN** the user selects clock mode
- **THEN** the current local time is displayed and updates at least once per second

#### Scenario: Switch to Pomodoro
- **GIVEN** the application is running
- **WHEN** the user selects Pomodoro mode
- **THEN** the Pomodoro screen with phase, cycle progress, and timer controls is displayed

### Requirement: Arrow-key duration picker
The application SHALL let the user set a duration with an HH:MM:SS picker driven entirely by arrow keys: left/right selects the field (hours, minutes, seconds) and up/down increments or decrements its value. No typed input is required, values MUST NOT go negative, and the picker SHALL be available for standalone countdown and Pomodoro durations.

#### Scenario: Select fields with left and right
- **GIVEN** the duration picker is focused
- **WHEN** the user presses the left or right arrow key
- **THEN** the active field moves to the previous or next time field (hours, minutes, seconds)

#### Scenario: Adjust value with up and down
- **GIVEN** a time field is active in the picker
- **WHEN** the user presses up or down
- **THEN** that field's value increments or decrements accordingly

#### Scenario: Values stay in range
- **GIVEN** a time field is at its minimum or maximum value
- **WHEN** the user presses down at the minimum or up at the maximum
- **THEN** the value is clamped and never becomes negative

### Requirement: Pomodoro cycle progression
Pomodoro SHALL run repeating focus, short-break, and long-break phases. Defaults MUST be 25 minutes focus, 5 minutes short break, 15 minutes long break, with a long break after every 4 focus phases. On phase completion the application SHALL run the completion alarm and advance to the next phase, and MUST display which phase is active and the current cycle progress.

#### Scenario: Focus completes into short break
- **GIVEN** a focus phase is running and it is not the fourth focus
- **WHEN** the focus phase reaches zero
- **THEN** the completion alarm plays and a short-break phase becomes active

#### Scenario: Fourth focus completes into long break
- **GIVEN** the fourth focus phase of a cycle is running
- **WHEN** that focus phase reaches zero
- **THEN** the completion alarm plays and a long-break phase becomes active

#### Scenario: Break completes into focus
- **GIVEN** a short-break or long-break phase is running
- **WHEN** the break reaches zero
- **THEN** the completion alarm plays and the next focus phase becomes active

#### Scenario: Phase and cycle are shown
- **GIVEN** Pomodoro mode is active
- **THEN** the screen displays the current phase and cycle progress (for example cycle 1/4)

### Requirement: Countdown controls and display
The countdown timer SHALL support start, pause, resume, and reset via keyboard controls. It MUST display remaining time as MM:SS, or HH:MM:SS when the remaining duration is one hour or more, updating at least every second while running. Pausing MUST preserve the remaining time; reset MUST return to the configured duration.

#### Scenario: Start and pause preserve remaining time
- **GIVEN** a configured countdown is idle
- **WHEN** the user starts it and later pauses it
- **THEN** the remaining time freezes at its current value and resumes from that value on next start

#### Scenario: Reset returns to configured duration
- **GIVEN** a countdown is running or paused
- **WHEN** the user resets the timer
- **THEN** the display returns to the configured duration and the timer is idle

#### Scenario: Time format adapts to duration
- **GIVEN** a countdown at or above one hour
- **THEN** the remaining time is displayed as HH:MM:SS, otherwise as MM:SS

### Requirement: Modern-minimal animated interface
The interface SHALL use large digits, a progress indicator reflecting the elapsed fraction of the current duration, and smooth color transitions. It MUST pulse when remaining time enters the final 10 percent and play a visual completion animation at zero. The progress indicator MUST accurately reflect remaining versus elapsed time.

#### Scenario: Progress indicator tracks elapsed fraction
- **GIVEN** a 10-minute countdown has run for 5 minutes
- **THEN** the progress indicator shows approximately 50 percent elapsed

#### Scenario: Low-time pulse
- **GIVEN** a running timer whose remaining time falls to 10 percent or less of total duration
- **THEN** the interface begins pulsing visually

#### Scenario: Completion animation
- **GIVEN** a running timer reaches zero
- **THEN** a visual completion animation is played

### Requirement: System-sound alarm with fallbacks
On timer or phase completion the application SHALL play a system sound from the freedesktop sound set (default alarm-clock-elapsed) repeatedly until the user dismisses or mutes it. If no external sound player is available, it MUST fall back to the terminal bell and SHOULD send a desktop notification. Muting MUST silence alarms and be toggleable by the user.

#### Scenario: Completion starts looping alarm
- **GIVEN** sound is not muted and a timer reaches zero
- **WHEN** the completion event fires
- **THEN** the configured system sound begins playing and repeats until dismissed

#### Scenario: Dismiss or mute stops the alarm
- **GIVEN** the alarm is sounding
- **WHEN** the user dismisses it or mutes sound
- **THEN** sound playback stops and does not replay until the next completion

#### Scenario: Fallback when no sound player exists
- **GIVEN** no external audio player is available on the system
- **WHEN** a timer reaches zero
- **THEN** the terminal bell is emitted and a desktop notification is sent when the notification tool is available

### Requirement: Keyboard controls and exit
The application SHALL expose keyboard controls: Space toggles start/pause, Tab or number keys switch modes, arrow keys edit the duration picker, `r` resets, `m` toggles mute, and `q` or Escape quits. On-screen hints MUST indicate the available controls.

#### Scenario: Quit key exits cleanly
- **GIVEN** the application is running
- **WHEN** the user presses `q` or Escape
- **THEN** the application exits and restores the terminal

#### Scenario: Mute key toggles sound
- **GIVEN** the application is running
- **WHEN** the user presses `m`
- **THEN** sound is muted or unmuted and the muted state is reflected in the UI

#### Scenario: Control hints are visible
- **GIVEN** any mode is displayed
- **THEN** the screen includes hints for the currently available keyboard controls
