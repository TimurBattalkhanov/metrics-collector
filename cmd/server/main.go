// Команда server запускает сервер сбора метрик.
package main

import (
	"context"
	"net/http"
	_ "net/http/pprof"
	"os"
	"os/signal"
	"syscall"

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

	auditor, closeAudit := newAudit(cfg)

	srv := newServer(cfg, store, db, logger, auditor)
	go runServer(srv)

	go func() {
		err := http.ListenAndServe("localhost:6060", nil)
		if err != nil {
			zap.S().Errorw("failed to start profiling http server", "error", err)
		}
	}()

	<-ctx.Done()

	shutdown(srv, closeStore, closeAudit)
}
