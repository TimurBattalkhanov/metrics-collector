package agent

import (
	"compress/gzip"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	models "github.com/TimurBattalkhanov/metrics-collector/internal/model"
)

func TestCollect(t *testing.T) {
	gauges := collect()

	for _, name := range []string{"Alloc", "HeapInuse", "Sys", "RandomValue"} {
		if _, ok := gauges[name]; !ok {
			t.Errorf("metric %s is not collected", name)
		}
	}
}

func TestCollectSystem(t *testing.T) {
	gauges, err := collectSystemMetrics()
	if err != nil {
		t.Fatalf("CollectSystemMetrics: %v", err)
	}

	if gauges["TotalMemory"] <= 0 {
		t.Errorf("TotalMemory must be greater than 0, got %v", gauges["TotalMemory"])
	}
	if _, ok := gauges["FreeMemory"]; !ok {
		t.Errorf("metric FreeMemory is not collected")
	}

	cpus := 0
	for name := range gauges {
		if strings.HasPrefix(name, "CPUutilization") {
			cpus++
		}
	}
	if cpus == 0 {
		t.Fatalf("no CPUutilization metrics collected")
	}

	for i := 1; i <= cpus; i++ {
		name := "CPUutilization" + strconv.Itoa(i)
		if _, ok := gauges[name]; !ok {
			t.Errorf("metric %s is not collected", name)
		}
	}
	if _, ok := gauges["CPUutilization0"]; ok {
		t.Errorf("CPUutilization numbering must start from 1")
	}
}

func TestSendBatch(t *testing.T) {
	var expected = "/updates"
	var path []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = append(path, r.URL.Path)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	agent := NewAgent(NewClient("", testRetryDelays()), srv.URL)

	if err := agent.SendBatch(context.Background(), buildBatch(map[string]float64{"Alloc": 12.5}, 3)); err != nil {
		t.Fatalf("SendBatch: %v", err)
	}
	if len(path) != 1 {
		t.Fatalf("expected 1 paths, got %d", len(path))
	}
	if path[0] != expected {
		t.Fatalf("expected %s, got %s", expected, path[0])
	}
}

