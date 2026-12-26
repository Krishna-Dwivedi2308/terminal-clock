package tui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"terminal-clock/internal/state"
	"terminal-clock/internal/timer"
)

type fakeAlarm struct {
	playing bool
	muted   bool
	starts  int
	stops   int
	toggles int
}

func (f *fakeAlarm) Start() {
	f.starts++
	if !f.muted {
		f.playing = true
	}
}

func (f *fakeAlarm) Stop() {
	f.stops++
	f.playing = false
}

func (f *fakeAlarm) ToggleMute() bool {
	f.toggles++
	f.muted = !f.muted
	if f.muted {
		f.playing = false
	}
	return f.muted
}

func (f *fakeAlarm) Muted() bool   { return f.muted }
func (f *fakeAlarm) Playing() bool { return f.playing }

type fakeWriter struct {
	payloads []state.Payload
}

func (w *fakeWriter) Write(p state.Payload) error {
	w.payloads = append(w.payloads, p)
	return nil
}

func newTestModel(t *testing.T) (*Model, *fakeAlarm, *fakeWriter) {
	t.Helper()
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	m := New()
	fa := &fakeAlarm{}
	fw := &fakeWriter{}
	m.alarm = fa
	m.writer = fw
	m.width, m.height = 100, 40
	m.colorMode = colorTrue
	m.now = time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	return m, fa, fw
}

func sendKey(m *Model, k tea.KeyMsg) tea.Cmd {
	_, cmd := m.Update(k)
	return cmd
}

func runeKey(s string) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func TestModeSwitchingAndScreenContent(t *testing.T) {
	m, _, _ := newTestModel(t)

	if m.tm.Mode != timer.ModePomodoro {
		t.Fatalf("expected pomodoro default, got %s", m.tm.Mode)
	}
	view := m.View()
	for _, want := range []string{"Pomodoro", "Focus", "Cycle 1/4"} {
		if !strings.Contains(view, want) {
			t.Errorf("pomodoro view missing %q", want)
		}
	}

	sendKey(m, runeKey("2"))
	if m.tm.Mode != timer.ModeCountdown {
		t.Fatalf("expected countdown after key 2, got %s", m.tm.Mode)
	}
	view = m.View()
	if !strings.Contains(view, "Countdown") {
		t.Error("countdown view missing Countdown label")
	}
	if !strings.Contains(view, "◆") {
		t.Error("active mode marker missing")
	}

	sendKey(m, runeKey("3"))
	if m.tm.Mode != timer.ModeClock {
		t.Fatalf("expected clock after key 3, got %s", m.tm.Mode)
	}
	view = m.View()
	if !strings.Contains(view, "Clock") {
		t.Error("clock view missing Clock label")
	}
	if !strings.Contains(view, "Sat, 26 Dec 2026") {
		t.Error("clock view missing date")
	}

	sendKey(m, tea.KeyMsg{Type: tea.KeyTab})
	if m.tm.Mode != timer.ModePomodoro {
		t.Fatalf("tab from clock should wrap to pomodoro, got %s", m.tm.Mode)
	}
	sendKey(m, tea.KeyMsg{Type: tea.KeyTab})
	if m.tm.Mode != timer.ModeCountdown {
		t.Fatalf("tab from pomodoro should go to countdown, got %s", m.tm.Mode)
	}
	sendKey(m, tea.KeyMsg{Type: tea.KeyTab})
	if m.tm.Mode != timer.ModeClock {
		t.Fatalf("tab from countdown should go to clock, got %s", m.tm.Mode)
	}
}

