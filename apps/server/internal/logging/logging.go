// Package logging configures the single operational log sink for the NCS Go backend.
package logging

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// Policy is the validated, effective logging configuration. It is the single
// source of truth for both the configured sink and the read-only policy
// endpoint, so reported values always match enforced behavior. It never
// contains the configured file path.
type Policy struct {
	Destination string `json:"logDestination"`
	RetentionScope string `json:"logRetentionScope"`
	MaxMB       *int   `json:"logMaxMB"`
	Backups     *int   `json:"logBackups"`
}

const (
	defaultMaxMB   = 10
	defaultBackups = 3
)

var (
	activeMu sync.RWMutex
	active   *Policy
)

// ResolvePolicy validates file settings in all modes, retaining startup validation.
// Container retention is external and unknown; file settings never describe it.
func ResolvePolicy(path string) (Policy, error) {
	maxMB, err := setting("NOCODE_LOG_MAX_MB", defaultMaxMB, 1, 1024)
	if err != nil {
		return Policy{}, err
	}
	backups, err := setting("NOCODE_LOG_BACKUPS", defaultBackups, 0, 20)
	if err != nil {
		return Policy{}, err
	}
	if strings.TrimSpace(path) == "" {
		return Policy{Destination: "container", RetentionScope: "external"}, nil
	}
	return Policy{Destination: "file", RetentionScope: "application", MaxMB: &maxMB, Backups: &backups}, nil
}

// ActivePolicy reports the sink and retention that Configure actually applied.
// The admin policy endpoint uses this snapshot instead of re-reading the
// environment, so a runtime env change cannot make the report disagree with the
// running writer.
func ActivePolicy() Policy {
	activeMu.RLock()
	current := active
	activeMu.RUnlock()
	if current != nil {
		result := *current
		if current.MaxMB != nil { value := *current.MaxMB; result.MaxMB = &value }
		if current.Backups != nil { value := *current.Backups; result.Backups = &value }
		return result
	}
	// No application-managed writer has been installed. Environment values alone
	// do not establish an enforced sink or external retention policy.
	return Policy{Destination: "container", RetentionScope: "external"}
}

// Configure uses one active log file and bounded archives in the same directory.
// Empty path keeps the existing stderr/container sink, whose retention is the
// container logging driver's responsibility. No feature-specific sinks.
func Configure(path string) (func(), error) {
	policy, err := ResolvePolicy(path)
	if err != nil {
		return nil, err
	}
	if policy.Destination == "container" {
		activeMu.Lock()
		active = &policy
		activeMu.Unlock()
		return func() {}, nil
	}
	writer, err := newRotatingWriter(path, int64(*policy.MaxMB)*1024*1024, *policy.Backups)
	if err != nil {
		return nil, err
	}
	previous := log.Writer()
	log.SetOutput(writer)
	activeMu.Lock()
	active = &policy
	activeMu.Unlock()
	return func() { log.SetOutput(previous); _ = writer.Close() }, nil
}

func setting(name string, fallback, minimum, maximum int) (int, error) {
	raw := os.Getenv(name)
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < minimum || value > maximum {
		return 0, errors.New("invalid " + name + " (allowed " + strconv.Itoa(minimum) + ".." + strconv.Itoa(maximum) + ")")
	}
	return value, nil
}

type rotatingWriter struct {
 mu sync.Mutex
 file *os.File
 path string
 size int64
 limit int64
 backups int
}

func newRotatingWriter(path string, limit int64, backups int) (*rotatingWriter, error) {
 if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil { return nil, err }
 writer := &rotatingWriter{path:path, limit:limit, backups:backups}
 if err := writer.open(); err != nil { return nil, err }
 // Apply a reduced retention setting to archives from an earlier run as well.
 entries, err := os.ReadDir(filepath.Dir(path))
 if err != nil { writer.Close(); return nil, err }
 prefix := filepath.Base(path)+"."
 for _, entry := range entries {
  if !entry.Type().IsRegular() || !strings.HasPrefix(entry.Name(), prefix) { continue }
  number, parseErr := strconv.Atoi(strings.TrimPrefix(entry.Name(), prefix))
  if parseErr == nil && number > backups && number > 0 {
   if err := os.Remove(filepath.Join(filepath.Dir(path),entry.Name())); err != nil { writer.Close(); return nil, err }
  }
 }
 return writer, nil
}
func (w *rotatingWriter) open() error {
 file, err := os.OpenFile(w.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
 if err != nil { return err }
 if err = file.Chmod(0600); err != nil { file.Close(); return err }
 stat, err := file.Stat()
 if err != nil { file.Close(); return err }
 w.file, w.size = file, stat.Size()
 return nil
}
func (w *rotatingWriter) rotate() error {
 if err := w.file.Close(); err != nil { return err }
 w.file = nil
 var err error
 if w.backups == 0 {
  err = os.Remove(w.path)
 } else {
  for i := w.backups; i >= 1; i-- {
   destination := fmt.Sprintf("%s.%d", w.path, i)
   source := w.path
   if i > 1 { source = fmt.Sprintf("%s.%d", w.path, i-1) }
   if _, statErr := os.Stat(source); os.IsNotExist(statErr) { continue } else if statErr != nil { err = statErr; break }
   // Windows rename does not replace an existing destination.
   if removeErr := os.Remove(destination); removeErr != nil && !os.IsNotExist(removeErr) { err = removeErr; break }
   if err = os.Rename(source, destination); err != nil { break }
  }
 }
 // Reopen even after a rotation failure, so later writes can recover.
 openErr := w.open()
 if err != nil { return err }
 return openErr
}
func (w *rotatingWriter) Write(data []byte) (int, error) {
 w.mu.Lock(); defer w.mu.Unlock()
 if w.file == nil { return 0, os.ErrClosed }
 if w.size > 0 && w.size+int64(len(data)) > w.limit {
  if err := w.rotate(); err != nil { return 0, err }
 }
 n, err := w.file.Write(data)
 w.size += int64(n)
 return n, err
}
func (w *rotatingWriter) Close() error {
 w.mu.Lock(); defer w.mu.Unlock()
 if w.file == nil { return nil }
 err := w.file.Close(); w.file = nil
 return err
}
