package timer

import (
	"fmt"
	"math"
	"time"
)

type Mode string

const (
	ModePomodoro  Mode = "pomodoro"
	ModeCountdown Mode = "countdown"
	ModeClock     Mode = "clock"
)

func (m Mode) String() string {
	switch m {
	case ModePomodoro:
		return "Pomodoro"
	case ModeCountdown:
		return "Countdown"
	case ModeClock:
		return "Clock"
	}
	return string(m)
}

type Status string

const (
	StatusIdle    Status = "idle"
	StatusRunning Status = "running"
	StatusPaused  Status = "paused"
)

type Phase string

const (
	PhaseFocus      Phase = "focus"
	PhaseShortBreak Phase = "short-break"
	PhaseLongBreak  Phase = "long-break"
)

func (p Phase) Label() string {
	switch p {
	case PhaseFocus:
		return "Focus"
	case PhaseShortBreak:
		return "Short Break"
	case PhaseLongBreak:
		return "Long Break"
	}
	return ""
}

type PomodoroConfig struct {
	Focus                 time.Duration
	ShortBreak            time.Duration
	LongBreak             time.Duration
	CyclesBeforeLongBreak int
}

func DefaultPomodoroConfig() PomodoroConfig {
	return PomodoroConfig{
		Focus:                 25 * time.Minute,
		ShortBreak:            5 * time.Minute,
		LongBreak:             15 * time.Minute,
		CyclesBeforeLongBreak: 4,
	}
}

const DefaultCountdownDuration = 5 * time.Minute

type Model struct {
	Mode      Mode
	Status    Status
	Muted     bool
	Duration  time.Duration
	Remaining time.Duration
	EndsAt    time.Time
	Phase     Phase
	Cycle     int
	Pomodoro  PomodoroConfig
	Countdown time.Duration
}

func New() Model {
	cfg := DefaultPomodoroConfig()
	m := Model{
		Mode:      ModePomodoro,
		Status:    StatusIdle,
		Pomodoro:  cfg,
		Countdown: DefaultCountdownDuration,
		Phase:     PhaseFocus,
		Cycle:     1,
	}
	m.Duration = cfg.Focus
	m.Remaining = m.Duration
	return m
}

func (m *Model) SetMode(mode Mode) {
	m.Mode = mode
	m.Status = StatusIdle
	m.EndsAt = time.Time{}
	switch mode {
	case ModePomodoro:
		m.Phase = PhaseFocus
		m.Cycle = 1
		m.Duration = m.Pomodoro.Focus
	case ModeCountdown:
		m.Phase = ""
		m.Cycle = 0
		m.Duration = m.Countdown
	case ModeClock:
		m.Phase = ""
		m.Cycle = 0
		m.Duration = 0
	}
	m.Remaining = m.Duration
}

func (m *Model) Start(now time.Time) {
	if m.Mode == ModeClock {
		return
	}
	if m.Status == StatusRunning {
		return
	}
	if m.Remaining <= 0 {
		return
	}
	m.EndsAt = now.Add(m.Remaining)
	m.Status = StatusRunning
}

func (m *Model) Pause(now time.Time) {
	if m.Status != StatusRunning {
		return
	}
	rem := m.EndsAt.Sub(now)
	if rem < 0 {
		rem = 0
	}
	m.Remaining = rem
	m.EndsAt = time.Time{}
	m.Status = StatusPaused
}

func (m *Model) Toggle(now time.Time) {
	if m.Status == StatusRunning {
		m.Pause(now)
		return
	}
	m.Start(now)
}

func (m *Model) Reset() {
	m.Status = StatusIdle
	m.EndsAt = time.Time{}
	m.Remaining = m.Duration
}

func (m *Model) RemainingAt(now time.Time) time.Duration {
	if m.Status != StatusRunning {
		if m.Remaining < 0 {
			return 0
		}
		return m.Remaining
	}
	r := m.EndsAt.Sub(now)
	if r < 0 {
		return 0
	}
	return r
}

func (m *Model) Tick(now time.Time) bool {
	if m.Status != StatusRunning {
		return false
	}
	if now.Before(m.EndsAt) {
		m.Remaining = m.EndsAt.Sub(now)
		return false
	}
	m.Remaining = 0
	m.EndsAt = time.Time{}
	if m.Mode == ModePomodoro {
		m.advancePomodoro(now)
	} else {
		m.Status = StatusIdle
	}
	return true
}

