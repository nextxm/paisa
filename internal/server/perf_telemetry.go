package server

import (
	"context"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

const (
	perfHeaderLatencyMS = "X-Paisa-Perf-Latency-Ms"
	perfHeaderSQLCount  = "X-Paisa-Perf-SQL-Count"
	perfHeaderSQLTimeMS = "X-Paisa-Perf-SQL-Time-Ms"

	perfSlowRequestThreshold = 500 * time.Millisecond
	perfMaxSamplesPerRoute   = 200
	perfMaxSlowRequests      = 50
)

type requestTelemetry struct {
	start    time.Time
	sqlCount atomic.Int64
	sqlNanos atomic.Int64
}

func beginRequestTelemetry(db *gorm.DB) (*gorm.DB, *requestTelemetry) {
	telemetry := &requestTelemetry{start: time.Now()}
	requestDB := db.Session(&gorm.Session{
		Logger: telemetryLogger{
			delegate: db.Logger,
			stats:    telemetry,
		},
	})
	return requestDB, telemetry
}

func (t *requestTelemetry) writeHeaders(c *gin.Context) {
	c.Header(perfHeaderLatencyMS, strconv.FormatInt(time.Since(t.start).Milliseconds(), 10))
	c.Header(perfHeaderSQLCount, strconv.FormatInt(t.sqlCount.Load(), 10))
	c.Header(perfHeaderSQLTimeMS, strconv.FormatFloat(float64(t.sqlNanos.Load())/float64(time.Millisecond), 'f', 3, 64))
}

func respondJSONWithTelemetry(db *gorm.DB, c *gin.Context, fn func(requestDB *gorm.DB) any) {
	requestDB, telemetry := beginRequestTelemetry(db)
	result := fn(requestDB)
	telemetry.writeHeaders(c)
	c.JSON(http.StatusOK, result)
}

type telemetryLogger struct {
	delegate gormlogger.Interface
	stats    *requestTelemetry
}

func (l telemetryLogger) LogMode(level gormlogger.LogLevel) gormlogger.Interface {
	return telemetryLogger{
		delegate: l.delegate.LogMode(level),
		stats:    l.stats,
	}
}

func (l telemetryLogger) Info(ctx context.Context, msg string, data ...interface{}) {
	l.delegate.Info(ctx, msg, data...)
}

func (l telemetryLogger) Warn(ctx context.Context, msg string, data ...interface{}) {
	l.delegate.Warn(ctx, msg, data...)
}

func (l telemetryLogger) Error(ctx context.Context, msg string, data ...interface{}) {
	l.delegate.Error(ctx, msg, data...)
}

func (l telemetryLogger) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	l.stats.sqlCount.Add(1)
	l.stats.sqlNanos.Add(time.Since(begin).Nanoseconds())
	l.delegate.Trace(ctx, begin, fc, err)
}

// ── In-memory performance metrics collector ──────────────────────────────────

type routeSample struct {
	latencyMS float64
	sqlCount  int64
	sqlMS     float64
}

type routeStats struct {
	Method         string
	Route          string
	Count          int64
	ErrorCount     int64
	SnapshotHits   int64
	SnapshotMisses int64
	MaxMS          float64
	LastMS         float64
	LastAt         time.Time
	samples        []routeSample
}

type snapshotStats struct {
	Kind       string  `json:"kind"`
	Count      int64   `json:"count"`
	ErrorCount int64   `json:"error_count"`
	LastMS     float64 `json:"last_ms"`
	MaxMS      float64 `json:"max_ms"`
	LastAt     string  `json:"last_at"`
	LastError  string  `json:"last_error,omitempty"`
}

type SlowRequestEntry struct {
	Timestamp string  `json:"timestamp"`
	Method    string  `json:"method"`
	Route     string  `json:"route"`
	Status    int     `json:"status"`
	LatencyMS float64 `json:"latency_ms"`
	SQLCount  int64   `json:"sql_count"`
	SQLMS     float64 `json:"sql_ms"`
	Source    string  `json:"source,omitempty"`
}