func TestPickerArrowKeysAdjustDuration(t *testing.T) {
	m, _, _ := newTestModel(t)
	m.switchMode(timer.ModeCountdown)

	if m.picker.Hours != 0 || m.picker.Minutes != 5 || m.picker.Seconds != 0 {
		t.Fatalf("expected picker 00:05:00, got %02d:%02d:%02d", m.picker.Hours, m.picker.Minutes, m.picker.Seconds)
	}

	sendKey(m, tea.KeyMsg{Type: tea.KeyRight})
	if m.picker.Field != timer.FieldMinutes {
		t.Fatalf("right arrow should select minutes, got %d", m.picker.Field)
	}
	sendKey(m, tea.KeyMsg{Type: tea.KeyUp})
	if m.picker.Minutes != 6 {
		t.Fatalf("up should increment minutes to 6, got %d", m.picker.Minutes)
	}
	if m.tm.Countdown != 6*time.Minute || m.tm.Duration != 6*time.Minute {
		t.Fatalf("timer duration should follow picker, got countdown=%v duration=%v", m.tm.Countdown, m.tm.Duration)
	}

	sendKey(m, tea.KeyMsg{Type: tea.KeyDown})
	sendKey(m, tea.KeyMsg{Type: tea.KeyDown})
	if m.picker.Minutes != 4 {
		t.Fatalf("down twice should decrement minutes to 4, got %d", m.picker.Minutes)
	}

	sendKey(m, tea.KeyMsg{Type: tea.KeyLeft})
	if m.picker.Field != timer.FieldHours {
		t.Fatalf("left arrow should select hours, got %d", m.picker.Field)
	}
	sendKey(m, tea.KeyMsg{Type: tea.KeyDown})
	if m.picker.Hours != 0 {
		t.Fatalf("hours should clamp at 0, got %d", m.picker.Hours)
	}

	sendKey(m, tea.KeyMsg{Type: tea.KeyRight})
	sendKey(m, tea.KeyMsg{Type: tea.KeyRight})
	sendKey(m, tea.KeyMsg{Type: tea.KeyDown})
	if m.picker.Seconds != 0 {
		t.Fatalf("seconds should clamp at 0, got %d", m.picker.Seconds)
	}
}

func TestArrowsIgnoredWhileRunning(t *testing.T) {
	m, _, _ := newTestModel(t)
	m.switchMode(timer.ModeCountdown)
	m.tm.Start(m.now)
	before := m.tm.Duration

	sendKey(m, tea.KeyMsg{Type: tea.KeyRight})
	sendKey(m, tea.KeyMsg{Type: tea.KeyUp})

	if m.picker.Field != timer.FieldHours {
		t.Errorf("picker field should not change while running")
	}
	if m.tm.Duration != before {
		t.Errorf("duration should not change while running")
	}
}

func TestSpaceStartPauseAndReset(t *testing.T) {
	m, fa, _ := newTestModel(t)
	m.switchMode(timer.ModeCountdown)

	sendKey(m, tea.KeyMsg{Type: tea.KeySpace})
	if m.tm.Status != timer.StatusRunning {
		t.Fatalf("space should start timer, got %s", m.tm.Status)
	}

	sendKey(m, tea.KeyMsg{Type: tea.KeySpace})
	if m.tm.Status != timer.StatusPaused {
		t.Fatalf("space should pause timer, got %s", m.tm.Status)
	}
	if !strings.Contains(m.View(), "paused") {
		t.Error("view should indicate paused state")
	}

	sendKey(m, runeKey("r"))
	if m.tm.Status != timer.StatusIdle {
		t.Fatalf("r should reset to idle, got %s", m.tm.Status)
	}
	if m.tm.Remaining != m.tm.Duration {
		t.Fatalf("reset should restore remaining to duration, got %v vs %v", m.tm.Remaining, m.tm.Duration)
	}
	if fa.stops == 0 {
		t.Error("reset should stop any alarm")
	}
}

func TestSpaceDismissesPlayingAlarm(t *testing.T) {
	m, fa, _ := newTestModel(t)
	m.switchMode(timer.ModeCountdown)
	fa.playing = true
	fa.starts = 0
	fa.stops = 0
	if !strings.Contains(m.View(), "dismiss alarm") {
		t.Fatal("alarm playing view should show dismiss hint")
	}

	sendKey(m, tea.KeyMsg{Type: tea.KeySpace})
	if fa.playing {
		t.Fatal("space should dismiss playing alarm")
	}
	if fa.stops != 1 {
		t.Fatalf("expected one stop call, got %d", fa.stops)
	}
	if m.tm.Status == timer.StatusRunning {
		t.Error("dismissing the alarm should not start the timer")
	}
}

func TestMuteToggle(t *testing.T) {
	m, fa, _ := newTestModel(t)

	sendKey(m, runeKey("m"))
	if !m.tm.Muted || !fa.Muted() {
		t.Fatal("m should mute")
	}
	if !strings.Contains(m.View(), "muted") {
		t.Error("view should reflect muted state")
	}

	sendKey(m, runeKey("m"))
	if m.tm.Muted || fa.Muted() {
		t.Fatal("m again should unmute")
	}
}

