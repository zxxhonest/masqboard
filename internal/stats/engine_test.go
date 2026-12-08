package stats

import (
	"fmt"
	"testing"
	"time"

	"dnsmasq-webui/internal/model"
)

func TestStatsEngineAggregationAndRingBuffer(t *testing.T) {
	eng := NewEngine(5)
	now := time.Now()

	for i := 0; i < 8; i++ {
		st := model.StatusCached
		lat := 0.3
		up := "-"
		if i%2 == 1 {
			st = model.StatusUpstream
			lat = float64(10 + i*5)
			up = "223.5.5.5"
		}
		eng.Record(model.QueryRecord{
			ID:        fmt.Sprintf("id-%d", i),
			Timestamp: now.Add(-time.Duration(i) * time.Second),
			Serial:    fmt.Sprintf("%d", i),
			ClientIP:  "192.168.1.50",
			Domain:    "example.com",
			QType:     "A",
			Status:    st,
			Answers:   []string{"1.2.3.4"},
			Upstream:  up,
			LatencyMs: lat,
		})
	}

	ov := eng.Overview(model.Range1h, 4, 4096)
	if ov.TotalQueries != 8 {
		t.Fatalf("expected 8 total queries, got %d", ov.TotalQueries)
	}
	if ov.CacheHitRate != 0.5 {
		t.Fatalf("expected 0.5 cache hit rate, got %v", ov.CacheHitRate)
	}

	logs := eng.QueryLogs(model.QueryLogsFilter{Page: 1, PageSize: 10}, nil)
	if logs.Total != 5 {
		t.Fatalf("expected ring buffer capped at 5, got %d", logs.Total)
	}
	if logs.Items[0].ID != "id-7" {
		t.Fatalf("expected newest log id-7 first, got %s", logs.Items[0].ID)
	}
}
