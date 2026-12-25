package audit

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
)

func readLines(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(string(data), "\n") {
		t.Fatalf("file must end with a newline, got %q", data)
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

func TestFileObserver_WritesEachEventOnNewLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.log")

	observer, err := NewFileObserver(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := observer.Update(context.Background(), Event{Timestamp: 12345678, Metrics: []string{"Alloc", "Frees"}, IPAddress: "192.168.0.42"}); err != nil {
		t.Fatal(err)
	}
	if err := observer.Update(context.Background(), Event{Timestamp: 12345679, Metrics: []string{"PollCount"}, IPAddress: "192.168.0.43"}); err != nil {
		t.Fatal(err)
	}
	if err := observer.Close(); err != nil {
		t.Fatal(err)
	}

	lines := readLines(t, path)
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d: %q", len(lines), lines)
	}
	assert.JSONEq(t, `{"ts":12345678,"metrics":["Alloc","Frees"],"ip_address":"192.168.0.42"}`, lines[0])
	assert.JSONEq(t, `{"ts":12345679,"metrics":["PollCount"],"ip_address":"192.168.0.43"}`, lines[1])
}

func TestFileObserver_AppendsToExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.log")

	for _, ts := range []int64{1, 2} {
		observer, err := NewFileObserver(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := observer.Update(context.Background(), Event{Timestamp: ts, Metrics: []string{"Alloc"}, IPAddress: "10.0.0.1"}); err != nil {
			t.Fatal(err)
		}
		if err := observer.Close(); err != nil {
			t.Fatal(err)
		}
	}

	lines := readLines(t, path)
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d: %q", len(lines), lines)
	}
	assert.JSONEq(t, `{"ts":1,"metrics":["Alloc"],"ip_address":"10.0.0.1"}`, lines[0])
	assert.JSONEq(t, `{"ts":2,"metrics":["Alloc"],"ip_address":"10.0.0.1"}`, lines[1])
}

func TestFileObserver_ConcurrentUpdates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.log")
	const count = 50

	observer, err := NewFileObserver(path)
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	for i := 0; i < count; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := observer.Update(context.Background(), Event{Timestamp: 1, Metrics: []string{"Alloc"}, IPAddress: "10.0.0.1"}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if err := observer.Close(); err != nil {
		t.Fatal(err)
	}

	lines := readLines(t, path)
	if len(lines) != count {
		t.Fatalf("expected %d lines, got %d", count, len(lines))
	}
	for _, line := range lines {
		assert.JSONEq(t, `{"ts":1,"metrics":["Alloc"],"ip_address":"10.0.0.1"}`, line)
	}
}

func TestNewFileObserver_InvalidPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing-dir", "audit.log")

	observer, err := NewFileObserver(path)

	assert.Error(t, err)
	assert.Nil(t, observer)
}

func TestFileObserver_UpdateAfterCloseReturnsError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.log")

	observer, err := NewFileObserver(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := observer.Close(); err != nil {
		t.Fatal(err)
	}

	assert.Error(t, observer.Update(context.Background(), Event{Timestamp: 1, Metrics: []string{"Alloc"}, IPAddress: "10.0.0.1"}))
}
