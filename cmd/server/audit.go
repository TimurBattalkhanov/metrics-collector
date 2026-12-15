package main

import (
	"github.com/TimurBattalkhanov/metrics-collector/internal/audit"
	"go.uber.org/zap"
)

func newAudit(cfg ServerConfig) (*audit.RequestAudit, func() error) {
	auditor := audit.RequestAudit{}
	closeAudit := func() error {
		return nil
	}

	if cfg.AuditFile != "" {
		fileObserver, err := audit.NewFileObserver(cfg.AuditFile)
		if err != nil {
			zap.S().Fatalw("failed to init audit file", "error", err)
		}
		closeAudit = func() error {
			return fileObserver.Close()
		}
		auditor.Register(fileObserver)
	}
	if cfg.AuditURL != "" {
		httpObserver := audit.NewHTTPObserver(cfg.AuditURL)
		auditor.Register(httpObserver)
	}
	return &auditor, closeAudit
}
