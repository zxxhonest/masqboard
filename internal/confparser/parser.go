package confparser

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"dnsmasq-webui/internal/model"
)

var (
	ErrNotFound     = errors.New("config item not found")
	ErrHashConflict = errors.New("config file was modified externally, please refresh")
)

type ValidationError struct {
	Output string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("dnsmasq syntax check failed: %s", e.Output)
}

type LineNode struct {
	Raw           string
	IsComment     bool
	Key           string
	Value         string
	HasValue      bool
	InlineComment string
	ID            string
	Category      string // "upstream", "record", "range", "host", "option", ""
}

type Manager struct {
	mu         sync.Mutex
	confPath   string
	lockPath   string
	dnsmasqBin string
	mockMode   bool
}

func NewManager(confPath, lockPath, dnsmasqBin string, mockMode bool) *Manager {
	return &Manager{
		confPath:   confPath,
		lockPath:   lockPath,
		dnsmasqBin: dnsmasqBin,
		mockMode:   mockMode,
	}
}

func (m *Manager) ConfPath() string {
	return m.confPath
}

func (m *Manager) EnsureMockConfig() error {
	if !m.mockMode {
		return nil
	}
	if _, err := os.Stat(m.confPath); err == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(m.confPath), 0755); err != nil {
		return err
	}
	sample := `# /etc/dnsmasq.conf (Mock Mode)
# 原有手工配置与注释完整保留，WebUI 仅局部更新管理的指令

# === 基础 DNS 配置 ===
port=53
interface=eth0
interface=br-lan
listen-address=127.0.0.1
listen-address=192.168.1.1
bind-interfaces
cache-size=4096
dns-forward-max=150
domain-needed
bogus-priv
no-resolv
log-queries=extra

# === 上游 DNS (server=) ===
server=223.5.5.5 # 阿里公共 DNS
server=119.29.29.29 # 腾讯 DNSPod
server=/corp.internal/10.0.0.53 # 公司内网域分流
server=/github.com/1.1.1.1 # 海外研发域名

# === 本地静态解析与拦截 ===
host-record=nas.home.arpa,192.168.1.10 # 群晖 NAS
host-record=pve.home.arpa,192.168.1.20 # Proxmox 宿主机
address=/dev.local/192.168.1.50 # 本地开发泛域名
cname=git.home.arpa,nas.home.arpa # Gitea 服务别名
address=/doubleclick.net/0.0.0.0 # 广告域名屏蔽
address=/telemetry.example.com/0.0.0.0 # 遥测上报拦截

# === DHCP 配置 ===
dhcp-authoritative
dhcp-leasefile=/var/lib/misc/dnsmasq.leases
dhcp-lease-max=256
dhcp-range=interface:br-lan,set:lan,192.168.1.100,192.168.1.220,255.255.255.0,12h # 主局域网地址池
dhcp-range=interface:eth0.20,set:iot,192.168.20.50,192.168.20.200,255.255.255.0,6h # IoT 设备隔离网段
dhcp-host=00:11:32:aa:bb:10,set:lan,192.168.1.10,nas-server,infinite # 群晖 NAS 固定IP
dhcp-host=52:54:00:8a:1c:20,set:lan,192.168.1.20,pve-node01,infinite # 虚拟化宿主机
dhcp-host=a4:83:e7:2c:99:50,set:lan,192.168.1.50,macbook-pro,24h # 办公笔记本
dhcp-host=dc:a6:32:77:01:88,set:lan,192.168.1.88,pi-monitor,24h # 树莓派探针
dhcp-option=tag:lan,option:router,192.168.1.1 # 主路由网关
dhcp-option=tag:lan,option:dns-server,192.168.1.1 # 指向本机 dnsmasq
dhcp-option=option:ntp-server,192.168.1.1 # 局域网校时
dhcp-option=tag:lan,option:domain-name,home.arpa # 本地域后缀

# === 用户自定义保留配置（WebUI 不触碰） ===
edns-packet-max=1232
local-ttl=60
`
	return os.WriteFile(m.confPath, []byte(sample), 0644)
}

func (m *Manager) ReadRaw() (model.RawConfigResponse, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	data, err := os.ReadFile(m.confPath)
	if err != nil {
		return model.RawConfigResponse{}, err
	}
	_, bakErr := os.Stat(m.confPath + ".bak")
	return model.RawConfigResponse{
		Content: string(data),
		Hash:    hashBytes(data),
		HasBak:  bakErr == nil,
	}, nil
}

func (m *Manager) ReadBundle() (model.ManagedConfigBundle, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	data, err := os.ReadFile(m.confPath)
	if err != nil {
		return model.ManagedConfigBundle{}, err
	}
	nodes := parseLines(string(data))
	bundle := nodesToBundle(nodes)
	bundle.BaseHash = hashBytes(data)
	return bundle, nil
}

