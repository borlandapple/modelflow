package metrics

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Built-in HTTP and business metric families. All are registered on Default()
// at init time; exporting them here lets application code record business events.
var (
	HTTPRequestsTotal = NewCounterVec(
		"modelflow_http_requests_total",
		"Total HTTP requests handled, by route pattern and status code.",
		"method", "route", "status",
	)
	HTTPRequestDurationSeconds = NewHistogramVec(
		"modelflow_http_request_duration_seconds",
		"HTTP request latency in seconds, by route pattern.",
		DefBuckets, "method", "route",
	)
	ChatRequestsTotal = NewCounterVec(
		"modelflow_chat_requests_total",
		"Total /v1/chat/completions requests, by model and outcome.",
		"model", "outcome",
	)
	RoutingDecisionsTotal = NewCounterVec(
		"modelflow_routing_decisions_total",
		"Total AUTO routing decisions, by complexity and outcome.",
		"complexity", "outcome",
	)
	WorkerTasksTotal = NewCounterVec(
		"modelflow_worker_tasks_total",
		"Total worker task executions, by task type and outcome.",
		"task_type", "outcome",
	)
	ResponseCacheHitsTotal = NewCounterVec(
		"modelflow_response_cache_hits_total",
		"Total response cache hits, by response kind.",
		"kind",
	)
	ResponseCacheMissesTotal = NewCounterVec(
		"modelflow_response_cache_misses_total",
		"Total response cache lookups that missed, by response kind.",
		"kind",
	)
	ConcurrencyGateInFlight = NewGaugeVec(
		"modelflow_concurrency_gate_inflight",
		"Current in-flight requests admitted by the global concurrency gate.",
	)
	ConcurrencyGateRejectedTotal = NewCounterVec(
		"modelflow_concurrency_gate_rejected_total",
		"Total requests rejected by the global concurrency gate.",
		"reason",
	)

	// M1 路由误判可观测：低基标签聚合；request_id / decision_id 只进 DB 与结构化日志。
	RoutingDecisionScore = NewHistogramVec(
		"modelflow_routing_decision_task_score",
		"Task complexity score of AUTO routing decisions, by complexity and confidence level.",
		[]float64{10, 20, 30, 40, 50, 60, 70, 80, 90, 100},
		"complexity", "confidence_level",
	)
	RoutingDecisionConfidence = NewHistogramVec(
		"modelflow_routing_decision_confidence",
		"Task complexity confidence of AUTO routing decisions, by complexity.",
		[]float64{0.2, 0.4, 0.65, 0.85, 1},
		"complexity",
	)
	RoutingCorrectionsTotal = NewCounterVec(
		"modelflow_routing_corrections_total",
		"User corrections of AUTO routing decisions, by complexity and correction type.",
		"complexity", "correction_type",
	)
	// M2 在线学习探索次数；关闭开关后不会增长。
	RoutingBanditExplorationsTotal = NewCounterVec(
		"modelflow_routing_bandit_explorations_total",
		"Total AUTO routing decisions that used bandit exploration instead of deterministic ranking.",
	)
)

func init() {
	Default().MustRegister(HTTPRequestsTotal)
	Default().MustRegister(HTTPRequestDurationSeconds)
	Default().MustRegister(ChatRequestsTotal)
	Default().MustRegister(RoutingDecisionsTotal)
	Default().MustRegister(WorkerTasksTotal)
	Default().MustRegister(ResponseCacheHitsTotal)
	Default().MustRegister(ResponseCacheMissesTotal)
	Default().MustRegister(ConcurrencyGateInFlight)
	Default().MustRegister(ConcurrencyGateRejectedTotal)
	Default().MustRegister(RoutingDecisionScore)
	Default().MustRegister(RoutingDecisionConfidence)
	Default().MustRegister(RoutingCorrectionsTotal)
	Default().MustRegister(RoutingBanditExplorationsTotal)
	Default().MustRegister(runtimeCollector{})
}

