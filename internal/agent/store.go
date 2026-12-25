package agent

import (
	"maps"
	"sync"
)

// Store хранит собранные метрики агента, безопасно для нескольких горутин.
type Store struct {
	mu        sync.Mutex
	gauges    map[string]float64
	pollCount int64
}

// NewStore создаёт пустое хранилище агента.
func NewStore() *Store {
	return &Store{
		gauges: make(map[string]float64),
	}
}

// UpdateGauges добавляет или заменяет значения метрик типа Gauge.
func (s *Store) UpdateGauges(gauges map[string]float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	maps.Copy(s.gauges, gauges)
}

// IncPollCount увеличивает счётчик опросов на единицу.
func (s *Store) IncPollCount() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pollCount++
}

// Snapshot возвращает копию метрик и счётчик опросов, после чего обнуляет счётчик.
func (s *Store) Snapshot() (map[string]float64, int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	gauges := maps.Clone(s.gauges)
	pollCount := s.pollCount
	s.pollCount = 0
	return gauges, pollCount
}
