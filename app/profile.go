package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"sync"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

// Upstreams — адреса соседних сервисов для GET /cats/{id}/profile
// (в ДЗ 2 это cat-facts и vet-clinic). Пустой адрес — то же, что недоступный сервис.
type Upstreams struct {
	FactsURL string // FACTS_URL, например http://cat-facts:8080
	VetURL   string // VET_URL, например http://vet-clinic:8080
}

// catProfile — котик из базы плюс данные соседних сервисов.
// В degraded перечислены сервисы, которые не ответили: их полей в ответе нет.
type catProfile struct {
	Cat
	Fact     string          `json:"fact,omitempty"`
	Checkup  json.RawMessage `json:"checkup,omitempty"`
	Degraded []string        `json:"degraded,omitempty"`
}

// newUpstreamClient — HTTP-клиент, который создаёт клиентский спан на каждый запрос
// и передаёт контекст трейса в заголовке traceparent: так спаны соседних сервисов
// попадают в тот же трейс. Имя спана вида "GET cat-facts:8080/fact".
func newUpstreamClient() *http.Client {
	return &http.Client{
		Timeout: 2 * time.Second,
		Transport: otelhttp.NewTransport(http.DefaultTransport,
			otelhttp.WithSpanNameFormatter(func(_ string, r *http.Request) string {
				return r.Method + " " + r.URL.Host + r.URL.Path
			})),
	}
}

// profile собирает карточку котика из базы, cat-facts и vet-clinic.
// Соседние сервисы опрашиваются параллельно (в Jaeger их спаны идут одновременно).
// Если какой-то не ответил, карточка всё равно отдаётся с кодом 200, но без его данных.
func (s *server) profile(w http.ResponseWriter, r *http.Request) {
	cat, ok := s.loadCat(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	resp := catProfile{Cat: cat}

	var factErr, vetErr error
	var wg sync.WaitGroup
	wg.Go(func() {
		var f struct {
			Fact string `json:"fact"`
		}
		factErr = s.getJSON(ctx, s.upstreams.FactsURL, "/fact", &f)
		resp.Fact = f.Fact
	})
	wg.Go(func() {
		vetErr = s.getJSON(ctx, s.upstreams.VetURL, "/checkup?age="+strconv.Itoa(cat.Age), &resp.Checkup)
	})
	wg.Wait()

	degrade := func(upstream string, err error) {
		if err != nil {
			slog.WarnContext(ctx, "upstream failed, profile is degraded", "upstream", upstream, "error", err)
			resp.Degraded = append(resp.Degraded, upstream)
		}
	}
	degrade("cat-facts", factErr)
	degrade("vet-clinic", vetErr)
	writeJSON(w, http.StatusOK, resp)
}

// getJSON делает GET base+path и раскладывает JSON-ответ в v. Любой код, кроме 200, — ошибка.
func (s *server) getJSON(ctx context.Context, base, path string, v any) error {
	if base == "" {
		return errors.New("address is not configured")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
	if err != nil {
		return err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10)) // дочитать, чтобы соединение вернулось в пул
		return fmt.Errorf("unexpected status %s", resp.Status)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(v)
}
