package repository

import (
	"context"
	"fmt"
	"maps"
	"sync"

	models "github.com/TimurBattalkhanov/metrics-collector/internal/model"
)

// MemStorage хранит метрики в памяти, безопасно для нескольких горутин.
type MemStorage struct {
	mutex    sync.RWMutex
	gauges   map[string]float64
	counters map[string]int64
}

// NewMemStorage создаёт пустое хранилище в памяти.
func NewMemStorage() *MemStorage {
	MemStorage := MemStorage{
		gauges:   make(map[string]float64),
		counters: make(map[string]int64),
	}
	return &MemStorage
}

// UpdateGauge заменяет значение метрики типа Gauge и возвращает его.
func (m *MemStorage) UpdateGauge(ctx context.Context, name string, value float64) (float64, error) {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	m.gauges[name] = value
	return m.gauges[name], nil
}

// UpdateCounter прибавляет value к метрике типа Counter и возвращает сумму.
func (m *MemStorage) UpdateCounter(ctx context.Context, name string, value int64) (int64, error) {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	m.counters[name] += value
	return m.counters[name], nil
}

// GetGauge возвращает значение метрики типа Gauge и false, если её нет.
func (m *MemStorage) GetGauge(ctx context.Context, name string) (float64, bool, error) {
	m.mutex.RLock()
	defer m.mutex.RUnlock()
	v, ok := m.gauges[name]
	return v, ok, nil
}

// GetCounter возвращает значение метрики типа Counter и false, если её нет.
func (m *MemStorage) GetCounter(ctx context.Context, name string) (int64, bool, error) {
	m.mutex.RLock()
	defer m.mutex.RUnlock()
	v, ok := m.counters[name]
	return v, ok, nil
}

// GetGauges возвращает копию всех метрик типа Gauge в виде имя - значение.
func (m *MemStorage) GetGauges(ctx context.Context) (map[string]float64, error) {
	m.mutex.RLock()
	defer m.mutex.RUnlock()
	result := make(map[string]float64, len(m.gauges))
	maps.Copy(result, m.gauges)
	return result, nil
}

// GetCounters возвращает копию всех метрик типа Counter в виде имя - значение.
func (m *MemStorage) GetCounters(ctx context.Context) (map[string]int64, error) {
	m.mutex.RLock()
	defer m.mutex.RUnlock()
	result := make(map[string]int64, len(m.counters))
	maps.Copy(result, m.counters)
	return result, nil
}

// UpdateBatch сохраняет набор метрик; при неизвестном типе возвращает ErrUnknownMetricType.
func (m *MemStorage) UpdateBatch(ctx context.Context, metrics []models.Metrics) error {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	for _, metric := range metrics {
		switch metric.MType {
		case models.Gauge:
			m.gauges[metric.ID] = *metric.Value
		case models.Counter:
			m.counters[metric.ID] += *metric.Delta
		default:
			return fmt.Errorf("%w: %s", ErrUnknownMetricType, metric.MType)
		}
	}
	return nil
}
