package metrics

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ponytail: agentless discovery is Linux/systemd-only, matching the existing
// metrics collector; add a platform adapter if NCS gains non-Linux targets.
const workloadsScript = `sh -c 'S=$(ss -H -lntup 2>/dev/null | head -n 160); printf "__NCS_SS__\n%s\n" "$S"; P=$(printf "%s\n" "$S" | grep -o "pid=[0-9]*" | cut -d= -f2 | sort -nu | paste -sd, -); printf "__NCS_PS__\n"; if [ -n "$P" ]; then ps -p "$P" -o pid=,ppid=,nlwp=,user:16=,pcpu=,pmem=,rss=,etimes=,stat=,comm= 2>/dev/null; fi; printf "__NCS_META__\n"; printf "%s\n" "$S" | grep -o "pid=[0-9]*" | cut -d= -f2 | sort -nu | while read pid; do unit=$(sed -n "s#.*\/\([^/]*\.service\).*#\1#p" /proc/$pid/cgroup 2>/dev/null | head -n1); enabled=unknown; if [ -n "$unit" ]; then enabled=$(systemctl --user is-enabled "$unit" 2>/dev/null || systemctl is-enabled "$unit" 2>/dev/null || echo unknown); fi; printf "%s\t%s\t%s\t%s\t%s\n" "$pid" "$(tr "\000\011\012" "   " < /proc/$pid/cmdline 2>/dev/null | cut -c1-500)" "$(readlink /proc/$pid/cwd 2>/dev/null)" "$unit" "$enabled"; done; printf "__NCS_LINGER__\n"; loginctl show-user "$USER" -p Linger --value 2>/dev/null || echo unknown; printf "__NCS_UNITS__\n"; systemctl --user list-unit-files "ncs-*.service" --no-legend --no-pager 2>/dev/null | head -n 80 | while read unit state rest; do [ -n "$unit" ] || continue; systemctl --user show "$unit" --no-pager -p Id -p Description -p ActiveState -p SubState -p MainPID -p UnitFileState -p WorkingDirectory -p Environment -p Restart -p CPUQuotaPerSecUSec -p MemoryMax 2>/dev/null; timer=${unit%.service}.timer; printf "NextRun=%s\nLastRun=%s\n" "$(systemctl --user show "$timer" -p NextElapseUSecRealtime --value 2>/dev/null)" "$(systemctl --user show "$timer" -p LastTriggerUSec --value 2>/dev/null)"; printf "\n"; done'`

var (
	ssPIDRE    = regexp.MustCompile(`pid=(\d+)`)
	ssNameRE   = regexp.MustCompile(`users:\(\("([^"]+)"`)
	unitIDRE   = regexp.MustCompile(`^ncs-[a-z0-9-]+\.service$`)
	unitSlugRE = regexp.MustCompile(`[^a-z0-9]+`)
	envKeyRE   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	revisionRE = regexp.MustCompile(`^[0-9]{10,19}\.(service|policy)$`)
)

type Workload struct {
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	Address        string  `json:"address"`
	Protocol       string  `json:"protocol"`
	Family         string  `json:"family"`
	Exposure       string  `json:"exposure"`
	Conflict       bool    `json:"conflict"`
	Port           int     `json:"port"`
	PID            int     `json:"pid"`
	User           string  `json:"user"`
	Command        string  `json:"command"`
	Cwd            string  `json:"cwd"`
	CPU            float64 `json:"cpu"`
	Memory         float64 `json:"memory"`
	MemoryBytes    int64   `json:"memoryBytes"`
	UptimeSeconds  int64   `json:"uptimeSeconds"`
	Status         string  `json:"status"`
	AutoStart      bool    `json:"autoStart"`
	AutoStartState string  `json:"autoStartState"`
	LingerState    string  `json:"lingerState"`
	Managed        bool    `json:"managed"`
	Unit           string  `json:"unit"`
	RestartPolicy  string  `json:"restartPolicy"`
	CPUQuota       string  `json:"cpuQuota"`
	MemoryLimit    string  `json:"memoryLimit"`
	NextRun        string  `json:"nextRun"`
	LastRun        string  `json:"lastRun"`
}

