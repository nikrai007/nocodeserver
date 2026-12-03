package metrics

import (
	"strings"
	"testing"
)

func TestParseWorkloadsLinksPortsProcessesAndManagedUnits(t *testing.T) {
	raw := strings.Join([]string{
		"__NCS_SS__", `tcp LISTEN 0 4096 127.0.0.1:3000 0.0.0.0:* users:(("node",pid=42,fd=19))`,
		"__NCS_PS__", "42 1 7 deploy 3.5 1.2 10240 90 S node",
		"__NCS_META__", "42\tnode server.js\t/srv/app\tncs-api-a1b2c3d4.service\tenabled",
		"__NCS_LINGER__", "yes",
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
	if got.Protocol != "tcp" || got.Family != "IPv4" || got.Exposure != "local" || got.LingerState != "yes" {
		t.Fatalf("unexpected port metadata: %#v", got)
	}
}

func TestParseWorkloadsIncludesUDPAndMarksPublicExposure(t *testing.T) {
	raw := "__NCS_SS__\nudp UNCONN 0 0 0.0.0.0:5353 0.0.0.0:* users:((\"dns\",pid=7,fd=3))\n__NCS_PS__\n7 1 1 root 0.1 0.1 512 10 S dns\n__NCS_META__\n7\tdns\t/srv/dns\t\tunknown\n"
	items := ParseWorkloads(raw)
	if len(items) != 1 || items[0].Protocol != "udp" || items[0].Exposure != "all interfaces" {
		t.Fatalf("unexpected UDP listener: %#v", items)
	}
}

func TestMarkPortConflictsScopesByProtocolAndAddress(t *testing.T) {
	items := []Workload{
		{Protocol: "tcp", Address: "0.0.0.0", Port: 8080, PID: 1, Status: "running"},
		{Protocol: "tcp", Address: "0.0.0.0", Port: 8080, PID: 2, Status: "running"},
		{Protocol: "udp", Address: "0.0.0.0", Port: 8080, PID: 3, Status: "running"},
	}
	markPortConflicts(items)
	if !items[0].Conflict || !items[1].Conflict || items[2].Conflict {
		t.Fatalf("unexpected conflicts: %#v", items)
	}
}

func TestWorkloadOperationsRejectUnmanagedTargets(t *testing.T) {
	collector := &Collector{}
	if _, err := collector.WorkloadLogs("server", "postgresql.service", 20); err == nil {
		t.Fatal("expected unmanaged logs target to be rejected")
	}
	if err := collector.DeleteWorkload("server", "../bad.service"); err == nil {
		t.Fatal("expected invalid delete target to be rejected")
	}
	if err := collector.CheckWorkload("server", "sctp", "127.0.0.1", 80); err == nil {
		t.Fatal("expected invalid protocol to be rejected")
	}
}

func TestValidateRunWorkloadRejectsRelativeScript(t *testing.T) {
	err := validateRunWorkload(RunWorkloadInput{Name: "API", Script: "server.js", Cwd: "/srv/app", Port: 3000})
	if err == nil {
		t.Fatal("expected relative script to be rejected")
	}
}

func TestValidateRunWorkloadRejectsUnsafePolicies(t *testing.T) {
	base := RunWorkloadInput{Name: "API", Script: "/srv/api", Cwd: "/srv", Port: 3000}
	base.RestartPolicy = "shell-command"
	if err := validateRunWorkload(base); err == nil {
		t.Fatal("expected restart policy rejection")
	}
	base.RestartPolicy = "on-failure"
	base.Recurrence = "every minute; rm"
	if err := validateRunWorkload(base); err == nil {
		t.Fatal("expected recurrence rejection")
	}
}

func TestValidateRunWorkloadEnvironmentAndLimits(t *testing.T) {
	base := RunWorkloadInput{Name: "API", Script: "/srv/api", Cwd: "/srv", Port: 3000}
	base.Environment = []string{"NODE_ENV=production"}
	base.CPUQuota = 250
	base.MemoryMaxMB = 512
	if err := validateRunWorkload(base); err != nil {
		t.Fatalf("valid configuration rejected: %v", err)
	}

	for _, value := range []string{"PORT=9000", "BAD-KEY=value", "MISSING_VALUE"} {
		input := base
		input.Environment = []string{value}
		if err := validateRunWorkload(input); err == nil {
			t.Fatalf("expected %q to be rejected", value)
		}
	}

	base.Environment = nil
	base.CPUQuota = 1001
	if err := validateRunWorkload(base); err == nil {
		t.Fatal("expected excessive CPU quota to be rejected")
	}
}

func TestSystemdQuoteEscapesUnitValues(t *testing.T) {
	got := systemdQuote(`C:\apps\"api" 50%`)
	want := `"C:\\apps\\\"api\" 50%%"`
	if got != want {
		t.Fatalf("systemdQuote() = %q, want %q", got, want)
	}
}

func TestValidateUpdateWorkload(t *testing.T) {
	valid := UpdateWorkloadInput{
		Unit: "ncs-api-a1b2c3d4.service", RestartPolicy: "always", CPUQuota: 200,
		MemoryMaxMB: 512, AutoStart: true,
	}
	if err := validateUpdateWorkload(valid); err != nil {
		t.Fatalf("valid update rejected: %v", err)
	}
	for _, input := range []UpdateWorkloadInput{
		{Unit: "postgresql.service", RestartPolicy: "always"},
		{Unit: valid.Unit, RestartPolicy: "shell-command"},
		{Unit: valid.Unit, RestartPolicy: "always", CPUQuota: 1001},
	} {
		if err := validateUpdateWorkload(input); err == nil {
			t.Fatalf("unsafe update accepted: %#v", input)
		}
	}
}

func TestParseWorkloadRevisionsRejectsUnsafePaths(t *testing.T) {
	raw := "ncs-api-a1b2c3d4.service/1733050000000000000.service\t1733050000.5\n../bad.service/1733050000.service\t1\n"
	revisions := ParseWorkloadRevisions(raw)
	if len(revisions) != 1 || revisions[0].Kind != "service" || revisions[0].CreatedAt != 1733050000 {
		t.Fatalf("unexpected revisions: %#v", revisions)
	}
}