func TestQuitKeysCleanup(t *testing.T) {
	keys := []tea.KeyMsg{
		runeKey("q"),
		{Type: tea.KeyEsc},
		{Type: tea.KeyCtrlC},
	}
	for _, k := range keys {
		m, fa, fw := newTestModel(t)
		fa.playing = true
		cmd := sendKey(m, k)
		if cmd == nil {
			t.Fatalf("key %q should return quit command", k.String())
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Fatalf("key %q should return QuitMsg", k.String())
		}
		if fa.playing || fa.stops == 0 {
			t.Errorf("key %q should stop alarm on quit", k.String())
		}
		if len(fw.payloads) == 0 || fw.payloads[len(fw.payloads)-1].Status != string(timer.StatusIdle) {
			t.Errorf("key %q should publish idle state on cleanup", k.String())
		}
	}
}

func TestCompletionStartsAlarmAndAnimation(t *testing.T) {
	m, fa, _ := newTestModel(t)
	base := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	m.tm.SetMode(timer.ModeCountdown)
	m.tm.SetCountdownDuration(time.Second)
	m.tm.Start(base)
	m.now = base

	m.Update(tickMsg(base.Add(time.Second)))

	if fa.starts != 1 {
		t.Fatalf("expected alarm Start once, got %d", fa.starts)
	}
	if !fa.playing {
		t.Fatal("alarm should be playing after completion")
	}
	if m.completedAt.IsZero() {
		t.Fatal("completion animation should be active")
	}
	if !strings.Contains(m.View(), "TIME'S UP") {
		t.Error("completion view should show TIME'S UP")
	}

	m.Update(tickMsg(base.Add(4 * time.Second)))
	if !m.completedAt.IsZero() {
		t.Error("completion animation should clear after its duration")
	}
	if strings.Contains(m.View(), "TIME'S UP") {
		t.Error("TIME'S UP should disappear after animation")
	}
}

func TestPomodoroCompletionStartsAlarmAndAdvances(t *testing.T) {
	m, fa, _ := newTestModel(t)
	base := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	m.tm.Start(base)
	m.now = base

	m.Update(tickMsg(base.Add(25 * time.Minute)))

	if fa.starts != 1 {
		t.Fatalf("expected alarm Start on phase completion, got %d", fa.starts)
	}
	if m.tm.Phase != timer.PhaseShortBreak {
		t.Fatalf("expected short break after focus, got %s", m.tm.Phase)
	}
}

func TestStatePublishedOnChangesAndWhileRunning(t *testing.T) {
	m, _, fw := newTestModel(t)
	m.switchMode(timer.ModeCountdown)

	n := len(fw.payloads)
	if n == 0 || fw.payloads[n-1].Mode != "countdown" {
		t.Fatalf("mode change should publish countdown payload, got %+v", fw.payloads)
	}

	sendKey(m, tea.KeyMsg{Type: tea.KeySpace})
	p := fw.payloads[len(fw.payloads)-1]
	if p.Status != "running" {
		t.Fatalf("start should publish running status, got %s", p.Status)
	}
	if p.EndsAt == 0 {
		t.Error("running payload should include ends_at")
	}

	before := len(fw.payloads)
	m.now = m.tm.EndsAt.Add(-4*time.Minute - 500*time.Millisecond)
	m.Update(tickMsg(m.now))
	if len(fw.payloads) <= before {
		t.Error("tick while running should publish updated state")
	}

	sendKey(m, tea.KeyMsg{Type: tea.KeySpace})
	p = fw.payloads[len(fw.payloads)-1]
	if p.Status != "paused" {
		t.Fatalf("pause should publish paused status, got %s", p.Status)
	}
	if p.EndsAt != 0 {
		t.Errorf("paused payload should have ends_at 0, got %d", p.EndsAt)
	}
}

func TestColorModesAndFallback(t *testing.T) {
	t.Setenv("COLORTERM", "truecolor")
	if detectColorMode() != colorTrue {
		t.Error("expected truecolor mode")
	}
	t.Setenv("COLORTERM", "24bit")
	if detectColorMode() != colorTrue {
		t.Error("expected truecolor for 24bit")
	}
	t.Setenv("COLORTERM", "")
	if detectColorMode() != color256 {
		t.Error("expected 256 fallback without COLORTERM")
	}

	red := rgb{255, 0, 0}
	if got := red.fg(colorTrue); got != "\x1b[38;2;255;0;0m" {
		t.Errorf("truecolor sequence = %q", got)
	}
	if got := red.fg(color256); got != "\x1b[38;5;196m" {
		t.Errorf("256 color sequence = %q", got)
	}

	m, _, _ := newTestModel(t)
	m.colorMode = color256
	v256 := m.View()
	if !strings.Contains(v256, "\x1b[38;5;") {
		t.Error("256 mode view should use 38;5 sequences")
	}
	if strings.Contains(v256, "38;2;") {
		t.Error("256 mode view must not contain truecolor sequences")
	}

	m.colorMode = colorTrue
	vTrue := m.View()
	if !strings.Contains(vTrue, "\x1b[38;2;") {
		t.Error("truecolor view should use 38;2 sequences")
	}
}