type RunWorkloadInput struct {
	Name          string
	Script        string
	Cwd           string
	Port          int
	Args          []string
	Schedule      time.Time
	Recurrence    string
	AutoStart     bool
	Protocol      string
	RestartPolicy string
	Environment   []string
	CPUQuota      int
	MemoryMaxMB   int
}

type UpdateWorkloadInput struct {
	Unit          string
	RestartPolicy string
	CPUQuota      int
	MemoryMaxMB   int
	AutoStart     bool
}

type WorkloadRevision struct {
	ID        string `json:"id"`
	Unit      string `json:"unit"`
	Kind      string `json:"kind"`
	CreatedAt int64  `json:"createdAt"`
}

func (c *Collector) Workloads(id string) ([]Workload, error) {
	raw, err := c.pool.Run(id, workloadsScript)
	if err != nil {
		return nil, err
	}
	return ParseWorkloads(string(raw)), nil
}

func ParseWorkloads(raw string) []Workload {
	sections := SplitSections(raw)
	procs := EnrichProcessMeta(ParseProcesses(sections["PS"]), sections["META"])
	byPID := make(map[int]Process, len(procs))
	meta := parseWorkloadMeta(sections["META"])
	for _, proc := range procs {
		byPID[proc.PID] = proc
	}

	items := make([]Workload, 0, 12)
	seen := map[string]bool{}
	linger := strings.TrimSpace(sections["LINGER"])
	for _, line := range strings.Split(sections["SS"], "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) < 5 {
			continue
		}
		protocol, state, localIndex := strings.ToLower(fields[0]), strings.ToUpper(fields[1]), 4
		if protocol != "tcp" && protocol != "udp" {
			protocol, state, localIndex = "tcp", strings.ToUpper(fields[0]), 3
		}
		if (protocol == "tcp" && state != "LISTEN") || (protocol == "udp" && state != "UNCONN") {
			continue
		}
		address, port := splitListenAddress(fields[localIndex])
		if port <= 0 {
			continue
		}
		pid := firstIntMatch(ssPIDRE, line)
		name := firstStringMatch(ssNameRE, line)
		key := fmt.Sprintf("%s:%s:%d:%d", protocol, address, port, pid)
		if seen[key] {
			continue
		}
		seen[key] = true
		proc, info := byPID[pid], meta[pid]
		if proc.Name != "" {
			name = proc.Name
		}
		if name == "" {
			name = "Unknown process"
		}
		command, cwd := proc.Command, proc.Cwd
		if info.command != "" {
			command = info.command
		}
		if info.cwd != "" {
			cwd = info.cwd
		}
		items = append(items, Workload{
			ID: fmt.Sprintf("%s-%d-%d", protocol, port, pid), Name: name, Address: address, Port: port,
			Protocol: protocol, Family: addressFamily(address), Exposure: addressExposure(address),
			PID: pid, User: proc.User, Command: command, Cwd: cwd, CPU: proc.CPU,
			Memory: proc.Memory, MemoryBytes: proc.MemoryBytes, UptimeSeconds: proc.ElapsedSeconds,
			Status: "running", AutoStart: info.enabled == "enabled", AutoStartState: info.enabled,
			Managed: unitIDRE.MatchString(info.unit), Unit: info.unit, LingerState: linger,
		})
	}

	for _, unit := range parseManagedUnits(sections["UNITS"]) {
		duplicate := false
		for i := range items {
			if items[i].Unit == unit.Unit || (unit.PID > 0 && items[i].PID == unit.PID) {
				items[i].Managed = true
				items[i].AutoStart = unit.AutoStart
				items[i].AutoStartState = unit.AutoStartState
				items[i].RestartPolicy = unit.RestartPolicy
				items[i].CPUQuota = unit.CPUQuota
				items[i].MemoryLimit = unit.MemoryLimit
				items[i].NextRun = unit.NextRun
				items[i].LastRun = unit.LastRun
				duplicate = true
			}
		}
		if !duplicate {
			if unit.Protocol == "" {
				unit.Protocol = "tcp"
			}
			unit.LingerState = linger
			items = append(items, unit)
		}
	}
	markPortConflicts(items)
	sort.Slice(items, func(i, j int) bool {
		if items[i].Status != items[j].Status {
			return items[i].Status == "running"
		}
		if items[i].Port != items[j].Port {
			return items[i].Port < items[j].Port
		}
		return items[i].Name < items[j].Name
	})
	return items
}

