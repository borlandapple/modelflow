// Package metrics provides a minimal, dependency-free Prometheus-compatible
// metrics registry, collectors and HTTP exposition. The text format follows
// Prometheus exposition format 0.0.4; no third-party module is required.
package metrics

import (
	"fmt"
	"io"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Collector emits one metric family in Prometheus text format.
type Collector interface {
	name() string
	collect(io.Writer)
}

// Registry holds collectors keyed by metric family name.
type Registry struct {
	mu       sync.RWMutex
	children map[string]Collector
}

// NewRegistry creates an empty registry.
func NewRegistry() *Registry {
	return &Registry{children: make(map[string]Collector)}
}

// Default returns the process-wide registry used by the built-in collectors.
func Default() *Registry { return defaultRegistry }

var defaultRegistry = NewRegistry()

// Register adds a collector to the default registry.
func Register(c Collector) error { return defaultRegistry.Register(c) }

// Register adds a collector; duplicate family names are rejected.
func (r *Registry) Register(c Collector) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.children[c.name()]; exists {
		return fmt.Errorf("metrics: duplicate collector %q", c.name())
	}
	r.children[c.name()] = c
	return nil
}

// MustRegister panics on registration error (for package-level collectors).
func (r *Registry) MustRegister(c Collector) {
	if err := r.Register(c); err != nil {
		panic(err)
	}
}

// Write renders all registered families, sorted by name for stable output.
func (r *Registry) Write(w io.Writer) {
	r.mu.RLock()
	names := make([]string, 0, len(r.children))
	for name := range r.children {
		names = append(names, name)
	}
	sort.Strings(names)
	cols := make([]Collector, 0, len(names))
	for _, name := range names {
		cols = append(cols, r.children[name])
	}
	r.mu.RUnlock()

	for _, c := range cols {
		c.collect(w)
	}
}

// --- cardinality guard ---

// DefaultMaxSeries caps the number of distinct label combinations a single
// vector may create. Without it, a caller-controlled label value (e.g. an
// arbitrary URL path segment or model name) can grow the internal map without
// bound and exhaust memory. Excess combinations are folded into a single
// ":overflow" series so the process stays alive and the anomaly is visible.
const DefaultMaxSeries = 10000

// overflowLabels returns the sentinel label values used when a vector hits
// its series limit. Every label becomes ":overflow" so the folded series is
// unambiguous in the exposition output.
func overflowLabels(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = ":overflow"
	}
	return out
}

// --- CounterVec ---

// CounterVec is a monotonically increasing counter with named labels.
type CounterVec struct {
	fName  string
	fHelp  string
	labels []string
	mu     sync.Mutex
	values map[string]float64
	// maxSeries bounds label cardinality; 0 disables the guard (tests only).
	maxSeries   int
	overflowKey string
}

// NewCounterVec creates a counter family.
func NewCounterVec(name, help string, labels ...string) *CounterVec {
	return &CounterVec{
		fName: name, fHelp: help, labels: labels,
		values: make(map[string]float64),
		maxSeries: DefaultMaxSeries, overflowKey: labelKey(overflowLabels(len(labels))),
	}
}

func (c *CounterVec) name() string { return c.fName }

// With returns a child identified by the given label values.
// When maxSeries is reached, new label combinations fold into the overflow
// series instead of growing the map without bound.
func (c *CounterVec) With(values ...string) *CounterChild {
	key := labelKey(values)
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.values[key]; !ok {
		if c.maxSeries > 0 && len(c.values) >= c.maxSeries {
			key = c.overflowKey
		}
		if _, ok := c.values[key]; !ok {
			c.values[key] = 0
		}
	}
	return &CounterChild{vec: c, key: key}
}

// CounterChild is one labelled series of a CounterVec.
type CounterChild struct {
	vec *CounterVec
	key string
}

// Inc adds one to the counter.
func (c *CounterChild) Inc() { c.Add(1) }

// Add adds v to the counter (negative values are ignored).
func (c *CounterChild) Add(v float64) {
	if v < 0 {
		return
	}
	c.vec.mu.Lock()
	c.vec.values[c.key] += v
	c.vec.mu.Unlock()
}

func (c *CounterVec) collect(w io.Writer) {
	writeHelpType(w, c.fName, c.fHelp, "counter")
	writeSamples(w, c.fName, c.labels, c.values, func(v float64) string { return formatValue(v) })
}

// --- GaugeVec ---

