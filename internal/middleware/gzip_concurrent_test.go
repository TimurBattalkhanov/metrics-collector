package middleware

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// TestGzipMiddlewareConcurrent проверяет, что переиспользование gzip-объектов из пулов
// не смешивает данные параллельных запросов. Запускать с -race.
func TestGzipMiddlewareConcurrent(t *testing.T) {
	const (
		workers  = 32
		requests = 50
	)

	// Обработчик возвращает тело запроса обратно в JSON-ответе, который middleware сожмёт.
	echo := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(body)
	})
	h := GzipMiddleware(echo)

	var wg sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < requests; i++ {
				// Каждый десятый запрос — битый gzip, чтобы задеть и ветку ошибки.
				if i%10 == 9 {
					req := httptest.NewRequest(http.MethodPost, "/update", bytes.NewReader([]byte("not gzip")))
					req.Header.Set("Content-Encoding", "gzip")
					req.Header.Set("Accept-Encoding", "gzip")
					rec := httptest.NewRecorder()

					h.ServeHTTP(rec, req)

					if rec.Code != http.StatusBadRequest {
						t.Errorf("broken gzip: got status %d, expected %d", rec.Code, http.StatusBadRequest)
					}
					continue
				}

				want := fmt.Sprintf(`{"id":"metric-%d-%d","type":"counter","delta":%d}`, worker, i, i)

				req := httptest.NewRequest(http.MethodPost, "/update", bytes.NewReader(gzipBytes(t, want)))
				req.Header.Set("Content-Encoding", "gzip")
				req.Header.Set("Accept-Encoding", "gzip")
				rec := httptest.NewRecorder()

				h.ServeHTTP(rec, req)

				if rec.Code != http.StatusOK {
					t.Errorf("got status %d, expected %d", rec.Code, http.StatusOK)
					continue
				}
				if rec.Header().Get("Content-Encoding") != "gzip" {
					t.Errorf("response is not gzip-encoded")
					continue
				}
				zr, err := gzip.NewReader(rec.Body)
				if err != nil {
					t.Errorf("open gzip response: %v", err)
					continue
				}
				got, err := io.ReadAll(zr)
				if err != nil {
					t.Errorf("read gzip response: %v", err)
					continue
				}
				if string(got) != want {
					t.Errorf("body: got %q, expected %q", got, want)
				}
			}
		}()
	}
	wg.Wait()
}
