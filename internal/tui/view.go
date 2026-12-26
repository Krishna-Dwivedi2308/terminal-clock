package tui

import (
	"fmt"
	"math"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"terminal-clock/internal/timer"
)

type colorMode int

const (
	colorTrue colorMode = iota
	color256
)

func detectColorMode() colorMode {
	ct := strings.ToLower(os.Getenv("COLORTERM"))
	if strings.Contains(ct, "truecolor") || strings.Contains(ct, "24bit") {
		return colorTrue
	}
	return color256
}

type rgb struct{ r, g, b int }

func clamp255(v int) int {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return v
}

func (c rgb) fg(mode colorMode) string {
	if mode == colorTrue {
		return fmt.Sprintf("\x1b[38;2;%d;%d;%dm", clamp255(c.r), clamp255(c.g), clamp255(c.b))
	}
	return fmt.Sprintf("\x1b[38;5;%dm", c.to256())
}

func (c rgb) to256() int {
	ri := (clamp255(c.r)*5 + 127) / 255
	gi := (clamp255(c.g)*5 + 127) / 255
	bi := (clamp255(c.b)*5 + 127) / 255
	return 16 + 36*ri + 6*gi + bi
}

func lerp(a, b rgb, t float64) rgb {
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	return rgb{
		r: int(math.Round(float64(a.r) + (float64(b.r)-float64(a.r))*t)),
		g: int(math.Round(float64(a.g) + (float64(b.g)-float64(a.g))*t)),
		b: int(math.Round(float64(a.b) + (float64(b.b)-float64(a.b))*t)),
	}
}

func scale(c rgb, f float64) rgb {
	return rgb{
		r: clamp255(int(math.Round(float64(c.r) * f))),
		g: clamp255(int(math.Round(float64(c.g) * f))),
		b: clamp255(int(math.Round(float64(c.b) * f))),
	}
}

func fgStyle(s string, c rgb, mode colorMode, bold bool) string {
	prefix := ""
	if bold {
		prefix = "\x1b[1m"
	}
	return prefix + c.fg(mode) + s + "\x1b[0m"
}

var (
	colorStart = rgb{124, 92, 255}
	colorEnd   = rgb{57, 211, 255}
	colorWarm  = rgb{255, 120, 80}
	colorWhite = rgb{255, 255, 255}
	colorDim   = rgb{110, 112, 130}
	colorText  = rgb{225, 227, 240}
	colorMuted = rgb{140, 142, 160}
)

var bigFont = map[byte][5]string{
	'0': {"███", "█ █", "█ █", "█ █", "███"},
	'1': {" █ ", "██ ", " █ ", " █ ", "███"},
	'2': {"███", "  █", "███", "█  ", "███"},
	'3': {"███", "  █", "███", "  █", "███"},
	'4': {"█ █", "█ █", "███", "  █", "  █"},
	'5': {"███", "█  ", "███", "  █", "███"},
	'6': {"███", "█  ", "███", "█ █", "███"},
	'7': {"███", "  █", "  █", "  █", "  █"},
	'8': {"███", "█ █", "███", "█ █", "███"},
	'9': {"███", "█ █", "███", "  █", "███"},
	':': {"   ", " █ ", "   ", " █ ", "   "},
	' ': {"   ", "   ", "   ", "   ", "   "},
}

func renderBig(text string, colors []rgb, mode colorMode) []string {
	rows := make([]string, 5)
	for i := 0; i < len(text); i++ {
		g, ok := bigFont[text[i]]
		if !ok {
			g = bigFont[' ']
		}
		c := colorText
		if i < len(colors) {
			c = colors[i]
		}
		for r := 0; r < 5; r++ {
			rows[r] += fgStyle(g[r], c, mode, false)
			if i < len(text)-1 {
				rows[r] += " "
			}
		}
	}
	return rows
}

func isLowTime(remaining, duration time.Duration) bool {
	if duration <= 0 || remaining <= 0 {
		return false
	}
	return float64(remaining) <= 0.10*float64(duration)
}

func pulseFactor(now time.Time) float64 {
	return 0.5 + 0.5*math.Sin(float64(now.UnixNano())/1e9*6.0)
}

func timerColor(progress float64, low bool, now time.Time) rgb {
	c := lerp(colorStart, colorEnd, progress)
	if low {
		p := pulseFactor(now)
		c = lerp(c, colorWarm, 0.35+0.35*p)
		c = scale(c, 0.65+0.35*p)
	}
	return c
}

func progressBar(fraction float64, width int, low bool, now time.Time, mode colorMode) string {
	if width < 1 {
		width = 1
	}
	filled := int(math.Round(fraction * float64(width)))
	if filled < 0 {
		filled = 0
	}
	if filled > width {
		filled = width
	}
	var b strings.Builder
	for i := 0; i < width; i++ {
		t := float64(i) / float64(max(width-1, 1))
		if i < filled {
			col := lerp(colorStart, colorEnd, t)
			if low {
				p := pulseFactor(now)
				col = lerp(col, colorWarm, 0.35+0.35*p)
			}
			b.WriteString(fgStyle("█", col, mode, false))
		} else {
			b.WriteString(fgStyle("░", colorDim, mode, false))
		}
	}
	return b.String()
}

