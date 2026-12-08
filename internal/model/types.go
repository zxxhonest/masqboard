package model

import "time"

type TimeRange string

const (
	Range15m TimeRange = "15m"
	Range1h  TimeRange = "1h"
	Range6h  TimeRange = "6h"
	Range24h TimeRange = "24h"
)

type QueryStatus string

const (
	StatusCached   QueryStatus = "cached"
	StatusLocal    QueryStatus = "local"
	StatusUpstream QueryStatus = "upstream"
	StatusNXDomain QueryStatus = "nxdomain"
	StatusBlocked  QueryStatus = "blocked"
	StatusFailed   QueryStatus = "failed"
	StatusTimeout  QueryStatus = "timeout"
)

type LoggingCheck struct {
	LogQueriesExtra bool   `json:"log_queries_extra"`
	JournaldReady   bool   `json:"journald_ready"`
	Warning         string `json:"warning"`
}

type SystemStatus struct {
	Active               bool         `json:"active"`
	SubState             string       `json:"sub_state"`
	Version              string       `json:"version"`
	PID                  int          `json:"pid"`
	UptimeSeconds        int64        `json:"uptime_seconds"`
	CpuPercent           float64      `json:"cpu_percent"`
	MemoryMB             float64      `json:"memory_mb"`
	ConfigPendingRestart bool         `json:"config_pending_restart"`
	MockMode             bool         `json:"mock_mode"`
	LoggingCheck         LoggingCheck `json:"logging_check"`
}

type LatencyBucket struct {
	Label string `json:"label"`
	Count uint64 `json:"count"`
}

type LatencySummary struct {
	P50Ms   float64         `json:"p50_ms"`
	P95Ms   float64         `json:"p95_ms"`
	P99Ms   float64         `json:"p99_ms"`
	Buckets []LatencyBucket `json:"buckets"`
}

type DashboardOverview struct {
	TotalQueries       uint64            `json:"total_queries"`
	QPS                float64           `json:"qps"`
	CacheHitRate       float64           `json:"cache_hit_rate"`
	ActiveLeases       int               `json:"active_leases"`
	CacheSizeLimit     int               `json:"cache_size_limit"`
	StatusDistribution map[string]uint64 `json:"status_distribution"`
	Latency            LatencySummary    `json:"latency"`
}

type TimeseriesPoint struct {
	Time         string  `json:"time"`
	QPS          float64 `json:"qps"`
	CacheHitRate float64 `json:"cache_hit_rate"`
	P50Ms        float64 `json:"p50_ms"`
	P95Ms        float64 `json:"p95_ms"`
}

type TopDomainItem struct {
	Domain string  `json:"domain"`
	Count  uint64  `json:"count"`
	Ratio  float64 `json:"ratio"`
}

type TopClientItem struct {
	IP       string  `json:"ip"`
	Hostname string  `json:"hostname"`
	Count    uint64  `json:"count"`
	Ratio    float64 `json:"ratio"`
}

type UpstreamStatItem struct {
	Server       string  `json:"server"`
	Queries      uint64  `json:"queries"`
	AvgLatencyMs float64 `json:"avg_latency_ms"`
	FailRate     float64 `json:"fail_rate"`
}

type TopStatsResponse struct {
	TopDomains   []TopDomainItem    `json:"top_domains"`
	TopClients   []TopClientItem    `json:"top_clients"`
	TopNXDomains []TopDomainItem    `json:"top_nx_domains"`
	Upstream     []UpstreamStatItem `json:"upstream_stats"`
	QTypes       map[string]uint64  `json:"qtypes"`
}

type QueryRecord struct {
	ID         string      `json:"id"`
	Timestamp  time.Time   `json:"timestamp"`
	Serial     string      `json:"serial"`
	ClientIP   string      `json:"client_ip"`
	ClientHost string      `json:"client_host"`
	Domain     string      `json:"domain"`
	QType      string      `json:"qtype"`
	Status     QueryStatus `json:"status"`
	Answers    []string    `json:"answers"`
	Upstream   string      `json:"upstream"`
	LatencyMs  float64     `json:"latency_ms"`
}

type QueryLogsFilter struct {
	Page         int
	PageSize     int
	Domain       string
	Client       string
	QType        string
	Status       string
	MinLatencyMs float64
	StartTS      int64
	EndTS        int64
}

