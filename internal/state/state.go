package state

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

type Payload struct {
	Mode             string `json:"mode"`
	Status           string `json:"status"`
	Phase            string `json:"phase"`
	DurationSeconds  int    `json:"duration_seconds"`
	RemainingSeconds int    `json:"remaining_seconds"`
	EndsAt           int64  `json:"ends_at"`
	Muted            bool   `json:"muted"`
	UpdatedAt        int64  `json:"updated_at"`
}

func Path() string {
	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
		return filepath.Join(dir, "terminal-clock", "state.json")
	}
	return filepath.Join("/tmp", fmt.Sprintf("terminal-clock-%d", os.Getuid()), "state.json")
}

type Writer struct {
	path string
}

func NewWriter(path string) *Writer {
	return &Writer{path: path}
}

func NewDefaultWriter() *Writer {
	return NewWriter(Path())
}

func (w *Writer) Path() string {
	return w.path
}

func (w *Writer) Write(p Payload) error {
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(w.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "state-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		tmp.Close()
		os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, w.path); err != nil {
		os.Remove(tmpName)
		return err
	}
	return nil
}