func addressFamily(address string) string {
	if address == "" {
		return "unknown"
	}
	if strings.Contains(address, ":") {
		return "IPv6"
	}
	return "IPv4"
}

func addressExposure(address string) string {
	ip := net.ParseIP(strings.Trim(address, "[]"))
	if address == "*" || address == "0.0.0.0" || address == "::" {
		return "all interfaces"
	}
	if ip == nil {
		return "unknown"
	}
	if ip.IsLoopback() {
		return "local"
	}
	if ip.IsPrivate() || ip.IsLinkLocalUnicast() {
		return "private"
	}
	return "public"
}

func markPortConflicts(items []Workload) {
	owners := map[string]map[int]bool{}
	for _, item := range items {
		if item.Status != "running" || item.Port == 0 || item.PID == 0 {
			continue
		}
		key := item.Protocol + ":" + item.Address + ":" + strconv.Itoa(item.Port)
		if owners[key] == nil {
			owners[key] = map[int]bool{}
		}
		owners[key][item.PID] = true
	}
	for i := range items {
		key := items[i].Protocol + ":" + items[i].Address + ":" + strconv.Itoa(items[i].Port)
		items[i].Conflict = len(owners[key]) > 1
	}
}

type workloadMeta struct{ command, cwd, unit, enabled string }

func parseWorkloadMeta(raw string) map[int]workloadMeta {
	out := map[int]workloadMeta{}
	for _, line := range strings.Split(raw, "\n") {
		parts := strings.SplitN(strings.TrimSpace(line), "\t", 5)
		if len(parts) < 3 {
			continue
		}
		pid, err := strconv.Atoi(parts[0])
		if err != nil {
			continue
		}
		item := workloadMeta{command: strings.TrimSpace(parts[1]), cwd: strings.TrimSpace(parts[2])}
		if len(parts) > 3 {
			item.unit = strings.TrimSpace(parts[3])
		}
		if len(parts) > 4 {
			item.enabled = strings.TrimSpace(strings.Split(parts[4], "\n")[0])
		}
		out[pid] = item
	}
	return out
}

func parseManagedUnits(raw string) []Workload {
	blocks := strings.Split(strings.TrimSpace(raw), "\n\n")
	out := make([]Workload, 0, len(blocks))
	for _, block := range blocks {
		values := map[string]string{}
		for _, line := range strings.Split(block, "\n") {
			key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
			if ok {
				values[key] = value
			}
		}
		unit := values["Id"]
		if !unitIDRE.MatchString(unit) {
			continue
		}
		pid, _ := strconv.Atoi(values["MainPID"])
		status := "stopped"
		if values["ActiveState"] == "active" {
			status = "running"
		}
		name := strings.TrimPrefix(values["Description"], "NCS Workload: ")
		if name == "" {
			name = strings.TrimSuffix(strings.TrimPrefix(unit, "ncs-"), ".service")
		}
		state := values["UnitFileState"]
		out = append(out, Workload{
			ID: "unit-" + unit, Name: name, Port: envPort(values["Environment"]), PID: pid,
			Cwd: values["WorkingDirectory"], Status: status, AutoStart: state == "enabled",
			AutoStartState: state, Managed: true, Unit: unit,
			RestartPolicy: values["Restart"], CPUQuota: values["CPUQuotaPerSecUSec"],
			MemoryLimit: values["MemoryMax"], NextRun: values["NextRun"], LastRun: values["LastRun"],
			Protocol: envString(values["Environment"], "NCS_PROTOCOL", "tcp"),
		})
	}
	return out
}

