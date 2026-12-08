package journal

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math/rand"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"dnsmasq-webui/internal/model"
	"dnsmasq-webui/internal/stats"
)

var extraLineRe = regexp.MustCompile(`^(\d+)\s+([0-9a-fA-F.:]+)/(\d+)\s+(.+)$`)
var queryRe = regexp.MustCompile(`^query\[([^\]]+)\]\s+(\S+)\s+from\s+(\S+)$`)

type journalEntry struct {
	Cursor         string `json:"__CURSOR"`
	RealtimeTS     string `json:"__REALTIME_TIMESTAMP"`
	SourceRealtime string `json:"_SOURCE_REALTIME_TIMESTAMP"`
	Message        string `json:"MESSAGE"`
}

type pendingQuery struct {
	Serial   string
	ClientIP string
	Domain   string
	QType    string
	Upstream string
	StartUS  int64
	LastUS   int64
	Answers  []string
	HasCName bool
}

type HostLookupFunc func(ip string) string
type OnRecordFunc func(rec model.QueryRecord)

type Collector struct {
	serviceName  string
	warmupWindow time.Duration
	mockMode     bool
	stats        *stats.Engine
	hostLookup   HostLookupFunc
	onRecord     OnRecordFunc

	mu      sync.Mutex
	pending map[string]*pendingQuery
	seq     int64
}

func NewCollector(
	serviceName string,
	warmupWindow time.Duration,
	mockMode bool,
	statsEng *stats.Engine,
	hostLookup HostLookupFunc,
	onRecord OnRecordFunc,
) *Collector {
	return &Collector{
		serviceName:  serviceName,
		warmupWindow: warmupWindow,
		mockMode:     mockMode,
		stats:        statsEng,
		hostLookup:   hostLookup,
		onRecord:     onRecord,
		pending:      make(map[string]*pendingQuery),
	}
}

func (c *Collector) Start(ctx context.Context) {
	if c.mockMode {
		c.seedMockHistory()
		go c.runMockStream(ctx)
		return
	}

	go c.runTimeoutSweeper(ctx)
	go c.runJournalLoop(ctx)
}

func (c *Collector) runJournalLoop(ctx context.Context) {
	lastCursor := c.warmupFromJournal(ctx)

	backoff := time.Second
	for {
		if ctx.Err() != nil {
			return
		}
		args := []string{"-u", c.serviceName, "-o", "json", "-f", "--no-pager"}
		if lastCursor != "" {
			args = append(args, "--after-cursor", lastCursor)
		} else {
			args = append(args, "-n", "0")
		}

		cmd := exec.CommandContext(ctx, "journalctl", args...)
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			log.Printf("[journal] stdout pipe error: %v", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
				continue
			}
		}
		if err := cmd.Start(); err != nil {
			log.Printf("[journal] failed to start journalctl: %v", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
				if backoff < 15*time.Second {
					backoff *= 2
				}
				continue
			}
		}

		backoff = time.Second
		scanner := bufio.NewScanner(stdout)
		scanner.Buffer(make([]byte, 64*1024), 1024*1024)
		for scanner.Scan() {
			var entry journalEntry
			if err := json.Unmarshal(scanner.Bytes(), &entry); err != nil {
				continue
			}
			if entry.Cursor != "" {
				lastCursor = entry.Cursor
			}
			c.ProcessLine(entryTimestampUS(entry), entry.Message, true)
		}
		_ = cmd.Wait()
	}
}

func (c *Collector) warmupFromJournal(ctx context.Context) string {
	if c.warmupWindow <= 0 {
		return ""
	}
	since := fmt.Sprintf("-%d seconds", int(c.warmupWindow.Seconds()))
	cmd := exec.CommandContext(ctx, "journalctl", "-u", c.serviceName, "--since", since, "-o", "json", "--no-pager")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return ""
	}
	if err := cmd.Start(); err != nil {
		log.Printf("[journal] warmup unavailable: %v", err)
		return ""
	}

	var lastCursor string
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	count := 0
	for scanner.Scan() {
		var entry journalEntry
		if err := json.Unmarshal(scanner.Bytes(), &entry); err != nil {
			continue
		}
		if entry.Cursor != "" {
			lastCursor = entry.Cursor
		}
		c.ProcessLine(entryTimestampUS(entry), entry.Message, false)
		count++
	}
	_ = cmd.Wait()
	c.flushStaleBefore(time.Now().Add(-5 * time.Second).UnixMicro())
	log.Printf("[journal] warmup loaded %d log lines", count)
	return lastCursor
}

