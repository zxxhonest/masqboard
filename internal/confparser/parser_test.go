package confparser

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dnsmasq-webui/internal/model"
)

func TestPartialUpdatePreservesUnmanagedDirectivesAndComments(t *testing.T) {
	dir := t.TempDir()
	confPath := filepath.Join(dir, "dnsmasq.conf")
	lockPath := filepath.Join(dir, "webui.lock")

	initial := `# Header comment must stay
port=53
# Custom unmanaged block
edns-packet-max=1232
local-ttl=60
user=dnsmasq

server=223.5.5.5 # Aliyun
server=/corp.internal/10.0.0.53
dhcp-host=aa:bb:cc:dd:ee:01,192.168.1.10,nas,infinite
`
	if err := os.WriteFile(confPath, []byte(initial), 0644); err != nil {
		t.Fatal(err)
	}

	mgr := NewManager(confPath, lockPath, "dnsmasq", true)
	bundle, err := mgr.ReadBundle()
	if err != nil {
		t.Fatalf("ReadBundle failed: %v", err)
	}
	if len(bundle.Upstreams) != 2 {
		t.Fatalf("expected 2 upstreams, got %d", len(bundle.Upstreams))
	}
	if len(bundle.DhcpHosts) != 1 {
		t.Fatalf("expected 1 dhcp-host, got %d", len(bundle.DhcpHosts))
	}

	// Modify first upstream, add a second dhcp-host, toggle log-queries=extra
	bundle.Upstreams[0].Server = "119.29.29.29"
	bundle.Upstreams[0].Comment = "DNSPod"
	bundle.DnsSettings.LogQueriesExtra = true
	bundle.DhcpHosts = append(bundle.DhcpHosts, model.DhcpHost{
		MAC:       "aa:bb:cc:dd:ee:02",
		IP:        "192.168.1.20",
		Hostname:  "pve",
		LeaseTime: "24h",
	})

	_, _, err = mgr.ApplyBundle(bundle)
	if err != nil {
		t.Fatalf("ApplyBundle failed: %v", err)
	}

	raw, err := os.ReadFile(confPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)

	for _, mustKeep := range []string{
		"# Header comment must stay",
		"# Custom unmanaged block",
		"edns-packet-max=1232",
		"local-ttl=60",
		"user=dnsmasq",
		"server=119.29.29.29 # DNSPod",
		"server=/corp.internal/10.0.0.53",
		"dhcp-host=aa:bb:cc:dd:ee:02,192.168.1.20,pve,24h",
		"log-queries=extra",
	} {
		if !strings.Contains(text, mustKeep) {
			t.Errorf("expected config to contain %q, got:\n%s", mustKeep, text)
		}
	}

	if strings.Contains(text, "223.5.5.5") {
		t.Errorf("expected old upstream 223.5.5.5 to be replaced, got:\n%s", text)
	}
}

func TestEmptyConfigProducesNoDefaultsAndNoSpuriousWrites(t *testing.T) {
	dir := t.TempDir()
	confPath := filepath.Join(dir, "dnsmasq.conf")
	lockPath := filepath.Join(dir, "webui.lock")

	initial := "# Blank config\n"
	if err := os.WriteFile(confPath, []byte(initial), 0644); err != nil {
		t.Fatal(err)
	}

	mgr := NewManager(confPath, lockPath, "dnsmasq", true)
	bundle, err := mgr.ReadBundle()
	if err != nil {
		t.Fatalf("ReadBundle failed: %v", err)
	}
	if bundle.DnsSettings.Port != 0 || bundle.DnsSettings.CacheSize != 0 || bundle.DhcpSettings.LeaseFile != "" {
		t.Fatalf("expected zero/empty unset fields, got: %+v %+v", bundle.DnsSettings, bundle.DhcpSettings)
	}

	_, _, err = mgr.ApplyBundle(bundle)
	if err != nil {
		t.Fatalf("ApplyBundle failed: %v", err)
	}
	raw, err := os.ReadFile(confPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != initial {
		t.Fatalf("expected blank config to stay untouched, got:\n%s", string(raw))
	}
}