func envString(raw, key, fallback string) string {
	prefix := key + "="
	for _, field := range strings.Fields(raw) {
		field = strings.Trim(field, `"`)
		if strings.HasPrefix(field, prefix) {
			return strings.TrimPrefix(field, prefix)
		}
	}
	return fallback
}

func envPort(raw string) int {
	for _, field := range strings.Fields(raw) {
		field = strings.Trim(field, `"`)
		if strings.HasPrefix(field, "NCS_PORT=") {
			port, _ := strconv.Atoi(strings.TrimPrefix(field, "NCS_PORT="))
			return port
		}
	}
	return 0
}

func splitListenAddress(value string) (string, int) {
	host, portText, err := net.SplitHostPort(value)
	if err != nil {
		index := strings.LastIndex(value, ":")
		if index < 0 {
			return "", 0
		}
		host, portText = value[:index], value[index+1:]
	}
	port, _ := strconv.Atoi(portText)
	return strings.Trim(host, "[]"), port
}

func firstIntMatch(re *regexp.Regexp, value string) int {
	match := re.FindStringSubmatch(value)
	if len(match) < 2 {
		return 0
	}
	n, _ := strconv.Atoi(match[1])
	return n
}

func firstStringMatch(re *regexp.Regexp, value string) string {
	match := re.FindStringSubmatch(value)
	if len(match) < 2 {
		return ""
	}
	return match[1]
}

func (c *Collector) RunWorkload(id string, in RunWorkloadInput) (string, error) {
	if err := validateRunWorkload(in); err != nil {
		return "", err
	}
	if in.Protocol == "" {
		in.Protocol = "tcp"
	}
	if in.RestartPolicy == "" {
		in.RestartPolicy = "on-failure"
	}
	check := "test -f " + shellQuote(in.Script) + " && test -x " + shellQuote(in.Script) +
		" && test -d " + shellQuote(in.Cwd) + " && ! ss -H -ln" + string(in.Protocol[0]) +
		" 'sport = :" + strconv.Itoa(in.Port) + "' 2>/dev/null | grep -q ."
	if _, err := c.pool.Run(id, check); err != nil {
		return "", fmt.Errorf("script, working folder, executable permission, or port availability check failed")
	}
	unit := workloadUnit(in.Name, in.Script, in.Port)
	service := "[Unit]\nDescription=NCS Workload: " + cleanUnitValue(in.Name) +
		"\nAfter=network-online.target\n\n[Service]\nType=simple\nWorkingDirectory=" + systemdQuote(in.Cwd) +
		"\nEnvironment=NCS_PORT=" + strconv.Itoa(in.Port) + "\nEnvironment=PORT=" + strconv.Itoa(in.Port) +
		"\nEnvironment=NCS_PROTOCOL=" + in.Protocol +
		"\nExecStart=" + systemdQuote(in.Script)
	for _, arg := range in.Args {
		service += " " + systemdQuote(arg)
	}
	for _, value := range in.Environment {
		service += "\nEnvironment=" + systemdQuote(value)
	}
	if in.CPUQuota > 0 {
		service += "\nCPUQuota=" + strconv.Itoa(in.CPUQuota) + "%"
	}
	if in.MemoryMaxMB > 0 {
		service += "\nMemoryMax=" + strconv.Itoa(in.MemoryMaxMB) + "M"
	}
	service += "\nRestart=" + in.RestartPolicy + "\nRestartSec=3\n\n[Install]\nWantedBy=default.target\n"
	command := backupUnitCommand(unit, "service") + "; " + installUnitCommand(unit, service)
	if !in.Schedule.IsZero() || in.Recurrence != "" {
		timerName := strings.TrimSuffix(unit, ".service") + ".timer"
		calendar := in.Recurrence
		if calendar == "" {
			calendar = in.Schedule.UTC().Format("2006-01-02 15:04:05 UTC")
		}
		timer := "[Unit]\nDescription=Schedule " + cleanUnitValue(in.Name) +
			"\n\n[Timer]\nOnCalendar=" + calendar +
			"\nPersistent=true\nUnit=" + unit + "\n\n[Install]\nWantedBy=timers.target\n"
		command += "; " + installUnitCommand(timerName, timer) + "; systemctl --user enable --now " + timerName
		if in.AutoStart {
			command += "; systemctl --user enable " + unit
		}
	} else if in.AutoStart {
		command += "; systemctl --user enable --now " + unit
	} else {
		command += "; systemctl --user start " + unit
	}
	if _, err := c.pool.Run(id, command); err != nil {
		return "", err
	}
	c.Invalidate(id)
	return unit, nil
}

