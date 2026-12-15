// cat-facts — сервис фактов о котиках. Его вызывают cats-api (GET /cats/{id}/profile)
// и vet-clinic, поэтому в одном трейсе он встречается дважды.
package main

import (
	"cmp"
	"math/rand/v2"
	"net/http"
	"time"

	"cat-services/obs"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
)

var tracer = otel.Tracer("cat-facts")

var facts = map[string][]string{
	"general": {
		"Cats sleep 12 to 16 hours a day.",
		"A cat purrs at 25 to 150 Hz.",
		"A cat has 32 muscles in each ear.",
		"Cats cannot taste sweetness.",
	},
	"health": {
		"Vaccinate your cat once a year.",
		"Fresh water next to the bowl helps the kidneys.",
		"Trim the claws every 2 to 3 weeks.",
		"An adult cat should see a vet once a year.",
	},
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /fact", fact)
	obs.Run("cat-facts", mux)
}

// fact отдаёт случайный факт по теме: ?topic=general (по умолчанию) или health.
// Поиск в «базе фактов» имитируется задержкой в отдельном спане facts.lookup.
// В 5% запросов кэш промахивается и поиск идёт в 10 раз дольше: такой выброс хорошо виден в Jaeger.
func fact(w http.ResponseWriter, r *http.Request) {
	topic := cmp.Or(r.URL.Query().Get("topic"), "general")
	list, ok := facts[topic]
	if !ok {
		obs.WriteError(w, http.StatusBadRequest, "unknown topic")
		return
	}

	_, span := tracer.Start(r.Context(), "facts.lookup")
	cacheHit := rand.Float64() >= 0.05
	delay := time.Duration(5+rand.IntN(20)) * time.Millisecond
	if !cacheHit {
		delay *= 10
	}
	time.Sleep(delay)
	span.SetAttributes(attribute.String("facts.topic", topic), attribute.Bool("facts.cache_hit", cacheHit))
	span.End()

	obs.WriteJSON(w, http.StatusOK, map[string]string{"topic": topic, "fact": list[rand.IntN(len(list))]})
}
