package timer

import (
	"testing"
	"time"
)

func TestStartPausePreservesRemaining(t *testing.T) {
	m := New()
	m.SetMode(ModeCountdown)
	m.SetCountdownDuration(10 * time.Minute)

	t0 := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	m.Start(t0)
	if m.Status != StatusRunning {
		t.Fatalf("expected running after Start, got %s", m.Status)
	}
	if !m.EndsAt.Equal(t0.Add(10 * time.Minute)) {
		t.Fatalf("expected EndsAt %v, got %v", t0.Add(10*time.Minute), m.EndsAt)
	}

	m.Pause(t0.Add(3 * time.Minute))
	if m.Status != StatusPaused {
		t.Fatalf("expected paused, got %s", m.Status)
	}
	if m.Remaining != 7*time.Minute {
		t.Fatalf("expected remaining 7m, got %v", m.Remaining)
	}
	if !m.EndsAt.IsZero() {
		t.Fatalf("expected EndsAt cleared on pause, got %v", m.EndsAt)
	}

	if got := m.RemainingAt(t0.Add(9 * time.Minute)); got != 7*time.Minute {
		t.Fatalf("paused remaining should stay frozen, got %v", got)
	}

	m.Start(t0.Add(20 * time.Minute))
	if m.Status != StatusRunning {
		t.Fatalf("expected running resume, got %s", m.Status)
	}
	if got := m.RemainingAt(t0.Add(22 * time.Minute)); got != 5*time.Minute {
		t.Fatalf("expected 5m remaining after resume, got %v", got)
	}
}

func TestResetReturnsToConfiguredDuration(t *testing.T) {
	m := New()
	m.SetMode(ModeCountdown)
	m.SetCountdownDuration(4 * time.Minute)

	t0 := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	m.Start(t0)
	m.Pause(t0.Add(90 * time.Second))
	if m.Remaining == m.Duration {
		t.Fatal("test precondition failed: remaining should differ from duration")
	}

	m.Reset()
	if m.Status != StatusIdle {
		t.Fatalf("expected idle after reset, got %s", m.Status)
	}
	if m.Remaining != 4*time.Minute || m.Duration != 4*time.Minute {
		t.Fatalf("expected 4m remaining/duration after reset, got %v/%v", m.Remaining, m.Duration)
	}
	if !m.EndsAt.IsZero() {
		t.Fatalf("expected EndsAt cleared, got %v", m.EndsAt)
	}
}

func TestStartIgnoredAtZeroOrClock(t *testing.T) {
	t0 := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)

	m := New()
	m.SetMode(ModeClock)
	m.Start(t0)
	if m.Status != StatusIdle {
		t.Fatalf("clock mode should not start, got %s", m.Status)
	}

	c := New()
	c.SetMode(ModeCountdown)
	c.SetCountdownDuration(0)
	c.Start(t0)
	if c.Status != StatusIdle {
		t.Fatalf("zero-duration timer should not start, got %s", c.Status)
	}
}

func TestTickBeforeDeadline(t *testing.T) {
	m := New()
	m.SetMode(ModeCountdown)
	m.SetCountdownDuration(time.Minute)
	t0 := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	m.Start(t0)

	if completed := m.Tick(t0.Add(30 * time.Second)); completed {
		t.Fatal("should not complete before deadline")
	}
	if m.Status != StatusRunning {
		t.Fatalf("expected still running, got %s", m.Status)
	}
	if m.RemainingAt(t0.Add(30*time.Second)) != 30*time.Second {
		t.Fatalf("expected ~30s remaining")
	}
}

func TestCountdownCompletion(t *testing.T) {
	m := New()
	m.SetMode(ModeCountdown)
	m.SetCountdownDuration(time.Minute)
	t0 := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	m.Start(t0)

	if completed := m.Tick(t0.Add(time.Minute)); !completed {
		t.Fatal("expected completion at deadline")
	}
	if m.Status != StatusIdle {
		t.Fatalf("expected idle after countdown completion, got %s", m.Status)
	}
	if m.Remaining != 0 {
		t.Fatalf("expected 0 remaining, got %v", m.Remaining)
	}
}