func (c *Collector) ControlWorkload(id, unit, action string, pid int) error {
	if unit != "" {
		if !unitIDRE.MatchString(unit) {
			return fmt.Errorf("invalid workload unit")
		}
		switch action {
		case "start", "stop", "restart":
		default:
			return fmt.Errorf("invalid action")
		}
		_, err := c.pool.Run(id, "systemctl --user "+action+" -- "+unit)
		if err == nil {
			c.Invalidate(id)
		}
		return err
	}
	if action != "stop" {
		return fmt.Errorf("only managed workloads can be started or restarted")
	}
	return c.KillProcess(id, pid)
}

func (c *Collector) UpdateWorkload(id string, in UpdateWorkloadInput) error {
	if err := validateUpdateWorkload(in); err != nil {
		return err
	}
	content := "[Service]\nRestart=" + in.RestartPolicy + "\nCPUQuota="
	if in.CPUQuota > 0 {
		content += strconv.Itoa(in.CPUQuota) + "%"
	}
	content += "\nMemoryMax="
	if in.MemoryMaxMB > 0 {
		content += strconv.Itoa(in.MemoryMaxMB) + "M"
	} else {
		content += "infinity"
	}
	content += "\n"

	dropIn := "$HOME/.config/systemd/user/" + in.Unit + ".d"
	encoded := base64.StdEncoding.EncodeToString([]byte(content))
	command := backupUnitCommand(in.Unit, "policy") + "; mkdir -p \"" + dropIn + "\"; printf %s " + encoded +
		" | base64 -d > \"" + dropIn + "/50-ncs-policy.conf\"; systemctl --user daemon-reload; "
	if in.AutoStart {
		command += "systemctl --user enable -- " + in.Unit
	} else {
		command += "systemctl --user disable -- " + in.Unit
	}
	command += "; systemctl --user try-restart -- " + in.Unit
	if _, err := c.pool.Run(id, command); err != nil {
		return err
	}
	c.Invalidate(id)
	return nil
}

func (c *Collector) WorkloadLogs(id, unit string, lines int) (string, error) {
	if !unitIDRE.MatchString(unit) {
		return "", fmt.Errorf("logs are available only for NCS-managed services")
	}
	if lines < 1 || lines > 500 {
		lines = 100
	}
	raw, err := c.pool.Run(id, "journalctl --user -u "+unit+" -n "+strconv.Itoa(lines)+" --no-pager -o short-iso 2>/dev/null")
	return strings.TrimSpace(string(raw)), err
}

func (c *Collector) WorkloadActivity(id string, lines int) (string, error) {
	if lines < 1 || lines > 500 {
		lines = 150
	}
	raw, err := c.pool.Run(id, "journalctl --user -u 'ncs-*' -n "+strconv.Itoa(lines)+" --no-pager -o short-iso 2>/dev/null")
	return strings.TrimSpace(string(raw)), err
}

func (c *Collector) WorkloadRevisions(id string) ([]WorkloadRevision, error) {
	raw, err := c.pool.Run(id, "test ! -d \"$HOME/.local/share/ncs/history\" || find \"$HOME/.local/share/ncs/history\" -mindepth 2 -maxdepth 2 -type f -printf '%P\\t%T@\\n' 2>/dev/null | sort -r | head -n 100")
	if err != nil {
		return nil, err
	}
	return ParseWorkloadRevisions(string(raw)), nil
}

