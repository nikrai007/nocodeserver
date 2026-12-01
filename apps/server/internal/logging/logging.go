// Package logging configures the single operational log sink for the NCS Go backend.
package logging

import (
 "fmt"
 "log"
 "os"
 "path/filepath"
 "strconv"
 "strings"
 "sync"
)

// Configure uses one active log file and bounded archives in the same directory.
// Empty path keeps the existing stderr/container sink. No feature-specific sinks.
func Configure(path string) (func(), error) {
 if path == "" { return func(){}, nil }
 maxMB, err := setting("NOCODE_LOG_MAX_MB", 10, 1, 1024)
 if err != nil { return nil, err }
 backups, err := setting("NOCODE_LOG_BACKUPS", 3, 0, 20)
 if err != nil { return nil, err }
 writer, err := newRotatingWriter(path, int64(maxMB)*1024*1024, backups)
 if err != nil { return nil, err }
 previous := log.Writer()
 log.SetOutput(writer)
 return func(){ log.SetOutput(previous); _ = writer.Close() }, nil
}

func setting(name string, fallback, minimum, maximum int) (int, error) {
 raw := os.Getenv(name)
 if raw == "" { return fallback, nil }
 value, err := strconv.Atoi(raw)
 if err != nil || value < minimum || value > maximum { return 0, fmt.Errorf("invalid %s", name) }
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
