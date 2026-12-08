package journal

import (
	"testing"

	"dnsmasq-webui/internal/model"
	"dnsmasq-webui/internal/stats"
)

func TestJournalExtraLogPairing(t *testing.T) {
	eng := stats.NewEngine(100)
	col := NewCollector("dnsmasq", 0, false, eng, func(ip string) string {
		if ip == "192.168.1.50" {
			return "macbook-pro"
		}
		return ""
	}, nil)

	// 1. Upstream query with forwarded + reply (24.5 ms)
	col.ProcessLine(1000000, "42 192.168.1.50/55123 query[A] api.github.com from 192.168.1.50", false)
	col.ProcessLine(1000500, "42 192.168.1.50/55123 forwarded api.github.com to 1.1.1.1", false)
	col.ProcessLine(1024500, "42 192.168.1.50/55123 reply api.github.com is 140.82.114.6", false)

	// 2. Cached query (0.3 ms)
	col.ProcessLine(2000000, "43 192.168.1.50/55124 query[A] cdn.jsdelivr.net from 192.168.1.50", false)
	col.ProcessLine(2000300, "43 192.168.1.50/55124 cached cdn.jsdelivr.net is 104.16.86.20", false)

	// 3. Blocked query (0.0.0.0)
	col.ProcessLine(3000000, "44 192.168.1.50/55125 query[HTTPS] doubleclick.net from 192.168.1.50", false)
	col.ProcessLine(3000100, "44 192.168.1.50/55125 config doubleclick.net is 0.0.0.0", false)

	logs := eng.QueryLogs(model.QueryLogsFilter{Page: 1, PageSize: 10}, nil)
	if logs.Total != 3 {
		t.Fatalf("expected 3 paired records, got %d", logs.Total)
	}
	if logs.Items[0].Status != model.StatusBlocked {
		t.Errorf("expected newest status blocked, got %s", logs.Items[0].Status)
	}
	if logs.Items[1].Status != model.StatusCached || logs.Items[1].LatencyMs != 0.3 {
		t.Errorf("unexpected cached record: %+v", logs.Items[1])
	}
	if logs.Items[2].Status != model.StatusUpstream || logs.Items[2].Upstream != "1.1.1.1" || logs.Items[2].LatencyMs != 24.5 {
		t.Errorf("unexpected upstream record: %+v", logs.Items[2])
	}
	if logs.Items[2].ClientHost != "macbook-pro" {
		t.Errorf("expected client host macbook-pro, got %s", logs.Items[2].ClientHost)
	}
}
