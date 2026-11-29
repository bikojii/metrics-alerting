package monitor

import (
	"context"
	"time"
)

type Store interface {
	CreateRule(context.Context, Rule) (Rule, error)
	ListRules(context.Context) ([]Rule, error)
	ListAlerts(context.Context, bool) ([]Alert, error)
	Insert(context.Context, Batch) (int, error)
	ListSeries(context.Context) ([]Series, error)
	History(context.Context, string, string, time.Time, time.Time, int) ([]Point, error)
}

type Service struct{ store Store }

func New(store Store) *Service { return &Service{store: store} }

func (s *Service) Ingest(ctx context.Context, batch Batch) (int, error) {
	if err := batch.Validate(time.Now()); err != nil {
		return 0, err
	}
	batch.ObservedAt = batch.ObservedAt.UTC().Truncate(time.Microsecond)
	return s.store.Insert(ctx, batch)
}

func (s *Service) Series(ctx context.Context) ([]Series, error) {
	return s.store.ListSeries(ctx)
}

func (s *Service) History(ctx context.Context, source, name string, from, to time.Time, limit int) ([]Point, error) {
	if !ValidIdentifier(source) || !ValidIdentifier(name) || !from.Before(to) || limit < 1 || limit > 1000 {
		return nil, ErrInvalid
	}
	return s.store.History(ctx, source, name, from, to, limit)
}
