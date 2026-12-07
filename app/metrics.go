package main

import (
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

type metrics struct {
	requests    *prometheus.CounterVec
	duration    *prometheus.HistogramVec
	catsCreated prometheus.Counter
}

// newMetrics регистрирует метрики в отдельном реестре (а не в глобальном),
// чтобы каждый тест мог создать свой чистый реестр.
func newMetrics(reg *prometheus.Registry) *metrics {
	reg.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)
	f := promauto.With(reg)
	labels := []string{"method", "route", "status"}
	return &metrics{
		requests: f.NewCounterVec(prometheus.CounterOpts{
			Name: "http_requests_total",
			Help: "Total number of HTTP requests.",
		}, labels),
		duration: f.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "http_request_duration_seconds",
			Help:    "HTTP request latency.",
			Buckets: prometheus.DefBuckets,
		}, labels),
		catsCreated: f.NewCounter(prometheus.CounterOpts{
			Name: "cats_created_total",
			Help: "Total number of cats created.",
		}),
	}
}

// statusRecorder запоминает код ответа, который записал хендлер.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// instrument пишет метрики и JSON-лог на каждый запрос (trace_id в лог добавляет traceHandler).
// Метка route — шаблон маршрута ("/cats/{id}"), а не реальный путь ("/cats/42"),
// иначе количество временных рядов в Prometheus росло бы с каждым id.
func (m *metrics) instrument(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		elapsed := time.Since(start)

		// ServeMux заполняет r.Pattern ("GET /cats/{id}") после выбора маршрута.
		route := "unmatched"
		if i := strings.IndexByte(r.Pattern, '/'); i >= 0 {
			route = r.Pattern[i:]
		}
		status := strconv.Itoa(rec.status)
		m.requests.WithLabelValues(r.Method, route, status).Inc()
		m.duration.WithLabelValues(r.Method, route, status).Observe(elapsed.Seconds())

		slog.InfoContext(r.Context(), "http request",
			"method", r.Method,
			"route", route,
			"path", r.URL.Path,
			"status", rec.status,
			"duration_ms", float64(elapsed.Microseconds())/1000,
		)
	})
}
