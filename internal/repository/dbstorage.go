package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	models "github.com/TimurBattalkhanov/metrics-collector/internal/model"
	"github.com/TimurBattalkhanov/metrics-collector/migrations"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

var retryDelays = []time.Duration{time.Second, 3 * time.Second, 5 * time.Second}

// DBStorage хранит метрики в PostgreSQL и повторяет запрос при временных ошибках.
type DBStorage struct {
	db *sql.DB
}

// NewDBStorage применяет миграции и создаёт хранилище поверх db.
func NewDBStorage(db *sql.DB) (*DBStorage, error) {
	err := migrations.Apply(db)
	if err != nil {
		return nil, err
	}
	return &DBStorage{
		db: db,
	}, nil
}

// UpdateGauge заменяет значение метрики типа Gauge и возвращает его.
func (dbs *DBStorage) UpdateGauge(ctx context.Context, id string, value float64) (float64, error) {
	err := withRetry(ctx, func() error {
		_, err := dbs.db.ExecContext(ctx, "INSERT INTO metrics (id, value, mtype) VALUES ($1, $2, $3) ON CONFLICT(id, mtype) DO "+
			"UPDATE SET value = $2", id, value, models.Gauge)
		return err
	})

	if err != nil {
		return 0, err
	}
	return value, nil
}

// UpdateCounter прибавляет delta к метрике типа Counter и возвращает сумму.
func (dbs *DBStorage) UpdateCounter(ctx context.Context, id string, delta int64) (int64, error) {
	var total int64
	err := withRetry(ctx, func() error {
		result := dbs.db.QueryRowContext(ctx, "INSERT INTO metrics (id, delta, mtype) VALUES ($1, $2, $3) ON CONFLICT(id, mtype) DO "+
			"UPDATE SET delta = metrics.delta + $2 RETURNING delta", id, delta, models.Counter)
		return result.Scan(&total)
	})

	if err != nil {
		return 0, err
	}
	return total, nil
}

// GetGauges возвращает все метрики типа Gauge в виде имя - значение.
func (dbs *DBStorage) GetGauges(ctx context.Context) (map[string]float64, error) {
	var metrics map[string]float64

	err := withRetry(ctx, func() error {
		result, err := dbs.db.QueryContext(ctx, "SELECT id, value FROM metrics WHERE mtype = $1", models.Gauge)
		if err != nil {
			return err
		}
		defer result.Close()

		metrics = make(map[string]float64)
		for result.Next() {
			var id string
			var value float64
			if err := result.Scan(&id, &value); err != nil {
				return err
			}
			metrics[id] = value
		}
		if err := result.Err(); err != nil {
			return err
		}
		return nil
	})

	if err != nil {
		return nil, err
	}
	return metrics, nil
}

// GetCounters возвращает все метрики типа Counter в виде имя - значение.
func (dbs *DBStorage) GetCounters(ctx context.Context) (map[string]int64, error) {
	var metrics map[string]int64
	err := withRetry(ctx, func() error {
		result, err := dbs.db.QueryContext(ctx, "SELECT id, delta FROM metrics WHERE mtype = $1", models.Counter)
		if err != nil {
			return err
		}
		defer result.Close()

		metrics = make(map[string]int64)
		for result.Next() {
			var id string
			var delta int64
			if err := result.Scan(&id, &delta); err != nil {
				return err
			}
			metrics[id] = delta
		}
		if err := result.Err(); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return metrics, nil
}

// GetGauge возвращает значение метрики типа Gauge и false, если её нет.
func (dbs *DBStorage) GetGauge(ctx context.Context, name string) (float64, bool, error) {
	var value float64
	var found bool

	err := withRetry(ctx, func() error {
		result := dbs.db.QueryRowContext(ctx, "SELECT value FROM metrics WHERE id = $1 AND mtype = $2", name, models.Gauge)
		if err := result.Scan(&value); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				found = false
				return nil
			}
			return err
		}
		found = true
		return nil
	})

	if err != nil {
		return 0, false, err
	}
	return value, found, nil
}

// GetCounter возвращает значение метрики типа Counter и false, если её нет.
func (dbs *DBStorage) GetCounter(ctx context.Context, name string) (int64, bool, error) {
	var delta int64
	var found bool

	err := withRetry(ctx, func() error {
		result := dbs.db.QueryRowContext(ctx, "SELECT delta FROM metrics WHERE id = $1 AND mtype = $2", name, models.Counter)
		if err := result.Scan(&delta); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				found = false
				return nil
			}
			return err
		}
		found = true
		return nil
	})

	if err != nil {
		return 0, false, err
	}
	return delta, found, nil
}

// UpdateBatch сохраняет набор метрик одним пакетом запросов; при неизвестном типе возвращает ErrUnknownMetricType.
func (dbs *DBStorage) UpdateBatch(ctx context.Context, metrics []models.Metrics) error {
	return withRetry(ctx, func() error {
		batch := &pgx.Batch{}
		for _, metric := range metrics {
			switch metric.MType {
			case models.Gauge:
				batch.Queue("INSERT INTO metrics (id, value, mtype) VALUES ($1, $2, $3) ON CONFLICT(id, mtype) DO "+
					"UPDATE SET value = $2", metric.ID, metric.Value, models.Gauge)
			case models.Counter:
				batch.Queue("INSERT INTO metrics (id, delta, mtype) VALUES ($1, $2, $3) ON CONFLICT(id, mtype) DO "+
					"UPDATE SET delta = metrics.delta + $2", metric.ID, metric.Delta, models.Counter)
			default:
				return fmt.Errorf("%w: %s", ErrUnknownMetricType, metric.MType)
			}
		}
		connection, err := dbs.db.Conn(ctx)
		if err != nil {
			return err
		}
		defer connection.Close()

		return connection.Raw(func(driverConn any) error {
			stdConn, ok := driverConn.(*stdlib.Conn)
			if !ok {
				return fmt.Errorf("unexpected driver connection type: %T", driverConn)
			}
			return stdConn.Conn().SendBatch(ctx, batch).Close()
		})
	})
}

func withRetry(ctx context.Context, fn func() error) error {
	err := fn()
	for _, delay := range retryDelays {
		if err == nil || classify(err) == nonRetriable {
			return err
		}
		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return ctx.Err()
		}
		err = fn()
	}
	if err == nil {
		return nil
	}
	return fmt.Errorf("операция прервана после %d попыток: %w", len(retryDelays)+1, err)
}
