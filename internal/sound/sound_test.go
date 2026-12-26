package sound

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type finishedProcess struct{}

func (finishedProcess) Wait() error { return nil }
func (finishedProcess) Kill() error { return nil }

type blockingProcess struct {
	done     chan struct{}
	once     sync.Once
	killed   atomic.Bool
	killCall atomic.Int32
}

func newBlockingProcess() *blockingProcess {
	return &blockingProcess{done: make(chan struct{})}
}

func (p *blockingProcess) Wait() error {
	<-p.done
	return nil
}

func (p *blockingProcess) Kill() error {
	p.killed.Store(true)
	p.killCall.Add(1)
	p.once.Do(func() { close(p.done) })
	return nil
}

func testAlarm() *Alarm {
	a := NewAlarm()
	a.soundFile = "/fake/sound.oga"
	a.lookPath = func(name string) (string, error) {
		if name == "pw-play" {
			return "/usr/bin/pw-play", nil
		}
		return "", errors.New("not found")
	}
	a.retryDelay = time.Millisecond
	a.notify = func(string, string) {}
	a.bell = io.Discard
	return a
}

func TestFindPlayerSelectionOrder(t *testing.T) {
	file := "/usr/share/sounds/freedesktop/stereo/alarm-clock-elapsed.oga"
	have := func(names ...string) func(string) (string, error) {
		set := map[string]bool{}
		for _, n := range names {
			set[n] = true
		}
		return func(n string) (string, error) {
			if set[n] {
				return "/usr/bin/" + n, nil
			}
			return "", errors.New("not found")
		}
	}

	p, ok := FindPlayer(have("pw-play", "canberra-gtk-play", "gst-launch-1.0"), file)
	if !ok || p.Name != "pw-play" {
		t.Fatalf("expected pw-play preferred, got %q ok=%v", p.Name, ok)
	}
	if len(p.Args) != 1 || p.Args[0] != file {
		t.Fatalf("unexpected pw-play args: %v", p.Args)
	}

	p, ok = FindPlayer(have("canberra-gtk-play", "gst-launch-1.0"), file)
	if !ok || p.Name != "canberra-gtk-play" {
		t.Fatalf("expected canberra-gtk-play when pw-play missing, got %q ok=%v", p.Name, ok)
	}
	if len(p.Args) != 2 || p.Args[0] != "-f" || p.Args[1] != file {
		t.Fatalf("unexpected canberra args: %v", p.Args)
	}

	p, ok = FindPlayer(have("gst-launch-1.0"), file)
	if !ok || p.Name != "gst-launch-1.0" {
		t.Fatalf("expected gst-launch-1.0 fallback, got %q ok=%v", p.Name, ok)
	}
	if len(p.Args) != 3 || p.Args[1] != "playbin" || p.Args[2] != "uri=file://"+file {
		t.Fatalf("unexpected gst args: %v", p.Args)
	}

	if _, ok := FindPlayer(have(), file); ok {
		t.Fatal("expected no player when none exist")
	}
}

func TestSoundFile(t *testing.T) {
	if got := SoundFile(""); got != FreedesktopSoundDir+"/"+DefaultSoundName {
		t.Fatalf("default sound path = %q", got)
	}
	if got := SoundFile("bell"); got != FreedesktopSoundDir+"/bell.oga" {
		t.Fatalf("name without ext = %q", got)
	}
	if got := SoundFile("complete.oga"); got != FreedesktopSoundDir+"/complete.oga" {
		t.Fatalf("name with ext = %q", got)
	}
	if got := SoundFile("/abs/path.oga"); got != "/abs/path.oga" {
		t.Fatalf("absolute path = %q", got)
	}
}

func TestAlarmLoopsUntilStopped(t *testing.T) {
	a := testAlarm()
	var count atomic.Int32
	a.spawn = func(string, []string) (process, error) {
		count.Add(1)
		return finishedProcess{}, nil
	}

	a.Start()
	deadline := time.Now().Add(2 * time.Second)
	for count.Load() < 3 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if count.Load() < 3 {
		t.Fatalf("expected alarm to loop, spawn count=%d", count.Load())
	}
	if !a.Playing() {
		t.Fatal("expected Playing() true while looping")
	}

	a.Stop()
	if a.Playing() {
		t.Fatal("expected Playing() false after Stop")
	}
	after := count.Load()
	time.Sleep(20 * time.Millisecond)
	if got := count.Load(); got != after {
		t.Fatalf("spawn continued after Stop: %d -> %d", after, got)
	}
}

func TestStopKillsActiveProcess(t *testing.T) {
	a := testAlarm()
	procs := make(chan *blockingProcess, 1)
	a.spawn = func(string, []string) (process, error) {
		p := newBlockingProcess()
		procs <- p
		return p, nil
	}

	a.Start()
	var p *blockingProcess
	select {
	case p = <-procs:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for spawn")
	}

	a.Stop()
	if !p.killed.Load() {
		t.Fatal("expected active process to be killed on Stop")
	}
	if a.Playing() {
		t.Fatal("expected not playing after Stop")
	}
}

func TestFallbackBellAndNotification(t *testing.T) {
	a := testAlarm()
	a.lookPath = func(string) (string, error) { return "", errors.New("none") }
	var bell bytes.Buffer
	a.bell = &bell
	notified := make(chan string, 1)
	a.notify = func(summary, body string) { notified <- summary }

	a.Start()
	select {
	case <-notified:
	case <-time.After(time.Second):
		t.Fatal("expected desktop notification on fallback")
	}
	if bell.String() != "\a" {
		t.Fatalf("expected terminal bell, got %q", bell.String())
	}

	deadline := time.Now().Add(time.Second)
	for a.Playing() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if a.Playing() {
		t.Fatal("fallback should finish without looping")
	}
}

func TestMuteSuppressesAndStops(t *testing.T) {
	a := testAlarm()
	var count atomic.Int32
	procs := make(chan *blockingProcess, 8)
	a.spawn = func(string, []string) (process, error) {
		count.Add(1)
		p := newBlockingProcess()
		procs <- p
		return p, nil
	}

	a.Start()
	var p *blockingProcess
	select {
	case p = <-procs:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for spawn")
	}

	if muted := a.ToggleMute(); !muted {
		t.Fatal("expected ToggleMute to return true")
	}
	if a.Playing() {
		t.Fatal("mute should stop active playback")
	}
	if !p.killed.Load() {
		t.Fatal("mute should kill the active process")
	}

	before := count.Load()
	a.Start()
	time.Sleep(15 * time.Millisecond)
	if a.Playing() || count.Load() != before {
		t.Fatalf("muted Start should not play (playing=%v spawns=%d)", a.Playing(), count.Load()-before)
	}

	if muted := a.ToggleMute(); muted {
		t.Fatal("expected ToggleMute to return false")
	}
	a.Start()
	select {
	case <-procs:
	case <-time.After(time.Second):
		t.Fatal("expected playback after unmute")
	}
	a.Stop()
}

func TestSpawnFailureFallsBack(t *testing.T) {
	a := testAlarm()
	a.spawn = func(string, []string) (process, error) { return nil, errors.New("exec failed") }
	var bell bytes.Buffer
	a.bell = &bell
	notified := make(chan struct{}, 1)
	a.notify = func(string, string) { notified <- struct{}{} }

	a.Start()
	select {
	case <-notified:
	case <-time.After(time.Second):
		t.Fatal("expected fallback notification when spawn fails")
	}
	if !strings.Contains(bell.String(), "\a") {
		t.Fatalf("expected bell on spawn failure, got %q", bell.String())
	}
	a.Stop()
}
