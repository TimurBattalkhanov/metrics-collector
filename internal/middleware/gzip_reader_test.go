package middleware

import (
	"bytes"
	"errors"
	"io"
	"testing"
)

// closeSpy — тело запроса, которое запоминает, закрыли ли его.
type closeSpy struct {
	io.Reader
	closed   int
	closeErr error
}

func (c *closeSpy) Close() error {
	c.closed++
	return c.closeErr
}

func TestNewCompressReader_NotGzipClosesBody(t *testing.T) {
	body := &closeSpy{Reader: bytes.NewReader([]byte("not gzip"))}

	cr, err := newCompressReader(body)
	if err == nil {
		t.Fatal("expected error for non-gzip body")
	}
	if cr != nil {
		t.Error("expected nil reader on error")
	}
	if body.closed != 1 {
		t.Errorf("body closed %d times, want 1", body.closed)
	}
}

func TestNewCompressReader_ValidGzipKeepsBodyOpen(t *testing.T) {
	body := &closeSpy{Reader: bytes.NewReader(gzipBytes(t, "hello"))}

	cr, err := newCompressReader(body)
	if err != nil {
		t.Fatal(err)
	}
	if body.closed != 0 {
		t.Fatalf("body closed %d times before reading, want 0", body.closed)
	}

	got, err := io.ReadAll(cr)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "hello" {
		t.Errorf("got %q, want %q", got, "hello")
	}
}

func TestCompressReader_CloseClosesBody(t *testing.T) {
	body := &closeSpy{Reader: bytes.NewReader(gzipBytes(t, "hello"))}

	cr, err := newCompressReader(body)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = io.ReadAll(cr); err != nil {
		t.Fatal(err)
	}
	if err = cr.Close(); err != nil {
		t.Errorf("unexpected close error: %v", err)
	}
	if body.closed != 1 {
		t.Errorf("body closed %d times, want 1", body.closed)
	}
}

func TestCompressReader_CloseReturnsBodyError(t *testing.T) {
	wantErr := errors.New("body close failed")
	body := &closeSpy{Reader: bytes.NewReader(gzipBytes(t, "hello")), closeErr: wantErr}

	cr, err := newCompressReader(body)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = io.ReadAll(cr); err != nil {
		t.Fatal(err)
	}
	if err = cr.Close(); !errors.Is(err, wantErr) {
		t.Errorf("got close error %v, want %v", err, wantErr)
	}
	if body.closed != 1 {
		t.Errorf("body closed %d times, want 1", body.closed)
	}
}

func TestCompressReader_CloseClosesBodyOnGzipError(t *testing.T) {
	data := gzipBytes(t, "hello, this body will be cut in the middle")
	body := &closeSpy{Reader: bytes.NewReader(data[:len(data)-10])}

	cr, err := newCompressReader(body)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = io.ReadAll(cr); err == nil {
		t.Fatal("expected read error for truncated gzip body")
	}
	if err = cr.Close(); err == nil {
		t.Error("expected close error for truncated gzip body")
	}
	if body.closed != 1 {
		t.Errorf("body closed %d times, want 1", body.closed)
	}
}
