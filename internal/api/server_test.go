package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dnsmasq-webui/internal/confparser"
	"dnsmasq-webui/internal/leases"
	"dnsmasq-webui/internal/model"
	"dnsmasq-webui/internal/service"
	"dnsmasq-webui/internal/stats"
)

func TestAPIApplyBundlePreservesUnmanagedAndValidates(t *testing.T) {
	dir := t.TempDir()
	confPath := filepath.Join(dir, "dnsmasq.conf")
	lockPath := filepath.Join(dir, "webui.lock")
	leasePath := filepath.Join(dir, "dnsmasq.leases")

	confMgr := confparser.NewManager(confPath, lockPath, "dnsmasq", true)
	if err := confMgr.EnsureMockConfig(); err != nil {
		t.Fatal(err)
	}
	leaseReader := leases.NewReader(leasePath, true)
	if err := leaseReader.EnsureMockLeases(); err != nil {
		t.Fatal(err)
	}
	statsEng := stats.NewEngine(100)
	statsEng.Record(model.QueryRecord{
		ID:        "test-1",
		Timestamp: time.Now(),
		ClientIP:  "192.168.1.50",
		Domain:    "api.github.com",
		QType:     "A",
		Status:    model.StatusCached,
		Answers:   []string{"140.82.114.6"},
		Upstream:  "-",
		LatencyMs: 0.3,
	})

	srv := NewServer(confMgr, statsEng, leaseReader, service.NewController("dnsmasq", "dnsmasq", true), NewLogHub(), "")
	router := srv.Router(nil)

	// 1. Read bundle
	req := httptest.NewRequest(http.MethodGet, "/api/v1/config/bundle", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GET bundle status=%d body=%s", w.Code, w.Body.String())
	}

	var bundleResp struct {
		Code int                       `json:"code"`
		Data model.ManagedConfigBundle `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &bundleResp); err != nil {
		t.Fatal(err)
	}

	// 2. Modify bundle and apply
	bundleResp.Data.DnsRecords = append(bundleResp.Data.DnsRecords, model.DnsRecord{
		Type:    model.RecordHost,
		Domain:  "test.home.arpa",
		Value:   "192.168.1.99",
		Comment: "API test record",
	})
	bodyBytes, _ := json.Marshal(bundleResp.Data)
	applyReq := httptest.NewRequest(http.MethodPut, "/api/v1/config/apply", bytes.NewReader(bodyBytes))
	applyReq.Header.Set("Content-Type", "application/json")
	w2 := httptest.NewRecorder()
	router.ServeHTTP(w2, applyReq)
	if w2.Code != http.StatusOK {
		t.Fatalf("PUT apply status=%d body=%s", w2.Code, w2.Body.String())
	}

	rawAfter, err := os.ReadFile(confPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rawAfter), "edns-packet-max=1232") {
		t.Errorf("unmanaged directive lost after apply")
	}
	if !strings.Contains(string(rawAfter), "host-record=test.home.arpa,192.168.1.99") {
		t.Errorf("new record not written after apply")
	}

	// 3. Verify dashboard overview & leases
	w3 := httptest.NewRecorder()
	router.ServeHTTP(w3, httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/overview?range=1h", nil))
	if w3.Code != http.StatusOK {
		t.Fatalf("GET overview status=%d", w3.Code)
	}
}
