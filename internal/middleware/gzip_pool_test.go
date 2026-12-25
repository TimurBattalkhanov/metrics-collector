package middleware

import (
	"bytes"
	"compress/gzip"
	"io"
	"runtime"
	"sync/atomic"
	"testing"
	"time"
)

// waitCollected запускает сборку мусора, пока не сработает финализатор объекта.
func waitCollected(collected *atomic.Bool) bool {
	for i := 0; i < 50 && !collected.Load(); i++ {
		runtime.GC()
		time.Sleep(5 * time.Millisecond)
	}
	return collected.Load()
}

type trackedBody struct{ io.Reader }

type trackedWriter struct{ io.Writer }

func TestReleaseReader_DoesNotRetainBody(t *testing.T) {
	var collected atomic.Bool
	reader := new(gzip.Reader)

	func() {
		body := &trackedBody{Reader: bytes.NewReader(gzipBytes(t, "hello"))}
		runtime.SetFinalizer(body, func(*trackedBody) { collected.Store(true) })
		if err := reader.Reset(body); err != nil {
			t.Fatal(err)
		}
		if _, err := io.ReadAll(reader); err != nil {
			t.Fatal(err)
		}
	}()

	releaseReader(reader)

	if !waitCollected(&collected) {
		t.Error("gzip reader still retains request body after release")
	}
	runtime.KeepAlive(reader)
}

func TestReleaseWriter_DoesNotRetainResponseWriter(t *testing.T) {
	var collected atomic.Bool
	writer := gzip.NewWriter(io.Discard)

	func() {
		w := &trackedWriter{Writer: io.Discard}
		runtime.SetFinalizer(w, func(*trackedWriter) { collected.Store(true) })
		writer.Reset(w)
		if _, err := writer.Write([]byte("hello")); err != nil {
			t.Fatal(err)
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
	}()

	releaseWriter(writer)

	if !waitCollected(&collected) {
		t.Error("gzip writer still retains response writer after release")
	}
	runtime.KeepAlive(writer)
}
