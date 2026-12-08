package service

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math/rand"
	"net"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"dnsmasq-webui/internal/confparser"
	"dnsmasq-webui/internal/model"
)

var versionRe = regexp.MustCompile(`Dnsmasq version\s+([0-9.]+)`)

type Controller struct {
	serviceName string
	dnsmasqBin  string
	mockMode    bool

	mu            sync.Mutex
	versionOnce   sync.Once
	cachedVersion string
	lastApplyAt   time.Time
	lastRestartAt time.Time
	mockActive    bool
	mockPID       int
	mockStartedAt time.Time
}

func NewController(serviceName, dnsmasqBin string, mockMode bool) *Controller {
	return &Controller{
		serviceName:   serviceName,
		dnsmasqBin:    dnsmasqBin,
		mockMode:      mockMode,
		mockActive:    true,
		mockPID:       1428,
		mockStartedAt: time.Now().Add(-51 * time.Hour),
	}
}

func (c *Controller) MarkConfigWritten() {
	c.mu.Lock()
	c.lastApplyAt = time.Now()
	c.mu.Unlock()
}

func (c *Controller) MarkServiceReloaded() {
	c.mu.Lock()
	c.lastRestartAt = time.Now()
	c.mu.Unlock()
}

func (c *Controller) Status(confMgr *confparser.Manager) model.SystemStatus {
	logCheck := confMgr.CheckLoggingConfig()

	c.mu.Lock()
	pendingRestart := !c.lastApplyAt.IsZero() && c.lastApplyAt.After(c.lastRestartAt)
	mockActive := c.mockActive
	mockPID := c.mockPID
	mockStart := c.mockStartedAt
	c.mu.Unlock()

	if c.mockMode {
		sub := "running"
		cpu := 0.6
		mem := 14.2
		uptime := int64(time.Since(mockStart).Seconds())
		if !mockActive {
			sub = "stopped"
			cpu = 0
			mem = 0
			uptime = 0
		}
		return model.SystemStatus{
			Active:               mockActive,
			SubState:             sub,
			Version:              "2.90",
			PID:                  mockPID,
			UptimeSeconds:        uptime,
			CpuPercent:           cpu,
			MemoryMB:             mem,
			ConfigPendingRestart: pendingRestart,
			MockMode:             true,
			LoggingCheck:         logCheck,
		}
	}

	out, err := exec.Command(
		"systemctl", "show", c.serviceName,
		"-p", "ActiveState,SubState,MainPID,ExecMainStartTimestampMonotonic",
	).Output()

	st := model.SystemStatus{
		Version:              c.getVersion(),
		ConfigPendingRestart: pendingRestart,
		MockMode:             false,
		LoggingCheck:         logCheck,
	}
	if err != nil {
		st.SubState = "unknown"
		return st
	}

	props := parseKeyValues(string(out))
	st.Active = props["ActiveState"] == "active"
	st.SubState = props["SubState"]
	if pid, err := strconv.Atoi(props["MainPID"]); err == nil {
		st.PID = pid
	}
	if st.PID > 0 {
		st.MemoryMB = readProcMemoryMB(st.PID)
		st.UptimeSeconds = readProcUptimeSec(st.PID)
	}
	return st
}

func (c *Controller) Action(action string) (string, error) {
	switch action {
	case "start", "stop", "restart", "reload", "clear-cache":
	default:
		return "", fmt.Errorf("unsupported action: %s", action)
	}

	if c.mockMode {
		c.mu.Lock()
		switch action {
		case "stop":
			c.mockActive = false
			c.mockPID = 0
		case "start", "restart":
			c.mockActive = true
			c.mockPID = 2000 + rand.Intn(4000)
			c.mockStartedAt = time.Now()
			c.lastRestartAt = time.Now()
		case "reload", "clear-cache":
			c.lastRestartAt = time.Now()
		}
		c.mu.Unlock()
		return fmt.Sprintf("mock systemctl %s %s: ok", action, c.serviceName), nil
	}

	if action == "reload" || action == "clear-cache" {
		pid, err := c.getMainPID()
		if err != nil || pid <= 0 {
			return "", fmt.Errorf("cannot locate running dnsmasq PID: %v", err)
		}
		if err := sendSIGHUP(pid); err != nil {
			return "", err
		}
		c.MarkServiceReloaded()
		return fmt.Sprintf("sent SIGHUP to dnsmasq (pid=%d)", pid), nil
	}

	out, err := exec.Command("systemctl", action, c.serviceName).CombinedOutput()
	if err != nil {
		return strings.TrimSpace(string(out)), fmt.Errorf("systemctl %s failed: %w (%s)", action, err, strings.TrimSpace(string(out)))
	}
	if action == "start" || action == "restart" {
		c.MarkServiceReloaded()
	}
	return fmt.Sprintf("systemctl %s %s: ok", action, c.serviceName), nil
}

func (c *Controller) getMainPID() (int, error) {
	out, err := exec.Command("systemctl", "show", c.serviceName, "-p", "MainPID", "--value").Output()
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(string(out)))
}

