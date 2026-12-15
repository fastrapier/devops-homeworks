package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCheckup(t *testing.T) {
	facts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("topic") != "health" {
			t.Errorf("vet-clinic must ask for a health tip, got %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"fact":"drink water"}`))
	}))
	defer facts.Close()

	tests := []struct {
		name     string
		factsURL string
		failRate float64
		query    string
		wantCode int
		want     checkup
	}{
		{"kitten", facts.URL, 0, "age=0", 200, checkup{Status: "healthy", NextVisitDays: 30, Tip: "drink water"}},
		{"senior", facts.URL, 0, "age=12", 200, checkup{Status: "senior, needs extra care", NextVisitDays: 180, Tip: "drink water"}},
		{"facts not configured", "", 0, "age=3", 200, checkup{Status: "healthy", NextVisitDays: 365}},
		{"busy", facts.URL, 1, "age=3", 503, checkup{}},
		{"bad age", facts.URL, 0, "age=-1", 400, checkup{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := clinic{factsURL: tt.factsURL, failRate: tt.failRate, client: http.DefaultClient}
			rec := httptest.NewRecorder()
			c.checkup(rec, httptest.NewRequest("GET", "/checkup?"+tt.query, nil))
			if rec.Code != tt.wantCode {
				t.Fatalf("got %d %s", rec.Code, rec.Body)
			}
			if tt.wantCode != 200 {
				return
			}
			var got checkup
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if got.Status != tt.want.Status || got.NextVisitDays != tt.want.NextVisitDays || got.Tip != tt.want.Tip {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}
