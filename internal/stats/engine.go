package stats

import (
	"math"
	"math/rand"
	"sort"
	"strings"
	"sync"
	"time"

	"dnsmasq-webui/internal/model"
)

const (
	numMinuteBuckets = 1440 // 24 hours
	maxSamplesPerMin = 256
)

var latencyLabels = [7]string{"<1ms", "1-5ms", "5-20ms", "20-50ms", "50-100ms", "100-500ms", ">500ms"}

type upstreamAgg struct {
	Queries        uint64
	Failed         uint64
	TotalLatencyMs float64
}

type MinuteBucket struct {
	MinuteUnix     int64
	Total          uint64
	StatusCounts   map[model.QueryStatus]uint64
	LatencyBuckets [7]uint64
	Samples        []float64
	SampleSeen     uint64
	TopDomains     map[string]uint64
	TopClients     map[string]uint64
	TopNXDomains   map[string]uint64
	QTypeCounts    map[string]uint64
	UpstreamStats  map[string]*upstreamAgg
}

func newMinuteBucket(minUnix int64) *MinuteBucket {
	return &MinuteBucket{
		MinuteUnix:    minUnix,
		StatusCounts:  make(map[model.QueryStatus]uint64),
		Samples:       make([]float64, 0, 64),
		TopDomains:    make(map[string]uint64),
		TopClients:    make(map[string]uint64),
		TopNXDomains:  make(map[string]uint64),
		QTypeCounts:   make(map[string]uint64),
		UpstreamStats: make(map[string]*upstreamAgg),
	}
}

type Engine struct {
	mu       sync.RWMutex
	buckets  [numMinuteBuckets]*MinuteBucket
	ring     []model.QueryRecord
	ringCap  int
	ringHead int // next write index
	ringLen  int
	rng      *rand.Rand
}

