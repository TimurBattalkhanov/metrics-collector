// Package audit реализует аудит запросов: события отправляются в файл и по HTTP.
package audit

import (
	"context"
	"sync"

	"go.uber.org/zap"
)

const (
	// queueSize — размер очереди событий каждого получателя.
	queueSize = 1024
	// workersPerObserver — сколько горутин доставляет события одному получателю.
	workersPerObserver = 4
)

// RequestObserver описывает получателя событий аудита.
type RequestObserver interface {
	// Update обрабатывает одно событие. Отмена ctx должна прерывать обработку.
	// Метод вызывается из нескольких горутин одновременно.
	Update(ctx context.Context, event Event) error
}

// RequestAudit рассылает события аудита зарегистрированным получателям.
//
// Доставка асинхронная: Notify кладёт событие в очередь получателя и сразу возвращается,
// а отправляют события фоновые горутины. У каждого получателя своя очередь и свои горутины,
// поэтому медленный получатель не задерживает ни обработчик запроса, ни остальных получателей.
//
// Нулевое значение готово к работе. Удаление получателей не поддерживается.
// Перед завершением программы нужно вызвать Shutdown.
type RequestAudit struct {
	mu     sync.RWMutex
	queues []chan Event
	closed bool

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// Event описывает событие аудита: время запроса, имена метрик и IP-адрес клиента.
type Event struct {
	Timestamp int64    `json:"ts"`
	Metrics   []string `json:"metrics"`
	IPAddress string   `json:"ip_address"`
}

// Register добавляет получателя событий и запускает для него горутины доставки.
// После Shutdown ничего не делает.
func (ra *RequestAudit) Register(o RequestObserver) {
	ra.mu.Lock()
	defer ra.mu.Unlock()

	if ra.closed {
		return
	}
	if ra.cancel == nil {
		ra.ctx, ra.cancel = context.WithCancel(context.Background())
	}

	queue := make(chan Event, queueSize)
	ra.queues = append(ra.queues, queue)
	for i := 0; i < workersPerObserver; i++ {
		ra.wg.Add(1)
		go ra.deliver(ra.ctx, o, queue)
	}
}

// deliver передаёт получателю события из очереди, пока очередь не закроют.
func (ra *RequestAudit) deliver(ctx context.Context, o RequestObserver, queue <-chan Event) {
	defer ra.wg.Done()
	for event := range queue {
		if err := o.Update(ctx, event); err != nil {
			zap.S().Errorw("failed to send audit event", "error", err)
		}
	}
}

// Notify ставит событие в очередь каждого получателя и не ждёт доставки.
// Если очередь получателя заполнена, событие для него отбрасывается с записью в лог.
func (ra *RequestAudit) Notify(event Event) {
	ra.mu.RLock()
	defer ra.mu.RUnlock()

	if ra.closed {
		return
	}
	for _, queue := range ra.queues {
		select {
		case queue <- event:
		default:
			zap.S().Warnw("audit queue is full, event dropped")
		}
	}
}

// Shutdown прекращает приём событий и ждёт, пока доставятся уже принятые.
// Если ctx истекает раньше, текущие отправки прерываются, а Shutdown возвращает ошибку ctx.
func (ra *RequestAudit) Shutdown(ctx context.Context) error {
	ra.mu.Lock()
	if ra.closed {
		ra.mu.Unlock()
		return nil
	}
	ra.closed = true
	for _, queue := range ra.queues {
		close(queue)
	}
	cancel := ra.cancel
	ra.mu.Unlock()

	if cancel == nil {
		return nil
	}
	defer cancel()

	done := make(chan struct{})
	go func() {
		ra.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		cancel()
		<-done
		return ctx.Err()
	}
}
