// Package output writes benchmark results as newline-delimited JSON (JSONL).
// One result per line. Files are created at results/YYYY-MM-DD/<benchmark>.jsonl.
package output

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Result is one benchmark observation.
type Result struct {
	Timestamp time.Time      `json:"timestamp"`
	Benchmark string         `json:"benchmark"`
	Provider  string         `json:"provider"`
	Model     string         `json:"model"`
	Metrics   map[string]any `json:"metrics"`
	Meta      map[string]any `json:"meta,omitempty"`
}

// Writer appends Results to a JSONL file.
type Writer struct {
	f    *os.File
	path string
}

func NewWriter(dir, benchmark string) (*Writer, error) {
	date := time.Now().Format("2006-01-02")
	dir = filepath.Join(dir, date)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("output: mkdir %s: %w", dir, err)
	}
	path := filepath.Join(dir, benchmark+".jsonl")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return nil, fmt.Errorf("output: open %s: %w", path, err)
	}
	return &Writer{f: f, path: path}, nil
}

func (w *Writer) Path() string { return w.path }

func (w *Writer) Write(r Result) error {
	r.Timestamp = time.Now().UTC()
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w.f, "%s\n", data)
	return err
}

func (w *Writer) Close() error { return w.f.Close() }