func NewEngine(ringCapacity int) *Engine {
	if ringCapacity <= 0 {
		ringCapacity = 50000
	}
	return &Engine{
		ring:    make([]model.QueryRecord, ringCapacity),
		ringCap: ringCapacity,
		rng:     rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

func (e *Engine) Record(rec model.QueryRecord) {
	e.mu.Lock()
	defer e.mu.Unlock()

	// 1. Insert into RingBuffer
	e.ring[e.ringHead] = rec
	e.ringHead = (e.ringHead + 1) % e.ringCap
	if e.ringLen < e.ringCap {
		e.ringLen++
	}

	// 2. Aggregate into MinuteBucket if within last 24h
	minUnix := rec.Timestamp.Truncate(time.Minute).Unix()
	slot := int((minUnix / 60) % numMinuteBuckets)
	if slot < 0 {
		slot += numMinuteBuckets
	}
	b := e.buckets[slot]
	if b == nil || b.MinuteUnix != minUnix {
		b = newMinuteBucket(minUnix)
		e.buckets[slot] = b
	}

	b.Total++
	b.StatusCounts[rec.Status]++
	b.LatencyBuckets[latencyBucketIndex(rec.LatencyMs)]++

	// Reservoir sampling for percentile calculation
	b.SampleSeen++
	if len(b.Samples) < maxSamplesPerMin {
		b.Samples = append(b.Samples, rec.LatencyMs)
	} else {
		j := e.rng.Int63n(int64(b.SampleSeen))
		if j < maxSamplesPerMin {
			b.Samples[j] = rec.LatencyMs
		}
	}

	if rec.Domain != "" {
		b.TopDomains[rec.Domain]++
		if rec.Status == model.StatusNXDomain {
			b.TopNXDomains[rec.Domain]++
		}
	}
	if rec.ClientIP != "" {
		b.TopClients[rec.ClientIP]++
	}
	if rec.QType != "" {
		b.QTypeCounts[rec.QType]++
	}
	if rec.Upstream != "" && rec.Upstream != "-" {
		ua, ok := b.UpstreamStats[rec.Upstream]
		if !ok {
			ua = &upstreamAgg{}
			b.UpstreamStats[rec.Upstream] = ua
		}
		ua.Queries++
		ua.TotalLatencyMs += rec.LatencyMs
		if rec.Status == model.StatusFailed || rec.Status == model.StatusTimeout {
			ua.Failed++
		}
	}
}

func (e *Engine) Overview(rng model.TimeRange, activeLeases, cacheSizeLimit int) model.DashboardOverview {
	duration := parseRangeDuration(rng)
	cutoff := time.Now().Add(-duration).Truncate(time.Minute).Unix()

	e.mu.RLock()
	defer e.mu.RUnlock()

	var total uint64
	statusDist := map[string]uint64{
		"cached":   0,
		"local":    0,
		"upstream": 0,
		"nxdomain": 0,
		"blocked":  0,
		"failed":   0,
		"timeout":  0,
	}
	var latCounts [7]uint64
	var allSamples []float64

	for _, b := range e.buckets {
		if b == nil || b.MinuteUnix < cutoff {
			continue
		}
		total += b.Total
		for st, cnt := range b.StatusCounts {
			statusDist[string(st)] += cnt
		}
		for i := 0; i < 7; i++ {
			latCounts[i] += b.LatencyBuckets[i]
		}
		allSamples = append(allSamples, b.Samples...)
	}

	buckets := make([]model.LatencyBucket, 7)
	for i := 0; i < 7; i++ {
		buckets[i] = model.LatencyBucket{Label: latencyLabels[i], Count: latCounts[i]}
	}

	sort.Float64s(allSamples)
	var hitRate float64
	if total > 0 {
		hitRate = round4(float64(statusDist["cached"]) / float64(total))
	}

	return model.DashboardOverview{
		TotalQueries:       total,
		QPS:                round2(float64(total) / duration.Seconds()),
		CacheHitRate:       hitRate,
		ActiveLeases:       activeLeases,
		CacheSizeLimit:     cacheSizeLimit,
		StatusDistribution: statusDist,
		Latency: model.LatencySummary{
			P50Ms:   round2(percentile(allSamples, 0.50)),
			P95Ms:   round2(percentile(allSamples, 0.95)),
			P99Ms:   round2(percentile(allSamples, 0.99)),
			Buckets: buckets,
		},
	}
}

func (e *Engine) Timeseries(rng model.TimeRange) []model.TimeseriesPoint {
	duration := parseRangeDuration(rng)
	var step time.Duration
	switch rng {
	case model.Range15m:
		step = time.Minute
	case model.Range1h:
		step = 3 * time.Minute
	case model.Range6h:
		step = 15 * time.Minute
	default:
		step = time.Hour
	}

	now := time.Now().Truncate(time.Minute)
	start := now.Add(-duration)
	numPoints := int(duration / step)
	if numPoints <= 0 {
		numPoints = 15
	}

	e.mu.RLock()
	defer e.mu.RUnlock()

	points := make([]model.TimeseriesPoint, 0, numPoints)
	for i := 0; i < numPoints; i++ {
		winStart := start.Add(time.Duration(i) * step)
		winEnd := winStart.Add(step)
		wsUnix := winStart.Unix()
		weUnix := winEnd.Unix()

		var winTotal uint64
		var winCached uint64
		var winSamples []float64

		for _, b := range e.buckets {
			if b == nil || b.MinuteUnix < wsUnix || b.MinuteUnix >= weUnix {
				continue
			}
			winTotal += b.Total
			winCached += b.StatusCounts[model.StatusCached]
			winSamples = append(winSamples, b.Samples...)
		}

		sort.Float64s(winSamples)
		hitRate := 0.0
		if winTotal > 0 {
			hitRate = round2(float64(winCached) * 100.0 / float64(winTotal))
		}
		points = append(points, model.TimeseriesPoint{
			Time:         winEnd.Format("15:04"),
			QPS:          round2(float64(winTotal) / step.Seconds()),
			CacheHitRate: hitRate,
			P50Ms:        round2(percentile(winSamples, 0.50)),
			P95Ms:        round2(percentile(winSamples, 0.95)),
		})
	}
	return points
}

func (e *Engine) TopStats(rng model.TimeRange, limit int, hostLookup func(ip string) string) model.TopStatsResponse {
	if limit <= 0 {
		limit = 10
	}
	duration := parseRangeDuration(rng)
	cutoff := time.Now().Add(-duration).Truncate(time.Minute).Unix()

	e.mu.RLock()
	defer e.mu.RUnlock()

	var total uint64
	var nxTotal uint64
	domains := make(map[string]uint64)
	clients := make(map[string]uint64)
	nxDomains := make(map[string]uint64)
	qtypes := make(map[string]uint64)
	upstreams := make(map[string]*upstreamAgg)

	for _, b := range e.buckets {
		if b == nil || b.MinuteUnix < cutoff {
			continue
		}
		total += b.Total
		nxTotal += b.StatusCounts[model.StatusNXDomain]
		for k, v := range b.TopDomains {
			domains[k] += v
		}
		for k, v := range b.TopClients {
			clients[k] += v
		}
		for k, v := range b.TopNXDomains {
			nxDomains[k] += v
		}
		for k, v := range b.QTypeCounts {
			qtypes[k] += v
		}
		for srv, ua := range b.UpstreamStats {
			agg, ok := upstreams[srv]
			if !ok {
				agg = &upstreamAgg{}
				upstreams[srv] = agg
			}
			agg.Queries += ua.Queries
			agg.Failed += ua.Failed
			agg.TotalLatencyMs += ua.TotalLatencyMs
		}
	}

	topDomains := sortTopDomains(domains, total, limit)
	topNX := sortTopDomains(nxDomains, nxTotal, limit)
	topClients := sortTopClients(clients, total, limit, hostLookup)

	upList := make([]model.UpstreamStatItem, 0, len(upstreams))
	for srv, agg := range upstreams {
		avgLat := 0.0
		failRate := 0.0
		if agg.Queries > 0 {
			avgLat = round2(agg.TotalLatencyMs / float64(agg.Queries))
			failRate = round2(float64(agg.Failed) * 100.0 / float64(agg.Queries))
		}
		upList = append(upList, model.UpstreamStatItem{
			Server:       srv,
			Queries:      agg.Queries,
			AvgLatencyMs: avgLat,
			FailRate:     failRate,
		})
	}
	sort.Slice(upList, func(i, j int) bool { return upList[i].Queries > upList[j].Queries })

	return model.TopStatsResponse{
		TopDomains:   topDomains,
		TopClients:   topClients,
		TopNXDomains: topNX,
		Upstream:     upList,
		QTypes:       qtypes,
	}
}

func (e *Engine) QueryLogs(f model.QueryLogsFilter, hostLookup func(ip string) string) model.QueryLogsResponse {
	if f.Page <= 0 {
		f.Page = 1
	}
	if f.PageSize <= 0 || f.PageSize > 500 {
		f.PageSize = 50
	}

	domainKw := strings.ToLower(strings.TrimSpace(f.Domain))
	clientKw := strings.ToLower(strings.TrimSpace(f.Client))

	e.mu.RLock()
	matched := make([]model.QueryRecord, 0, f.PageSize)
	// Iterate newest -> oldest in ring buffer
	for i := 0; i < e.ringLen; i++ {
		idx := (e.ringHead - 1 - i + e.ringCap) % e.ringCap
		rec := e.ring[idx]
		if rec.ClientHost == "" && hostLookup != nil {
			rec.ClientHost = hostLookup(rec.ClientIP)
		}

		if domainKw != "" && !strings.Contains(strings.ToLower(rec.Domain), domainKw) {
			continue
		}
		if clientKw != "" &&
			!strings.Contains(strings.ToLower(rec.ClientIP), clientKw) &&
			!strings.Contains(strings.ToLower(rec.ClientHost), clientKw) {
			continue
		}
		if f.Status != "" && f.Status != "all" && string(rec.Status) != f.Status {
			continue
		}
		if f.QType != "" && f.QType != "all" && !strings.EqualFold(rec.QType, f.QType) {
			continue
		}
		if f.MinLatencyMs > 0 && rec.LatencyMs < f.MinLatencyMs {
			continue
		}
		if f.StartTS > 0 && rec.Timestamp.Unix() < f.StartTS {
			continue
		}
		if f.EndTS > 0 && rec.Timestamp.Unix() > f.EndTS {
			continue
		}
		matched = append(matched, rec)
	}
	e.mu.RUnlock()

	total := len(matched)
	start := (f.Page - 1) * f.PageSize
	if start >= total {
		return model.QueryLogsResponse{
			Total:    total,
			Page:     f.Page,
			PageSize: f.PageSize,
			Items:    []model.QueryRecord{},
		}
	}
	end := start + f.PageSize
	if end > total {
		end = total
	}
	return model.QueryLogsResponse{
		Total:    total,
		Page:     f.Page,
		PageSize: f.PageSize,
		Items:    matched[start:end],
	}
}

func sortTopDomains(counts map[string]uint64, denom uint64, limit int) []model.TopDomainItem {
	items := make([]model.TopDomainItem, 0, len(counts))
	for d, c := range counts {
		ratio := 0.0
		if denom > 0 {
			ratio = round2(float64(c) * 100.0 / float64(denom))
		}
		items = append(items, model.TopDomainItem{Domain: d, Count: c, Ratio: ratio})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Count > items[j].Count })
	if len(items) > limit {
		items = items[:limit]
	}
	return items
}

func sortTopClients(counts map[string]uint64, denom uint64, limit int, hostLookup func(string) string) []model.TopClientItem {
	items := make([]model.TopClientItem, 0, len(counts))
	for ip, c := range counts {
		ratio := 0.0
		if denom > 0 {
			ratio = round2(float64(c) * 100.0 / float64(denom))
		}
		host := ""
		if hostLookup != nil {
			host = hostLookup(ip)
		}
		items = append(items, model.TopClientItem{IP: ip, Hostname: host, Count: c, Ratio: ratio})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Count > items[j].Count })
	if len(items) > limit {
		items = items[:limit]
	}
	return items
}

func parseRangeDuration(r model.TimeRange) time.Duration {
	switch r {
	case model.Range15m:
		return 15 * time.Minute
	case model.Range1h:
		return time.Hour
	case model.Range6h:
		return 6 * time.Hour
	default:
		return 24 * time.Hour
	}
}

func latencyBucketIndex(ms float64) int {
	switch {
	case ms < 1:
		return 0
	case ms < 5:
		return 1
	case ms < 20:
		return 2
	case ms < 50:
		return 3
	case ms < 100:
		return 4
	case ms < 500:
		return 5
	default:
		return 6
	}
}

func percentile(sorted []float64, p float64) float64 {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	idx := int(math.Ceil(p*float64(n))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= n {
		idx = n - 1
	}
	return sorted[idx]
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func round4(v float64) float64 {
	return math.Round(v*10000) / 10000
}
