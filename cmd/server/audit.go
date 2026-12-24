package main

import (
	"context"
	"errors"

	"github.com/TimurBattalkhanov/metrics-collector/internal/audit"
)

// newAudit создаёт аудит запросов по настройкам. Возвращённую функцию нужно вызвать при завершении:
// она дожидается доставки принятых событий и закрывает файл аудита.
func newAudit(cfg ServerConfig) (*audit.RequestAudit, func(context.Context) error, error) {
	// Сначала создаём всех получателей и только потом регистрируем:
	// регистрация запускает горутины, а при ошибке их не должно остаться.
	var observers []audit.RequestObserver
	closeFile := func() error {
		return nil
	}

	if cfg.AuditURL != "" {
		httpObserver, err := audit.NewHTTPObserver(cfg.AuditURL)
		if err != nil {
			return nil, nil, err
		}
		observers = append(observers, httpObserver)
	}
	if cfg.AuditFile != "" {
		fileObserver, err := audit.NewFileObserver(cfg.AuditFile)
		if err != nil {
			return nil, nil, err
		}
		closeFile = fileObserver.Close
		observers = append(observers, fileObserver)
	}

	auditor := &audit.RequestAudit{}
	for _, observer := range observers {
		auditor.Register(observer)
	}

	closeAudit := func(ctx context.Context) error {
		return errors.Join(auditor.Shutdown(ctx), closeFile())
	}
	return auditor, closeAudit, nil
}
