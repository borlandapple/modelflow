// Package tracing provides a dependency-free minimal W3C trace context and an
// OTLP/HTTP JSON exporter. It is intentionally stdlib-only so the project keeps
// building with -mod=vendor and no network access.
//
// Design rules (mirroring the rest of the project):
//   - nil *Tracer means "disabled". Every method is nil-safe, so call sites do
//     not need an if-guards; a disabled tracer performs no allocation, no
//     goroutine, no encoding and no I/O.
//   - Sampling is head-based and derived from the trace ID, so it is stable
//     and deterministic (easy to test without a random source).
//   - High-cardinality IDs (request_id / decision_id) are span attributes only,
//     never metric labels.
package tracing

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"math"
	"sync"
	"time"
)

// Attr is a string span attribute. Use SetAttrInt for numeric values.
type Attr struct {
	Key   string
	Value string
}

// Span is the minimal recording surface used by call sites.
type Span interface {
	SetAttr(key, value string)
	SetAttrInt(key string, value int64)
	AddEvent(name string)
	RecordError(err error)
	End()
}

// Tracer creates spans and owns the background OTLP exporter.
type Tracer struct {
	enabled     bool
	sampleRate  float64
	serviceName string
	exporter    *exporter
}

// New returns a disabled (nil) tracer when enabled is false, otherwise a
// tracer backed by an OTLP/HTTP JSON exporter pointed at endpoint.
func New(endpoint, serviceName string, enabled bool, sampleRate float64, timeout time.Duration) *Tracer {
	if !enabled {
		return nil
	}
	if serviceName == "" {
		serviceName = "modelflow-api"
	}
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	return &Tracer{
		enabled:     true,
		sampleRate:  sampleRate,
		serviceName: serviceName,
		exporter:    newExporter(normalizeEndpoint(endpoint), serviceName, timeout),
	}
}

// Enabled reports whether tracing is active. Nil-safe.
func (t *Tracer) Enabled() bool { return t != nil && t.enabled }

// Shutdown flushes pending spans and stops the exporter. Nil-safe.
func (t *Tracer) Shutdown(ctx context.Context) error {
	if t == nil || t.exporter == nil {
		return nil
	}
	return t.exporter.shutdown(ctx)
}

// shouldSample implements head-based sampling over the low 63 bits of the
// trace ID. rate<=0 samples nothing, rate>=1 samples everything.
func (t *Tracer) shouldSample(traceID [16]byte) bool {
	if t == nil {
		return false
	}
	if t.sampleRate <= 0 {
		return false
	}
	if t.sampleRate >= 1 {
		return true
	}
	v := binary.BigEndian.Uint64(traceID[8:]) & 0x7fffffffffffffff
	return float64(v)/float64(math.MaxInt64) < t.sampleRate
}

type ctxKey int

const (
	spanKey ctxKey = iota
	remoteKey
)

// RemoteContext is a W3C traceparent extracted from an inbound request.
type RemoteContext struct {
	TraceID [16]byte
	SpanID  [8]byte
	Flags   byte
}

// ContextWithRemote attaches an extracted remote trace context.
func ContextWithRemote(ctx context.Context, remote *RemoteContext) context.Context {
	if remote == nil {
		return ctx
	}
	return context.WithValue(ctx, remoteKey, remote)
}

// RemoteFromContext returns the inbound remote trace context, if any.
func RemoteFromContext(ctx context.Context) *RemoteContext {
	if ctx == nil {
		return nil
	}
	r, _ := ctx.Value(remoteKey).(*RemoteContext)
	return r
}

// ContextWithSpan attaches a span to ctx so child spans can inherit it.
func ContextWithSpan(ctx context.Context, s Span) context.Context {
	if s == nil {
		return ctx
	}
	return context.WithValue(ctx, spanKey, s)
}

// SpanFromContext returns the active span, if any.
func SpanFromContext(ctx context.Context) Span {
	if ctx == nil {
		return nil
	}
	s, _ := ctx.Value(spanKey).(Span)
	return s
}

// Start begins a span named name, inheriting the active span (or inbound
// traceparent) from ctx. Nil tracer returns ctx unchanged plus a noop span.
func (t *Tracer) Start(ctx context.Context, name string, attrs ...Attr) (context.Context, Span) {
	if !t.Enabled() {
		return ctx, noopSpan{}
	}
	if ctx == nil {
		ctx = context.Background()
	}

	var traceID [16]byte
	var parentID [8]byte
	parentSampled := false

	if p, ok := SpanFromContext(ctx).(*recordingSpan); ok && p != nil {
		traceID = p.traceID
		parentID = p.spanID
		parentSampled = p.sampled
	} else if remote := RemoteFromContext(ctx); remote != nil {
		traceID = remote.TraceID
		parentID = remote.SpanID
		parentSampled = remote.Flags&1 == 1
	} else {
		_, _ = rand.Read(traceID[:])
	}

	sampled := parentSampled || t.shouldSample(traceID)
	s := &recordingSpan{
		tracer:   t,
		traceID:  traceID,
		spanID:   newSpanID(),
		parentID: parentID,
		name:     name,
		start:    time.Now(),
		sampled:  sampled,
	}
	for _, a := range attrs {
		s.SetAttr(a.Key, a.Value)
	}
	return ContextWithSpan(ctx, s), s
}

// recordingSpan is a single span. It is safe for concurrent SetAttr / End.
type recordingSpan struct {
	tracer   *Tracer
	traceID  [16]byte
	spanID   [8]byte
	parentID [8]byte
	name     string
	start    time.Time
	sampled  bool

	mu         sync.Mutex
	end        time.Time
	ended      bool
	attrs      []otlpKeyValue
	events     []otlpEvent
	status     *otlpStatus
	traceFlags byte
}

func newSpanID() [8]byte {
	var id [8]byte
	_, _ = rand.Read(id[:])
	return id
}

func (s *recordingSpan) SetAttr(key, value string) {
	if s == nil || key == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.attrs = append(s.attrs, stringAttr(key, value))
}

func (s *recordingSpan) SetAttrInt(key string, value int64) {
	if s == nil || key == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.attrs = append(s.attrs, intAttr(key, value))
}

func (s *recordingSpan) AddEvent(name string) {
	if s == nil || name == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, otlpEvent{
		TimeUnixNano: unixNano(time.Now()),
		Name:         name,
	})
}

func (s *recordingSpan) RecordError(err error) {
	if s == nil || err == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status = &otlpStatus{Code: 2, Message: err.Error()}
}

func (s *recordingSpan) End() {
	if s == nil {
		return
	}
	s.mu.Lock()
	if s.ended {
		s.mu.Unlock()
		return
	}
	s.ended = true
	s.end = time.Now()
	s.mu.Unlock()

	if !s.sampled || s.tracer == nil || s.tracer.exporter == nil {
		return
	}
	s.tracer.exporter.enqueue(s)
}

// noopSpan is returned whenever tracing is off. All methods are no-ops.
type noopSpan struct{}

func (noopSpan) SetAttr(string, string)   {}
func (noopSpan) SetAttrInt(string, int64) {}
func (noopSpan) AddEvent(string)          {}
func (noopSpan) RecordError(error)        {}
func (noopSpan) End()                     {}