func (c *Controller) getVersion() string {
	c.versionOnce.Do(func() {
		out, err := exec.Command(c.dnsmasqBin, "--version").Output()
		if err == nil {
			if m := versionRe.FindStringSubmatch(string(out)); len(m) == 2 {
				c.cachedVersion = m[1]
				return
			}
		}
		c.cachedVersion = "unknown"
	})
	return c.cachedVersion
}

// TestUpstream probes an upstream DNS server via UDP query and returns latency in ms.
func (c *Controller) TestUpstream(server string, port int) (float64, error) {
	if port <= 0 {
		port = 53
	}
	if c.mockMode {
		time.Sleep(time.Duration(4+rand.Intn(28)) * time.Millisecond)
		return float64(4+rand.Intn(30)) + 0.4, nil
	}
	_, lat, err := rawDNSLookup(net.JoinHostPort(server, strconv.Itoa(port)), "example.com", "A", 3*time.Second)
	return lat, err
}

// Diagnose executes a DNS lookup against local dnsmasq.
func (c *Controller) Diagnose(domain, qtype string, port int) model.DiagnoseResult {
	if port <= 0 {
		port = 53
	}
	if qtype == "" {
		qtype = "A"
	}
	target := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))

	if c.mockMode {
		lat := float64(1+rand.Intn(18)) + 0.3
		return model.DiagnoseResult{
			Domain:    domain,
			Type:      strings.ToUpper(qtype),
			Server:    target,
			Answers:   []string{"93.184.216.34"},
			LatencyMs: lat,
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	r := &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			d := net.Dialer{Timeout: 3 * time.Second}
			return d.DialContext(ctx, "udp", target)
		},
	}
	start := time.Now()
	var answers []string
	var err error
	switch strings.ToUpper(qtype) {
	case "CNAME":
		var cname string
		cname, err = r.LookupCNAME(ctx, domain)
		if err == nil {
			answers = []string{cname}
		}
	case "TXT":
		answers, err = r.LookupTXT(ctx, domain)
	default:
		var ips []net.IP
		ips, err = r.LookupIP(ctx, "ip", domain)
		for _, ip := range ips {
			answers = append(answers, ip.String())
		}
	}
	lat := float64(time.Since(start).Microseconds()) / 1000.0
	res := model.DiagnoseResult{
		Domain:    domain,
		Type:      strings.ToUpper(qtype),
		Server:    target,
		Answers:   answers,
		LatencyMs: float64(int(lat*10+0.5)) / 10.0,
	}
	if err != nil {
		res.Error = err.Error()
	}
	return res
}

func rawDNSLookup(addr, domain, qtype string, timeout time.Duration) ([]string, float64, error) {
	conn, err := net.DialTimeout("udp", addr, timeout)
	if err != nil {
		return nil, 0, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))

	pkt := buildDNSQueryPacket(domain, qtype)
	start := time.Now()
	if _, err := conn.Write(pkt); err != nil {
		return nil, 0, err
	}
	buf := make([]byte, 512)
	n, err := conn.Read(buf)
	lat := float64(time.Since(start).Microseconds()) / 1000.0
	if err != nil {
		return nil, lat, err
	}
	if n < 12 {
		return nil, lat, errors.New("short DNS response")
	}
	return []string{fmt.Sprintf("response=%d bytes", n)}, float64(int(lat*10+0.5)) / 10.0, nil
}

func buildDNSQueryPacket(domain, qtype string) []byte {
	var buf []byte
	buf = append(buf, 0x12, 0x34) // ID
	buf = append(buf, 0x01, 0x00) // Standard query, recursion desired
	buf = append(buf, 0x00, 0x01) // QDCOUNT = 1
	buf = append(buf, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00)
	for _, label := range strings.Split(strings.TrimSuffix(domain, "."), ".") {
		if label == "" {
			continue
		}
		buf = append(buf, byte(len(label)))
		buf = append(buf, []byte(label)...)
	}
	buf = append(buf, 0x00) // root
	qt := uint16(1)
	if strings.EqualFold(qtype, "AAAA") {
		qt = 28
	}
	var tail [4]byte
	binary.BigEndian.PutUint16(tail[0:2], qt)
	binary.BigEndian.PutUint16(tail[2:4], 1) // IN
	return append(buf, tail[:]...)
}

func parseKeyValues(out string) map[string]string {
	m := make(map[string]string)
	for _, line := range strings.Split(out, "\n") {
		if idx := strings.IndexByte(line, '='); idx > 0 {
			m[strings.TrimSpace(line[:idx])] = strings.TrimSpace(line[idx+1:])
		}
	}
	return m
}

func readProcMemoryMB(pid int) float64 {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "VmRSS:") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				if kb, err := strconv.ParseFloat(fields[1], 64); err == nil {
					return float64(int((kb/1024.0)*10+0.5)) / 10.0
				}
			}
		}
	}
	return 0
}

func readProcUptimeSec(pid int) int64 {
	info, err := os.Stat(fmt.Sprintf("/proc/%d", pid))
	if err != nil {
		return 0
	}
	return int64(time.Since(info.ModTime()).Seconds())
}