func entryTimestampUS(e journalEntry) int64 {
	raw := e.SourceRealtime
	if raw == "" {
		raw = e.RealtimeTS
	}
	if us, err := strconv.ParseInt(raw, 10, 64); err == nil && us > 0 {
		return us
	}
	return time.Now().UnixMicro()
}

// ProcessLine feeds a single dnsmasq log line (with microsecond timestamp) into the pairing state machine.
func (c *Collector) ProcessLine(tsUS int64, msg string, broadcast bool) {
	m := extraLineRe.FindStringSubmatch(strings.TrimSpace(msg))
	if len(m) != 5 {
		return
	}
	serial := m[1]
	clientPortKey := serial + "|" + m[2] + ":" + m[3]
	action := strings.TrimSpace(m[4])

	// 1. query[TYPE] DOMAIN from IP
	if qm := queryRe.FindStringSubmatch(action); len(qm) == 4 {
		c.mu.Lock()
		c.pending[clientPortKey] = &pendingQuery{
			Serial:   serial,
			ClientIP: qm[3],
			Domain:   qm[2],
			QType:    strings.ToUpper(qm[1]),
			Upstream: "-",
			StartUS:  tsUS,
			LastUS:   tsUS,
		}
		c.mu.Unlock()
		return
	}

	// 2. forwarded DOMAIN to UPSTREAM
	if strings.HasPrefix(action, "forwarded ") {
		if idx := strings.LastIndex(action, " to "); idx > 0 {
			upstream := strings.TrimSpace(action[idx+4:])
			c.mu.Lock()
			if pq, ok := c.pending[clientPortKey]; ok {
				pq.Upstream = upstream
				pq.LastUS = tsUS
			}
			c.mu.Unlock()
		}
		return
	}

	// 3. cached / config / /etc/hosts / DHCP / reply
	var status model.QueryStatus
	var val string
	isReply := false

	switch {
	case strings.HasPrefix(action, "cached "):
		val = extractIsValue(action)
		if strings.EqualFold(val, "NXDOMAIN") {
			status = model.StatusNXDomain
		} else {
			status = model.StatusCached
		}
	case strings.HasPrefix(action, "config "):
		val = extractIsValue(action)
		if val == "0.0.0.0" || val == "::" {
			status = model.StatusBlocked
		} else if strings.EqualFold(val, "NXDOMAIN") {
			status = model.StatusNXDomain
		} else {
			status = model.StatusLocal
		}
	case strings.HasPrefix(action, "/etc/hosts "), strings.HasPrefix(action, "DHCP "):
		val = extractIsValue(action)
		status = model.StatusLocal
	case strings.HasPrefix(action, "reply "):
		isReply = true
		val = extractIsValue(action)
	default:
		return
	}

	c.mu.Lock()
	pq, ok := c.pending[clientPortKey]
	if !ok {
		c.mu.Unlock()
		return
	}
	pq.LastUS = tsUS
	if val != "" {
		pq.Answers = append(pq.Answers, val)
	}

	if isReply {
		if val == "<CNAME>" {
			pq.HasCName = true
			c.mu.Unlock()
			return
		}
		upperVal := strings.ToUpper(val)
		switch {
		case upperVal == "NXDOMAIN":
			status = model.StatusNXDomain
		case upperVal == "SERVFAIL" || upperVal == "REFUSED" || upperVal == "FORMERR":
			status = model.StatusFailed
		default:
			status = model.StatusUpstream
		}
	}

	delete(c.pending, clientPortKey)
	c.seq++
	seqID := c.seq
	c.mu.Unlock()

	latencyMs := float64(tsUS-pq.StartUS) / 1000.0
	if latencyMs < 0.05 {
		latencyMs = 0.1
	}
	rec := model.QueryRecord{
		ID:         fmt.Sprintf("q-%d-%s", seqID, pq.Serial),
		Timestamp:  time.UnixMicro(tsUS),
		Serial:     pq.Serial,
		ClientIP:   pq.ClientIP,
		ClientHost: c.resolveHost(pq.ClientIP),
		Domain:     pq.Domain,
		QType:      pq.QType,
		Status:     status,
		Answers:    pq.Answers,
		Upstream:   pq.Upstream,
		LatencyMs:  round1(latencyMs),
	}
	c.stats.Record(rec)
	if broadcast && c.onRecord != nil {
		c.onRecord(rec)
	}
}