type RouteMetricSummary struct {
	Method         string  `json:"method"`
	Route          string  `json:"route"`
	Count          int64   `json:"count"`
	ErrorCount     int64   `json:"error_count"`
	AvgMS          float64 `json:"avg_ms"`
	P50MS          float64 `json:"p50_ms"`
	P95MS          float64 `json:"p95_ms"`
	MaxMS          float64 `json:"max_ms"`
	LastMS         float64 `json:"last_ms"`
	AvgSQLCount    float64 `json:"avg_sql_count"`
	AvgSQLMS       float64 `json:"avg_sql_ms"`
	SnapshotHits   int64   `json:"snapshot_hits,omitempty"`
	SnapshotMisses int64   `json:"snapshot_misses,omitempty"`
	LastAt         string  `json:"last_at"`
}

type PerfMetricsSnapshot struct {
	UptimeSec    int64                `json:"uptime_sec"`
	Routes       []RouteMetricSummary `json:"routes"`
	Snapshots    []snapshotStats      `json:"snapshots"`
	SlowRequests []SlowRequestEntry   `json:"slow_requests"`
}

type perfMetricsRegistry struct {
	mu           sync.Mutex
	startedAt    time.Time
	routes       map[string]*routeStats
	snapshots    map[string]*snapshotStats
	slowRequests []SlowRequestEntry
}

var globalPerfMetrics = &perfMetricsRegistry{
	startedAt: time.Now(),
	routes:    make(map[string]*routeStats),
	snapshots: make(map[string]*snapshotStats),
}

func (r *perfMetricsRegistry) reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.startedAt = time.Now()
	r.routes = make(map[string]*routeStats)
	r.snapshots = make(map[string]*snapshotStats)
	r.slowRequests = nil
}

func (r *perfMetricsRegistry) recordRequest(method, route string, status int, latency time.Duration, sqlCount int64, sqlMS float64, source string) {
	ms := float64(latency.Microseconds()) / 1000.0
	key := method + " " + route
	now := time.Now()

	r.mu.Lock()
	rs, ok := r.routes[key]
	if !ok {
		rs = &routeStats{Method: method, Route: route}
		r.routes[key] = rs
	}
	rs.Count++
	if status >= 400 {
		rs.ErrorCount++
	}
	switch source {
	case "snapshot":
		rs.SnapshotHits++
	case "live":
		rs.SnapshotMisses++
	}
	if ms > rs.MaxMS {
		rs.MaxMS = ms
	}
	rs.LastMS = ms
	rs.LastAt = now
	if len(rs.samples) >= perfMaxSamplesPerRoute {
		copy(rs.samples, rs.samples[1:])
		rs.samples[len(rs.samples)-1] = routeSample{latencyMS: ms, sqlCount: sqlCount, sqlMS: sqlMS}
	} else {
		rs.samples = append(rs.samples, routeSample{latencyMS: ms, sqlCount: sqlCount, sqlMS: sqlMS})
	}

	if latency >= perfSlowRequestThreshold {
		entry := SlowRequestEntry{
			Timestamp: now.UTC().Format(time.RFC3339),
			Method:    method,
			Route:     route,
			Status:    status,
			LatencyMS: round2(ms),
			SQLCount:  sqlCount,
			SQLMS:     round2(sqlMS),
			Source:    source,
		}
		if len(r.slowRequests) >= perfMaxSlowRequests {
			copy(r.slowRequests, r.slowRequests[1:])
			r.slowRequests[len(r.slowRequests)-1] = entry
		} else {
			r.slowRequests = append(r.slowRequests, entry)
		}
	}
	r.mu.Unlock()

	if latency >= perfSlowRequestThreshold {
		log.WithFields(log.Fields{
			"method":      method,
			"route":       route,
			"status":      status,
			"duration_ms": round2(ms),
			"sql_count":   sqlCount,
			"sql_ms":      round2(sqlMS),
			"source":      source,
		}).Warn("Slow API request")
	}
}

func recordSnapshotRefreshMetric(kind snapshotKind, duration time.Duration, err error) {
	ms := round2(float64(duration.Microseconds()) / 1000.0)
	now := time.Now().UTC().Format(time.RFC3339)

	globalPerfMetrics.mu.Lock()
	defer globalPerfMetrics.mu.Unlock()
	st, ok := globalPerfMetrics.snapshots[string(kind)]
	if !ok {
		st = &snapshotStats{Kind: string(kind)}
		globalPerfMetrics.snapshots[string(kind)] = st
	}
	st.Count++
	if err != nil {
		st.ErrorCount++
		st.LastError = err.Error()
	} else {
		st.LastError = ""
	}
	st.LastMS = ms
	if ms > st.MaxMS {
		st.MaxMS = ms
	}
	st.LastAt = now
}

