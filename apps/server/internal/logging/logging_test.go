package logging

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPolicyMatchesConfiguredSink(t *testing.T) {
	t.Setenv("NOCODE_LOG_PATH", "")
	t.Setenv("NOCODE_LOG_MAX_MB", "")
	t.Setenv("NOCODE_LOG_BACKUPS", "")
	policy, err := ResolvePolicy("")
	if err != nil || policy.Destination != "container" || policy.RetentionScope != "external" || policy.MaxMB != nil || policy.Backups != nil {
		t.Fatalf("default policy: %+v %v", policy, err)
	}
	policy, err = ResolvePolicy(filepath.Join(t.TempDir(), "ncs.log"))
	if err != nil || policy.Destination != "file" || policy.RetentionScope != "application" || policy.MaxMB == nil || *policy.MaxMB != 10 || policy.Backups == nil || *policy.Backups != 3 {
		t.Fatalf("file policy: %+v %v", policy, err)
	}
	t.Setenv("NOCODE_LOG_MAX_MB", "7")
	t.Setenv("NOCODE_LOG_BACKUPS", "0")
	if policy, err = ResolvePolicy("/tmp/ncs.log"); err != nil || policy.MaxMB == nil || *policy.MaxMB != 7 || policy.Backups == nil || *policy.Backups != 0 {
		t.Fatalf("explicit policy: %+v %v", policy, err)
	}
	// Invalid retention fails resolution even for the container sink so startup
	// and the reported policy can never disagree about accepted values.
	for _, bad := range []struct{ name, value string }{
		{"NOCODE_LOG_MAX_MB", "0"}, {"NOCODE_LOG_MAX_MB", "1025"}, {"NOCODE_LOG_MAX_MB", "x"},
		{"NOCODE_LOG_BACKUPS", "-1"}, {"NOCODE_LOG_BACKUPS", "21"},
	} {
		t.Setenv(bad.name, bad.value)
		if _, err := ResolvePolicy(""); err == nil {
			t.Fatalf("accepted invalid %s=%q", bad.name, bad.value)
		}
		if _, err := Configure(""); err == nil {
			t.Fatalf("configured invalid %s=%q", bad.name, bad.value)
		}
		t.Setenv(bad.name, "")
	}
}

func TestActivePolicyReportsEnforcedSinkNotCurrentEnv(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ncs.log")
	t.Setenv("NOCODE_LOG_MAX_MB", "2")
	t.Setenv("NOCODE_LOG_BACKUPS", "1")
	closeLog, err := Configure(path)
	if err != nil {
		t.Fatal(err)
	}
	defer closeLog()
	if got := ActivePolicy(); got.Destination != "file" || got.RetentionScope != "application" || got.MaxMB == nil || *got.MaxMB != 2 || got.Backups == nil || *got.Backups != 1 {
		t.Fatalf("active policy %+v", got)
	}
	// Runtime env drift must not change what the endpoint reports.
	t.Setenv("NOCODE_LOG_MAX_MB", "9")
	t.Setenv("NOCODE_LOG_BACKUPS", "7")
	if got := ActivePolicy(); got.Destination != "file" || got.RetentionScope != "application" || got.MaxMB == nil || *got.MaxMB != 2 || got.Backups == nil || *got.Backups != 1 {
		t.Fatalf("policy drifted with env: %+v", got)
	}
	// The reported retention is the retention the writer enforces: 2 MB limit
	// and one archive, observed by filling the log.
	line := strings.Repeat("x", 1024) + "\n"
	for i := 0; i < 2500; i++ {
		log.Print(line)
	}
	closeLog()
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	var archives int
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "ncs.log.") {
			archives++
		}
	}
	if archives != 1 {
		t.Fatalf("reported 1 backup but found %d archives", archives)
	}
	info, err := os.Stat(path)
	if err != nil || info.Size() > 2*1024*1024 {
		t.Fatalf("active file exceeded reported limit: %v %v", info, err)
	}
}

func TestContainerPolicyDoesNotClaimFileRetention(t *testing.T) {
	previousWriter := log.Writer()
	for _, settings := range [][2]string{{"2", "1"}, {"7", "5"}} {
		t.Setenv("NOCODE_LOG_MAX_MB", settings[0])
		t.Setenv("NOCODE_LOG_BACKUPS", settings[1])
		closeLog, err := Configure("")
		if err != nil { t.Fatal(err) }
		closeLog()
		if log.Writer() != previousWriter { t.Fatal("container configuration changed sink") }
		got := ActivePolicy()
		if got.Destination != "container" || got.RetentionScope != "external" || got.MaxMB != nil || got.Backups != nil { t.Fatalf("file settings reported as container limits: %+v", got) }
		raw, err := json.Marshal(got)
		if err != nil || !strings.Contains(string(raw), `"logMaxMB":null`) || !strings.Contains(string(raw), `"logBackups":null`) { t.Fatalf("unknown limits not preserved in JSON: %s %v", raw, err) }
	}
}

func TestFailedFileConfigureDoesNotPublishPolicy(t *testing.T) {
	t.Setenv("NOCODE_LOG_MAX_MB", "2"); t.Setenv("NOCODE_LOG_BACKUPS", "0")
	closeLog, err := Configure(filepath.Join(t.TempDir(), "active.log")); if err != nil { t.Fatal(err) }; defer closeLog()
	badPath := t.TempDir() // A directory cannot be opened as the log file.
	t.Setenv("NOCODE_LOG_MAX_MB", "7")
	if _, err := Configure(badPath); err == nil { t.Fatal("invalid file sink accepted") }
	got := ActivePolicy()
	if got.MaxMB == nil || *got.MaxMB != 2 || got.Backups == nil || *got.Backups != 0 { t.Fatal("failed configuration changed reported policy") }
	*got.MaxMB = 99
	if next := ActivePolicy(); next.MaxMB == nil || *next.MaxMB != 2 { t.Fatal("caller mutated active policy") }
}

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