// CheckLoggingConfig verifies log-queries=extra and ensures log-facility isn't hijacked to a plain file.
func (m *Manager) CheckLoggingConfig() model.LoggingCheck {
	data, err := os.ReadFile(m.confPath)
	if err != nil {
		return model.LoggingCheck{
			LogQueriesExtra: false,
			JournaldReady:   false,
			Warning:         fmt.Sprintf("无法读取配置文件: %v", err),
		}
	}
	nodes := parseLines(string(data))
	hasExtra := false
	hasFileFacility := false
	facilityVal := ""
	for _, n := range nodes {
		if n.IsComment {
			continue
		}
		if n.Key == "log-queries" && strings.EqualFold(strings.TrimSpace(n.Value), "extra") {
			hasExtra = true
		}
		if n.Key == "log-facility" {
			v := strings.TrimSpace(n.Value)
			if v != "" && v != "-" && !strings.HasPrefix(strings.ToUpper(v), "LOCAL") && !strings.EqualFold(v, "DAEMON") {
				hasFileFacility = true
				facilityVal = v
			}
		}
	}
	var warnings []string
	if !hasExtra {
		warnings = append(warnings, "未配置 log-queries=extra，无法进行并发配对与毫秒级延迟统计")
	}
	if hasFileFacility {
		warnings = append(warnings, fmt.Sprintf("检测到 log-facility=%s，日志未输出到 journald", facilityVal))
	}
	return model.LoggingCheck{
		LogQueriesExtra: hasExtra,
		JournaldReady:   hasExtra && !hasFileFacility,
		Warning:         strings.Join(warnings, "；"),
	}
}

func (m *Manager) ValidateText(content string) (string, error) {
	return m.validateContent([]byte(content))
}

// WriteRaw atomically validates and writes raw config text under write lock.
func (m *Manager) WriteRaw(content, baseHash string) (model.RawConfigResponse, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	fl, err := acquireOSFileLock(m.lockPath)
	if err != nil {
		return model.RawConfigResponse{}, "", err
	}
	defer fl.release()

	current, err := os.ReadFile(m.confPath)
	if err == nil && baseHash != "" && hashBytes(current) != baseHash {
		return model.RawConfigResponse{}, "", ErrHashConflict
	}

	normalized := strings.ReplaceAll(content, "\r\n", "\n")
	if !strings.HasSuffix(normalized, "\n") {
		normalized += "\n"
	}

	out, err := m.validateAndSwap([]byte(normalized))
	if err != nil {
		return model.RawConfigResponse{}, out, err
	}

	return model.RawConfigResponse{
		Content: normalized,
		Hash:    hashBytes([]byte(normalized)),
		HasBak:  true,
	}, out, nil
}

// RollbackFromBackup validates and restores /etc/dnsmasq.conf.bak under write lock.
func (m *Manager) RollbackFromBackup() (model.RawConfigResponse, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	fl, err := acquireOSFileLock(m.lockPath)
	if err != nil {
		return model.RawConfigResponse{}, "", err
	}
	defer fl.release()

	bakData, err := os.ReadFile(m.confPath + ".bak")
	if err != nil {
		return model.RawConfigResponse{}, "", err
	}
	out, err := m.validateAndSwap(bakData)
	if err != nil {
		return model.RawConfigResponse{}, out, err
	}
	return model.RawConfigResponse{
		Content: string(bakData),
		Hash:    hashBytes(bakData),
		HasBak:  true,
	}, out, nil
}

// ApplyBundle acquires write lock, reads latest config, applies only UI-managed directives
// (modify in place if matched, insert if absent, remove if deleted), validates, and atomically replaces.
func (m *Manager) ApplyBundle(bundle model.ManagedConfigBundle) (model.ManagedConfigBundle, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	fl, err := acquireOSFileLock(m.lockPath)
	if err != nil {
		return model.ManagedConfigBundle{}, "", err
	}
	defer fl.release()

	current, err := os.ReadFile(m.confPath)
	if err != nil {
		return model.ManagedConfigBundle{}, "", err
	}

	nodes := parseLines(string(current))
	nodes = applyBundleToNodes(nodes, bundle)
	rendered := renderNodes(nodes)

	out, err := m.validateAndSwap([]byte(rendered))
	if err != nil {
		return model.ManagedConfigBundle{}, out, err
	}

	updated := nodesToBundle(parseLines(rendered))
	updated.BaseHash = hashBytes([]byte(rendered))
	return updated, out, nil
}

// EnableLogQueriesExtra safely ensures log-queries=extra exists in dnsmasq.conf.
func (m *Manager) EnableLogQueriesExtra() (string, error) {
	bundle, err := m.ReadBundle()
	if err != nil {
		return "", err
	}
	bundle.DnsSettings.LogQueriesExtra = true
	_, out, err := m.ApplyBundle(bundle)
	return out, err
}

