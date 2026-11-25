package postgres

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/bikojii/metrics-alerting/internal/monitor"
)

func (s *Store) CreateRule(ctx context.Context, rule monitor.Rule) (monitor.Rule, error) {
	err := s.db.QueryRowContext(ctx, `INSERT INTO monitor_rules (source, metric, operator, threshold)
		VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING RETURNING id`,
		rule.Source, rule.Metric, rule.Operator, rule.Threshold).Scan(&rule.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return monitor.Rule{}, monitor.ErrConflict
	}
	return rule, err
}

func (s *Store) ListRules(ctx context.Context) ([]monitor.Rule, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, source, metric, operator, threshold FROM monitor_rules ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []monitor.Rule{}
	for rows.Next() {
		var rule monitor.Rule
		if err := rows.Scan(&rule.ID, &rule.Source, &rule.Metric, &rule.Operator, &rule.Threshold); err != nil {
			return nil, err
		}
		result = append(result, rule)
	}
	return result, rows.Err()
}

func (s *Store) ListAlerts(ctx context.Context, active bool) ([]monitor.Alert, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT a.id, r.id, r.source, r.metric, r.operator, r.threshold,
		a.opened_at, a.opened_value, a.resolved_at, a.resolved_value
		FROM monitor_alerts a JOIN monitor_rules r ON r.id = a.rule_id
		WHERE NOT $1 OR a.resolved_at IS NULL ORDER BY a.opened_at DESC, a.id DESC LIMIT 100`, active)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []monitor.Alert{}
	for rows.Next() {
		var alert monitor.Alert
		r := &alert.Rule
		if err := rows.Scan(&alert.ID, &r.ID, &r.Source, &r.Metric, &r.Operator, &r.Threshold,
			&alert.OpenedAt, &alert.OpenedValue, &alert.ResolvedAt, &alert.ResolvedValue); err != nil {
			return nil, err
		}
		result = append(result, alert)
	}
	return result, rows.Err()
}

func evaluate(ctx context.Context, tx *sql.Tx, source string, sample monitor.Sample, at time.Time) error {
	rows, err := tx.QueryContext(ctx, `SELECT id, operator, threshold FROM monitor_rules
		WHERE source = $1 AND metric = $2 ORDER BY id`, source, sample.Name)
	if err != nil {
		return err
	}
	defer rows.Close()
	var rules []monitor.Rule
	for rows.Next() {
		var rule monitor.Rule
		if err := rows.Scan(&rule.ID, &rule.Operator, &rule.Threshold); err != nil {
			return err
		}
		rules = append(rules, rule)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, rule := range rules {
		var err error
		if rule.Matches(sample.Value) {
			_, err = tx.ExecContext(ctx, `INSERT INTO monitor_alerts (rule_id, opened_at, opened_value)
				VALUES ($1, $2, $3) ON CONFLICT (rule_id) WHERE resolved_at IS NULL DO NOTHING`,
				rule.ID, at, sample.Value)
		} else {
			_, err = tx.ExecContext(ctx, `UPDATE monitor_alerts SET resolved_at = $2, resolved_value = $3
				WHERE rule_id = $1 AND resolved_at IS NULL`, rule.ID, at, sample.Value)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
