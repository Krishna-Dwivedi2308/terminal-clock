package state

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestWriteAndReadPayload(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "terminal-clock", "state.json")
	w := NewWriter(path)

	p := Payload{
		Mode:             "pomodoro",
		Status:           "running",
		Phase:            "focus",
		DurationSeconds:  1500,
		RemainingSeconds: 1200,
		EndsAt:           1798291200,
		Muted:            false,
		UpdatedAt:        1798289400,
	}
	if err := w.Write(p); err != nil {
		t.Fatalf("Write returned error: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	var got Payload
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if got != p {
		t.Fatalf("round-trip mismatch: got %+v want %+v", got, p)
	}

	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("raw unmarshal: %v", err)
	}
	for _, key := range []string{"mode", "status", "phase", "duration_seconds", "remaining_seconds", "ends_at", "muted", "updated_at"} {
		if _, ok := raw[key]; !ok {
			t.Errorf("missing expected JSON key %q", key)
		}
	}

	entries, _ := os.ReadDir(filepath.Dir(path))
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".tmp" {
			t.Errorf("leftover temp file: %s", e.Name())
		}
	}
}

func TestConcurrentReadsNeverObservePartialWrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	w := NewWriter(path)

	if err := w.Write(Payload{Mode: "countdown", Status: "idle"}); err != nil {
		t.Fatalf("initial write: %v", err)
	}

	stop := make(chan struct{})
	var wg sync.WaitGroup
	var writeErr error

	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			p := Payload{
				Mode:             "pomodoro",
				Status:           "running",
				Phase:            "focus",
				DurationSeconds:  1500,
				RemainingSeconds: 1500 - i%1500,
				EndsAt:           int64(1798291200 + i),
				UpdatedAt:        int64(1798289400 + i),
			}
			if err := w.Write(p); err != nil {
				writeErr = fmt.Errorf("write %d: %w", i, err)
				return
			}
		}
	}()

	for i := 0; i < 300; i++ {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %d: %v", i, err)
		}
		var p Payload
		if err := json.Unmarshal(data, &p); err != nil {
			t.Fatalf("observed partial/invalid document on read %d: %v\n%s", i, err, data)
		}
	}
	close(stop)
	wg.Wait()
	if writeErr != nil {
		t.Fatalf("writer error: %v", writeErr)
	}
}

func TestPathResolution(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", "/run/user/1000")
	want := filepath.Join("/run/user/1000", "terminal-clock", "state.json")
	if got := Path(); got != want {
		t.Fatalf("Path() with XDG_RUNTIME_DIR = %q, want %q", got, want)
	}

	t.Setenv("XDG_RUNTIME_DIR", "")
	wantFallback := filepath.Join("/tmp", fmt.Sprintf("terminal-clock-%d", os.Getuid()), "state.json")
	if got := Path(); got != wantFallback {
		t.Fatalf("Path() fallback = %q, want %q", got, wantFallback)
	}
}
