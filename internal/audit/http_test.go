package audit

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHTTPObserver_SendsEventByPost(t *testing.T) {
	var gotMethod, gotPath, gotContentType string
	var gotBody []byte

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotContentType = r.Header.Get("Content-Type")
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	observer, err := NewHTTPObserver(srv.URL + "/audit")
	require.NoError(t, err)
	observer.backoff = time.Millisecond

	err = observer.Update(context.Background(), Event{Timestamp: 12345678, Metrics: []string{"Alloc", "Frees"}, IPAddress: "192.168.0.42"})
	if err != nil {
		t.Fatal(err)
	}

	assert.Equal(t, http.MethodPost, gotMethod)
	assert.Equal(t, "/audit", gotPath)
	assert.Equal(t, "application/json", gotContentType)
	assert.JSONEq(t, `{"ts":12345678,"metrics":["Alloc","Frees"],"ip_address":"192.168.0.42"}`, string(gotBody))
}

func TestHTTPObserver_ResponseStatus(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		wantErr bool
	}{
		{"200 OK", http.StatusOK, false},
		{"201 Created", http.StatusCreated, false},
		{"204 No Content", http.StatusNoContent, false},
		{"400 Bad Request", http.StatusBadRequest, true},
		{"404 Not Found", http.StatusNotFound, true},
		{"500 Internal Server Error", http.StatusInternalServerError, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.status)
			}))
			defer srv.Close()

			observer, err := NewHTTPObserver(srv.URL)
			require.NoError(t, err)
			observer.backoff = time.Millisecond

			err = observer.Update(context.Background(), Event{Timestamp: 1, Metrics: []string{"Alloc"}, IPAddress: "10.0.0.1"})

			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestHTTPObserver_UnavailableServer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close()

	observer, err := NewHTTPObserver(url)
	require.NoError(t, err)
	observer.backoff = time.Millisecond

	assert.Error(t, observer.Update(context.Background(), Event{Timestamp: 1, Metrics: []string{"Alloc"}, IPAddress: "10.0.0.1"}))
}

func TestNewHTTPObserver(t *testing.T) {
	tests := []struct {
		name    string
		url     string
		wantErr bool
	}{
		{name: "http with path", url: "http://localhost:8080/audit", wantErr: false},
		{name: "https", url: "https://example.com", wantErr: false},
		{name: "no scheme", url: "localhost:8080", wantErr: true},
		{name: "unsupported scheme", url: "ftp://example.com", wantErr: true},
		{name: "empty host", url: "http://", wantErr: true},
		{name: "unparsable", url: "http://exa mple.com", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			observer, err := NewHTTPObserver(tt.url)

			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, observer)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, observer)
			}
		})
	}
}

func TestHTTPObserver_ReusesConnection(t *testing.T) {
	var newConns atomic.Int32

	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"status":"ok"}`))
	}))
	srv.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			newConns.Add(1)
		}
	}
	srv.Start()
	defer srv.Close()

	observer, err := NewHTTPObserver(srv.URL)
	require.NoError(t, err)
	observer.backoff = time.Millisecond

	for range 10 {
		require.NoError(t, observer.Update(context.Background(), Event{Timestamp: 1, Metrics: []string{"Alloc"}, IPAddress: "10.0.0.1"}))
	}

	assert.Equal(t, int32(1), newConns.Load())
}

func TestHTTPObserver_Retry(t *testing.T) {
	tests := []struct {
		name         string
		statuses     []int // ответы сервера по порядку; последний повторяется
		wantErr      bool
		wantRequests int32
	}{
		{name: "success from first attempt", statuses: []int{http.StatusOK}, wantErr: false, wantRequests: 1},
		{name: "5xx then success", statuses: []int{http.StatusServiceUnavailable, http.StatusBadGateway, http.StatusOK}, wantErr: false, wantRequests: 3},
		{name: "5xx until attempts run out", statuses: []int{http.StatusInternalServerError}, wantErr: true, wantRequests: maxAttempts},
		{name: "4xx is not retried", statuses: []int{http.StatusBadRequest}, wantErr: true, wantRequests: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var requests atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				n := int(requests.Add(1))
				if n > len(tt.statuses) {
					n = len(tt.statuses)
				}
				w.WriteHeader(tt.statuses[n-1])
			}))
			defer srv.Close()

			observer, err := NewHTTPObserver(srv.URL)
			require.NoError(t, err)
			observer.backoff = time.Millisecond

			err = observer.Update(context.Background(), Event{Timestamp: 1, Metrics: []string{"Alloc"}, IPAddress: "10.0.0.1"})

			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
			assert.Equal(t, tt.wantRequests, requests.Load())
		})
	}
}

func TestHTTPObserver_RetryResendsBody(t *testing.T) {
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(body))
		if len(bodies) == 1 {
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer srv.Close()

	observer, err := NewHTTPObserver(srv.URL)
	require.NoError(t, err)
	observer.backoff = time.Millisecond

	require.NoError(t, observer.Update(context.Background(), Event{Timestamp: 1, Metrics: []string{"Alloc"}, IPAddress: "10.0.0.1"}))

	require.Len(t, bodies, 2)
	assert.JSONEq(t, `{"ts":1,"metrics":["Alloc"],"ip_address":"10.0.0.1"}`, bodies[1])
}

func TestHTTPObserver_ContextCancelsRequest(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-release
	}))
	defer srv.Close()
	defer close(release)

	observer, err := NewHTTPObserver(srv.URL)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		<-started
		cancel()
	}()

	begin := time.Now()
	err = observer.Update(ctx, Event{Timestamp: 1})

	assert.ErrorIs(t, err, context.Canceled)
	assert.Less(t, time.Since(begin), 2*time.Second, "Update must not wait for client timeout or retries")
}

func TestHTTPObserver_ContextCancelsBackoff(t *testing.T) {
	var requests atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
		cancel()
	}))
	defer srv.Close()

	observer, err := NewHTTPObserver(srv.URL)
	require.NoError(t, err)
	observer.backoff = time.Hour

	begin := time.Now()
	err = observer.Update(ctx, Event{Timestamp: 1})

	assert.Error(t, err)
	assert.Less(t, time.Since(begin), 2*time.Second, "Update must not sleep the whole backoff")
	assert.Equal(t, int32(1), requests.Load())
}
