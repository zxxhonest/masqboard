package leases

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"dnsmasq-webui/internal/model"
)

type Reader struct {
	defaultPath string
	mockMode    bool

	mu          sync.RWMutex
	ipToHost    map[string]string
	lastRefresh time.Time
}

func NewReader(defaultPath string, mockMode bool) *Reader {
	return &Reader{
		defaultPath: defaultPath,
		mockMode:    mockMode,
		ipToHost:    make(map[string]string),
	}
}

func (r *Reader) EnsureMockLeases() error {
	if !r.mockMode {
		return nil
	}
	if _, err := os.Stat(r.defaultPath); err == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(r.defaultPath), 0755); err != nil {
		return err
	}
	now := time.Now().Unix()
	lines := []string{
		fmt.Sprintf("%d 00:11:32:aa:bb:10 192.168.1.10 nas-server 01:00:11:32:aa:bb:10", now+41200),
		fmt.Sprintf("%d 52:54:00:8a:1c:20 192.168.1.20 pve-node01 01:52:54:00:8a:1c:20", now+39800),
		fmt.Sprintf("%d a4:83:e7:2c:99:50 192.168.1.50 macbook-pro 01:a4:83:e7:2c:99:50", now+78200),
		fmt.Sprintf("%d b8:27:eb:44:10:91 192.168.1.105 win11-workstation 01:b8:27:eb:44:10:91", now+28400),
		fmt.Sprintf("%d 7c:d1:c3:91:e0:12 192.168.1.112 iphone-16 01:7c:d1:c3:91:e0:12", now+19300),
		fmt.Sprintf("%d f0:18:98:1a:22:cd 192.168.1.118 apple-tv 01:f0:18:98:1a:22:cd", now+33100),
		fmt.Sprintf("%d e4:5f:01:33:bc:77 192.168.1.121 ipad-air 01:e4:5f:01:33:bc:77", now+14500),
		fmt.Sprintf("%d 64:90:c1:55:aa:66 192.168.20.66 mi-airpurifier 01:64:90:c1:55:aa:66", now+16200),
	}
	return os.WriteFile(r.defaultPath, []byte(strings.Join(lines, "\n")+"\n"), 0644)
}

func (r *Reader) ListLeases(configuredPath string, staticHosts []model.DhcpHost) ([]model.DhcpLease, error) {
	path := strings.TrimSpace(configuredPath)
	if path == "" || r.mockMode {
		path = r.defaultPath
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return []model.DhcpLease{}, nil
		}
		return nil, err
	}

	staticMACs := make(map[string]bool, len(staticHosts))
	for _, h := range staticHosts {
		if h.MAC != "" {
			staticMACs[strings.ToLower(strings.TrimSpace(h.MAC))] = true
		}
	}

	now := time.Now().Unix()
	hostMap := make(map[string]string)
	var leases []model.DhcpLease

	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		exp, err := strconv.ParseInt(fields[0], 10, 64)
		if err != nil {
			continue
		}
		mac := strings.ToLower(fields[1])
		ip := fields[2]
		hostname := fields[3]
		clientID := ""
		if len(fields) >= 5 {
			clientID = fields[4]
		}

		if hostname != "" && hostname != "*" {
			hostMap[ip] = hostname
		}
		leases = append(leases, model.DhcpLease{
			ExpiryUnix:    exp,
			RemainingText: formatRemaining(exp - now),
			MAC:           mac,
			IP:            ip,
			Hostname:      hostname,
			ClientID:      clientID,
			IsStatic:      staticMACs[mac],
		})
	}

	r.mu.Lock()
	r.ipToHost = hostMap
	r.lastRefresh = time.Now()
	r.mu.Unlock()

	return leases, nil
}

func (r *Reader) LookupHost(ip string) string {
	r.mu.RLock()
	needRefresh := time.Since(r.lastRefresh) > 15*time.Second
	host := r.ipToHost[ip]
	r.mu.RUnlock()

	if needRefresh {
		_, _ = r.ListLeases("", nil)
		r.mu.RLock()
		host = r.ipToHost[ip]
		r.mu.RUnlock()
	}
	return host
}

func formatRemaining(sec int64) string {
	if sec <= 0 {
		return "已过期"
	}
	h := sec / 3600
	m := (sec % 3600) / 60
	if h > 0 {
		return fmt.Sprintf("%dh %02dm", h, m)
	}
	return fmt.Sprintf("%dm", m)
}
