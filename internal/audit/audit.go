package audit

import (
	"go.uber.org/zap"
)

type RequestObserver interface {
	Update(Event) error
}

type RequestAudit struct {
	observers []RequestObserver
}

type Event struct {
	Timestamp int64    `json:"ts"`
	Metrics   []string `json:"metrics"`
	IPAddress string   `json:"ip_address"`
}

func (ra *RequestAudit) Register(o RequestObserver) {
	ra.observers = append(ra.observers, o)
}

func (ra *RequestAudit) Notify(event Event) {
	for _, observer := range ra.observers {
		err := observer.Update(event)
		if err != nil {
			zap.S().Errorw("failed to send audit event", "error", err)
		}
	}
}