func TestSendBatchGzip(t *testing.T) {
	var received [][]models.Metrics

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Encoding") != "gzip" {
			t.Errorf("Content-Encoding: expected %q but actual is %q", "gzip", r.Header.Get("Content-Encoding"))
		}

		gzr, err := gzip.NewReader(r.Body)
		if err != nil {
			t.Errorf("body is not gzip: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		defer gzr.Close()

		var batch []models.Metrics
		if err := json.NewDecoder(gzr).Decode(&batch); err != nil {
			t.Errorf("decode body: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		received = append(received, batch)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	agent := NewAgent(NewClient("", testRetryDelays()), srv.URL)

	if err := agent.SendBatch(context.Background(), buildBatch(map[string]float64{"Alloc": 12.5}, 3)); err != nil {
		t.Fatalf("SendBatch: %v", err)
	}
	if err := agent.SendBatch(context.Background(), buildBatch(map[string]float64{"Alloc": 13.5}, 4)); err != nil {
		t.Fatalf("SendBatch: %v", err)
	}

	if len(received) != 2 {
		t.Fatalf("requests: expected %d but actual is %d", 2, len(received))
	}

	expected := []struct {
		alloc     float64
		pollCount int64
	}{
		{alloc: 12.5, pollCount: 3},
		{alloc: 13.5, pollCount: 4},
	}

	for i, batch := range received {
		byID := make(map[string]models.Metrics, len(batch))
		for _, m := range batch {
			byID[m.ID] = m
		}

		alloc, ok := byID["Alloc"]
		if !ok || alloc.MType != models.Gauge || alloc.Value == nil || *alloc.Value != expected[i].alloc {
			t.Errorf("batch %d: Alloc expected %v but actual is %+v", i, expected[i].alloc, alloc)
		}

		pc, ok := byID["PollCount"]
		if !ok || pc.MType != models.Counter || pc.Delta == nil || *pc.Delta != expected[i].pollCount {
			t.Errorf("batch %d: PollCount expected %d but actual is %+v", i, expected[i].pollCount, pc)
		}
	}
}

func TestSendBatchHashed(t *testing.T) {
	var srcHash string
	var expectedHash string
	key := "secret key"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		srcHash = r.Header.Get("HashSHA256")
		if srcHash == "" {
			t.Errorf("HashSHA256 must not be empty")
		}

		if r.Header.Get("Content-Encoding") != "gzip" {
			t.Errorf("Content-Encoding: expected %q but actual is %q", "gzip", r.Header.Get("Content-Encoding"))
		}

		gzr, err := gzip.NewReader(r.Body)
		if err != nil {
			t.Errorf("body is not gzip: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		defer gzr.Close()

		body, err := io.ReadAll(gzr)
		if err != nil {
			t.Errorf("Body is not readable: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		h := hmac.New(sha256.New, []byte(key))
		h.Write(body)
		expectedHash = base64.StdEncoding.EncodeToString(h.Sum(nil))

		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	agent := NewAgent(NewClient(key, testRetryDelays()), srv.URL)

	if err := agent.SendBatch(context.Background(), buildBatch(map[string]float64{"Alloc": 12.5}, 3)); err != nil {
		t.Fatalf("SendBatch: %v", err)
	}

	if expectedHash == "" || srcHash == "" {
		t.Errorf("HashSHA256 must not be empty")
	}
	if expectedHash != srcHash {
		t.Fatalf("expected %s, got %s", expectedHash, srcHash)
	}
}

func TestSendBatchNotHashed(t *testing.T) {
	var expected = "/updates"
	var path []string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = append(path, r.URL.Path)

		srcHash := r.Header.Get("HashSHA256")
		if srcHash != "" {
			t.Errorf("HashSHA256 must be empty when secret key is not provided")
		}

		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	agent := NewAgent(NewClient("", testRetryDelays()), srv.URL)
	if err := agent.SendBatch(context.Background(), buildBatch(map[string]float64{"Alloc": 12.5}, 3)); err != nil {
		t.Fatalf("SendBatch: %v", err)
	}

	if len(path) != 1 {
		t.Fatalf("expected 1 paths, got %d", len(path))
	}
	if path[0] != expected {
		t.Fatalf("expected %s, got %s", expected, path[0])
	}
}

func TestRunWorkerRateLimit(t *testing.T) {
	const (
		rateLimit = 2
		jobsCount = 10
	)

	var (
		mu       sync.Mutex
		inFlight int
		maxSeen  int
		total    int
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		inFlight++
		total++
		if inFlight > maxSeen {
			maxSeen = inFlight
		}
		mu.Unlock()

		time.Sleep(10 * time.Millisecond)

		mu.Lock()
		inFlight--
		mu.Unlock()

		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	agent := NewAgent(NewClient("", testRetryDelays()), srv.URL)
	jobs := make(chan []models.Metrics)

	var wg sync.WaitGroup
	for range rateLimit {
		wg.Go(func() {
			agent.RunWorker(context.Background(), jobs)
		})
	}

	for i := range jobsCount {
		jobs <- buildBatch(map[string]float64{"Alloc": float64(i)}, 1)
	}
	close(jobs)
	wg.Wait()

	if total != jobsCount {
		t.Errorf("expected %d requests, got %d", jobsCount, total)
	}
	if maxSeen > rateLimit {
		t.Errorf("expected at most %d concurrent requests, got %d", rateLimit, maxSeen)
	}
	if maxSeen < rateLimit {
		t.Errorf("expected workers to run in parallel (%d), got %d", rateLimit, maxSeen)
	}
}

func testRetryDelays() []time.Duration {
	return []time.Duration{time.Millisecond, time.Millisecond, time.Millisecond}
}
