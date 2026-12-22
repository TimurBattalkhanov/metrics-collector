// Package audit реализует аудит запросов: события отправляются в файл и по HTTP.
package audit

import (
	"go.uber.org/zap"
)

// RequestObserver описывает получателя событий аудита.
type RequestObserver interface {
	// Update обрабатывает одно событие.
	Update(Event) error
}

// RequestAudit рассылает события аудита зарегистрированным получателям.
type RequestAudit struct {
	observers []RequestObserver
}

// Event описывает событие аудита: время запроса, имена метрик и IP-адрес клиента.
type Event struct {
	Timestamp int64    `json:"ts"`
	Metrics   []string `json:"metrics"`
	IPAddress string   `json:"ip_address"`
}

// Register добавляет получателя событий.
func (ra *RequestAudit) Register(o RequestObserver) {
	ra.observers = append(ra.observers, o)
}

// Notify передаёт событие всем получателям; ошибки пишутся в лог.
func (ra *RequestAudit) Notify(event Event) {
	for _, observer := range ra.observers {
		err := observer.Update(event)
		if err != nil {
			zap.S().Errorw("failed to send audit event", "error", err)
		}
	}
}
