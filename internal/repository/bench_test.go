package repository

import (
	"context"
	"path/filepath"
	"strconv"
	"testing"

	models "github.com/TimurBattalkhanov/metrics-collector/internal/model"
)

func benchMetrics(n int) []models.Metrics {
	metrics := make([]models.Metrics, 0, n+1)
	for i := range n {
		v := float64(i) * 1.5
		metrics = append(metrics, models.Metrics{ID: "Metric" + strconv.Itoa(i), MType: models.Gauge, Value: &v})
	}
	delta := int64(5)
	metrics = append(metrics, models.Metrics{ID: "PollCount", MType: models.Counter, Delta: &delta})
	return metrics
}

func BenchmarkMemStorageUpdateBatch(b *testing.B) {
	ctx := context.Background()
	store := NewMemStorage()
	metrics := benchMetrics(40)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := store.UpdateBatch(ctx, metrics); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkMemStorageGetGauges(b *testing.B) {
	ctx := context.Background()
	store := NewMemStorage()
	if err := store.UpdateBatch(ctx, benchMetrics(40)); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := store.GetGauges(ctx); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkFileStorageSave(b *testing.B) {
	ctx := context.Background()
	store := NewFileStorage(NewMemStorage(), filepath.Join(b.TempDir(), "metrics.json"), false)
	if err := store.UpdateBatch(ctx, benchMetrics(40)); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := store.Save(ctx); err != nil {
			b.Fatal(err)
		}
	}
}