// MutateBundle provides a short write-lock helper for single-item CRUD endpoints.
func (m *Manager) MutateBundle(fn func(b *model.ManagedConfigBundle) error) (model.ManagedConfigBundle, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	fl, err := acquireOSFileLock(m.lockPath)
	if err != nil {
		return model.ManagedConfigBundle{}, "", err
	}
	defer fl.release()

	current, err := os.ReadFile(m.confPath)
	if err != nil {
		return model.ManagedConfigBundle{}, "", err
	}
	nodes := parseLines(string(current))
	bundle := nodesToBundle(nodes)
	if err := fn(&bundle); err != nil {
		return model.ManagedConfigBundle{}, "", err
	}
	nodes = applyBundleToNodes(nodes, bundle)
	rendered := renderNodes(nodes)

	out, err := m.validateAndSwap([]byte(rendered))
	if err != nil {
		return model.ManagedConfigBundle{}, out, err
	}
	updated := nodesToBundle(parseLines(rendered))
	updated.BaseHash = hashBytes([]byte(rendered))
	return updated, out, nil
}

func (m *Manager) validateAndSwap(newData []byte) (string, error) {
	dir := filepath.Dir(m.confPath)
	tmpFile := filepath.Join(dir, ".dnsmasq.conf.webui.tmp")

	mode := os.FileMode(0644)
	if info, err := os.Stat(m.confPath); err == nil {
		mode = info.Mode()
	}

	if err := os.WriteFile(tmpFile, newData, mode); err != nil {
		return "", err
	}
	defer func() { _ = os.Remove(tmpFile) }()

	out, err := m.validateTmpFile(tmpFile, newData)
	if err != nil {
		return out, err
	}

	// Backup existing file before atomic swap
	if oldData, err := os.ReadFile(m.confPath); err == nil {
		_ = os.WriteFile(m.confPath+".bak", oldData, mode)
	}

	if err := os.Rename(tmpFile, m.confPath); err != nil {
		return out, err
	}
	return out, nil
}

func (m *Manager) validateContent(data []byte) (string, error) {
	dir := filepath.Dir(m.confPath)
	_ = os.MkdirAll(dir, 0755)
	tmpFile := filepath.Join(dir, ".dnsmasq.conf.validate.tmp")
	if err := os.WriteFile(tmpFile, data, 0644); err != nil {
		return "", err
	}
	defer func() { _ = os.Remove(tmpFile) }()
	return m.validateTmpFile(tmpFile, data)
}

func (m *Manager) validateTmpFile(tmpPath string, data []byte) (string, error) {
	if m.mockMode {
		// Mock validator checks intentional invalid markers and port bounds
		text := string(data)
		if strings.Contains(text, "invalid-syntax") {
			msg := fmt.Sprintf("dnsmasq: bad option at %s\ndnsmasq: syntax check FAILED.", tmpPath)
			return msg, &ValidationError{Output: msg}
		}
		for _, n := range parseLines(text) {
			if !n.IsComment && n.Key == "port" {
				p, err := strconv.Atoi(strings.TrimSpace(n.Value))
				if err != nil || p < 0 || p > 65535 {
					msg := fmt.Sprintf("dnsmasq: bad port '%s' in %s", n.Value, tmpPath)
					return msg, &ValidationError{Output: msg}
				}
			}
		}
		return "dnsmasq: syntax check OK. (mock)", nil
	}

	cmd := exec.Command(m.dnsmasqBin, "--test", "-C", tmpPath)
	var combined bytes.Buffer
	cmd.Stdout = &combined
	cmd.Stderr = &combined
	err := cmd.Run()
	out := strings.TrimSpace(combined.String())
	if err != nil {
		if out == "" {
			out = err.Error()
		}
		return out, &ValidationError{Output: out}
	}
	if out == "" {
		out = "dnsmasq: syntax check OK."
	}
	return out, nil
}

func hashBytes(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// --- Line Parser & Renderer ---

func parseLines(content string) []LineNode {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	rawLines := strings.Split(content, "\n")
	if len(rawLines) > 0 && rawLines[len(rawLines)-1] == "" {
		rawLines = rawLines[:len(rawLines)-1]
	}

	nodes := make([]LineNode, 0, len(rawLines))
	seen := make(map[string]int)

	for _, raw := range rawLines {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			nodes = append(nodes, LineNode{Raw: raw, IsComment: true})
			continue
		}

		directive, comment := splitInlineComment(trimmed)
		key := directive
		val := ""
		hasVal := false
		if eqIdx := strings.IndexByte(directive, '='); eqIdx >= 0 {
			key = strings.TrimSpace(directive[:eqIdx])
			val = strings.TrimSpace(directive[eqIdx+1:])
			hasVal = true
		} else {
			key = strings.TrimSpace(directive)
		}

		cat := categorizeKey(key, val)
		id := ""
		if cat != "" {
			base := shortHash(key + "=" + val)
			occ := seen[base]
			seen[base] = occ + 1
			id = fmt.Sprintf("%s:%d", base, occ)
		}

		nodes = append(nodes, LineNode{
			Raw:           raw,
			IsComment:     false,
			Key:           key,
			Value:         val,
			HasValue:      hasVal,
			InlineComment: comment,
			ID:            id,
			Category:      cat,
		})
	}
	return nodes
}