func ParseWorkloadRevisions(raw string) []WorkloadRevision {
	var revisions []WorkloadRevision
	for _, line := range strings.Split(strings.TrimSpace(raw), "\n") {
		parts := strings.SplitN(line, "\t", 2)
		if len(parts) != 2 {
			continue
		}
		unit, revision, ok := strings.Cut(parts[0], "/")
		if !ok || !unitIDRE.MatchString(unit) || !revisionRE.MatchString(revision) {
			continue
		}
		created, _ := strconv.ParseFloat(parts[1], 64)
		revisions = append(revisions, WorkloadRevision{
			ID: revision, Unit: unit, Kind: strings.TrimPrefix(filepath.Ext(revision), "."), CreatedAt: int64(created),
		})
	}
	return revisions
}

func (c *Collector) RollbackWorkload(id, unit, revision string) error {
	if !unitIDRE.MatchString(unit) || !revisionRE.MatchString(revision) {
		return fmt.Errorf("invalid service revision")
	}
	source := "$HOME/.local/share/ncs/history/" + unit + "/" + revision
	target := "$HOME/.config/systemd/user/" + unit
	if strings.HasSuffix(revision, ".policy") {
		target += ".d/50-ncs-policy.conf"
	}
	command := "test -f \"" + source + "\"; mkdir -p \"$(dirname \"" + target + "\")\"; cp -- \"" + source + "\" \"" + target + "\"; systemctl --user daemon-reload; systemctl --user try-restart -- " + unit
	if _, err := c.pool.Run(id, command); err != nil {
		return err
	}
	c.Invalidate(id)
	return nil
}

func (c *Collector) CheckWorkload(id, protocol, address string, port int) error {
	if port < 1 || port > 65535 || (protocol != "tcp" && protocol != "udp") {
		return fmt.Errorf("invalid health-check target")
	}
	if protocol == "udp" {
		_, err := c.pool.Run(id, "ss -H -lnu 'sport = :"+strconv.Itoa(port)+"' 2>/dev/null | grep -q .")
		return err
	}
	if address == "" || address == "*" || address == "0.0.0.0" || address == "::" {
		address = "127.0.0.1"
	}
	if net.ParseIP(address) == nil {
		return fmt.Errorf("invalid health-check address")
	}
	command := "if command -v nc >/dev/null 2>&1; then nc -z -w 3 " + shellQuote(address) + " " + strconv.Itoa(port) +
		"; else timeout 3 bash -c " + shellQuote("</dev/tcp/"+address+"/"+strconv.Itoa(port)) + "; fi"
	_, err := c.pool.Run(id, command)
	return err
}

func (c *Collector) DeleteWorkload(id, unit string) error {
	if !unitIDRE.MatchString(unit) {
		return fmt.Errorf("only NCS-managed services can be removed")
	}
	timer := strings.TrimSuffix(unit, ".service") + ".timer"
	command := "systemctl --user disable --now -- " + unit + " " + timer + " 2>/dev/null || true; rm -f -- \"$HOME/.config/systemd/user/" + unit + "\" \"$HOME/.config/systemd/user/" + timer + "\"; rm -rf -- \"$HOME/.config/systemd/user/" + unit + ".d\"; systemctl --user daemon-reload"
	if _, err := c.pool.Run(id, command); err != nil {
		return err
	}
	c.Invalidate(id)
	return nil
}