func (m *Model) advancePomodoro(now time.Time) {
	switch m.Phase {
	case PhaseFocus:
		if m.Cycle >= m.Pomodoro.CyclesBeforeLongBreak {
			m.Phase = PhaseLongBreak
			m.Duration = m.Pomodoro.LongBreak
		} else {
			m.Phase = PhaseShortBreak
			m.Duration = m.Pomodoro.ShortBreak
		}
	case PhaseShortBreak:
		m.Phase = PhaseFocus
		m.Cycle++
		m.Duration = m.Pomodoro.Focus
	case PhaseLongBreak:
		m.Phase = PhaseFocus
		m.Cycle = 1
		m.Duration = m.Pomodoro.Focus
	}
	m.Remaining = m.Duration
	m.EndsAt = now.Add(m.Duration)
	m.Status = StatusRunning
}

func (m *Model) SetCountdownDuration(d time.Duration) {
	if d < 0 {
		d = 0
	}
	m.Countdown = d
	if m.Mode == ModeCountdown && m.Status == StatusIdle {
		m.Duration = d
		m.Remaining = d
	}
}

func (m *Model) CurrentPhaseDuration() time.Duration {
	switch m.Phase {
	case PhaseFocus:
		return m.Pomodoro.Focus
	case PhaseShortBreak:
		return m.Pomodoro.ShortBreak
	case PhaseLongBreak:
		return m.Pomodoro.LongBreak
	}
	return 0
}

func (m *Model) SetCurrentPhaseDuration(d time.Duration) {
	if d < 0 {
		d = 0
	}
	switch m.Phase {
	case PhaseFocus:
		m.Pomodoro.Focus = d
	case PhaseShortBreak:
		m.Pomodoro.ShortBreak = d
	case PhaseLongBreak:
		m.Pomodoro.LongBreak = d
	default:
		return
	}
	if m.Status == StatusIdle {
		m.Duration = d
		m.Remaining = d
	}
}

func FormatRemaining(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	total := int(math.Ceil(d.Seconds()))
	if d >= time.Hour {
		h := total / 3600
		m := (total % 3600) / 60
		s := total % 60
		return fmt.Sprintf("%02d:%02d:%02d", h, m, s)
	}
	m := total / 60
	s := total % 60
	return fmt.Sprintf("%02d:%02d", m, s)
}

func ProgressFraction(duration, remaining time.Duration) float64 {
	if duration <= 0 {
		return 1
	}
	if remaining < 0 {
		remaining = 0
	}
	if remaining > duration {
		remaining = duration
	}
	elapsed := duration - remaining
	return float64(elapsed) / float64(duration)
}

func FormatClock(t time.Time) string {
	return t.Format("15:04:05")
}

type PickerField int

const (
	FieldHours PickerField = iota
	FieldMinutes
	FieldSeconds
)

const (
	maxHours   = 99
	maxMinutes = 59
	maxSeconds = 59
)

type Picker struct {
	Hours   int
	Minutes int
	Seconds int
	Field   PickerField
}

func NewPicker(d time.Duration) Picker {
	if d < 0 {
		d = 0
	}
	total := int(d.Seconds())
	return Picker{
		Hours:   total / 3600,
		Minutes: (total % 3600) / 60,
		Seconds: total % 60,
	}
}

func (p Picker) Duration() time.Duration {
	return time.Duration(p.Hours)*time.Hour +
		time.Duration(p.Minutes)*time.Minute +
		time.Duration(p.Seconds)*time.Second
}

func (p *Picker) PrevField() {
	if p.Field > FieldHours {
		p.Field--
	}
}

func (p *Picker) NextField() {
	if p.Field < FieldSeconds {
		p.Field++
	}
}

func (p *Picker) Increase() {
	switch p.Field {
	case FieldHours:
		if p.Hours < maxHours {
			p.Hours++
		}
	case FieldMinutes:
		if p.Minutes < maxMinutes {
			p.Minutes++
		}
	case FieldSeconds:
		if p.Seconds < maxSeconds {
			p.Seconds++
		}
	}
}

func (p *Picker) Decrease() {
	switch p.Field {
	case FieldHours:
		if p.Hours > 0 {
			p.Hours--
		}
	case FieldMinutes:
		if p.Minutes > 0 {
			p.Minutes--
		}
	case FieldSeconds:
		if p.Seconds > 0 {
			p.Seconds--
		}
	}
}
