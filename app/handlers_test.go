package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// memStore — in-memory фейк Store для тестов, база не нужна.
type memStore struct {
	mu      sync.Mutex
	cats    []Cat
	nextID  int64
	pingErr error
}

func (m *memStore) List(context.Context) ([]Cat, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.cats), nil
}

func (m *memStore) Get(_ context.Context, id int64) (Cat, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, c := range m.cats {
		if c.ID == id {
			return c, nil
		}
	}
	return Cat{}, ErrNotFound
}

func (m *memStore) Create(_ context.Context, name string, age int) (Cat, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextID++
	c := Cat{ID: m.nextID, Name: name, Age: age, CreatedAt: time.Now()}
	m.cats = append(m.cats, c)
	return c, nil
}

func (m *memStore) Delete(_ context.Context, id int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, c := range m.cats {
		if c.ID == id {
			m.cats = slices.Delete(m.cats, i, i+1)
			return nil
		}
	}
	return ErrNotFound
}

func (m *memStore) Ping(context.Context) error { return m.pingErr }

// do отправляет запрос в хендлер и возвращает код ответа и тело.
func do(t *testing.T, h http.Handler, method, path, body string) (int, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	return rec.Code, rec.Body.String()
}

func TestCatsCRUD(t *testing.T) {
	h := newHandler(&memStore{}, Upstreams{})

	if code, body := do(t, h, "GET", "/cats", ""); code != 200 || strings.TrimSpace(body) != "[]" {
		t.Fatalf("empty list: got %d %q", code, body)
	}

	code, body := do(t, h, "POST", "/cats", `{"name":"Murzik","age":3}`)
	if code != http.StatusCreated {
		t.Fatalf("create: got %d %q", code, body)
	}
	var created Cat
	if err := json.Unmarshal([]byte(body), &created); err != nil {
		t.Fatal(err)
	}
	if created.ID != 1 || created.Name != "Murzik" || created.Age != 3 {
		t.Fatalf("create: unexpected cat %+v", created)
	}

	if code, body := do(t, h, "GET", "/cats/1", ""); code != 200 || !strings.Contains(body, `"Murzik"`) {
		t.Fatalf("get: got %d %q", code, body)
	}
	if code, _ := do(t, h, "DELETE", "/cats/1", ""); code != http.StatusNoContent {
		t.Fatalf("delete: got %d", code)
	}
	if code, _ := do(t, h, "GET", "/cats/1", ""); code != http.StatusNotFound {
		t.Fatalf("get after delete: got %d", code)
	}
	if code, _ := do(t, h, "DELETE", "/cats/1", ""); code != http.StatusNotFound {
		t.Fatalf("delete missing: got %d", code)
	}
}

func TestBadRequests(t *testing.T) {
	h := newHandler(&memStore{}, Upstreams{})
	tests := []struct {
		name, method, path, body string
	}{
		{"invalid json", "POST", "/cats", `{`},
		{"empty name", "POST", "/cats", `{"name":"  ","age":1}`},
		{"negative age", "POST", "/cats", `{"name":"Barsik","age":-1}`},
		{"non-numeric id", "GET", "/cats/abc", ""},
		{"zero id", "DELETE", "/cats/0", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if code, body := do(t, h, tt.method, tt.path, tt.body); code != http.StatusBadRequest {
				t.Fatalf("got %d %q, want 400", code, body)
			}
		})
	}
}

func TestProbes(t *testing.T) {
	store := &memStore{}
	h := newHandler(store, Upstreams{})

	if code, _ := do(t, h, "GET", "/healthz", ""); code != 200 {
		t.Fatalf("healthz: got %d", code)
	}
	if code, _ := do(t, h, "GET", "/readyz", ""); code != 200 {
		t.Fatalf("readyz: got %d", code)
	}

	store.pingErr = errors.New("connection refused")
	if code, _ := do(t, h, "GET", "/readyz", ""); code != http.StatusServiceUnavailable {
		t.Fatalf("readyz with broken db: got %d", code)
	}
	if code, _ := do(t, h, "GET", "/healthz", ""); code != 200 {
		t.Fatalf("healthz must not depend on db: got %d", code)
	}
}

func TestMetrics(t *testing.T) {
	h := newHandler(&memStore{}, Upstreams{})
	do(t, h, "POST", "/cats", `{"name":"Murzik","age":3}`)
	do(t, h, "GET", "/cats/1", "")
	do(t, h, "GET", "/nope", "")

	code, body := do(t, h, "GET", "/metrics", "")
	if code != 200 {
		t.Fatalf("metrics: got %d", code)
	}
	for _, want := range []string{
		"cats_created_total 1",
		`http_requests_total{method="GET",route="/cats/{id}",status="200"} 1`,
		`http_requests_total{method="GET",route="unmatched",status="404"} 1`,
		"http_request_duration_seconds_bucket",
		"go_goroutines",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("metrics output does not contain %q", want)
		}
	}
}

// upstream — фейковый соседний сервис, всегда отвечает status и body.
func upstream(t *testing.T, status int, body string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestProfile(t *testing.T) {
	facts := upstream(t, 200, `{"fact":"cats sleep a lot"}`)
	vet := upstream(t, 200, `{"status":"healthy"}`)
	busyVet := upstream(t, 503, `{"error":"busy"}`)

	tests := []struct {
		name      string
		upstreams Upstreams
		want      catProfile
	}{
		{"all upstreams ok", Upstreams{FactsURL: facts, VetURL: vet},
			catProfile{Fact: "cats sleep a lot", Checkup: json.RawMessage(`{"status":"healthy"}`)}},
		{"vet fails", Upstreams{FactsURL: facts, VetURL: busyVet},
			catProfile{Fact: "cats sleep a lot", Degraded: []string{"vet-clinic"}}},
		{"not configured", Upstreams{},
			catProfile{Degraded: []string{"cat-facts", "vet-clinic"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHandler(&memStore{}, tt.upstreams)
			do(t, h, "POST", "/cats", `{"name":"Murzik","age":3}`)

			code, body := do(t, h, "GET", "/cats/1/profile", "")
			if code != 200 {
				t.Fatalf("got %d %q", code, body)
			}
			var got catProfile
			if err := json.Unmarshal([]byte(body), &got); err != nil {
				t.Fatal(err)
			}
			if got.Name != "Murzik" || got.Fact != tt.want.Fact ||
				string(got.Checkup) != string(tt.want.Checkup) || !slices.Equal(got.Degraded, tt.want.Degraded) {
				t.Fatalf("got %s", body)
			}
		})
	}

	h := newHandler(&memStore{}, Upstreams{FactsURL: facts, VetURL: vet})
	if code, _ := do(t, h, "GET", "/cats/42/profile", ""); code != http.StatusNotFound {
		t.Fatalf("missing cat: got %d", code)
	}
}
