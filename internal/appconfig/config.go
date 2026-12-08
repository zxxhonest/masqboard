package appconfig

import (
	"flag"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

type Config struct {
	ListenAddr   string
	ConfPath     string
	LeaseFile    string
	LockFile     string
	DnsmasqBin   string
	ServiceName  string
	MockMode     bool
	WarmupWindow time.Duration
	RingCapacity int
	AuthPassword string
}

func LoadFromFlagsAndEnv() Config {
	defaultConf := "/etc/dnsmasq.conf"
	defaultLease := "/var/lib/misc/dnsmasq.leases"
	defaultLock := "/run/dnsmasq-webui.lock"
	defaultMock := false

	if runtime.GOOS == "windows" {
		defaultMock = true
		tmp := filepath.Join(os.TempDir(), "dnsmasq-webui-mock")
		defaultConf = filepath.Join(tmp, "dnsmasq.conf")
		defaultLease = filepath.Join(tmp, "dnsmasq.leases")
		defaultLock = filepath.Join(tmp, "dnsmasq-webui.lock")
	}

	cfg := Config{}
	flag.StringVar(&cfg.ListenAddr, "listen", getEnv("DNSMASQ_UI_LISTEN", ":8080"), "HTTP listen address")
	flag.StringVar(&cfg.ConfPath, "conf", getEnv("DNSMASQ_UI_CONF", defaultConf), "Path to dnsmasq.conf")
	flag.StringVar(&cfg.LeaseFile, "lease-file", getEnv("DNSMASQ_UI_LEASES", defaultLease), "Fallback path to dnsmasq.leases")
	flag.StringVar(&cfg.LockFile, "lock-file", getEnv("DNSMASQ_UI_LOCK", defaultLock), "Path to write lock file")
	flag.StringVar(&cfg.DnsmasqBin, "dnsmasq-bin", getEnv("DNSMASQ_BIN", "dnsmasq"), "Path to dnsmasq binary")
	flag.StringVar(&cfg.ServiceName, "service", getEnv("DNSMASQ_SERVICE", "dnsmasq"), "systemd unit name")
	flag.BoolVar(&cfg.MockMode, "mock", defaultMock || getEnv("DNSMASQ_UI_MOCK", "") == "1", "Run in mock mode without systemd/journald")
	flag.DurationVar(&cfg.WarmupWindow, "warmup", 24*time.Hour, "Journald warmup lookback duration")
	flag.IntVar(&cfg.RingCapacity, "ring-size", 50000, "Max query logs kept in memory")
	flag.StringVar(&cfg.AuthPassword, "password", getEnv("DNSMASQ_UI_PASSWORD", ""), "Optional UI password")
	flag.Parse()

	return cfg
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
