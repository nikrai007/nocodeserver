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
const workloadsScript = `sh -c 'S=$(ss -ltnpH 2>/dev/null | head -n 120); printf "__NCS_SS__\n%s\n" "$S"; P=$(printf "%s\n" "$S" | grep -o "pid=[0-9]*" | cut -d= -f2 | sort -nu | paste -sd, -); printf "__NCS_PS__\n"; if [ -n "$P" ]; then ps -p "$P" -o pid=,ppid=,nlwp=,user:16=,pcpu=,pmem=,rss=,etimes=,stat=,comm= 2>/dev/null; fi; printf "__NCS_META__\n"; printf "%s\n" "$S" | grep -o "pid=[0-9]*" | cut -d= -f2 | sort -nu | while read pid; do unit=$(sed -n "s#.*\/\([^/]*\.service\).*#\1#p" /proc/$pid/cgroup 2>/dev/null | head -n1); enabled=unknown; if [ -n "$unit" ]; then enabled=$(systemctl --user is-enabled "$unit" 2>/dev/null || systemctl is-enabled "$unit" 2>/dev/null || echo unknown); fi; printf "%s\t%s\t%s\t%s\t%s\n" "$pid" "$(tr "\000\011\012" "   " < /proc/$pid/cmdline 2>/dev/null | cut -c1-500)" "$(readlink /proc/$pid/cwd 2>/dev/null)" "$unit" "$enabled"; done; printf "__NCS_UNITS__\n"; systemctl --user list-unit-files "ncs-*.service" --no-legend --no-pager 2>/dev/null | head -n 80 | while read unit state rest; do [ -n "$unit" ] || continue; systemctl --user show "$unit" --no-pager -p Id -p Description -p ActiveState -p SubState -p MainPID -p UnitFileState -p WorkingDirectory -p Environment 2>/dev/null; printf "\n"; done'`

var (
	ssPIDRE    = regexp.MustCompile(`pid=(\d+)`)
	ssNameRE   = regexp.MustCompile(`users:\(\("([^"]+)"`)
	unitIDRE   = regexp.MustCompile(`^ncs-[a-z0-9-]+\.service$`)
	unitSlugRE = regexp.MustCompile(`[^a-z0-9]+`)
)

type Workload struct {
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	Address        string  `json:"address"`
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
	Managed        bool    `json:"managed"`
	Unit           string  `json:"unit"`
}

type RunWorkloadInput struct {
	Name      string
	Script    string
	Cwd       string
	Port      int
	Args      []string
	Schedule  time.Time
	AutoStart bool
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
	for _, line := range strings.Split(sections["SS"], "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) < 4 || !strings.EqualFold(fields[0], "LISTEN") {
			continue
		}
		address, port := splitListenAddress(fields[3])
		if port <= 0 {
			continue
		}
		pid := firstIntMatch(ssPIDRE, line)
		name := firstStringMatch(ssNameRE, line)
		key := fmt.Sprintf("%s:%d:%d", address, port, pid)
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
			ID: fmt.Sprintf("port-%d-%d", port, pid), Name: name, Address: address, Port: port,
			PID: pid, User: proc.User, Command: command, Cwd: cwd, CPU: proc.CPU,
			Memory: proc.Memory, MemoryBytes: proc.MemoryBytes, UptimeSeconds: proc.ElapsedSeconds,
			Status: "running", AutoStart: info.enabled == "enabled", AutoStartState: info.enabled,
			Managed: unitIDRE.MatchString(info.unit), Unit: info.unit,
		})
	}

	for _, unit := range parseManagedUnits(sections["UNITS"]) {
		duplicate := false
		for i := range items {
			if items[i].Unit == unit.Unit || (unit.PID > 0 && items[i].PID == unit.PID) {
				items[i].Managed = true
				items[i].AutoStart = unit.AutoStart
				items[i].AutoStartState = unit.AutoStartState
				duplicate = true
			}
		}
		if !duplicate {
			items = append(items, unit)
		}
	}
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
		})
	}
	return out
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
	unit := workloadUnit(in.Name, in.Script, in.Port)
	service := "[Unit]\nDescription=NCS Workload: " + cleanUnitValue(in.Name) +
		"\nAfter=network-online.target\n\n[Service]\nType=simple\nWorkingDirectory=" + systemdQuote(in.Cwd) +
		"\nEnvironment=NCS_PORT=" + strconv.Itoa(in.Port) + "\nEnvironment=PORT=" + strconv.Itoa(in.Port) +
		"\nExecStart=" + systemdQuote(in.Script)
	for _, arg := range in.Args {
		service += " " + systemdQuote(arg)
	}
	service += "\nRestart=on-failure\nRestartSec=3\n\n[Install]\nWantedBy=default.target\n"
	command := installUnitCommand(unit, service)
	if !in.Schedule.IsZero() {
		timerName := strings.TrimSuffix(unit, ".service") + ".timer"
		timer := "[Unit]\nDescription=Schedule " + cleanUnitValue(in.Name) +
			"\n\n[Timer]\nOnCalendar=" + in.Schedule.UTC().Format("2006-01-02 15:04:05 UTC") +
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
	if len(in.Args) > 20 {
		return fmt.Errorf("too many arguments")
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

func systemdQuote(value string) string {
	value = strings.ReplaceAll(value, `\\`, `\\\\`)
	value = strings.ReplaceAll(value, `"`, `\\\"`)
	value = strings.ReplaceAll(value, "%", "%%")
	return `"` + value + `"`
}

func cleanUnitValue(value string) string {
	return strings.TrimSpace(strings.NewReplacer("\n", " ", "\r", " ").Replace(value))
}
