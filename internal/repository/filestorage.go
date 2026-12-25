package repository

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"os"
	"time"

	models "github.com/TimurBattalkhanov/metrics-collector/internal/model"
	"go.uber.org/zap"
)

// FileStorage оборачивает другое хранилище и сохраняет его метрики в файл.
type FileStorage struct {
	store    Storage
	path     string
	syncSave bool
}

// NewFileStorage создаёт хранилище с файлом path; при syncSave файл пишется после каждого обновления.
func NewFileStorage(storage Storage, path string, syncSave bool) *FileStorage {
	return &FileStorage{
		path:     path,
		syncSave: syncSave,
		store:    storage,
	}
}

// RunIntervalSave сохраняет метрики в файл каждые interval, пока не отменён ctx.
func (fs *FileStorage) RunIntervalSave(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			if err := fs.Save(ctx); err != nil {
				zap.S().Errorw("failed to save metrics", "error", err)
			}
		case <-ctx.Done():
			return
		}
	}
}

// Save записывает все метрики в файл.
func (fs *FileStorage) Save(ctx context.Context) error {
	gauges, err := fs.store.GetGauges(ctx)
	if err != nil {
		return err
	}
	counters, err := fs.store.GetCounters(ctx)
	if err != nil {
		return err
	}
	metrics := make([]models.Metrics, 0, len(gauges)+len(counters))
	for k, v := range gauges {
		metric := models.Metrics{
			ID:    k,
			MType: models.Gauge,
			Value: &v,
		}
		metrics = append(metrics, metric)
	}
	for k, v := range counters {
		metric := models.Metrics{
			ID:    k,
			MType: models.Counter,
			Delta: &v,
		}
		metrics = append(metrics, metric)
	}

	p, err := newProducer(fs.path)
	if err != nil {
		return err
	}
	defer p.close()

	err = p.writeMetrics(metrics)
	if err != nil {
		return err
	}
	return nil
}

// Load читает метрики из файла в хранилище; отсутствие файла не считается ошибкой.
func (fs *FileStorage) Load(ctx context.Context) error {
	c, err := newConsumer(fs.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}

	defer c.close()

	metrics, err := c.readMetrics()
	if err != nil {
		return err
	}

	for _, v := range metrics {
		if v.MType == models.Gauge && v.Value != nil {
			_, err = fs.store.UpdateGauge(ctx, v.ID, *v.Value)
			if err != nil {
				return err
			}
			continue
		}
		if v.MType == models.Counter && v.Delta != nil {
			_, err = fs.store.UpdateCounter(ctx, v.ID, *v.Delta)
			if err != nil {
				return err
			}
		}
	}
	return nil
}

type producer struct {
	file   *os.File
	writer *bufio.Writer
}

func newProducer(filename string) (*producer, error) {
	file, err := os.OpenFile(filename, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0666)
	if err != nil {
		return nil, err
	}

	return &producer{
		file:   file,
		writer: bufio.NewWriter(file),
	}, nil
}

func (p *producer) writeMetrics(metrics []models.Metrics) error {
	data, err := json.Marshal(metrics)
	if err != nil {
		return err
	}

	if _, err = p.writer.Write(data); err != nil {
		return err
	}

	if err = p.writer.WriteByte('\n'); err != nil {
		return err
	}

	return p.writer.Flush()
}

func (p *producer) close() error {
	return p.file.Close()
}

type consumer struct {
	file    *os.File
	scanner *bufio.Scanner
}

func newConsumer(filename string) (*consumer, error) {
	file, err := os.OpenFile(filename, os.O_RDONLY, 0666)
	if err != nil {
		return nil, err
	}

	return &consumer{
		file:    file,
		scanner: bufio.NewScanner(file),
	}, nil
}

func (c *consumer) readMetrics() ([]models.Metrics, error) {
	if !c.scanner.Scan() {
		return nil, c.scanner.Err()
	}
	data := c.scanner.Bytes()

	var metrics []models.Metrics
	err := json.Unmarshal(data, &metrics)
	if err != nil {
		return nil, err
	}

	return metrics, nil
}

func (c *consumer) close() error {
	return c.file.Close()
}

// UpdateGauge заменяет значение метрики типа Gauge и возвращает его.
func (fs *FileStorage) UpdateGauge(ctx context.Context, id string, value float64) (float64, error) {
	v, err := fs.store.UpdateGauge(ctx, id, value)
	if err != nil {
		return 0, err
	}
	if fs.syncSave {
		if err := fs.Save(ctx); err != nil {
			return 0, err
		}
	}
	return v, nil
}

// UpdateCounter прибавляет value к метрике типа Counter и возвращает сумму.
func (fs *FileStorage) UpdateCounter(ctx context.Context, id string, value int64) (int64, error) {
	v, err := fs.store.UpdateCounter(ctx, id, value)
	if err != nil {
		return 0, err
	}
	if fs.syncSave {
		if err := fs.Save(ctx); err != nil {
			return 0, err
		}
	}
	return v, nil
}

// GetGauges возвращает все метрики типа Gauge в виде имя - значение.
func (fs *FileStorage) GetGauges(ctx context.Context) (map[string]float64, error) {
	return fs.store.GetGauges(ctx)
}

// GetCounters возвращает все метрики типа Counter в виде имя - значение.
func (fs *FileStorage) GetCounters(ctx context.Context) (map[string]int64, error) {
	return fs.store.GetCounters(ctx)
}

// GetGauge возвращает значение метрики типа Gauge и false, если её нет.
func (fs *FileStorage) GetGauge(ctx context.Context, name string) (float64, bool, error) {
	return fs.store.GetGauge(ctx, name)
}

// GetCounter возвращает значение метрики типа Counter и false, если её нет.
func (fs *FileStorage) GetCounter(ctx context.Context, name string) (int64, bool, error) {
	return fs.store.GetCounter(ctx, name)
}

// UpdateBatch сохраняет набор метрик за один вызов.
func (fs *FileStorage) UpdateBatch(ctx context.Context, metrics []models.Metrics) error {
	if err := fs.store.UpdateBatch(ctx, metrics); err != nil {
		return err
	}
	if fs.syncSave {
		if err := fs.Save(ctx); err != nil {
			return err
		}
	}
	return nil
}
