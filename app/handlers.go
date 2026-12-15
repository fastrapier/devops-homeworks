package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

type server struct {
	store     Store
	metrics   *metrics
	upstreams Upstreams
	client    *http.Client
}

// newHandler собирает роутер и оборачивает его в middleware.
// Порядок: otelhttp (спан) → instrument (метрики, лог с trace_id) → ServeMux.
func newHandler(store Store, upstreams Upstreams) http.Handler {
	reg := prometheus.NewRegistry() // свой реестр у каждого хендлера: в тестах метрики не пересекаются
	s := &server{store: store, metrics: newMetrics(reg), upstreams: upstreams, client: newUpstreamClient()}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.healthz)
	mux.HandleFunc("GET /readyz", s.readyz)
	mux.HandleFunc("GET /cats", s.listCats)
	mux.HandleFunc("POST /cats", s.createCat)
	mux.HandleFunc("GET /cats/{id}", s.getCat)
	mux.HandleFunc("DELETE /cats/{id}", s.deleteCat)
	mux.HandleFunc("GET /cats/{id}/profile", s.profile)
	mux.Handle("GET /metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{Registry: reg}))

	return otelhttp.NewHandler(s.metrics.instrument(mux), "http.server")
}

// healthz — liveness: процесс жив и отвечает. Базу не трогаем, чтобы
// k8s не перезапускал под из-за проблем с Postgres.
func (s *server) healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// readyz — readiness: готовы принимать трафик, только если база доступна.
func (s *server) readyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.store.Ping(ctx); err != nil {
		slog.WarnContext(ctx, "readiness check failed", "error", err)
		writeError(w, http.StatusServiceUnavailable, "database is unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *server) listCats(w http.ResponseWriter, r *http.Request) {
	cats, err := s.store.List(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if cats == nil {
		cats = []Cat{} // в JSON отдаём [], а не null
	}
	writeJSON(w, http.StatusOK, cats)
}

func (s *server) getCat(w http.ResponseWriter, r *http.Request) {
	if cat, ok := s.loadCat(w, r); ok {
		writeJSON(w, http.StatusOK, cat)
	}
}

// loadCat достаёт котика по {id} из пути. Если не вышло, сам отвечает
// клиенту (400, 404 или 500) и возвращает false.
func (s *server) loadCat(w http.ResponseWriter, r *http.Request) (Cat, bool) {
	id, ok := parseID(w, r)
	if !ok {
		return Cat{}, false
	}
	cat, err := s.store.Get(r.Context(), id)
	switch {
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case err != nil:
		s.internalError(w, r, err)
	default:
		return cat, true
	}
	return Cat{}, false
}

func (s *server) createCat(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
		Age  int    `json:"age"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || req.Age < 0 {
		writeError(w, http.StatusBadRequest, "name is required and age must be >= 0")
		return
	}

	cat, err := s.store.Create(r.Context(), req.Name, req.Age)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	s.metrics.catsCreated.Inc()
	slog.InfoContext(r.Context(), "cat created", "cat_id", cat.ID, "name", cat.Name)
	w.Header().Set("Location", "/cats/"+strconv.FormatInt(cat.ID, 10))
	writeJSON(w, http.StatusCreated, cat)
}

func (s *server) deleteCat(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	err := s.store.Delete(r.Context(), id)
	switch {
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case err != nil:
		s.internalError(w, r, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func parseID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "id must be a positive integer")
		return 0, false
	}
	return id, true
}

// internalError пишет подробности в лог, а клиенту отдаёт только общий текст.
func (s *server) internalError(w http.ResponseWriter, r *http.Request, err error) {
	slog.ErrorContext(r.Context(), "request failed", "path", r.URL.Path, "error", err)
	writeError(w, http.StatusInternalServerError, "internal error")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
