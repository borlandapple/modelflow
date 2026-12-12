package tracing

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/modelflow/modelflow/internal/platform"
)

// OTLP/HTTP JSON payload types. Only the fields Tempo needs are emitted; the
// format is defined by the OpenTelemetry OTLP JSON encoding.
type otlpAnyValue struct {
	StringValue *string `json:"stringValue,omitempty"`
	IntValue    *string `json:"intValue,omitempty"`
}

type otlpKeyValue struct {
	Key   string       `json:"key"`
	Value otlpAnyValue `json:"value"`
}

type otlpEvent struct {
	TimeUnixNano string         `json:"timeUnixNano"`
	Name         string         `json:"name"`
	Attributes   []otlpKeyValue `json:"attributes,omitempty"`
}

type otlpStatus struct {
	Code    int    `json:"code"`
	Message string `json:"message,omitempty"`
}

type otlpSpan struct {
	TraceID      string         `json:"traceId"`
	SpanID       string         `json:"spanId"`
	ParentSpanID string         `json:"parentSpanId,omitempty"`
	Name         string         `json:"name"`
	Kind         int            `json:"kind"`
	StartTime    string         `json:"startTimeUnixNano"`
	EndTime      string         `json:"endTimeUnixNano"`
	Attributes   []otlpKeyValue `json:"attributes,omitempty"`
	Events       []otlpEvent    `json:"events,omitempty"`
	Status       *otlpStatus    `json:"status,omitempty"`
	Flags        int            `json:"flags"`
}

type otlpScopeSpans struct {
	Scope otlpScope  `json:"scope"`
	Spans []otlpSpan `json:"spans"`
}

type otlpScope struct {
	Name string `json:"name"`
}

type otlpResource struct {
	Attributes []otlpKeyValue `json:"attributes"`
}

type otlpResourceSpans struct {
	Resource   otlpResource     `json:"resource"`
	ScopeSpans []otlpScopeSpans `json:"scopeSpans"`
}

type otlpPayload struct {
	ResourceSpans []otlpResourceSpans `json:"resourceSpans"`
}

func stringAttr(k, v string) otlpKeyValue {
	return otlpKeyValue{Key: k, Value: otlpAnyValue{StringValue: &v}}
}

func intAttr(k string, v int64) otlpKeyValue {
	s := strconv.FormatInt(v, 10)
	return otlpKeyValue{Key: k, Value: otlpAnyValue{IntValue: &s}}
}

func unixNano(t time.Time) string {
	return strconv.FormatInt(t.UnixNano(), 10)
}

// normalizeEndpoint turns legacy "localhost:4317" / "host:4318" into a valid
// OTLP/HTTP traces URL. A fully qualified http(s) URL is kept as-is; a bare
// host with a path keeps that path.
func normalizeEndpoint(endpoint string) string {
	s := strings.TrimSpace(endpoint)
	if s == "" {
		return "http://localhost:4318/v1/traces"
	}
	if !strings.Contains(s, "://") {
		s = "http://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return "http://localhost:4318/v1/traces"
	}
	if u.Path == "" || u.Path == "/" {
		u.Path = "/v1/traces"
	}
	return u.String()
}

// exporter batches spans and POSTs them to an OTLP/HTTP receiver.
type exporter struct {
	endpoint    string
	serviceName string
	client      *http.Client
	queue       chan *recordingSpan
	done        chan struct{}
	closed      chan struct{}
	closeOnce   sync.Once
	wg          sync.WaitGroup
}

func newExporter(endpoint, serviceName string, timeout time.Duration) *exporter {
	e := &exporter{
		endpoint:    endpoint,
		serviceName: serviceName,
		client:      platform.NewHTTPClient(timeout),
		queue:       make(chan *recordingSpan, 2048),
		done:        make(chan struct{}),
		closed:      make(chan struct{}),
	}
	e.wg.Add(1)
	go e.loop()
	return e
}

func (e *exporter) enqueue(s *recordingSpan) {
	select {
	case <-e.closed:
		return
	case e.queue <- s:
	default:
		// Never block a request on telemetry; drop with a rate-limited-enough log.
		slog.Warn("tracing queue full, span dropped", "name", s.name)
	}
}

func (e *exporter) loop() {
	defer e.wg.Done()
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	batch := make([]*recordingSpan, 0, 512)
	for {
		select {
		case s := <-e.queue:
			batch = append(batch, s)
			if len(batch) >= 512 {
				e.flush(batch)
				batch = batch[:0]
			}
		case <-ticker.C:
			if len(batch) > 0 {
				e.flush(batch)
				batch = batch[:0]
			}
		case <-e.done:
			for {
				select {
				case s := <-e.queue:
					batch = append(batch, s)
				default:
					if len(batch) > 0 {
						e.flush(batch)
					}
					return
				}
			}
		}
	}
}

func (e *exporter) flush(batch []*recordingSpan) {
	if len(batch) == 0 {
		return
	}
	svc := e.serviceName
	payload := otlpPayload{
		ResourceSpans: []otlpResourceSpans{{
			Resource: otlpResource{Attributes: []otlpKeyValue{stringAttr("service.name", svc)}},
			ScopeSpans: []otlpScopeSpans{{
				Scope: otlpScope{Name: "modelflow"},
				Spans: make([]otlpSpan, 0, len(batch)),
			}},
		}},
	}
	spans := &payload.ResourceSpans[0].ScopeSpans[0].Spans
	for _, s := range batch {
		s.mu.Lock()
		flags := s.traceFlags
		if s.sampled && flags == 0 {
			flags = 1
		}
		item := otlpSpan{
			TraceID:    hex.EncodeToString(s.traceID[:]),
			SpanID:     hex.EncodeToString(s.spanID[:]),
			Name:       s.name,
			Kind:       2, // SPAN_KIND_SERVER
			StartTime:  unixNano(s.start),
			EndTime:    unixNano(s.end),
			Attributes: s.attrs,
			Events:     s.events,
			Status:     s.status,
			Flags:      int(flags),
		}
		if s.parentID != [8]byte{} {
			item.ParentSpanID = hex.EncodeToString(s.parentID[:])
		}
		s.mu.Unlock()
		*spans = append(*spans, item)
	}

	body, err := json.Marshal(payload)
	if err != nil {
		slog.Warn("tracing encode failed", "error", err)
		return
	}
	req, err := http.NewRequest(http.MethodPost, e.endpoint, bytes.NewReader(body))
	if err != nil {
		slog.Warn("tracing build request failed", "error", err)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := e.client.Do(req)
	if err != nil {
		slog.Warn("tracing export failed", "error", err, "endpoint", e.endpoint)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		slog.Warn("tracing export non-2xx", "status", resp.StatusCode, "endpoint", e.endpoint)
	}
}

func (e *exporter) shutdown(ctx context.Context) error {
	e.closeOnce.Do(func() {
		close(e.closed)
		close(e.done)
	})
	finished := make(chan struct{})
	go func() { e.wg.Wait(); close(finished) }()
	select {
	case <-finished:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("tracing shutdown: %w", ctx.Err())
	}
}