type QueryLogsResponse struct {
	Total    int           `json:"total"`
	Page     int           `json:"page"`
	PageSize int           `json:"page_size"`
	Items    []QueryRecord `json:"items"`
}

type DnsSettings struct {
	Port            int    `json:"port"`
	Interfaces      string `json:"interfaces"`
	ListenAddresses string `json:"listen_addresses"`
	BindInterfaces  bool   `json:"bind_interfaces"`
	CacheSize       int    `json:"cache_size"`
	DomainNeeded    bool   `json:"domain_needed"`
	BogusPriv       bool   `json:"bogus_priv"`
	NoResolv        bool   `json:"no_resolv"`
	StrictOrder     bool   `json:"strict_order"`
	AllServers      bool   `json:"all_servers"`
	NoNegcache      bool   `json:"no_negcache"`
	DNSSEC          bool   `json:"dnssec"`
	DnsForwardMax   int    `json:"dns_forward_max"`
	LogQueriesExtra bool   `json:"log_queries_extra"`
}

type UpstreamServer struct {
	ID         string   `json:"id"`
	Domain     string   `json:"domain"`
	Server     string   `json:"server"`
	Port       int      `json:"port"`
	Comment    string   `json:"comment"`
	LastTestMs *float64 `json:"last_test_ms,omitempty"`
	LastTestOk *bool    `json:"last_test_ok,omitempty"`
}

type DnsRecordType string

const (
	RecordHost    DnsRecordType = "host"
	RecordAddress DnsRecordType = "address"
	RecordCName   DnsRecordType = "cname"
	RecordBlock   DnsRecordType = "block"
)

type DnsRecord struct {
	ID      string        `json:"id"`
	Type    DnsRecordType `json:"type"`
	Domain  string        `json:"domain"`
	Value   string        `json:"value"`
	Comment string        `json:"comment"`
}

type DhcpSettings struct {
	Authoritative bool   `json:"authoritative"`
	LeaseFile     string `json:"lease_file"`
	LeaseMax      int    `json:"lease_max"`
}

type DhcpRange struct {
	ID            string `json:"id"`
	InterfaceName string `json:"interface_name"`
	StartIP       string `json:"start_ip"`
	EndIP         string `json:"end_ip"`
	Netmask       string `json:"netmask"`
	LeaseTime     string `json:"lease_time"`
	Tag           string `json:"tag"`
	Comment       string `json:"comment"`
}

type DhcpHost struct {
	ID        string `json:"id"`
	MAC       string `json:"mac"`
	IP        string `json:"ip"`
	Hostname  string `json:"hostname"`
	LeaseTime string `json:"lease_time"`
	Ignore    bool   `json:"ignore"`
	Tag       string `json:"tag"`
	Comment   string `json:"comment"`
}

type DhcpOption struct {
	ID      string `json:"id"`
	Code    string `json:"code"`
	Name    string `json:"name"`
	Value   string `json:"value"`
	Tag     string `json:"tag"`
	Comment string `json:"comment"`
}

type DhcpLease struct {
	ExpiryUnix    int64  `json:"expiry_unix"`
	RemainingText string `json:"remaining_text"`
	MAC           string `json:"mac"`
	IP            string `json:"ip"`
	Hostname      string `json:"hostname"`
	ClientID      string `json:"client_id"`
	IsStatic      bool   `json:"is_static"`
}

type ManagedConfigBundle struct {
	DnsSettings  DnsSettings      `json:"dns_settings"`
	Upstreams    []UpstreamServer `json:"upstreams"`
	DnsRecords   []DnsRecord      `json:"dns_records"`
	DhcpSettings DhcpSettings     `json:"dhcp_settings"`
	DhcpRanges   []DhcpRange      `json:"dhcp_ranges"`
	DhcpHosts    []DhcpHost       `json:"dhcp_hosts"`
	DhcpOptions  []DhcpOption     `json:"dhcp_options"`
	BaseHash     string           `json:"base_hash,omitempty"`
}

type RawConfigResponse struct {
	Content string `json:"content"`
	Hash    string `json:"hash"`
	HasBak  bool   `json:"has_bak"`
}

type DiagnoseResult struct {
	Domain    string   `json:"domain"`
	Type      string   `json:"type"`
	Server    string   `json:"server"`
	Answers   []string `json:"answers"`
	LatencyMs float64  `json:"latency_ms"`
	Error     string   `json:"error,omitempty"`
}