func (c *Collector) runTimeoutSweeper(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			c.flushStaleBefore(now.Add(-5 * time.Second).UnixMicro())
		}
	}
}

func (c *Collector) flushStaleBefore(cutoffUS int64) {
	var expired []*pendingQuery
	c.mu.Lock()
	for k, pq := range c.pending {
		if pq.StartUS < cutoffUS {
			expired = append(expired, pq)
			delete(c.pending, k)
		}
	}
	c.mu.Unlock()

	for _, pq := range expired {
		status := model.StatusTimeout
		answers := pq.Answers
		if pq.HasCName && len(answers) > 0 {
			status = model.StatusUpstream
		} else if len(answers) == 0 {
			answers = []string{"TIMEOUT"}
		}
		c.mu.Lock()
		c.seq++
		seqID := c.seq
		c.mu.Unlock()

		rec := model.QueryRecord{
			ID:         fmt.Sprintf("q-%d-%s", seqID, pq.Serial),
			Timestamp:  time.UnixMicro(pq.LastUS),
			Serial:     pq.Serial,
			ClientIP:   pq.ClientIP,
			ClientHost: c.resolveHost(pq.ClientIP),
			Domain:     pq.Domain,
			QType:      pq.QType,
			Status:     status,
			Answers:    answers,
			Upstream:   pq.Upstream,
			LatencyMs:  round1(float64(pq.LastUS-pq.StartUS) / 1000.0),
		}
		if rec.LatencyMs <= 0 {
			rec.LatencyMs = 5000.0
		}
		c.stats.Record(rec)
		if c.onRecord != nil {
			c.onRecord(rec)
		}
	}
}

func (c *Collector) resolveHost(ip string) string {
	if c.hostLookup != nil {
		if h := c.hostLookup(ip); h != "" {
			return h
		}
	}
	return ""
}

func extractIsValue(action string) string {
	if idx := strings.Index(action, " is "); idx >= 0 {
		return strings.TrimSpace(action[idx+4:])
	}
	return ""
}

func round1(v float64) float64 {
	return float64(int(v*10+0.5)) / 10.0
}

// --- Mock Traffic Generator ---

type mockTemplate struct {
	clientIP string
	domain   string
	qtype    string
	status   model.QueryStatus
	answers  []string
	upstream string
	baseMs   float64
	weight   int
}