func (r *perfMetricsRegistry) snapshot() PerfMetricsSnapshot {
	r.mu.Lock()
	defer r.mu.Unlock()

	routes := make([]RouteMetricSummary, 0, len(r.routes))
	for _, rs := range r.routes {
		latencies := make([]float64, len(rs.samples))
		var sumLat, sumSQLMS float64
		var sumSQLCount int64
		for i, s := range rs.samples {
			latencies[i] = s.latencyMS
			sumLat += s.latencyMS
			sumSQLCount += s.sqlCount
			sumSQLMS += s.sqlMS
		}
		sort.Float64s(latencies)
		n := len(latencies)
		avgMS := 0.0
		p50MS := 0.0
		p95MS := 0.0
		avgSQLCount := 0.0
		avgSQLMS := 0.0
		if n > 0 {
			avgMS = sumLat / float64(n)
			p50MS = latencies[n/2]
			p95Idx := (n*95+99)/100 - 1
			if p95Idx < 0 {
				p95Idx = 0
			}
			if p95Idx >= n {
				p95Idx = n - 1
			}
			p95MS = latencies[p95Idx]
			avgSQLCount = float64(sumSQLCount) / float64(n)
			avgSQLMS = sumSQLMS / float64(n)
		}
		routes = append(routes, RouteMetricSummary{
			Method:         rs.Method,
			Route:          rs.Route,
			Count:          rs.Count,
			ErrorCount:     rs.ErrorCount,
			AvgMS:          round2(avgMS),
			P50MS:          round2(p50MS),
			P95MS:          round2(p95MS),
			MaxMS:          round2(rs.MaxMS),
			LastMS:         round2(rs.LastMS),
			AvgSQLCount:    round2(avgSQLCount),
			AvgSQLMS:       round2(avgSQLMS),
			SnapshotHits:   rs.SnapshotHits,
			SnapshotMisses: rs.SnapshotMisses,
			LastAt:         rs.LastAt.UTC().Format(time.RFC3339),
		})
	}
	sort.Slice(routes, func(i, j int) bool {
		if routes[i].P95MS != routes[j].P95MS {
			return routes[i].P95MS > routes[j].P95MS
		}
		return routes[i].Route < routes[j].Route
	})

	snapshots := make([]snapshotStats, 0, len(r.snapshots))
	for _, st := range r.snapshots {
		snapshots = append(snapshots, *st)
	}
	sort.Slice(snapshots, func(i, j int) bool {
		return snapshots[i].Kind < snapshots[j].Kind
	})

	slow := make([]SlowRequestEntry, len(r.slowRequests))
	for i := range r.slowRequests {
		slow[i] = r.slowRequests[len(r.slowRequests)-1-i]
	}

	return PerfMetricsSnapshot{
		UptimeSec:    int64(time.Since(r.startedAt).Seconds()),
		Routes:       routes,
		Snapshots:    snapshots,
		SlowRequests: slow,
	}
}

func round2(v float64) float64 {
	return float64(int64(v*100+0.5)) / 100
}

func perfMetricsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		path := c.Request.URL.Path
		if (!strings.HasPrefix(path, "/api/") && !strings.HasPrefix(path, "/connect/")) || path == "/api/jobs/stream" {
			c.Next()
			return
		}
		start := time.Now()
		c.Next()

		route := c.FullPath()
		if route == "" {
			route = path
		}
		latency := time.Since(start)
		sqlCount, _ := strconv.ParseInt(c.Writer.Header().Get(perfHeaderSQLCount), 10, 64)
		sqlMS, _ := strconv.ParseFloat(c.Writer.Header().Get(perfHeaderSQLTimeMS), 64)
		source := c.Writer.Header().Get("X-Paisa-Perf-Dashboard-Source")
		if source == "" {
			source = c.Writer.Header().Get("X-Paisa-Perf-Report-Source")
		}
		globalPerfMetrics.recordRequest(c.Request.Method, route, c.Writer.Status(), latency, sqlCount, sqlMS, source)
	}
}
