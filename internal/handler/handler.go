// Package handler содержит HTTP-хендлеры сервера сбора метрик и роутер с маршрутами.
package handler

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/TimurBattalkhanov/metrics-collector/internal/audit"
	middlewares "github.com/TimurBattalkhanov/metrics-collector/internal/middleware"
	models "github.com/TimurBattalkhanov/metrics-collector/internal/model"
	"github.com/TimurBattalkhanov/metrics-collector/internal/repository"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"go.uber.org/zap"
)

// NewRouter создаёт роутер с маршрутами, логированием и gzip; при непустом key проверяется подпись.
func NewRouter(s repository.Storage, db *sql.DB, logger *zap.SugaredLogger, auditor *audit.RequestAudit, key string) http.Handler {
	r := chi.NewRouter()
	r.Use(middlewares.HTTPLogging(logger))
	r.Use(middlewares.GzipMiddleware)
	if key != "" {
		r.Use(middlewares.HashMiddleware(key))
	}
	r.Use(middleware.StripSlashes)
	r.Get("/", DefaultHandler(s))
	r.Get("/value/{type}/{name}", GetHandler(s))
	r.Get("/ping", PingHandler(db))
	r.Post("/update/{type}/{name}/{value}", UpdateHandler(s, auditor))
	r.Post("/update", UpdatePostHandler(s, auditor))
	r.Post("/value", ValuePostHandler(s))
	r.Post("/updates", BatchUpdatePostHandler(s, auditor))
	return r
}

// UpdateHandler реализует POST /update/{type}/{name}/{value}: сохраняет метрику из адреса запроса.
// Коды ответа: 200, 400 (неизвестный тип или значение не число), 500.
func UpdateHandler(s repository.Storage, auditor *audit.RequestAudit) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {

		metricType := chi.URLParam(r, "type")
		name := chi.URLParam(r, "name")
		rawValue := chi.URLParam(r, "value")

		switch metricType {
		case models.Gauge:
			v, err := strconv.ParseFloat(rawValue, 64)
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_, err = s.UpdateGauge(r.Context(), name, v)
			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
		case models.Counter:
			v, err := strconv.ParseInt(rawValue, 10, 64)
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_, err = s.UpdateCounter(r.Context(), name, v)
			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
		default:
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)

		notifyAudit(auditor, r, []string{name})
	}
}

// GetHandler реализует GET /value/{type}/{name}: возвращает значение метрики текстом.
// Коды ответа: 200, 400 (неизвестный тип), 404 (метрики нет), 500.
func GetHandler(s repository.Storage) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		metricType := chi.URLParam(r, "type")
		name := chi.URLParam(r, "name")

		value := ""

		switch metricType {
		case models.Gauge:
			v, ok, err := s.GetGauge(r.Context(), name)
			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			value = strconv.FormatFloat(v, 'f', -1, 64)
		case models.Counter:
			v, ok, err := s.GetCounter(r.Context(), name)
			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			value = strconv.FormatInt(v, 10)
		default:
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		io.WriteString(w, value)
	}
}

// DefaultHandler реализует GET /: возвращает HTML-таблицу со всеми метриками.
// Коды ответа: 200, 500.
func DefaultHandler(s repository.Storage) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {

		gauges, err := s.GetGauges(r.Context())
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		counters, err := s.GetCounters(r.Context())
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)

		fmt.Fprintln(w, "<html><body><table border=\"1\">")
		fmt.Fprintln(w, "<tr><th>Тип</th><th>Имя</th><th>Значение</th></tr>")

		for name, v := range gauges {
			fmt.Fprintf(w, "<tr><td>%s</td><td>%s</td><td>%s</td></tr>\n",
				models.Gauge, name, strconv.FormatFloat(v, 'f', -1, 64))
		}

		for name, v := range counters {
			fmt.Fprintf(w, "<tr><td>%s</td><td>%s</td><td>%d</td></tr>\n",
				models.Counter, name, v)
		}
		fmt.Fprintln(w, "</table></body></html>")
	}
}

