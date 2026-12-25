package audit

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testWorkers — число горутин доставки в тестах, где порядок событий не важен.
const testWorkers = 4

// fakeObserver запоминает полученные события.
type fakeObserver struct {
	mu     sync.Mutex
	events []Event
	err    error
}

func (f *fakeObserver) Update(_ context.Context, event Event) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, event)
	return f.err
}

func (f *fakeObserver) received() []Event {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Event(nil), f.events...)
}

// blockingObserver держит каждое событие, пока не закроют release или не отменят контекст.
type blockingObserver struct {
	fakeObserver
	release chan struct{}
}

func (b *blockingObserver) Update(ctx context.Context, event Event) error {
	select {
	case <-b.release:
	case <-ctx.Done():
		return ctx.Err()
	}
	return b.fakeObserver.Update(ctx, event)
}

// shutdown дожидается доставки всех принятых событий.
func shutdown(t *testing.T, auditor *RequestAudit) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	require.NoError(t, auditor.Shutdown(ctx))
}

func TestRequestAudit_NotifyAllObservers(t *testing.T) {
	first := &fakeObserver{}
	second := &fakeObserver{}
	event := Event{Timestamp: 12345678, Metrics: []string{"Alloc", "Frees"}, IPAddress: "192.168.0.42"}

	auditor := &RequestAudit{}
	auditor.Register(first, testWorkers)
	auditor.Register(second, testWorkers)
	auditor.Notify(event)
	shutdown(t, auditor)

	assert.Equal(t, []Event{event}, first.received())
	assert.Equal(t, []Event{event}, second.received())
}

func TestRequestAudit_ObserverErrorDoesNotStopOthers(t *testing.T) {
	failing := &fakeObserver{err: errors.New("receiver is down")}
	healthy := &fakeObserver{}
	event := Event{Timestamp: 1, Metrics: []string{"PollCount"}, IPAddress: "10.0.0.1"}

	auditor := &RequestAudit{}
	auditor.Register(failing, testWorkers)
	auditor.Register(healthy, testWorkers)
	auditor.Notify(event)
	shutdown(t, auditor)

	assert.Equal(t, []Event{event}, failing.received())
	assert.Equal(t, []Event{event}, healthy.received())
}

func TestRequestAudit_NotifyWithoutObservers(t *testing.T) {
	auditor := &RequestAudit{}

	assert.NotPanics(t, func() {
		auditor.Notify(Event{Timestamp: 1, Metrics: []string{"Alloc"}, IPAddress: "10.0.0.1"})
	})
	shutdown(t, auditor)
}

func TestRequestAudit_EveryNotifyIsDelivered(t *testing.T) {
	observer := &fakeObserver{}
	first := Event{Timestamp: 1, Metrics: []string{"Alloc"}, IPAddress: "10.0.0.1"}
	second := Event{Timestamp: 2, Metrics: []string{"Frees"}, IPAddress: "10.0.0.2"}

	auditor := &RequestAudit{}
	auditor.Register(observer, testWorkers)
	auditor.Notify(first)
	auditor.Notify(second)
	shutdown(t, auditor)

	// Доставляют несколько горутин, поэтому порядок событий не гарантируется.
	assert.ElementsMatch(t, []Event{first, second}, observer.received())
}

func TestRequestAudit_SlowObserverDoesNotBlock(t *testing.T) {
	slow := &blockingObserver{release: make(chan struct{})}
	healthy := &fakeObserver{}
	event := Event{Timestamp: 1, Metrics: []string{"Alloc"}, IPAddress: "10.0.0.1"}

	auditor := &RequestAudit{}
	auditor.Register(slow, testWorkers)
	auditor.Register(healthy, testWorkers)

	// Notify не должен ждать зависшего получателя.
	notified := make(chan struct{})
	go func() {
		auditor.Notify(event)
		close(notified)
	}()
	select {
	case <-notified:
	case <-time.After(time.Second):
		t.Fatal("Notify is blocked by a slow observer")
	}

	// Остальные получатели получают событие, пока медленный ещё занят.
	assert.Eventually(t, func() bool { return len(healthy.received()) == 1 }, time.Second, 5*time.Millisecond)
	assert.Empty(t, slow.received())

	close(slow.release)
	shutdown(t, auditor)
	assert.Equal(t, []Event{event}, slow.received())
}

func TestRequestAudit_SingleWorkerKeepsOrder(t *testing.T) {
	const total = 500
	observer := &fakeObserver{}

	auditor := &RequestAudit{}
	auditor.Register(observer, 1)

	want := make([]Event, 0, total)
	for i := 0; i < total; i++ {
		event := Event{Timestamp: int64(i)}
		want = append(want, event)
		auditor.Notify(event)
	}
	shutdown(t, auditor)

	assert.Equal(t, want, observer.received())
}

func TestRequestAudit_FullQueueDropsEvents(t *testing.T) {
	slow := &blockingObserver{release: make(chan struct{})}
	const total = queueSize + testWorkers + 100

	auditor := &RequestAudit{}
	auditor.Register(slow, testWorkers)

	notified := make(chan struct{})
	go func() {
		for i := 0; i < total; i++ {
			auditor.Notify(Event{Timestamp: int64(i)})
		}
		close(notified)
	}()
	select {
	case <-notified:
	case <-time.After(5 * time.Second):
		t.Fatal("Notify is blocked by a full queue")
	}

	close(slow.release)
	shutdown(t, auditor)

	// В очередь помещается queueSize событий, ещё по одному могут держать горутины доставки.
	got := len(slow.received())
	assert.GreaterOrEqual(t, got, queueSize)
	assert.LessOrEqual(t, got, queueSize+testWorkers)
}

func TestRequestAudit_ShutdownTimeoutCancelsDelivery(t *testing.T) {
	stuck := &blockingObserver{release: make(chan struct{})}

	auditor := &RequestAudit{}
	auditor.Register(stuck, testWorkers)
	auditor.Notify(Event{Timestamp: 1})

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	// Получатель не отвечает: Shutdown должен отменить доставку и вернуться, а не зависнуть.
	assert.ErrorIs(t, auditor.Shutdown(ctx), context.DeadlineExceeded)
	assert.Empty(t, stuck.received())
}

func TestRequestAudit_UseAfterShutdown(t *testing.T) {
	observer := &fakeObserver{}

	auditor := &RequestAudit{}
	auditor.Register(observer, testWorkers)
	shutdown(t, auditor)

	assert.NotPanics(t, func() {
		auditor.Notify(Event{Timestamp: 1})
		auditor.Register(&fakeObserver{}, testWorkers)
	})
	shutdown(t, auditor)
	assert.Empty(t, observer.received())
}

func TestRequestAudit_ConcurrentRegisterAndNotify(t *testing.T) {
	auditor := &RequestAudit{}

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			auditor.Register(&fakeObserver{}, testWorkers)
		}()
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				auditor.Notify(Event{Timestamp: int64(j)})
			}
		}()
	}
	wg.Wait()
	shutdown(t, auditor)
}
