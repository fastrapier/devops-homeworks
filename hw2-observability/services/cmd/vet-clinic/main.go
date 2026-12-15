// vet-clinic — «ветклиника»: осмотр котика по возрасту. Её вызывает cats-api
// (GET /cats/{id}/profile), а сама она ходит в cat-facts за советом по уходу.
package main

import (
	"context"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"os"
	"strconv"
	"time"

	"cat-services/obs"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
)

var tracer = otel.Tracer("vet-clinic")

type clinic struct {
	factsURL string       // FACTS_URL, например http://cat-facts:8080
	client   *http.Client // с трейсингом, см. obs.NewClient
	failRate float64      // доля запросов, на которые клиника отвечает 503
}

type checkup struct {
	Status        string   `json:"status"`
	Vaccines      []string `json:"vaccines"`
	NextVisitDays int      `json:"next_visit_in_days"`
	Tip           string   `json:"tip,omitempty"`
}

func main() {
	failRate := 0.1
	if v, err := strconv.ParseFloat(os.Getenv("FAIL_RATE"), 64); err == nil {
		failRate = v
	}
	c := &clinic{factsURL: os.Getenv("FACTS_URL"), client: obs.NewClient(time.Second), failRate: failRate}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /checkup", c.checkup)
	obs.Run("vet-clinic", mux)
}

// checkup — осмотр котика: ?age=N. С вероятностью FAIL_RATE (по умолчанию 0.1) отвечает 503,
// чтобы в Jaeger были трейсы с ошибкой, а cats-api показывал деградацию профиля.
// Совет по уходу берётся из cat-facts; если тот не ответил, осмотр отдаётся без совета.
func (c *clinic) checkup(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	age, err := strconv.Atoi(r.URL.Query().Get("age"))
	if err != nil || age < 0 {
		obs.WriteError(w, http.StatusBadRequest, "age must be a non-negative integer")
		return
	}
	if rand.Float64() < c.failRate {
		slog.WarnContext(ctx, "all vets are busy, checkup rejected")
		obs.WriteError(w, http.StatusServiceUnavailable, "all vets are busy")
		return
	}

	res := examine(ctx, age)
	var tip struct {
		Fact string `json:"fact"`
	}
	if err := obs.GetJSON(ctx, c.client, c.factsURL, "/fact?topic=health", &tip); err != nil {
		slog.WarnContext(ctx, "no tip from cat-facts", "error", err)
	}
	res.Tip = tip.Fact
	obs.WriteJSON(w, http.StatusOK, res)
}

// examine имитирует осмотр (20–60 мс) в отдельном спане vet.examine.
func examine(ctx context.Context, age int) checkup {
	_, span := tracer.Start(ctx, "vet.examine")
	defer span.End()
	time.Sleep(time.Duration(20+rand.IntN(40)) * time.Millisecond)

	res := checkup{Status: "healthy", Vaccines: []string{"rabies", "fvrcp"}, NextVisitDays: 365}
	switch {
	case age < 1:
		res.Vaccines = append(res.Vaccines, "felv")
		res.NextVisitDays = 30
	case age >= 10:
		res.Status = "senior, needs extra care"
		res.NextVisitDays = 180
	}
	span.SetAttributes(attribute.Int("cat.age", age), attribute.String("vet.status", res.Status))
	return res
}