func TestPickerFieldNavigation(t *testing.T) {
	p := NewPicker(1*time.Hour + 2*time.Minute + 3*time.Second)
	if p.Hours != 1 || p.Minutes != 2 || p.Seconds != 3 {
		t.Fatalf("unexpected initial picker values: %+v", p)
	}
	if p.Field != FieldHours {
		t.Fatalf("expected hours field initially, got %d", p.Field)
	}

	p.NextField()
	if p.Field != FieldMinutes {
		t.Fatalf("expected minutes, got %d", p.Field)
	}
	p.NextField()
	if p.Field != FieldSeconds {
		t.Fatalf("expected seconds, got %d", p.Field)
	}
	p.NextField()
	if p.Field != FieldSeconds {
		t.Fatalf("NextField should clamp at seconds, got %d", p.Field)
	}

	p.PrevField()
	p.PrevField()
	p.PrevField()
	if p.Field != FieldHours {
		t.Fatalf("PrevField should clamp at hours, got %d", p.Field)
	}

	if p.Duration() != 1*time.Hour+2*time.Minute+3*time.Second {
		t.Fatalf("duration round-trip mismatch: %v", p.Duration())
	}
}

func TestPickerAdjustAndClamp(t *testing.T) {
	p := Picker{Hours: 0, Minutes: 59, Seconds: 0, Field: FieldMinutes}

	p.Increase()
	if p.Minutes != 59 {
		t.Fatalf("minutes should clamp at %d, got %d", maxMinutes, p.Minutes)
	}

	p.Field = FieldSeconds
	p.Decrease()
	if p.Seconds != 0 {
		t.Fatalf("seconds should clamp at 0, got %d", p.Seconds)
	}
	p.Increase()
	if p.Seconds != 1 {
		t.Fatalf("seconds should increment to 1, got %d", p.Seconds)
	}

	p.Field = FieldHours
	p.Decrease()
	if p.Hours != 0 {
		t.Fatalf("hours should clamp at 0, got %d", p.Hours)
	}
	p.Hours = maxHours
	p.Increase()
	if p.Hours != maxHours {
		t.Fatalf("hours should clamp at %d, got %d", maxHours, p.Hours)
	}
}

func TestPomodoroDefaults(t *testing.T) {
	m := New()
	if m.Mode != ModePomodoro {
		t.Fatalf("expected default mode pomodoro, got %s", m.Mode)
	}
	if m.Phase != PhaseFocus || m.Cycle != 1 {
		t.Fatalf("expected focus cycle 1, got %s cycle %d", m.Phase, m.Cycle)
	}
	if m.Duration != 25*time.Minute {
		t.Fatalf("expected 25m focus default, got %v", m.Duration)
	}
	cfg := m.Pomodoro
	if cfg.Focus != 25*time.Minute || cfg.ShortBreak != 5*time.Minute || cfg.LongBreak != 15*time.Minute || cfg.CyclesBeforeLongBreak != 4 {
		t.Fatalf("unexpected pomodoro defaults: %+v", cfg)
	}
}

func TestPomodoroFocusToShortBreak(t *testing.T) {
	m := New()
	t0 := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	m.Start(t0)

	if completed := m.Tick(t0.Add(25 * time.Minute)); !completed {
		t.Fatal("expected focus completion")
	}
	if m.Phase != PhaseShortBreak {
		t.Fatalf("expected short break, got %s", m.Phase)
	}
	if m.Duration != 5*time.Minute {
		t.Fatalf("expected 5m short break, got %v", m.Duration)
	}
	if m.Cycle != 1 {
		t.Fatalf("expected cycle stay 1, got %d", m.Cycle)
	}
	if m.Status != StatusRunning {
		t.Fatalf("expected next phase auto-started, got %s", m.Status)
	}
}

