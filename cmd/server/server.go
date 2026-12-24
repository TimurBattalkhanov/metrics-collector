package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"

	"github.com/TimurBattalkhanov/metrics-collector/internal/audit"
	"github.com/TimurBattalkhanov/metrics-collector/internal/handler"
	storage "github.com/TimurBattalkhanov/metrics-collector/internal/repository"
	"go.uber.org/zap"
)

func newServer(cfg ServerConfig, store storage.Storage, db *sql.DB, logger *zap.SugaredLogger, auditor *audit.RequestAudit) *http.Server {
	return &http.Server{Addr: cfg.Address, Handler: handler.NewRouter(store, db, logger, auditor, cfg.Key)}
}

func runServer(srv *http.Server) {
	err := srv.ListenAndServe()
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		zap.S().Fatalw("failed to start server", "error", err)
	}
}

// shutdown останавливает серверы и закрывает аудит и хранилище. pprofSrv равен nil, если профилирование выключено.
func shutdown(srv, pprofSrv *http.Server, closeStore, closeAudit func(context.Context) error) {
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err := srv.Shutdown(shutdownCtx)
	if err != nil {
		zap.S().Errorw("failed to shutdown server", "error", err)
	}
	if pprofSrv != nil {
		err = pprofSrv.Shutdown(shutdownCtx)
		if err != nil {
			zap.S().Errorw("failed to shutdown profiling server", "error", err)
		}
	}
	err = closeAudit(shutdownCtx)
	if err != nil {
		zap.S().Errorw("failed to close audit", "error", err)
	}
	err = closeStore(shutdownCtx)
	if err != nil {
		zap.S().Fatalw("failed to close store", "error", err)
	}
}