func (m *Model) View() string {
	w, h := m.width, m.height
	if w <= 0 {
		w = 80
	}
	if h <= 0 {
		h = 24
	}
	mode := m.colorMode

	lines := []string{m.headerText(mode), ""}
	if m.tm.Mode == timer.ModeClock {
		lines = append(lines, m.clockContent(mode)...)
	} else {
		lines = append(lines, m.timerContent(mode)...)
	}
	lines = append(lines, "", m.hints(mode))

	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, strings.Join(lines, "\n"))
}

func (m *Model) headerText(mode colorMode) string {
	parts := []string{"◆ " + m.tm.Mode.String()}
	if m.tm.Mode != timer.ModeClock && m.tm.Status == timer.StatusPaused {
		parts = append(parts, "paused")
	}
	if m.tm.Mode == timer.ModePomodoro && m.tm.Phase != "" {
		parts = append(parts, m.tm.Phase.Label())
		parts = append(parts, fmt.Sprintf("Cycle %d/%d", m.tm.Cycle, m.tm.Pomodoro.CyclesBeforeLongBreak))
	}
	if m.tm.Muted {
		parts = append(parts, "muted")
	}
	return fgStyle(strings.Join(parts, " · "), colorMuted, mode, true)
}

func (m *Model) timerContent(mode colorMode) []string {
	var lines []string
	rem := m.tm.RemainingAt(m.now)
	progress := timer.ProgressFraction(m.tm.Duration, rem)
	low := m.tm.Status == timer.StatusRunning && isLowTime(rem, m.tm.Duration)

	if m.completedAt.IsZero() && m.pickerEditable() {
		text := m.pickerText()
		lines = append(lines, renderBig(text, m.pickerColors(text), mode)...)
		lines = append(lines, "")
		lines = append(lines, fgStyle("← → select field · ↑ ↓ adjust", colorMuted, mode, false))
		return lines
	}

	if !m.completedAt.IsZero() {
		text := timer.FormatRemaining(rem)
		colors := make([]rgb, len(text))
		for i := range colors {
			colors[i] = m.completionColor()
		}
		lines = append(lines, renderBig(text, colors, mode)...)
		lines = append(lines, "")
		lines = append(lines, fgStyle("✦ TIME'S UP ✦", m.completionColor(), mode, true))
		return lines
	}

	text := timer.FormatRemaining(rem)
	col := timerColor(progress, low, m.now)
	colors := make([]rgb, len(text))
	for i := range colors {
		colors[i] = col
	}
	lines = append(lines, renderBig(text, colors, mode)...)
	lines = append(lines, "")

	barWidth := 40
	if m.width > 0 {
		bw := m.width - 16
		if bw < 10 {
			bw = 10
		}
		if bw > 50 {
			bw = 50
		}
		barWidth = bw
	}
	bar := "[" + progressBar(progress, barWidth, low, m.now, mode) + "] " + fmt.Sprintf("%3.0f%%", progress*100)
	lines = append(lines, bar)
	if m.tm.Status == timer.StatusPaused {
		lines = append(lines, "")
		lines = append(lines, fgStyle("paused", colorMuted, mode, false))
	}
	return lines
}

func (m *Model) completionColor() rgb {
	p := 0.5 + 0.5*math.Sin(m.now.Sub(m.completedAt).Seconds()*12)
	return lerp(colorWarm, colorWhite, p)
}

func (m *Model) pickerText() string {
	return fmt.Sprintf("%02d:%02d:%02d", m.picker.Hours, m.picker.Minutes, m.picker.Seconds)
}

func pickerFieldForIndex(i int) timer.PickerField {
	switch {
	case i < 2:
		return timer.FieldHours
	case i < 5:
		return timer.FieldMinutes
	default:
		return timer.FieldSeconds
	}
}

func (m *Model) pickerColors(text string) []rgb {
	colors := make([]rgb, len(text))
	accent := lerp(colorStart, colorEnd, 0.5)
	for i := range text {
		if pickerFieldForIndex(i) == m.picker.Field {
			colors[i] = accent
		} else {
			colors[i] = colorDim
		}
	}
	return colors
}

func (m *Model) clockContent(mode colorMode) []string {
	text := timer.FormatClock(m.now)
	frac := float64(m.now.Second()) / 60.0
	col := lerp(colorStart, colorEnd, frac)
	colors := make([]rgb, len(text))
	for i := range colors {
		colors[i] = col
	}
	lines := renderBig(text, colors, mode)
	lines = append(lines, "")
	lines = append(lines, fgStyle(m.now.Format("Mon, 02 Jan 2006"), colorMuted, mode, false))
	return lines
}

func (m *Model) hints(mode colorMode) string {
	var hint string
	switch {
	case m.alarm != nil && m.alarm.Playing():
		hint = "Space dismiss alarm · m mute · q quit"
	case m.tm.Mode == timer.ModeClock:
		hint = "Tab / 1 2 3 mode · m mute · q quit"
	case m.pickerEditable():
		hint = "←→ field · ↑↓ adjust · Space start · Tab mode · m mute · q quit"
	default:
		hint = "Space start/pause · r reset · Tab mode · m mute · q quit"
	}
	return fgStyle(hint, colorDim, mode, false)
}