func TestPomodoroFourthFocusToLongBreak(t *testing.T) {
	m := New()
	m.Cycle = 4
	m.Phase = PhaseFocus
	m.Duration = m.Pomodoro.Focus
	m.Remaining = m.Pomodoro.Focus

	t0 := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	m.Start(t0)
	if completed := m.Tick(t0.Add(25 * time.Minute)); !completed {
		t.Fatal("expected focus completion")
	}
	if m.Phase != PhaseLongBreak {
		t.Fatalf("expected long break, got %s", m.Phase)
	}
	if m.Duration != 15*time.Minute {
		t.Fatalf("expected 15m long break, got %v", m.Duration)
	}
	if m.Cycle != 4 {
		t.Fatalf("expected cycle 4, got %d", m.Cycle)
	}
}

func TestPomodoroBreakReturnsToFocus(t *testing.T) {
	t0 := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)

	m := New()
	m.Phase = PhaseShortBreak
	m.Cycle = 2
	m.Duration = m.Pomodoro.ShortBreak
	m.Remaining = m.Pomodoro.ShortBreak
	m.Start(t0)
	if completed := m.Tick(t0.Add(5 * time.Minute)); !completed {
		t.Fatal("expected short break completion")
	}
	if m.Phase != PhaseFocus {
		t.Fatalf("expected focus, got %s", m.Phase)
	}
	if m.Cycle != 3 {
		t.Fatalf("expected cycle 3 after short break, got %d", m.Cycle)
	}

	l := New()
	l.Phase = PhaseLongBreak
	l.Cycle = 4
	l.Duration = l.Pomodoro.LongBreak
	l.Remaining = l.Pomodoro.LongBreak
	l.Start(t0)
	if completed := l.Tick(t0.Add(15 * time.Minute)); !completed {
		t.Fatal("expected long break completion")
	}
	if l.Phase != PhaseFocus {
		t.Fatalf("expected focus, got %s", l.Phase)
	}
	if l.Cycle != 1 {
		t.Fatalf("expected cycle reset to 1 after long break, got %d", l.Cycle)
	}
	if l.Duration != 25*time.Minute {
		t.Fatalf("expected 25m focus, got %v", l.Duration)
	}
}

func TestFormatRemainingBoundaries(t *testing.T) {
	cases := []struct {
		d    time.Duration
		want string
	}{
		{-5 * time.Second, "00:00"},
		{0, "00:00"},
		{59 * time.Second, "00:59"},
		{time.Minute, "01:00"},
		{25 * time.Minute, "25:00"},
		{59*time.Minute + 59*time.Second, "59:59"},
		{time.Hour, "01:00:00"},
		{time.Hour + time.Minute + time.Second, "01:01:01"},
		{2*time.Hour + 3*time.Minute + 4*time.Second, "02:03:04"},
	}
	for _, c := range cases {
		if got := FormatRemaining(c.d); got != c.want {
			t.Errorf("FormatRemaining(%v) = %q, want %q", c.d, got, c.want)
		}
	}
}

func TestProgressFraction(t *testing.T) {
	cases := []struct {
		duration  time.Duration
		remaining time.Duration
		want      float64
	}{
		{10 * time.Minute, 5 * time.Minute, 0.5},
		{10 * time.Minute, 10 * time.Minute, 0},
		{10 * time.Minute, 0, 1},
		{10 * time.Minute, -time.Minute, 1},
		{10 * time.Minute, 20 * time.Minute, 0},
		{0, 5 * time.Minute, 1},
		{-time.Second, 0, 1},
	}
	for _, c := range cases {
		got := ProgressFraction(c.duration, c.remaining)
		if got < c.want-1e-9 || got > c.want+1e-9 {
			t.Errorf("ProgressFraction(%v,%v) = %v, want %v", c.duration, c.remaining, got, c.want)
		}
	}
}

func TestFormatClock(t *testing.T) {
	cases := []struct {
		t    time.Time
		want string
	}{
		{time.Date(2026, 12, 26, 9, 5, 7, 0, time.UTC), "09:05:07"},
		{time.Date(2026, 12, 26, 23, 59, 59, 0, time.UTC), "23:59:59"},
		{time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC), "00:00:00"},
	}
	for _, c := range cases {
		if got := FormatClock(c.t); got != c.want {
			t.Errorf("FormatClock(%v) = %q, want %q", c.t, got, c.want)
		}
	}
}