func splitInlineComment(line string) (string, string) {
	// In dnsmasq.conf, '#' starts an inline comment only when preceded by whitespace
	// (so server=8.8.8.8#53 is preserved as part of the directive).
	for i := 1; i < len(line); i++ {
		if line[i] == '#' && (line[i-1] == ' ' || line[i-1] == '\t') {
			return strings.TrimSpace(line[:i]), strings.TrimSpace(line[i+1:])
		}
	}
	return line, ""
}

func categorizeKey(key, val string) string {
	switch key {
	case "server":
		return "upstream"
	case "host-record", "address", "cname":
		return "record"
	case "dhcp-range":
		return "range"
	case "dhcp-host":
		return "host"
	case "dhcp-option":
		return "option"
	default:
		_ = val
		return ""
	}
}

func shortHash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])[:12]
}

func renderNodes(nodes []LineNode) string {
	lines := make([]string, len(nodes))
	for i, n := range nodes {
		lines[i] = n.Raw
	}
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}

func formatDirective(key, val string, hasVal bool, comment string) string {
	line := key
	if hasVal {
		line = key + "=" + val
	}
	if comment != "" {
		line += " # " + comment
	}
	return line
}

// --- Nodes <-> ManagedConfigBundle ---

func nodesToBundle(nodes []LineNode) model.ManagedConfigBundle {
	b := model.ManagedConfigBundle{
		DnsSettings: model.DnsSettings{
			Port:          53,
			CacheSize:     150,
			DnsForwardMax: 150,
		},
		DhcpSettings: model.DhcpSettings{
			LeaseFile: "/var/lib/misc/dnsmasq.leases",
			LeaseMax:  150,
		},
		Upstreams:   []model.UpstreamServer{},
		DnsRecords:  []model.DnsRecord{},
		DhcpRanges:  []model.DhcpRange{},
		DhcpHosts:   []model.DhcpHost{},
		DhcpOptions: []model.DhcpOption{},
	}

	var ifaces []string
	var listens []string

	for _, n := range nodes {
		if n.IsComment {
			continue
		}
		switch n.Key {
		case "port":
			if v, err := strconv.Atoi(n.Value); err == nil {
				b.DnsSettings.Port = v
			}
		case "interface":
			if n.Value != "" {
				ifaces = append(ifaces, n.Value)
			}
		case "listen-address":
			if n.Value != "" {
				listens = append(listens, n.Value)
			}
		case "bind-interfaces":
			b.DnsSettings.BindInterfaces = true
		case "cache-size":
			if v, err := strconv.Atoi(n.Value); err == nil {
				b.DnsSettings.CacheSize = v
			}
		case "dns-forward-max":
			if v, err := strconv.Atoi(n.Value); err == nil {
				b.DnsSettings.DnsForwardMax = v
			}
		case "domain-needed":
			b.DnsSettings.DomainNeeded = true
		case "bogus-priv":
			b.DnsSettings.BogusPriv = true
		case "no-resolv":
			b.DnsSettings.NoResolv = true
		case "strict-order":
			b.DnsSettings.StrictOrder = true
		case "all-servers":
			b.DnsSettings.AllServers = true
		case "no-negcache":
			b.DnsSettings.NoNegcache = true
		case "dnssec":
			b.DnsSettings.DNSSEC = true
		case "log-queries":
			if strings.EqualFold(n.Value, "extra") {
				b.DnsSettings.LogQueriesExtra = true
			}
		case "dhcp-authoritative":
			b.DhcpSettings.Authoritative = true
		case "dhcp-leasefile":
			if n.Value != "" {
				b.DhcpSettings.LeaseFile = n.Value
			}
		case "dhcp-lease-max":
			if v, err := strconv.Atoi(n.Value); err == nil {
				b.DhcpSettings.LeaseMax = v
			}
		case "server":
			b.Upstreams = append(b.Upstreams, parseUpstreamNode(n))
		case "host-record", "address", "cname":
			b.DnsRecords = append(b.DnsRecords, parseRecordNode(n))
		case "dhcp-range":
			b.DhcpRanges = append(b.DhcpRanges, parseRangeNode(n))
		case "dhcp-host":
			b.DhcpHosts = append(b.DhcpHosts, parseHostNode(n))
		case "dhcp-option":
			b.DhcpOptions = append(b.DhcpOptions, parseOptionNode(n))
		}
	}

	b.DnsSettings.Interfaces = strings.Join(ifaces, ", ")
	b.DnsSettings.ListenAddresses = strings.Join(listens, ", ")
	return b
}

