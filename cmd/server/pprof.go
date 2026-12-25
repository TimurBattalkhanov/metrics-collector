package main

import (
	"errors"
	"net/http"
	_ "net/http/pprof" // регистрирует обработчики /debug/pprof в http.DefaultServeMux

	"go.uber.org/zap"
)

// newPprofServer создаёт отладочный сервер профилирования.
// Если адрес не задан, профилирование выключено и функция возвращает nil.
func newPprofServer(cfg ServerConfig) *http.Server {
	if cfg.PprofAddress == "" {
		return nil
	}
	return &http.Server{Addr: cfg.PprofAddress, Handler: http.DefaultServeMux}
}

func runPprofServer(srv *http.Server) {
	err := srv.ListenAndServe()
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		zap.S().Errorw("failed to start profiling http server", "error", err)
	}
}
