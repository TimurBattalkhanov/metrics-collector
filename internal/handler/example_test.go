package handler

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/TimurBattalkhanov/metrics-collector/internal/audit"
	"github.com/TimurBattalkhanov/metrics-collector/internal/repository"
	"go.uber.org/zap"
)

func ExampleUpdateHandler() {
	store := repository.NewMemStorage()
	router := NewRouter(store, nil, zap.NewNop().Sugar(), &audit.RequestAudit{}, "")

	req := httptest.NewRequest(http.MethodPost, "/update/gauge/Alloc/12.5", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	value, _, _ := store.GetGauge(req.Context(), "Alloc")
	fmt.Println(rec.Code)
	fmt.Println(value)

	// Output:
	// 200
	// 12.5
}

func ExampleGetHandler() {
	store := repository.NewMemStorage()
	store.UpdateGauge(context.Background(), "Alloc", 12.5)
	router := NewRouter(store, nil, zap.NewNop().Sugar(), &audit.RequestAudit{}, "")

	req := httptest.NewRequest(http.MethodGet, "/value/gauge/Alloc", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	fmt.Println(rec.Code)
	fmt.Println(rec.Body.String())

	// Output:
	// 200
	// 12.5
}

func ExampleDefaultHandler() {
	store := repository.NewMemStorage()
	store.UpdateGauge(context.Background(), "Alloc", 12.5)
	router := NewRouter(store, nil, zap.NewNop().Sugar(), &audit.RequestAudit{}, "")

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	fmt.Println(rec.Code)
	fmt.Println(rec.Header().Get("Content-Type"))
	fmt.Println(strings.Contains(rec.Body.String(), "<td>Alloc</td><td>12.5</td>"))

	// Output:
	// 200
	// text/html; charset=utf-8
	// true
}

func ExampleUpdatePostHandler() {
	store := repository.NewMemStorage()
	store.UpdateCounter(context.Background(), "PollCount", 5)
	router := NewRouter(store, nil, zap.NewNop().Sugar(), &audit.RequestAudit{}, "")

	body := strings.NewReader(`{"id":"PollCount","type":"counter","delta":3}`)
	req := httptest.NewRequest(http.MethodPost, "/update", body)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	fmt.Println(rec.Code)
	fmt.Println(strings.TrimSpace(rec.Body.String()))

	// Output:
	// 200
	// {"id":"PollCount","type":"counter","delta":8}
}

func ExampleValuePostHandler() {
	store := repository.NewMemStorage()
	store.UpdateGauge(context.Background(), "Alloc", 12.5)
	router := NewRouter(store, nil, zap.NewNop().Sugar(), &audit.RequestAudit{}, "")

	body := strings.NewReader(`{"id":"Alloc","type":"gauge"}`)
	req := httptest.NewRequest(http.MethodPost, "/value", body)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	fmt.Println(rec.Code)
	fmt.Println(strings.TrimSpace(rec.Body.String()))

	// Output:
	// 200
	// {"id":"Alloc","type":"gauge","value":12.5}
}

func ExampleBatchUpdatePostHandler() {
	store := repository.NewMemStorage()
	router := NewRouter(store, nil, zap.NewNop().Sugar(), &audit.RequestAudit{}, "")

	body := strings.NewReader(`[
		{"id":"Alloc","type":"gauge","value":12.5},
		{"id":"PollCount","type":"counter","delta":3}
	]`)
	req := httptest.NewRequest(http.MethodPost, "/updates", body)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	gauge, _, _ := store.GetGauge(req.Context(), "Alloc")
	counter, _, _ := store.GetCounter(req.Context(), "PollCount")
	fmt.Println(rec.Code)
	fmt.Println(gauge, counter)

	// Output:
	// 200
	// 12.5 3
}

func ExamplePingHandler() {
	store := repository.NewMemStorage()
	router := NewRouter(store, nil, zap.NewNop().Sugar(), &audit.RequestAudit{}, "")

	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	fmt.Println(rec.Code)

	// Output:
	// 200
}