func parseUpstreamNode(n LineNode) model.UpstreamServer {
	u := model.UpstreamServer{
		ID:      n.ID,
		Port:    53,
		Comment: n.InlineComment,
	}
	val := n.Value
	if strings.HasPrefix(val, "/") {
		// /domain/server
		parts := strings.SplitN(val[1:], "/", 2)
		if len(parts) == 2 {
			u.Domain = parts[0]
			val = parts[1]
		}
	}
	if hashIdx := strings.IndexByte(val, '#'); hashIdx >= 0 {
		u.Server = val[:hashIdx]
		if p, err := strconv.Atoi(val[hashIdx+1:]); err == nil {
			u.Port = p
		}
	} else {
		u.Server = val
	}
	return u
}

func formatUpstreamNode(u model.UpstreamServer) LineNode {
	target := strings.TrimSpace(u.Server)
	if u.Port > 0 && u.Port != 53 {
		target = fmt.Sprintf("%s#%d", target, u.Port)
	}
	val := target
	if strings.TrimSpace(u.Domain) != "" {
		val = fmt.Sprintf("/%s/%s", strings.TrimSpace(u.Domain), target)
	}
	return LineNode{
		Raw:           formatDirective("server", val, true, u.Comment),
		Key:           "server",
		Value:         val,
		HasValue:      true,
		InlineComment: u.Comment,
		Category:      "upstream",
	}
}

func parseRecordNode(n LineNode) model.DnsRecord {
	r := model.DnsRecord{
		ID:      n.ID,
		Comment: n.InlineComment,
	}
	switch n.Key {
	case "host-record":
		r.Type = model.RecordHost
		parts := strings.SplitN(n.Value, ",", 2)
		if len(parts) == 2 {
			r.Domain = strings.TrimSpace(parts[0])
			r.Value = strings.TrimSpace(parts[1])
		}
	case "cname":
		r.Type = model.RecordCName
		parts := strings.SplitN(n.Value, ",", 2)
		if len(parts) == 2 {
			r.Domain = strings.TrimSpace(parts[0])
			r.Value = strings.TrimSpace(parts[1])
		}
	case "address":
		val := strings.TrimPrefix(n.Value, "/")
		parts := strings.SplitN(val, "/", 2)
		if len(parts) == 2 {
			r.Domain = strings.TrimSpace(parts[0])
			r.Value = strings.TrimSpace(parts[1])
		}
		if r.Value == "0.0.0.0" || r.Value == "::" || r.Value == "" {
			r.Type = model.RecordBlock
			if r.Value == "" {
				r.Value = "0.0.0.0"
			}
		} else {
			r.Type = model.RecordAddress
		}
	}
	return r
}

func formatRecordNode(r model.DnsRecord) LineNode {
	var key, val string
	switch r.Type {
	case model.RecordHost:
		key = "host-record"
		val = fmt.Sprintf("%s,%s", strings.TrimSpace(r.Domain), strings.TrimSpace(r.Value))
	case model.RecordCName:
		key = "cname"
		val = fmt.Sprintf("%s,%s", strings.TrimSpace(r.Domain), strings.TrimSpace(r.Value))
	case model.RecordBlock:
		key = "address"
		v := strings.TrimSpace(r.Value)
		if v == "" {
			v = "0.0.0.0"
		}
		val = fmt.Sprintf("/%s/%s", strings.TrimSpace(r.Domain), v)
	default:
		key = "address"
		val = fmt.Sprintf("/%s/%s", strings.TrimSpace(r.Domain), strings.TrimSpace(r.Value))
	}
	return LineNode{
		Raw:           formatDirective(key, val, true, r.Comment),
		Key:           key,
		Value:         val,
		HasValue:      true,
		InlineComment: r.Comment,
		Category:      "record",
	}
}

func parseRangeNode(n LineNode) model.DhcpRange {
	r := model.DhcpRange{
		ID:      n.ID,
		Comment: n.InlineComment,
	}
	tokens := splitCommaTrim(n.Value)
	var ips []string
	for _, tok := range tokens {
		switch {
		case strings.HasPrefix(tok, "interface:"):
			r.InterfaceName = strings.TrimPrefix(tok, "interface:")
		case strings.HasPrefix(tok, "set:"):
			r.Tag = strings.TrimPrefix(tok, "set:")
		case strings.HasPrefix(tok, "tag:"):
			r.Tag = strings.TrimPrefix(tok, "tag:")
		default:
			ips = append(ips, tok)
		}
	}
	if len(ips) >= 1 {
		r.StartIP = ips[0]
	}
	if len(ips) >= 2 {
		r.EndIP = ips[1]
	}
	if len(ips) >= 3 {
		// Could be netmask or lease time
		if strings.Contains(ips[2], ".") {
			r.Netmask = ips[2]
			if len(ips) >= 4 {
				r.LeaseTime = ips[3]
			}
		} else {
			r.LeaseTime = ips[2]
		}
	}
	return r
}

