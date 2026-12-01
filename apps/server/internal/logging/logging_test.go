package logging

import (
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSharedLogSink(t *testing.T) {
	path := filepath.Join(t.TempDir(), "logs", "ncs.log")
	closeLog, err := Configure(path)
	if err != nil {
		t.Fatal(err)
	}
	log.Print("server.existing.event")
	log.Print("ai.request.finished status=completed")
	closeLog()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "server.existing.event") || !strings.Contains(string(data), "ai.request.finished") {
		t.Fatal("events did not share the same sink")
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("log permissions must be owner-only")
	}
}

func TestRotationKeepsBoundedArchives(t *testing.T) {
 path := filepath.Join(t.TempDir(), "ncs.log")
 writer, err := newRotatingWriter(path, 12, 2)
 if err != nil { t.Fatal(err) }
 for _, line := range []string{"first-event\n", "second-event\n", "third-event\n", "fourth-event\n"} {
  if _, err := writer.Write([]byte(line)); err != nil { t.Fatal(err) }
 }
 writer.Close()
 latest, _ := os.ReadFile(path)
 if string(latest) != "fourth-event\n" { t.Fatal("wrong active log") }
 previous, _ := os.ReadFile(path+".1")
 if string(previous) != "third-event\n" { t.Fatal("wrong previous log") }
 if _, err := os.Stat(path+".3"); !os.IsNotExist(err) { t.Fatal("archive count unbounded") }
}

func TestReducedRetentionPrunesOnlyNumberedArchives(t *testing.T) {
 path := filepath.Join(t.TempDir(), "ncs.log")
 os.WriteFile(path+".4", []byte("old"), 0600)
 os.WriteFile(path+".notes", []byte("keep"), 0600)
 writer, err := newRotatingWriter(path, 1024, 2)
 if err != nil { t.Fatal(err) }
 writer.Close()
 if _, err := os.Stat(path+".4"); !os.IsNotExist(err) { t.Fatal("expired archive retained") }
 if _, err := os.Stat(path+".notes"); err != nil { t.Fatal("unrelated file removed") }
}