// GaugeVec is a value that may go up or down.
type GaugeVec struct {
	fName  string
	fHelp  string
	labels []string
	mu     sync.Mutex
	values map[string]float64
	// maxSeries bounds label cardinality; 0 disables the guard (tests only).
	maxSeries   int
	overflowKey string
}

// NewGaugeVec creates a gauge family.
func NewGaugeVec(name, help string, labels ...string) *GaugeVec {
	return &GaugeVec{
		fName: name, fHelp: help, labels: labels,
		values: make(map[string]float64),
		maxSeries: DefaultMaxSeries, overflowKey: labelKey(overflowLabels(len(labels))),
	}
}

func (g *GaugeVec) name() string { return g.fName }

// With returns a child identified by the given label values.
// When maxSeries is reached, new label combinations fold into the overflow series.
func (g *GaugeVec) With(values ...string) *GaugeChild {
	key := labelKey(values)
	g.mu.Lock()
	defer g.mu.Unlock()
	if _, ok := g.values[key]; !ok {
		if g.maxSeries > 0 && len(g.values) >= g.maxSeries {
			key = g.overflowKey
		}
		if _, ok := g.values[key]; !ok {
			g.values[key] = 0
		}
	}
	return &GaugeChild{vec: g, key: key}
}

// GaugeChild is one labelled series of a GaugeVec.
type GaugeChild struct {
	vec *GaugeVec
	key string
}

// Set sets the gauge value.
func (g *GaugeChild) Set(v float64) {
	g.vec.mu.Lock()
	g.vec.values[g.key] = v
	g.vec.mu.Unlock()
}

// Inc adds one to the gauge.
func (g *GaugeChild) Inc() { g.Add(1) }

// Dec subtracts one from the gauge.
func (g *GaugeChild) Dec() { g.Add(-1) }

// Add adds v to the gauge.
func (g *GaugeChild) Add(v float64) {
	g.vec.mu.Lock()
	g.vec.values[g.key] += v
	g.vec.mu.Unlock()
}

func (g *GaugeVec) collect(w io.Writer) {
	writeHelpType(w, g.fName, g.fHelp, "gauge")
	writeSamples(w, g.fName, g.labels, g.values, func(v float64) string { return formatValue(v) })
}

// --- HistogramVec ---

// DefBuckets are sensible latency buckets in seconds for HTTP handlers.
var DefBuckets = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10}

// HistogramVec records observations into cumulative buckets.
type HistogramVec struct {
	fName  string
	fHelp  string
	labels []string
	bounds []float64
	mu     sync.Mutex
	values map[string]*histogramChild
	// maxSeries bounds label cardinality; 0 disables the guard (tests only).
	maxSeries   int
	overflowKey string
}

// NewHistogramVec creates a histogram family.
func NewHistogramVec(name, help string, buckets []float64, labels ...string) *HistogramVec {
	if len(buckets) == 0 {
		buckets = DefBuckets
	}
	bounds := append([]float64(nil), buckets...)
	sort.Float64s(bounds)
	return &HistogramVec{
		fName: name, fHelp: help, labels: labels, bounds: bounds,
		values: make(map[string]*histogramChild),
		maxSeries: DefaultMaxSeries, overflowKey: labelKey(overflowLabels(len(labels))),
	}
}

func (h *HistogramVec) name() string { return h.fName }

// With returns a child identified by the given label values.
// When maxSeries is reached, new label combinations fold into the overflow series.
func (h *HistogramVec) With(values ...string) *HistogramChild {
	key := labelKey(values)
	h.mu.Lock()
	defer h.mu.Unlock()
	child, ok := h.values[key]
	if !ok {
		if h.maxSeries > 0 && len(h.values) >= h.maxSeries {
			key = h.overflowKey
			child, ok = h.values[key]
		}
		if !ok {
			child = &histogramChild{buckets: make([]uint64, len(h.bounds))}
			h.values[key] = child
		}
	}
	return &HistogramChild{vec: h, key: key, child: child}
}

// HistogramChild is one labelled series of a HistogramVec.
type HistogramChild struct {
	vec   *HistogramVec
	key   string
	child *histogramChild
}

type histogramChild struct {
	mu      sync.Mutex
	count   uint64
	sum     float64
	buckets []uint64
}