func formatRangeNode(r model.DhcpRange) LineNode {
	var parts []string
	if strings.TrimSpace(r.InterfaceName) != "" {
		parts = append(parts, "interface:"+strings.TrimSpace(r.InterfaceName))
	}
	if strings.TrimSpace(r.Tag) != "" {
		parts = append(parts, "set:"+strings.TrimSpace(r.Tag))
	}
	parts = append(parts, strings.TrimSpace(r.StartIP), strings.TrimSpace(r.EndIP))
	if strings.TrimSpace(r.Netmask) != "" {
		parts = append(parts, strings.TrimSpace(r.Netmask))
	}
	if strings.TrimSpace(r.LeaseTime) != "" {
		parts = append(parts, strings.TrimSpace(r.LeaseTime))
	}
	val := strings.Join(parts, ",")
	return LineNode{
		Raw:           formatDirective("dhcp-range", val, true, r.Comment),
		Key:           "dhcp-range",
		Value:         val,
		HasValue:      true,
		InlineComment: r.Comment,
		Category:      "range",
	}
}

func parseHostNode(n LineNode) model.DhcpHost {
	h := model.DhcpHost{
		ID:      n.ID,
		Comment: n.InlineComment,
	}
	tokens := splitCommaTrim(n.Value)
	for _, tok := range tokens {
		switch {
		case tok == "ignore":
			h.Ignore = true
		case strings.HasPrefix(tok, "set:"):
			h.Tag = strings.TrimPrefix(tok, "set:")
		case strings.Contains(tok, ":"):
			if h.MAC == "" {
				h.MAC = tok
			}
		case isIPv4OrV6Like(tok):
			h.IP = tok
		case isLeaseDuration(tok):
			h.LeaseTime = tok
		default:
			if h.Hostname == "" {
				h.Hostname = tok
			}
		}
	}
	return h
}

func formatHostNode(h model.DhcpHost) LineNode {
	var parts []string
	if strings.TrimSpace(h.MAC) != "" {
		parts = append(parts, strings.TrimSpace(h.MAC))
	}
	if strings.TrimSpace(h.Tag) != "" {
		parts = append(parts, "set:"+strings.TrimSpace(h.Tag))
	}
	if h.Ignore {
		parts = append(parts, "ignore")
	} else {
		if strings.TrimSpace(h.IP) != "" {
			parts = append(parts, strings.TrimSpace(h.IP))
		}
		if strings.TrimSpace(h.Hostname) != "" {
			parts = append(parts, strings.TrimSpace(h.Hostname))
		}
		if strings.TrimSpace(h.LeaseTime) != "" {
			parts = append(parts, strings.TrimSpace(h.LeaseTime))
		}
	}
	val := strings.Join(parts, ",")
	return LineNode{
		Raw:           formatDirective("dhcp-host", val, true, h.Comment),
		Key:           "dhcp-host",
		Value:         val,
		HasValue:      true,
		InlineComment: h.Comment,
		Category:      "host",
	}
}

func parseOptionNode(n LineNode) model.DhcpOption {
	o := model.DhcpOption{
		ID:      n.ID,
		Comment: n.InlineComment,
	}
	tokens := splitCommaTrim(n.Value)
	idx := 0
	if idx < len(tokens) && strings.HasPrefix(tokens[idx], "tag:") {
		o.Tag = strings.TrimPrefix(tokens[idx], "tag:")
		idx++
	}
	if idx < len(tokens) {
		o.Code = tokens[idx]
		idx++
	}
	if idx < len(tokens) {
		o.Value = strings.Join(tokens[idx:], ",")
	}
	o.Name = optionDisplayName(o.Code)
	return o
}

func formatOptionNode(o model.DhcpOption) LineNode {
	var parts []string
	if strings.TrimSpace(o.Tag) != "" {
		parts = append(parts, "tag:"+strings.TrimSpace(o.Tag))
	}
	parts = append(parts, strings.TrimSpace(o.Code), strings.TrimSpace(o.Value))
	val := strings.Join(parts, ",")
	return LineNode{
		Raw:           formatDirective("dhcp-option", val, true, o.Comment),
		Key:           "dhcp-option",
		Value:         val,
		HasValue:      true,
		InlineComment: o.Comment,
		Category:      "option",
	}
}

func optionDisplayName(code string) string {
	switch code {
	case "option:router", "3":
		return "默认网关 (Option 3)"
	case "option:dns-server", "6":
		return "DNS 服务器 (Option 6)"
	case "option:domain-name", "15":
		return "搜索域 (Option 15)"
	case "option:mtu", "26":
		return "MTU (Option 26)"
	case "option:ntp-server", "42":
		return "NTP 服务器 (Option 42)"
	default:
		return code
	}
}