func TestProgressBarReflectsElapsedFraction(t *testing.T) {
	now := time.Unix(0, 0)
	bar := progressBar(0.5, 10, false, now, colorTrue)
	if got := strings.Count(bar, "█"); got != 5 {
		t.Errorf("50%% bar filled blocks = %d, want 5", got)
	}
	if got := strings.Count(bar, "░"); got != 5 {
		t.Errorf("50%% bar empty blocks = %d, want 5", got)
	}
	if got := strings.Count(progressBar(0, 10, false, now, colorTrue), "█"); got != 0 {
		t.Errorf("0%% bar filled = %d, want 0", got)
	}
	if got := strings.Count(progressBar(1, 10, false, now, colorTrue), "█"); got != 10 {
		t.Errorf("100%% bar filled = %d, want 10", got)
	}

	frac := timer.ProgressFraction(10*time.Minute, 5*time.Minute)
	if frac != 0.5 {
		t.Fatalf("10m timer at 5m remaining progress = %v, want 0.5", frac)
	}
}

func TestLowTimePulseBoundary(t *testing.T) {
	if !isLowTime(10*time.Second, 100*time.Second) {
		t.Error("exactly 10% remaining should be low time")
	}
	if isLowTime(11*time.Second, 100*time.Second) {
		t.Error("above 10% remaining should not be low time")
	}
	if isLowTime(0, 100*time.Second) {
		t.Error("zero remaining should not trigger running pulse")
	}
	if isLowTime(10*time.Second, 0) {
		t.Error("zero duration should not be low time")
	}

	now := time.Unix(0, 0)
	if timerColor(0.5, true, now) == timerColor(0.5, false, now) {
		t.Error("low-time color should differ from normal color")
	}
}

func TestBigDigitsRender(t *testing.T) {
	rows := renderBig("1:23", []rgb{colorText, colorText, colorText, colorText}, colorTrue)
	if len(rows) != 5 {
		t.Fatalf("expected 5 rows, got %d", len(rows))
	}
	for i, r := range rows {
		if !strings.Contains(r, "█") {
			t.Errorf("row %d missing block glyphs: %q", i, r)
		}
		if !strings.Contains(r, "\x1b[38;2;") {
			t.Errorf("row %d missing color sequence", i)
		}
	}
}

func TestViewFillsTerminalAndResizes(t *testing.T) {
	m, _, _ := newTestModel(t)
	m.width, m.height = 80, 24

	view := m.View()
	if got := strings.Count(view, "\n") + 1; got != 24 {
		t.Errorf("view lines = %d, want 24", got)
	}

	m.Update(tea.WindowSizeMsg{Width: 120, Height: 50})
	if m.width != 120 || m.height != 50 {
		t.Fatalf("resize not applied: %dx%d", m.width, m.height)
	}
	view = m.View()
	if got := strings.Count(view, "\n") + 1; got != 50 {
		t.Errorf("resized view lines = %d, want 50", got)
	}
}

func TestHintsAlwaysVisible(t *testing.T) {
	m, _, _ := newTestModel(t)
	if !strings.Contains(m.View(), "q quit") {
		t.Error("picker view missing quit hint")
	}
	m.switchMode(timer.ModeClock)
	if !strings.Contains(m.View(), "Tab / 1 2 3 mode") {
		t.Error("clock view missing mode hint")
	}
	m.switchMode(timer.ModeCountdown)
	sendKey(m, tea.KeyMsg{Type: tea.KeySpace})
	if !strings.Contains(m.View(), "Space start/pause") {
		t.Error("running view missing start/pause hint")
	}
}

func TestPickerFieldForIndex(t *testing.T) {
	cases := map[int]timer.PickerField{
		0: timer.FieldHours,
		1: timer.FieldHours,
		3: timer.FieldMinutes,
		4: timer.FieldMinutes,
		6: timer.FieldSeconds,
		7: timer.FieldSeconds,
	}
	for idx, want := range cases {
		if got := pickerFieldForIndex(idx); got != want {
			t.Errorf("pickerFieldForIndex(%d) = %v, want %v", idx, got, want)
		}
	}
}
