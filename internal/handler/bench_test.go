package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/TimurBattalkhanov/metrics-collector/internal/audit"
	models "github.com/TimurBattalkhanov/metrics-collector/internal/model"
	"github.com/TimurBattalkhanov/metrics-collector/internal/repository"
	"go.uber.org/zap"
)

func newBenchRouter() http.Handler {
	return NewRouter(repository.NewMemStorage(), nil, zap.NewNop().Sugar(), &audit.RequestAudit{}, "")
}

func benchBatch(b *testing.B, n int) string {
	metrics := make([]models.Metrics, 0, n+1)
	for i := range n {
		v := float64(i) * 1.5
		metrics = append(metrics, models.Metrics{ID: "Metric" + strconv.Itoa(i), MType: models.Gauge, Value: &v})
	}
	delta := int64(5)
	metrics = append(metrics, models.Metrics{ID: "PollCount", MType: models.Counter, Delta: &delta})

	data, err := json.Marshal(metrics)
	if err != nil {
		b.Fatal(err)
	}
	return string(data)
}

func BenchmarkUpdatePostHandler(b *testing.B) {
	router := newBenchRouter()
	body := `{"id":"Alloc","type":"gauge","value":1234567.5}`

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		req := httptest.NewRequest(http.MethodPost, "/update", strings.NewReader(body))
		router.ServeHTTP(httptest.NewRecorder(), req)
	}
}

func BenchmarkBatchUpdatePostHandler(b *testing.B) {
	router := newBenchRouter()
	body := benchBatch(b, 40)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		req := httptest.NewRequest(http.MethodPost, "/updates", strings.NewReader(body))
		router.ServeHTTP(httptest.NewRecorder(), req)
	}
}

func BenchmarkValuePostHandler(b *testing.B) {
	router := newBenchRouter()
	update := httptest.NewRequest(http.MethodPost, "/update", strings.NewReader(`{"id":"Alloc","type":"gauge","value":1234567.5}`))
	router.ServeHTTP(httptest.NewRecorder(), update)
	body := `{"id":"Alloc","type":"gauge"}`

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		req := httptest.NewRequest(http.MethodPost, "/value", strings.NewReader(body))
		router.ServeHTTP(httptest.NewRecorder(), req)
	}
}