// --- Partial In-Place Update Engine ---

func applyBundleToNodes(nodes []LineNode, bundle model.ManagedConfigBundle) []LineNode {
	// 1. Single-value & boolean keys (modify in place if present, insert if needed, delete if false)
	nodes = upsertIntKey(nodes, "port", bundle.DnsSettings.Port, 53)
	nodes = replaceMultiValueKey(nodes, "interface", splitCommaTrim(bundle.DnsSettings.Interfaces))
	nodes = replaceMultiValueKey(nodes, "listen-address", splitCommaTrim(bundle.DnsSettings.ListenAddresses))
	nodes = upsertBoolKey(nodes, "bind-interfaces", bundle.DnsSettings.BindInterfaces)
	nodes = upsertIntKey(nodes, "cache-size", bundle.DnsSettings.CacheSize, 150)
	nodes = upsertIntKey(nodes, "dns-forward-max", bundle.DnsSettings.DnsForwardMax, 150)
	nodes = upsertBoolKey(nodes, "domain-needed", bundle.DnsSettings.DomainNeeded)
	nodes = upsertBoolKey(nodes, "bogus-priv", bundle.DnsSettings.BogusPriv)
	nodes = upsertBoolKey(nodes, "no-resolv", bundle.DnsSettings.NoResolv)
	nodes = upsertBoolKey(nodes, "strict-order", bundle.DnsSettings.StrictOrder)
	nodes = upsertBoolKey(nodes, "all-servers", bundle.DnsSettings.AllServers)
	nodes = upsertBoolKey(nodes, "no-negcache", bundle.DnsSettings.NoNegcache)
	nodes = upsertBoolKey(nodes, "dnssec", bundle.DnsSettings.DNSSEC)
	nodes = upsertStringBoolKey(nodes, "log-queries", "extra", bundle.DnsSettings.LogQueriesExtra)

	nodes = upsertBoolKey(nodes, "dhcp-authoritative", bundle.DhcpSettings.Authoritative)
	nodes = upsertStringKey(nodes, "dhcp-leasefile", bundle.DhcpSettings.LeaseFile, "/var/lib/misc/dnsmasq.leases")
	nodes = upsertIntKey(nodes, "dhcp-lease-max", bundle.DhcpSettings.LeaseMax, 150)

	// 2. Managed collections (match by ID -> modify in place; missing in file -> insert near siblings; removed -> delete)
	nodes = reconcileCategory(nodes, "upstream", toKeyedUpstreams(bundle.Upstreams))
	nodes = reconcileCategory(nodes, "record", toKeyedRecords(bundle.DnsRecords))
	nodes = reconcileCategory(nodes, "range", toKeyedRanges(bundle.DhcpRanges))
	nodes = reconcileCategory(nodes, "host", toKeyedHosts(bundle.DhcpHosts))
	nodes = reconcileCategory(nodes, "option", toKeyedOptions(bundle.DhcpOptions))

	return nodes
}

type keyedNode struct {
	id   string
	node LineNode
}

func toKeyedUpstreams(items []model.UpstreamServer) []keyedNode {
	out := make([]keyedNode, len(items))
	for i, it := range items {
		out[i] = keyedNode{id: it.ID, node: formatUpstreamNode(it)}
	}
	return out
}

func toKeyedRecords(items []model.DnsRecord) []keyedNode {
	out := make([]keyedNode, len(items))
	for i, it := range items {
		out[i] = keyedNode{id: it.ID, node: formatRecordNode(it)}
	}
	return out
}

func toKeyedRanges(items []model.DhcpRange) []keyedNode {
	out := make([]keyedNode, len(items))
	for i, it := range items {
		out[i] = keyedNode{id: it.ID, node: formatRangeNode(it)}
	}
	return out
}

func toKeyedHosts(items []model.DhcpHost) []keyedNode {
	out := make([]keyedNode, len(items))
	for i, it := range items {
		out[i] = keyedNode{id: it.ID, node: formatHostNode(it)}
	}
	return out
}

func toKeyedOptions(items []model.DhcpOption) []keyedNode {
	out := make([]keyedNode, len(items))
	for i, it := range items {
		out[i] = keyedNode{id: it.ID, node: formatOptionNode(it)}
	}
	return out
}

