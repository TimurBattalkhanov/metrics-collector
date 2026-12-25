// Package repository содержит интерфейс хранилища метрик и его реализации:
// в памяти, в файле и в PostgreSQL.
package repository

import (
	"context"
	"errors"

	models "github.com/TimurBattalkhanov/metrics-collector/internal/model"
)

// ErrUnknownMetricType возвращается из UpdateBatch, если в наборе
// есть метрика неизвестного типа.
var ErrUnknownMetricType = errors.New("unknown metric type")

// Storage описывает хранилище метрик.
type Storage interface {
	// UpdateGauge заменяет значение метрики типа Gauge и возвращает сохранённое значение.
	UpdateGauge(ctx context.Context, name string, value float64) (float64, error)
	// UpdateCounter прибавляет value к метрике типа Counter и возвращает накопленную сумму.
	UpdateCounter(ctx context.Context, name string, value int64) (int64, error)
	// UpdateBatch сохраняет набор метрик за один вызов.
	UpdateBatch(ctx context.Context, value []models.Metrics) error
	// GetGauge возвращает значение метрики типа Gauge.
	// Второе значение равно false, если метрики с таким именем нет.
	GetGauge(ctx context.Context, name string) (float64, bool, error)
	// GetCounter возвращает значение метрики типа Counter.
	// Второе значение равно false, если метрики с таким именем нет.
	GetCounter(ctx context.Context, name string) (int64, bool, error)
	// GetGauges возвращает все метрики типа Gauge в виде имя - значение.
	GetGauges(ctx context.Context) (map[string]float64, error)
	// GetCounters возвращает все метрики типа Counter в виде имя - значение.
	GetCounters(ctx context.Context) (map[string]int64, error)
}
