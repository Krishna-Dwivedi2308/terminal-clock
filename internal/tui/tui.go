package tui

import (
	"fmt"
	"math"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"terminal-clock/internal/sound"
	"terminal-clock/internal/state"
	"terminal-clock/internal/timer"
)

type Alarm interface {
	Start()
	Stop()
	ToggleMute() bool
	Muted() bool
	Playing() bool
}

type StateWriter interface {
	Write(state.Payload) error
}

const (
	tickInterval                = 100 * time.Millisecond
	completionAnimationDuration = 2 * time.Second
)

type tickMsg time.Time

type Model struct {
	tm     timer.Model
	alarm  Alarm
	writer StateWriter

	width, height int
	now           time.Time

	picker      timer.Picker
	completedAt time.Time

	colorMode colorMode

	lastKey     string
	lastPublish time.Time
}

func New() *Model {
	tm := timer.New()
	m := &Model{
		tm:        tm,
		alarm:     sound.NewAlarm(),
		writer:    state.NewDefaultWriter(),
		now:       time.Now(),
		picker:    timer.NewPicker(tm.Duration),
		colorMode: detectColorMode(),
	}
	m.publishNow()
	return m
}

func (m *Model) cleanup() {
	if m.alarm != nil {
		m.alarm.Stop()
	}
	if m.writer != nil {
		p := state.Payload{
			Mode:      string(m.tm.Mode),
			Status:    string(timer.StatusIdle),
			UpdatedAt: time.Now().Unix(),
			Muted:     m.tm.Muted,
		}
		_ = m.writer.Write(p)
	}
}

func (m *Model) Init() tea.Cmd {
	return tea.Batch(m.tickCmd(), func() tea.Msg { return tea.HideCursor() })
}

func (m *Model) tickCmd() tea.Cmd {
	return tea.Tick(tickInterval, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil
	case tickMsg:
		m.now = time.Time(msg)
		completed := m.tm.Tick(m.now)
		if completed {
			m.completedAt = m.now
			if m.alarm != nil && !m.tm.Muted {
				m.alarm.Start()
			}
		}
		if !m.completedAt.IsZero() && m.now.Sub(m.completedAt) >= completionAnimationDuration {
			m.completedAt = time.Time{}
		}
		m.maybePublish()
		return m, m.tickCmd()
	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m *Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	m.now = time.Now()
	key := msg.String()

	switch key {
	case "q", "esc", "ctrl+c":
		m.cleanup()
		return m, tea.Quit
	case "m":
		if m.alarm != nil {
			m.tm.Muted = m.alarm.ToggleMute()
		} else {
			m.tm.Muted = !m.tm.Muted
		}
		m.publishNow()
		return m, nil
	case "tab":
		m.switchMode(nextMode(m.tm.Mode))
		return m, nil
	case "1":
		m.switchMode(timer.ModePomodoro)
		return m, nil
	case "2":
		m.switchMode(timer.ModeCountdown)
		return m, nil
	case "3":
		m.switchMode(timer.ModeClock)
		return m, nil
	case "r":
		m.stopAlarm()
		m.tm.Reset()
		m.syncPicker()
		m.completedAt = time.Time{}
		m.publishNow()
		return m, nil
	case " ":
		if m.alarm != nil && m.alarm.Playing() {
			m.stopAlarm()
			return m, nil
		}
		if m.tm.Mode == timer.ModeClock {
			return m, nil
		}
		m.tm.Toggle(m.now)
		m.publishNow()
		return m, nil
	case "left", "right", "up", "down":
		if !m.pickerEditable() {
			return m, nil
		}
		switch key {
		case "left":
			m.picker.PrevField()
		case "right":
			m.picker.NextField()
		case "up":
			m.picker.Increase()
		case "down":
			m.picker.Decrease()
		}
		m.applyPicker()
		return m, nil
	}
	return m, nil
}

func (m *Model) stopAlarm() {
	if m.alarm != nil {
		m.alarm.Stop()
	}
}

func (m *Model) switchMode(mode timer.Mode) {
	m.stopAlarm()
	m.tm.SetMode(mode)
	m.completedAt = time.Time{}
	m.syncPicker()
	m.publishNow()
}

func nextMode(cur timer.Mode) timer.Mode {
	switch cur {
	case timer.ModePomodoro:
		return timer.ModeCountdown
	case timer.ModeCountdown:
		return timer.ModeClock
	default:
		return timer.ModePomodoro
	}
}

func (m *Model) pickerEditable() bool {
	if m.tm.Status != timer.StatusIdle {
		return false
	}
	return m.tm.Mode == timer.ModeCountdown || m.tm.Mode == timer.ModePomodoro
}

func (m *Model) currentDuration() time.Duration {
	switch m.tm.Mode {
	case timer.ModeCountdown:
		return m.tm.Countdown
	case timer.ModePomodoro:
		return m.tm.CurrentPhaseDuration()
	}
	return 0
}

func (m *Model) syncPicker() {
	p := timer.NewPicker(m.currentDuration())
	p.Field = m.picker.Field
	m.picker = p
}

func (m *Model) applyPicker() {
	d := m.picker.Duration()
	switch m.tm.Mode {
	case timer.ModeCountdown:
		m.tm.SetCountdownDuration(d)
	case timer.ModePomodoro:
		m.tm.SetCurrentPhaseDuration(d)
	default:
		return
	}
	m.publishNow()
}

func (m *Model) currentPayload() state.Payload {
	rem := m.tm.RemainingAt(m.now)
	p := state.Payload{
		Mode:             string(m.tm.Mode),
		Status:           string(m.tm.Status),
		Phase:            string(m.tm.Phase),
		DurationSeconds:  int(math.Ceil(m.tm.Duration.Seconds())),
		RemainingSeconds: int(math.Ceil(rem.Seconds())),
		Muted:            m.tm.Muted,
		UpdatedAt:        m.now.Unix(),
	}
	if m.tm.Status == timer.StatusRunning && !m.tm.EndsAt.IsZero() {
		p.EndsAt = m.tm.EndsAt.Unix()
	}
	return p
}

func payloadKey(p state.Payload) string {
	return fmt.Sprintf("%s|%s|%s|%d|%d|%d|%t",
		p.Mode, p.Status, p.Phase, p.DurationSeconds, p.RemainingSeconds, p.EndsAt, p.Muted)
}

func (m *Model) publishNow() {
	m.writePayload(m.currentPayload())
}

func (m *Model) maybePublish() {
	p := m.currentPayload()
	key := payloadKey(p)
	if key != m.lastKey || (m.tm.Status == timer.StatusRunning && m.now.Sub(m.lastPublish) >= time.Second) {
		m.writePayload(p)
	}
}

func (m *Model) writePayload(p state.Payload) {
	if m.writer == nil {
		return
	}
	if err := m.writer.Write(p); err == nil {
		m.lastKey = payloadKey(p)
		m.lastPublish = m.now
	}
}

func Run() error {
	m := New()
	p := tea.NewProgram(m, tea.WithAltScreen())
	_, err := p.Run()
	m.cleanup()
	return err
}