func reconcileCategory(nodes []LineNode, category string, desired []keyedNode) []LineNode {
	desiredByID := make(map[string]LineNode, len(desired))
	for _, d := range desired {
		if d.id != "" {
			desiredByID[d.id] = d.node
		}
	}

	matchedIDs := make(map[string]bool)
	result := make([]LineNode, 0, len(nodes)+len(desired))
	lastCatPos := -1

	for _, n := range nodes {
		if n.IsComment || n.Category != category {
			result = append(result, n)
			continue
		}
		if replacement, ok := desiredByID[n.ID]; ok && !matchedIDs[n.ID] {
			matchedIDs[n.ID] = true
			result = append(result, replacement)
			lastCatPos = len(result) - 1
		}
		// Otherwise: this item was deleted in the UI -> omit it from result
	}

	// Collect newly added items (empty ID or ID not matched)
	var inserts []LineNode
	for _, d := range desired {
		if d.id == "" || !matchedIDs[d.id] {
			inserts = append(inserts, d.node)
		}
	}
	if len(inserts) == 0 {
		return result
	}

	if lastCatPos >= 0 {
		head := append([]LineNode{}, result[:lastCatPos+1]...)
		head = append(head, inserts...)
		head = append(head, result[lastCatPos+1:]...)
		return head
	}

	// Category had no existing lines: append at end
	return append(result, inserts...)
}

func upsertIntKey(nodes []LineNode, key string, val, defaultVal int) []LineNode {
	return upsertStringKey(nodes, key, strconv.Itoa(val), strconv.Itoa(defaultVal))
}

func upsertStringKey(nodes []LineNode, key, val, defaultVal string) []LineNode {
	val = strings.TrimSpace(val)
	foundIdx := -1
	for i, n := range nodes {
		if !n.IsComment && n.Key == key {
			foundIdx = i
		}
	}
	if foundIdx >= 0 {
		if val == "" {
			return append(nodes[:foundIdx], nodes[foundIdx+1:]...)
		}
		nodes[foundIdx].Value = val
		nodes[foundIdx].HasValue = true
		nodes[foundIdx].Raw = formatDirective(key, val, true, nodes[foundIdx].InlineComment)
		return nodes
	}
	if val != "" && val != defaultVal {
		return append(nodes, LineNode{
			Raw:      formatDirective(key, val, true, ""),
			Key:      key,
			Value:    val,
			HasValue: true,
		})
	}
	return nodes
}

func upsertBoolKey(nodes []LineNode, key string, enabled bool) []LineNode {
	var out []LineNode
	found := false
	for _, n := range nodes {
		if !n.IsComment && n.Key == key {
			if enabled && !found {
				found = true
				out = append(out, n)
			}
			// If disabled, drop matching line(s); if duplicate when enabled, deduplicate
			continue
		}
		out = append(out, n)
	}
	if enabled && !found {
		out = append(out, LineNode{
			Raw: key,
			Key: key,
		})
	}
	return out
}

func upsertStringBoolKey(nodes []LineNode, key, expectedVal string, enabled bool) []LineNode {
	var out []LineNode
	found := false
	for _, n := range nodes {
		if !n.IsComment && n.Key == key {
			if enabled && !found {
				found = true
				n.Value = expectedVal
				n.HasValue = true
				n.Raw = formatDirective(key, expectedVal, true, n.InlineComment)
				out = append(out, n)
			}
			continue
		}
		out = append(out, n)
	}
	if enabled && !found {
		out = append(out, LineNode{
			Raw:      formatDirective(key, expectedVal, true, ""),
			Key:      key,
			Value:    expectedVal,
			HasValue: true,
		})
	}
	return out
}

func replaceMultiValueKey(nodes []LineNode, key string, values []string) []LineNode {
	firstIdx := -1
	out := make([]LineNode, 0, len(nodes))
	for _, n := range nodes {
		if !n.IsComment && n.Key == key {
			if firstIdx < 0 {
				firstIdx = len(out)
			}
			continue
		}
		out = append(out, n)
	}
	if len(values) == 0 {
		return out
	}
	newNodes := make([]LineNode, len(values))
	for i, v := range values {
		newNodes[i] = LineNode{
			Raw:      formatDirective(key, v, true, ""),
			Key:      key,
			Value:    v,
			HasValue: true,
		}
	}
	if firstIdx >= 0 {
		head := append([]LineNode{}, out[:firstIdx]...)
		head = append(head, newNodes...)
		head = append(head, out[firstIdx:]...)
		return head
	}
	return append(out, newNodes...)
}

func splitCommaTrim(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	var out []string
	for _, p := range parts {
		t := strings.TrimSpace(p)
		if t != "" {
			out = append(out, t)
		}
	}
	return out
}

func isIPv4OrV6Like(s string) bool {
	return strings.Count(s, ".") == 3 || strings.Contains(s, ":")
}

func isLeaseDuration(s string) bool {
	if s == "infinite" {
		return true
	}
	if len(s) >= 2 {
		last := s[len(s)-1]
		if last == 's' || last == 'm' || last == 'h' || last == 'd' || last == 'w' {
			_, err := strconv.Atoi(s[:len(s)-1])
			return err == nil
		}
	}
	return false
}