// Handler returns an http.Handler that renders the default registry in
// Prometheus text exposition format.
func Handler(reg *Registry) http.Handler {
	if reg == nil {
		reg = Default()
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		reg.Write(w)
	})
}

// WithHTTPMetrics records request count and latency for every request.
// Route labels are normalised URL paths: identifier-like segments (UUIDs and
// pure numbers) are collapsed to ":id" so that per-request values never
// explode the Prometheus label cardinality.
func WithHTTPMetrics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		route := normalisePath(r.URL.Path)
		HTTPRequestsTotal.With(r.Method, route, strconv.Itoa(rec.status)).Inc()
		HTTPRequestDurationSeconds.With(r.Method, route).Observe(time.Since(start).Seconds())
	})
}

// statusRecorder captures the response status while preserving optional
// http interfaces used by streaming and WebSocket responses.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	return s.ResponseWriter.Write(b)
}

func (s *statusRecorder) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// normalisePath collapses path segments that look like identifiers so that
// per-request values never become label cardinalities.
func normalisePath(path string) string {
	if path == "" {
		return "/"
	}
	parts := strings.Split(path, "/")
	for i, p := range parts {
		if p == "" {
			continue
		}
		if isIdentifierLike(p) {
			parts[i] = ":id"
		}
	}
	out := strings.Join(parts, "/")
	if !strings.HasPrefix(out, "/") {
		out = "/" + out
	}
	return out
}

func isIdentifierLike(s string) bool {
	// Standard UUID: 8-4-4-4-12 hex digits separated by dashes.
	if looksLikeUUID(s) {
		return true
	}
	// Long hex string (e.g. Mongo ObjectID or hash without dashes).
	if len(s) >= 30 && isHex(s) {
		return true
	}
	// Purely numeric segment (e.g. /users/123).
	allNumeric := true
	for _, c := range s {
		if c >= '0' && c <= '9' {
			continue
		}
		allNumeric = false
		break
	}
	if allNumeric {
		return len(s) > 0
	}
	// Long opaque token (random id / hash / base64url). Arbitrary path segments
	// must never become label cardinalities: an unauthenticated caller can send
	// /anything/<random> forever. The URL-safe charset + length threshold keeps
	// business segments such as "qwen3.5:9b" (contains '.'/':') intact.
	if len(s) >= 20 && isOpaqueToken(s) {
		return true
	}
	return false
}

// isOpaqueToken reports whether s is a long identifier-like string made of
// URL-safe characters (letters, digits, '-', '_') with optional base64 '=' padding
// at the end. Such segments are collapsed to ":id".
func isOpaqueToken(s string) bool {
	core := strings.TrimRight(s, "=")
	if len(core) < 20 {
		return false
	}
	for _, c := range core {
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' {
			continue
		}
		return false
	}
	return true
}

func looksLikeUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, c := range s {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
			continue
		}
		if (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F') {
			continue
		}
		return false
	}
	return true
}

func isHex(s string) bool {
	for _, c := range s {
		if (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F') {
			continue
		}
		return false
	}
	return true
}

// CounterValue / GaugeValue / HistogramCount are test/introspection helpers
// that read the current value of a labelled series without exposing internals.
func CounterValue(vec *CounterVec, values ...string) float64 {
	vec.mu.Lock()
	defer vec.mu.Unlock()
	return vec.values[labelKey(values)]
}

func GaugeValue(vec *GaugeVec, values ...string) float64 {
	vec.mu.Lock()
	defer vec.mu.Unlock()
	return vec.values[labelKey(values)]
}

func HistogramCount(vec *HistogramVec, values ...string) uint64 {
	vec.mu.Lock()
	child, ok := vec.values[labelKey(values)]
	vec.mu.Unlock()
	if !ok {
		return 0
	}
	child.mu.Lock()
	defer child.mu.Unlock()
	return child.count
}

// MustRegisterDefault registers an extra collector on the default registry,
// panicking on duplicate names. Used by optional modules at startup.
func MustRegisterDefault(c Collector) {
	if err := Register(c); err != nil {
		panic(fmt.Sprintf("metrics: %v", err))
	}
}
