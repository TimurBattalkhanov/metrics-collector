package middleware

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/TimurBattalkhanov/metrics-collector/internal/sign"
)

const benchBody = `[{"id":"Alloc","type":"gauge","value":1234567.5},{"id":"HeapInuse","type":"gauge","value":7654321},{"id":"RandomValue","type":"gauge","value":0.42},{"id":"PollCount","type":"counter","delta":5}]`

var benchHandler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	io.Copy(io.Discard, r.Body)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	io.WriteString(w, benchBody)
})

func BenchmarkGzipMiddleware(b *testing.B) {
	var buf bytes.Buffer
	gzw := gzip.NewWriter(&buf)
	gzw.Write([]byte(benchBody))
	gzw.Close()
	body := buf.Bytes()

	h := GzipMiddleware(benchHandler)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		req := httptest.NewRequest(http.MethodPost, "/updates", bytes.NewReader(body))
		req.Header.Set("Content-Encoding", "gzip")
		req.Header.Set("Accept-Encoding", "gzip")
		h.ServeHTTP(httptest.NewRecorder(), req)
	}
}

func BenchmarkHashMiddleware(b *testing.B) {
	key := "secret key"
	body := []byte(benchBody)
	hash := sign.CalcHash(key, body)

	h := HashMiddleware(key)(benchHandler)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		req := httptest.NewRequest(http.MethodPost, "/updates", bytes.NewReader(body))
		req.Header.Set("HashSHA256", hash)
		h.ServeHTTP(httptest.NewRecorder(), req)
	}
}
