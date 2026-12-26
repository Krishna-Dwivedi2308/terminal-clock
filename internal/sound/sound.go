package sound

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

const (
	DefaultSoundName    = "alarm-clock-elapsed.oga"
	FreedesktopSoundDir = "/usr/share/sounds/freedesktop/stereo"
)

func SoundFile(name string) string {
	if name == "" {
		name = DefaultSoundName
	}
	if filepath.IsAbs(name) {
		return name
	}
	if filepath.Ext(name) == "" {
		name += ".oga"
	}
	return filepath.Join(FreedesktopSoundDir, name)
}

type Player struct {
	Name string
	Args []string
}

type playerSpec struct {
	name string
	args func(file string) []string
}

var playerChain = []playerSpec{
	{"pw-play", func(f string) []string { return []string{f} }},
	{"canberra-gtk-play", func(f string) []string { return []string{"-f", f} }},
	{"gst-launch-1.0", func(f string) []string { return []string{"-q", "playbin", "uri=file://" + f} }},
}

func FindPlayer(lookPath func(string) (string, error), soundFile string) (Player, bool) {
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	for _, spec := range playerChain {
		if _, err := lookPath(spec.name); err == nil {
			return Player{Name: spec.name, Args: spec.args(soundFile)}, true
		}
	}
	return Player{}, false
}

type process interface {
	Wait() error
	Kill() error
}

type execProcess struct {
	cmd *exec.Cmd
}

func (p execProcess) Wait() error { return p.cmd.Wait() }

func (p execProcess) Kill() error {
	if p.cmd.Process != nil {
		return p.cmd.Process.Kill()
	}
	return nil
}

func execSpawn(name string, args []string) (process, error) {
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return execProcess{cmd: cmd}, nil
}

func notifySend(summary, body string) {
	path, err := exec.LookPath("notify-send")
	if err != nil {
		return
	}
	cmd := exec.Command(path, summary, body)
	if err := cmd.Start(); err != nil {
		return
	}
	go func() { _ = cmd.Wait() }()
}

type Alarm struct {
	soundFile string
	muted     bool

	mu      sync.Mutex
	active  bool
	stopCh  chan struct{}
	doneCh  chan struct{}
	current process

	lookPath   func(string) (string, error)
	spawn      func(name string, args []string) (process, error)
	notify     func(summary, body string)
	bell       io.Writer
	retryDelay time.Duration
}

func NewAlarm() *Alarm {
	return &Alarm{
		soundFile:  SoundFile(""),
		lookPath:   exec.LookPath,
		spawn:      execSpawn,
		notify:     notifySend,
		bell:       os.Stdout,
		retryDelay: 400 * time.Millisecond,
	}
}

func (a *Alarm) SoundFile() string {
	return a.soundFile
}

func (a *Alarm) SetSoundFile(name string) {
	a.mu.Lock()
	a.soundFile = SoundFile(name)
	a.mu.Unlock()
}

func (a *Alarm) Muted() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.muted
}

func (a *Alarm) Playing() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.active
}

func (a *Alarm) SetMuted(m bool) {
	a.mu.Lock()
	a.muted = m
	a.mu.Unlock()
	if m {
		a.Stop()
	}
}

func (a *Alarm) ToggleMute() bool {
	a.mu.Lock()
	a.muted = !a.muted
	muted := a.muted
	a.mu.Unlock()
	if muted {
		a.Stop()
	}
	return muted
}

func (a *Alarm) Start() {
	a.mu.Lock()
	if a.muted || a.active {
		a.mu.Unlock()
		return
	}
	stop := make(chan struct{})
	done := make(chan struct{})
	a.stopCh = stop
	a.doneCh = done
	a.active = true
	a.mu.Unlock()
	go a.loop(stop, done)
}

func (a *Alarm) Stop() {
	a.mu.Lock()
	if !a.active {
		a.mu.Unlock()
		return
	}
	stop := a.stopCh
	done := a.doneCh
	a.active = false
	a.stopCh = nil
	a.doneCh = nil
	a.mu.Unlock()
	close(stop)
	<-done
}

func (a *Alarm) loop(stop, done chan struct{}) {
	defer close(done)

	a.mu.Lock()
	file := a.soundFile
	a.mu.Unlock()

	player, ok := FindPlayer(a.lookPath, file)
	if !ok {
		a.emitFallback()
		a.clearActive(stop)
		return
	}

	for {
		select {
		case <-stop:
			a.clearActive(stop)
			return
		default:
		}

		proc, err := a.spawn(player.Name, player.Args)
		if err != nil {
			a.emitFallback()
			a.clearActive(stop)
			return
		}
		a.setCurrent(proc)

		exited := make(chan struct{})
		go func(p process) {
			_ = p.Wait()
			close(exited)
		}(proc)

		select {
		case <-stop:
			_ = proc.Kill()
			<-exited
			a.clearCurrent(proc)
			a.clearActive(stop)
			return
		case <-exited:
			a.clearCurrent(proc)
		}

		timer := time.NewTimer(a.retryDelay)
		select {
		case <-stop:
			timer.Stop()
			a.clearActive(stop)
			return
		case <-timer.C:
		}
	}
}

func (a *Alarm) emitFallback() {
	if a.bell != nil {
		fmt.Fprint(a.bell, "\a")
	}
	if a.notify != nil {
		a.notify("Timer finished", "Your timer has reached zero")
	}
}

func (a *Alarm) setCurrent(p process) {
	a.mu.Lock()
	a.current = p
	a.mu.Unlock()
}

func (a *Alarm) clearCurrent(p process) {
	a.mu.Lock()
	if a.current == p {
		a.current = nil
	}
	a.mu.Unlock()
}

func (a *Alarm) clearActive(stop chan struct{}) {
	a.mu.Lock()
	if a.stopCh == stop {
		a.active = false
		a.stopCh = nil
		a.doneCh = nil
	}
	a.mu.Unlock()
}
