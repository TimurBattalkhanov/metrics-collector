// Package models содержит сущность метрики для обмена между агентом и сервером.
package models

// Типы метрик.
const (
	Counter = "counter" // Counter = счетчик: новое значение прибавляется к сохраненному.
	Gauge   = "gauge"   // Gauge = измерение: новое значение заменяет сохраненное.
)

// Metrics описывает одну метрику.
// В зависимости от типа указывается одно из полей: Delta или Value.
type Metrics struct {
	ID    string   `json:"id"`              // наименование метрики.
	MType string   `json:"type"`            // тип метрики: gauge или counter.
	Delta *int64   `json:"delta,omitempty"` // для типа Counter: в запросе приращение, в ответе сумма.
	Value *float64 `json:"value,omitempty"` // значение для типа Gauge.
}