var mockTemplates = []mockTemplate{
	{"192.168.1.50", "api.github.com", "A", model.StatusCached, []string{"140.82.114.6"}, "-", 0.3, 18},
	{"192.168.1.50", "api.github.com", "A", model.StatusUpstream, []string{"140.82.114.6"}, "1.1.1.1", 36.5, 5},
	{"192.168.1.50", "cdn.jsdelivr.net", "A", model.StatusCached, []string{"104.16.86.20"}, "-", 0.2, 16},
	{"192.168.1.105", "gateway.icloud.com", "AAAA", model.StatusCached, []string{"2620:149:a43::10"}, "-", 0.4, 15},
	{"192.168.20.66", "ot.io.mi.com", "A", model.StatusUpstream, []string{"120.92.96.18"}, "119.29.29.29", 12.4, 10},
	{"192.168.1.10", "registry-1.docker.io", "A", model.StatusUpstream, []string{"54.236.113.205"}, "223.5.5.5", 24.8, 9},
	{"192.168.1.105", "nas.home.arpa", "A", model.StatusLocal, []string{"192.168.1.10"}, "-", 0.1, 8},
	{"192.168.1.112", "doubleclick.net", "HTTPS", model.StatusBlocked, []string{"0.0.0.0"}, "-", 0.2, 6},
	{"192.168.1.105", "wpad.home.arpa", "A", model.StatusNXDomain, []string{"NXDOMAIN"}, "-", 0.5, 5},
	{"192.168.1.88", "gitlab.corp.internal", "A", model.StatusUpstream, []string{"10.0.12.8"}, "10.0.0.53", 3.4, 4},
	{"192.168.1.20", "deb.debian.org", "A", model.StatusCached, []string{"151.101.110.132"}, "-", 0.3, 12},
	{"192.168.1.50", "pypi.org", "A", model.StatusUpstream, []string{"151.101.0.223"}, "223.5.5.5", 18.2, 6},
	{"192.168.1.105", "broken-upstream.invalid", "A", model.StatusFailed, []string{"SERVFAIL"}, "223.5.5.5", 162.4, 1},
	{"192.168.1.121", "slow-cdn.example.org", "A", model.StatusTimeout, []string{"TIMEOUT"}, "1.1.1.1", 5000.0, 1},
}

func pickMockTemplate(r *rand.Rand) mockTemplate {
	totalW := 0
	for _, t := range mockTemplates {
		totalW += t.weight
	}
	roll := r.Intn(totalW)
	acc := 0
	for _, t := range mockTemplates {
		acc += t.weight
		if roll < acc {
			return t
		}
	}
	return mockTemplates[0]
}

func (c *Collector) seedMockHistory() {
	r := rand.New(rand.NewSource(42))
	now := time.Now()
	const totalSeed = 3600
	for i := totalSeed; i > 0; i-- {
		tpl := pickMockTemplate(r)
		ts := now.Add(-time.Duration(i*6) * time.Second)
		lat := tpl.baseMs
		if tpl.status != model.StatusTimeout && lat > 1 {
			lat = lat * (0.75 + r.Float64()*0.55)
		}
		c.seq++
		rec := model.QueryRecord{
			ID:         fmt.Sprintf("mock-%d", c.seq),
			Timestamp:  ts,
			Serial:     strconv.FormatInt(1000+c.seq, 10),
			ClientIP:   tpl.clientIP,
			ClientHost: c.resolveHost(tpl.clientIP),
			Domain:     tpl.domain,
			QType:      tpl.qtype,
			Status:     tpl.status,
			Answers:    tpl.answers,
			Upstream:   tpl.upstream,
			LatencyMs:  round1(lat),
		}
		c.stats.Record(rec)
	}
	log.Printf("[journal] mock mode seeded %d historical queries", totalSeed)
}

func (c *Collector) runMockStream(ctx context.Context) {
	r := rand.New(rand.NewSource(time.Now().UnixNano()))
	ticker := time.NewTicker(1200 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			tpl := pickMockTemplate(r)
			lat := tpl.baseMs
			if tpl.status != model.StatusTimeout && lat > 1 {
				lat = lat * (0.8 + r.Float64()*0.45)
			}
			c.mu.Lock()
			c.seq++
			seqID := c.seq
			c.mu.Unlock()

			rec := model.QueryRecord{
				ID:         fmt.Sprintf("mock-%d", seqID),
				Timestamp:  time.Now(),
				Serial:     strconv.FormatInt(5000+seqID, 10),
				ClientIP:   tpl.clientIP,
				ClientHost: c.resolveHost(tpl.clientIP),
				Domain:     tpl.domain,
				QType:      tpl.qtype,
				Status:     tpl.status,
				Answers:    tpl.answers,
				Upstream:   tpl.upstream,
				LatencyMs:  round1(lat),
			}
			c.stats.Record(rec)
			if c.onRecord != nil {
				c.onRecord(rec)
			}
		}
	}
}