// UpdatePostHandler реализует POST /update: сохраняет метрику из JSON и возвращает её с актуальным значением.
// Коды ответа: 200, 400 (некорректный JSON, неизвестный тип, нет delta или value), 500.
func UpdatePostHandler(s repository.Storage, auditor *audit.RequestAudit) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req models.Metrics
		dec := json.NewDecoder(r.Body)
		if err := dec.Decode(&req); err != nil {
			zap.L().Error("Error decoding request", zap.Error(err))
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		metricType := req.MType
		name := req.ID

		switch metricType {
		case models.Gauge:
			if req.Value == nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			v, err := s.UpdateGauge(r.Context(), name, *req.Value)
			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			req.Value = &v
		case models.Counter:
			if req.Delta == nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			v, err := s.UpdateCounter(r.Context(), name, *req.Delta)
			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			req.Delta = &v
		default:
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		enc := json.NewEncoder(w)
		if err := enc.Encode(req); err != nil {
			zap.L().Error("error encoding response", zap.Error(err))
			return
		}

		notifyAudit(auditor, r, []string{name})
	}
}

// ValuePostHandler реализует POST /value: по полям id и type возвращает метрику в JSON.
// Коды ответа: 200, 400 (некорректный JSON, неизвестный тип), 404 (метрики нет), 500.
func ValuePostHandler(s repository.Storage) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req models.Metrics
		dec := json.NewDecoder(r.Body)
		if err := dec.Decode(&req); err != nil {
			zap.L().Error("Error decoding request", zap.Error(err))
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		metricType := req.MType
		name := req.ID

		switch metricType {
		case models.Gauge:
			v, ok, err := s.GetGauge(r.Context(), name)
			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			req.Value = &v
		case models.Counter:
			v, ok, err := s.GetCounter(r.Context(), name)
			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			req.Delta = &v
		default:
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		enc := json.NewEncoder(w)
		if err := enc.Encode(req); err != nil {
			zap.L().Error("error encoding response", zap.Error(err))
			return
		}
		zap.L().Info("sending HTTP 200 response")
	}
}

// BatchUpdatePostHandler реализует POST /updates: сохраняет массив метрик из JSON, тело ответа пустое.
// Коды ответа: 200, 400 (некорректный JSON, неизвестный тип, нет delta или value), 500.
func BatchUpdatePostHandler(s repository.Storage, auditor *audit.RequestAudit) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var metrics []models.Metrics
		dec := json.NewDecoder(r.Body)
		if err := dec.Decode(&metrics); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		for _, m := range metrics {
			switch m.MType {
			case models.Gauge:
				if m.Value == nil {
					w.WriteHeader(http.StatusBadRequest)
					return
				}
			case models.Counter:
				if m.Delta == nil {
					w.WriteHeader(http.StatusBadRequest)
					return
				}
			default:
				w.WriteHeader(http.StatusBadRequest)
				return
			}
		}

		if err := s.UpdateBatch(r.Context(), metrics); err != nil {
			if errors.Is(err, repository.ErrUnknownMetricType) {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			zap.L().Error("error updating batch", zap.Error(err))
			w.WriteHeader(http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		zap.L().Info("sending HTTP 200 response")

		ids := make([]string, 0, len(metrics))
		for _, m := range metrics {
			ids = append(ids, m.ID)
		}

		notifyAudit(auditor, r, ids)
	}
}

// PingHandler реализует GET /ping: проверяет соединение с базой данных.
// Коды ответа: 200 (база доступна или не настроена), 500.
func PingHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if db == nil {
			w.WriteHeader(http.StatusOK)
			return
		}
		err := db.PingContext(r.Context())
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
	}
}

func notifyAudit(auditor *audit.RequestAudit, r *http.Request, metrics []string) {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}

	auditor.Notify(audit.Event{
		Timestamp: time.Now().Unix(),
		Metrics:   metrics,
		IPAddress: host,
	})
}