// Observe records a single observation v.
func (h *HistogramChild) Observe(v float64) {
	vec := h.vec
	h.child.mu.Lock()
	h.child.count++
	h.child.sum += v
	for i, bound := range vec.bounds {
		if v <= bound {
			h.child.buckets[i]++
		}
	}
	h.child.mu.Unlock()
}

func (h *HistogramVec) collect(w io.Writer) {
	writeHelpType(w, h.fName, h.fHelp, "histogram")
	h.mu.Lock()
	keys := make([]string, 0, len(h.values))
	for k := range h.values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	type snapshot struct {
		key     string
		count   uint64
		sum     float64
		buckets []uint64
	}
	snaps := make([]snapshot, 0, len(keys))
	for _, k := range keys {
		child := h.values[k]
		child.mu.Lock()
		snaps = append(snaps, snapshot{k, child.count, child.sum, append([]uint64(nil), child.buckets...)})
		child.mu.Unlock()
	}
	h.mu.Unlock()

	for _, s := range snaps {
		for i, bound := range h.bounds {
			name := h.fName + "_bucket"
			labels := append(append([]label{}, labelsFromKey(h.labels, s.key)...), label{"le", formatValue(bound)})
			writeSample(w, name, labels, strconv.FormatUint(s.buckets[i], 10))
		}
		labels := append([]label{}, labelsFromKey(h.labels, s.key)...)
		writeSample(w, h.fName+"_sum", labels, formatValue(s.sum))
		writeSample(w, h.fName+"_count", labels, strconv.FormatUint(s.count, 10))
	}
}

// --- runtime collector ---

type runtimeCollector struct{}

func (runtimeCollector) name() string { return "modelflow_go_runtime" }

func (runtimeCollector) collect(w io.Writer) {
	writeHelpType(w, "go_goroutines", "Number of goroutines currently running.", "gauge")
	writeSample(w, "go_goroutines", nil, strconv.Itoa(runtime.NumGoroutine()))

	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	type gauge struct{ name, help string; value uint64 }
	gauges := []gauge{
		{"go_memstats_alloc_bytes", "Bytes allocated and still in use.", m.Alloc},
		{"go_memstats_heap_alloc_bytes", "Bytes allocated on the heap and still in use.", m.HeapAlloc},
		{"go_memstats_heap_sys_bytes", "Bytes obtained from system for heap.", m.HeapSys},
		{"go_memstats_stack_inuse_bytes", "Bytes of stack in use.", m.StackInuse},
		{"go_memstats_gc_sys_bytes", "Bytes used by garbage collector metadata.", m.GCSys},
		{"go_memstats_total_alloc_bytes", "Total bytes allocated (cumulative).", m.TotalAlloc},
	}
	for _, g := range gauges {
		writeHelpType(w, g.name, g.help, "gauge")
		writeSample(w, g.name, nil, strconv.FormatUint(g.value, 10))
	}
	writeHelpType(w, "go_gc_duration_seconds_sum", "Cumulative garbage collection pause time in seconds.", "counter")
	writeSample(w, "go_gc_duration_seconds_sum", nil, formatValue(float64(m.PauseTotalNs)/float64(time.Second.Nanoseconds())))
}

// --- exposition helpers ---

type label struct{ key, value string }

func labelKey(values []string) string { return strings.Join(values, "\x00") }
func labelsFromKey(names []string, key string) []label {
	values := strings.Split(key, "\x00")
	out := make([]label, 0, len(names))
	for i, name := range names {
		v := ""
		if i < len(values) {
			v = values[i]
		}
		out = append(out, label{name, v})
	}
	return out
}

func writeHelpType(w io.Writer, name, help, typ string) {
	fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s %s\n", name, help, name, typ)
}

func writeSamples(w io.Writer, name string, names []string, values map[string]float64, format func(float64) string) {
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		writeSample(w, name, labelsFromKey(names, k), format(values[k]))
	}
}

func writeSample(w io.Writer, name string, labels []label, value string) {
	fmt.Fprintf(w, "%s", name)
	if len(labels) > 0 {
		fmt.Fprint(w, "{")
		for i, l := range labels {
			if i > 0 {
				fmt.Fprint(w, ",")
			}
			fmt.Fprintf(w, "%s=\"%s\"", l.key, escapeLabelValue(l.value))
		}
		fmt.Fprint(w, "}")
	}
	fmt.Fprintf(w, " %s\n", value)
}

func escapeLabelValue(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	s = strings.ReplaceAll(s, "\n", `\n`)
	return s
}

func formatValue(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }
