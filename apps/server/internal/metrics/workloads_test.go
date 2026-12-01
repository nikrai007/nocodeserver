package metrics

import (
	"strings"
	"testing"
)

func TestParseWorkloadsLinksPortsProcessesAndManagedUnits(t *testing.T) {
	raw := strings.Join([]string{
		"__NCS_SS__", `LISTEN 0 4096 127.0.0.1:3000 0.0.0.0:* users:(("node",pid=42,fd=19))`,
		"__NCS_PS__", "42 1 7 deploy 3.5 1.2 10240 90 S node",
		"__NCS_META__", "42\tnode server.js\t/srv/app\tncs-api-a1b2c3d4.service\tenabled",
		"__NCS_UNITS__", "Id=ncs-api-a1b2c3d4.service\nDescription=NCS Workload: API\nActiveState=active\nSubState=running\nMainPID=42\nUnitFileState=enabled\nWorkingDirectory=/srv/app\nEnvironment=NCS_PORT=3000 PORT=3000",
	}, "\n")
	items := ParseWorkloads(raw)
	if len(items) != 1 {
		t.Fatalf("workloads = %d, want 1: %#v", len(items), items)
	}
	got := items[0]
	if got.Port != 3000 || got.PID != 42 || got.Cwd != "/srv/app" || !got.Managed || !got.AutoStart {
		t.Fatalf("unexpected workload: %#v", got)
	}
}

func TestValidateRunWorkloadRejectsRelativeScript(t *testing.T) {
	err := validateRunWorkload(RunWorkloadInput{Name: "API", Script: "server.js", Cwd: "/srv/app", Port: 3000})
	if err == nil {
		t.Fatal("expected relative script to be rejected")
	}
}