func validateRunWorkload(in RunWorkloadInput) error {
	if strings.TrimSpace(in.Name) == "" || len(in.Name) > 80 {
		return fmt.Errorf("name is required and must be at most 80 characters")
	}
	if !filepath.IsAbs(in.Script) || strings.ContainsAny(in.Script, "\r\n\x00") {
		return fmt.Errorf("script must be an absolute remote path")
	}
	if !filepath.IsAbs(in.Cwd) || strings.ContainsAny(in.Cwd, "\r\n\x00") {
		return fmt.Errorf("working directory must be an absolute remote path")
	}
	if in.Port < 1 || in.Port > 65535 {
		return fmt.Errorf("port must be between 1 and 65535")
	}
	if in.Protocol != "" && in.Protocol != "tcp" && in.Protocol != "udp" {
		return fmt.Errorf("protocol must be tcp or udp")
	}
	if in.RestartPolicy != "" && in.RestartPolicy != "no" && in.RestartPolicy != "on-failure" && in.RestartPolicy != "always" {
		return fmt.Errorf("invalid restart policy")
	}
	if in.Recurrence != "" && in.Recurrence != "hourly" && in.Recurrence != "daily" && in.Recurrence != "weekly" {
		return fmt.Errorf("recurrence must be hourly, daily, or weekly")
	}
	if len(in.Args) > 20 {
		return fmt.Errorf("too many arguments")
	}
	if len(in.Environment) > 30 {
		return fmt.Errorf("too many environment variables")
	}
	for _, value := range in.Environment {
		key, val, ok := strings.Cut(value, "=")
		if !ok || !envKeyRE.MatchString(key) || key == "PORT" || key == "NCS_PORT" || key == "NCS_PROTOCOL" || len(val) > 1024 || strings.ContainsAny(val, "\r\n\x00") {
			return fmt.Errorf("invalid environment variable")
		}
	}
	if in.CPUQuota < 0 || in.CPUQuota > 1000 {
		return fmt.Errorf("CPU quota must be between 1 and 1000 percent")
	}
	if in.MemoryMaxMB < 0 || in.MemoryMaxMB > 1048576 {
		return fmt.Errorf("memory limit is too large")
	}
	for _, arg := range in.Args {
		if len(arg) > 256 || strings.ContainsAny(arg, "\r\n\x00") {
			return fmt.Errorf("invalid argument")
		}
	}
	if !in.Schedule.IsZero() && in.Schedule.Before(time.Now().Add(-time.Minute)) {
		return fmt.Errorf("schedule must be in the future")
	}
	return nil
}

func validateUpdateWorkload(in UpdateWorkloadInput) error {
	if !unitIDRE.MatchString(in.Unit) {
		return fmt.Errorf("only NCS-managed services can be configured")
	}
	if in.RestartPolicy != "no" && in.RestartPolicy != "on-failure" && in.RestartPolicy != "always" {
		return fmt.Errorf("invalid restart policy")
	}
	if in.CPUQuota < 0 || in.CPUQuota > 1000 {
		return fmt.Errorf("CPU quota must be between 1 and 1000 percent")
	}
	if in.MemoryMaxMB < 0 || in.MemoryMaxMB > 1048576 {
		return fmt.Errorf("memory limit is too large")
	}
	return nil
}

func shellQuote(value string) string { return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'" }

func workloadUnit(name, script string, port int) string {
	slug := strings.Trim(unitSlugRE.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if slug == "" {
		slug = "workload"
	}
	if len(slug) > 28 {
		slug = slug[:28]
	}
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(script+":"+strconv.Itoa(port))))[:8]
	return "ncs-" + slug + "-" + hash + ".service"
}

func installUnitCommand(name, content string) string {
	encoded := base64.StdEncoding.EncodeToString([]byte(content))
	return "mkdir -p \"$HOME/.config/systemd/user\"; printf %s " + encoded +
		" | base64 -d > \"$HOME/.config/systemd/user/" + name + "\"; systemctl --user daemon-reload"
}

func backupUnitCommand(unit, kind string) string {
	source := "$HOME/.config/systemd/user/" + unit
	if kind == "policy" {
		source += ".d/50-ncs-policy.conf"
	}
	destination := "$HOME/.local/share/ncs/history/" + unit
	return "if test -f \"" + source + "\"; then mkdir -p \"" + destination + "\"; cp -- \"" + source + "\" \"" + destination + "/$(date +%s%N)." + kind + "\"; fi"
}

func systemdQuote(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `"`, `\"`)
	value = strings.ReplaceAll(value, "%", "%%")
	return `"` + value + `"`
}

func cleanUnitValue(value string) string {
	return strings.TrimSpace(strings.NewReplacer("\n", " ", "\r", " ").Replace(value))
}
