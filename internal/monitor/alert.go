package monitor

import (
	"context"
	"math"
	"time"
)

type Rule struct {
	ID        int64   `json:"id,omitempty"`
	Source    string  `json:"source"`
	Metric    string  `json:"metric"`
	Operator  string  `json:"operator"`
	Threshold float64 `json:"threshold"`
}

func (r Rule) Validate() error {
	if !ValidIdentifier(r.Source) || !ValidIdentifier(r.Metric) ||
		(r.Operator != "gt" && r.Operator != "lt") ||
		math.IsNaN(r.Threshold) || math.IsInf(r.Threshold, 0) {
		return ErrInvalid
	}
	return nil
}

func (r Rule) Matches(value float64) bool {
	return (r.Operator == "gt" && value > r.Threshold) || (r.Operator == "lt" && value < r.Threshold)
}

type Alert struct {
	ID            int64      `json:"id"`
	Rule          Rule       `json:"rule"`
	OpenedAt      time.Time  `json:"opened_at"`
	OpenedValue   float64    `json:"opened_value"`
	ResolvedAt    *time.Time `json:"resolved_at"`
	ResolvedValue *float64   `json:"resolved_value"`
}

func (s *Service) CreateRule(ctx context.Context, rule Rule) (Rule, error) {
	if err := rule.Validate(); err != nil {
		return Rule{}, err
	}
	return s.store.CreateRule(ctx, rule)
}

func (s *Service) Rules(ctx context.Context) ([]Rule, error) { return s.store.ListRules(ctx) }

func (s *Service) Alerts(ctx context.Context, active bool) ([]Alert, error) {
	return s.store.ListAlerts(ctx, active)
}
