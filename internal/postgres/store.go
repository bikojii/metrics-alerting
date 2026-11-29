package postgres

import (
	"context"
	"database/sql"
	_ "embed"
	"time"

	"github.com/bikojii/metrics-alerting/internal/monitor"
	_ "github.com/lib/pq"
)

//go:embed schema.sql
var schema string

type Store struct{ db *sql.DB }

func Open(ctx context.Context, dsn string) (*Store, error) {
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(12)
	db.SetMaxIdleConns(4)
	if _, err := db.ExecContext(ctx, schema); err != nil {
		_ = db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error                   { return s.db.Close() }
func (s *Store) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }

func (s *Store) Insert(ctx context.Context, b monitor.Batch) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	// Upserting the source takes a row lock and orders concurrent batches from that source.
	if _, err := tx.ExecContext(ctx, `INSERT INTO monitor_sources VALUES ($1, $2)
		ON CONFLICT (name) DO UPDATE SET last_seen_at = GREATEST(monitor_sources.last_seen_at, EXCLUDED.last_seen_at)`,
		b.Source, b.ObservedAt); err != nil {
		return 0, err
	}
	var inserted int
	for _, sample := range b.Samples {
		latest, err := tx.ExecContext(ctx, `INSERT INTO monitor_series VALUES ($1, $2, $3, $4)
			ON CONFLICT (source, name) DO UPDATE SET latest_at = EXCLUDED.latest_at, latest_value = EXCLUDED.latest_value
			WHERE monitor_series.latest_at < EXCLUDED.latest_at`, b.Source, sample.Name, b.ObservedAt, sample.Value)
		if err != nil {
			return 0, err
		}
		result, err := tx.ExecContext(ctx, `INSERT INTO monitor_points VALUES ($1, $2, $3, $4)
			ON CONFLICT (source, name, observed_at) DO NOTHING`, b.Source, sample.Name, b.ObservedAt, sample.Value)
		if err != nil {
			return 0, err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return 0, err
		}
		inserted += int(n)
		updated, err := latest.RowsAffected()
		if err != nil {
			return 0, err
		}
		if updated > 0 && n > 0 {
			if err := evaluate(ctx, tx, b.Source, sample, b.ObservedAt); err != nil {
				return 0, err
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return inserted, nil
}

func (s *Store) ListSeries(ctx context.Context) ([]monitor.Series, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT source, name, latest_at, latest_value FROM monitor_series ORDER BY source, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []monitor.Series{}
	for rows.Next() {
		var row monitor.Series
		if err := rows.Scan(&row.Source, &row.Name, &row.Latest.ObservedAt, &row.Latest.Value); err != nil {
			return nil, err
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

func (s *Store) History(ctx context.Context, source, name string, from, to time.Time, limit int) ([]monitor.Point, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT observed_at, value FROM (
		SELECT observed_at, value FROM monitor_points WHERE source = $1 AND name = $2
		AND observed_at >= $3 AND observed_at < $4 ORDER BY observed_at DESC LIMIT $5
	) recent ORDER BY observed_at`, source, name, from, to, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []monitor.Point{}
	for rows.Next() {
		var row monitor.Point
		if err := rows.Scan(&row.ObservedAt, &row.Value); err != nil {
			return nil, err
		}
		result = append(result, row)
	}
	return result, rows.Err()
}
