// Команда server запускает сервер сбора метрик.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.uber.org/zap"
)

func main() {
	cfg := NewServerConfig()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger, err := newLogger()
	if err != nil {
		panic(err)
	}
	defer logger.Sync()

	store, db, closeStore, err := newStorage(ctx, cfg)
	if err != nil {
		zap.S().Fatalw("failed to init storage", "error", err)
	}

	auditor, closeAudit, err := newAudit(cfg)
	if err != nil {
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if closeErr := closeStore(shutCtx); closeErr != nil {
			zap.S().Errorw("failed to close store", "error", closeErr)
		}
		cancel()
		zap.S().Fatalw("failed to init auditor", "error", err)
	}

	srv := newServer(cfg, store, db, logger, auditor)
	go runServer(srv)

	pprofSrv := newPprofServer(cfg)
	if pprofSrv != nil {
		go runPprofServer(pprofSrv)
	}

	<-ctx.Done()

	shutdown(srv, pprofSrv, closeStore, closeAudit)
}
