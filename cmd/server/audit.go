package main

import (
	"context"
	"errors"

	"github.com/TimurBattalkhanov/metrics-collector/internal/audit"
)

const (
	// httpAuditWorkers — число горутин доставки для HTTP-приёмника: с одной горутиной
	// события уходят в порядке поступления. При медленном приёмнике значение можно увеличить.
	httpAuditWorkers = 1
	// fileAuditWorkers — для файла одна горутина: запись всё равно идёт под мьютексом,
	// а строки остаются в порядке поступления событий.
	fileAuditWorkers = 1
)

// newAudit создаёт аудит запросов по настройкам. Возвращённую функцию нужно вызвать при завершении:
// она дожидается доставки принятых событий и закрывает файл аудита.
func newAudit(cfg ServerConfig) (*audit.RequestAudit, func(context.Context) error, error) {
	// Сначала создаём всех получателей и только потом регистрируем:
	// регистрация запускает горутины, а при ошибке их не должно остаться.
	var httpObserver *audit.HTTPObserver
	var fileObserver *audit.FileObserver
	closeFile := func() error {
		return nil
	}

	if cfg.AuditURL != "" {
		var err error
		httpObserver, err = audit.NewHTTPObserver(cfg.AuditURL)
		if err != nil {
			return nil, nil, err
		}
	}
	if cfg.AuditFile != "" {
		var err error
		fileObserver, err = audit.NewFileObserver(cfg.AuditFile)
		if err != nil {
			return nil, nil, err
		}
		closeFile = fileObserver.Close
	}

	auditor := &audit.RequestAudit{}
	if httpObserver != nil {
		auditor.Register(httpObserver, httpAuditWorkers)
	}
	if fileObserver != nil {
		auditor.Register(fileObserver, fileAuditWorkers)
	}

	closeAudit := func(ctx context.Context) error {
		return errors.Join(auditor.Shutdown(ctx), closeFile())
	}
	return auditor, closeAudit, nil
}
