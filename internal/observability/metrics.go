package observability

import (
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type Metrics struct {
	registry            *prometheus.Registry
	requestsTotal       *prometheus.CounterVec
	requestLatency      *prometheus.HistogramVec
	redirectCacheHits   prometheus.Counter
	redirectCacheMisses prometheus.Counter
	dbFallbackTotal     prometheus.Counter
	rateLimitedTotal    prometheus.Counter
}

func NewMetrics() *Metrics {
	registry := prometheus.NewRegistry()

	m := &Metrics{
		registry: registry,
		requestsTotal: prometheus.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: "turbolink",
				Name:      "http_requests_total",
				Help:      "Total number of HTTP requests.",
			},
			[]string{"method", "route", "status"},
		),
		requestLatency: prometheus.NewHistogramVec(
			prometheus.HistogramOpts{
				Namespace: "turbolink",
				Name:      "http_request_duration_seconds",
				Help:      "HTTP request latency in seconds.",
				Buckets:   prometheus.DefBuckets,
			},
			[]string{"method", "route"},
		),
		redirectCacheHits: prometheus.NewCounter(
			prometheus.CounterOpts{
				Namespace: "turbolink",
				Name:      "redirect_cache_hits_total",
				Help:      "Total redirect cache hits.",
			},
		),
		redirectCacheMisses: prometheus.NewCounter(
			prometheus.CounterOpts{
				Namespace: "turbolink",
				Name:      "redirect_cache_misses_total",
				Help:      "Total redirect cache misses.",
			},
		),
		dbFallbackTotal: prometheus.NewCounter(
			prometheus.CounterOpts{
				Namespace: "turbolink",
				Name:      "redirect_db_fallback_total",
				Help:      "Total redirect lookups that fell back to Postgres.",
			},
		),
		rateLimitedTotal: prometheus.NewCounter(
			prometheus.CounterOpts{
				Namespace: "turbolink",
				Name:      "rate_limited_requests_total",
				Help:      "Total requests rejected by the rate limiter.",
			},
		),
	}

	registry.MustRegister(
		m.requestsTotal,
		m.requestLatency,
		m.redirectCacheHits,
		m.redirectCacheMisses,
		m.dbFallbackTotal,
		m.rateLimitedTotal,
	)

	return m
}

func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{})
}

func (m *Metrics) ObserveRequest(method, route string, status int, duration time.Duration) {
	m.requestsTotal.WithLabelValues(method, route, strconv.Itoa(status)).Inc()
	m.requestLatency.WithLabelValues(method, route).Observe(duration.Seconds())
}

func (m *Metrics) IncRedirectCacheHit() {
	m.redirectCacheHits.Inc()
}

func (m *Metrics) IncRedirectCacheMiss() {
	m.redirectCacheMisses.Inc()
}

func (m *Metrics) IncDBFallback() {
	m.dbFallbackTotal.Inc()
}

func (m *Metrics) IncRateLimited() {
	m.rateLimitedTotal.Inc()
}
