package postgres

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/bikojii/metrics-alerting/internal/monitor"
)

func TestMonitoringLifecycle(t *testing.T) {
	dsn := os.Getenv("MONITOR_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set MONITOR_TEST_DATABASE_URL to a disposable PostgreSQL database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	store, err := Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	service := monitor.New(store)
	source := "media-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		reopened, err := Open(ctx, dsn)
		if err != nil {
			t.Errorf("connect for fixture cleanup: %v", err)
			return
		}
		defer reopened.Close()
		for _, statement := range []string{
			"DELETE FROM monitor_alerts WHERE rule_id IN (SELECT id FROM monitor_rules WHERE source = $1)",
			"DELETE FROM monitor_rules WHERE source = $1",
			"DELETE FROM monitor_points WHERE source = $1",
			"DELETE FROM monitor_series WHERE source = $1",
			"DELETE FROM monitor_sources WHERE name = $1",
		} {
			if _, err := reopened.db.ExecContext(ctx, statement, source); err != nil {
				t.Errorf("fixture cleanup: %v", err)
				return
			}
		}
	})
	start := time.Now().UTC().Truncate(time.Microsecond).Add(-10 * time.Second)
	const metric = "app_http_last_ms"
	if _, err := service.CreateRule(ctx, monitor.Rule{Source: source, Metric: metric, Operator: "gt", Threshold: 250}); err != nil {
		t.Fatal(err)
	}
	write := func(at time.Time, value float64, want int) {
		t.Helper()
		got, err := service.Ingest(ctx, monitor.Batch{Source: source, ObservedAt: at, Samples: []monitor.Sample{{Name: metric, Value: value}}})
		if err != nil || got != want {
			t.Fatalf("ingest = %d, %v, want %d", got, err, want)
		}
	}
	write(start, 500, 1)
	write(start, 10, 0)
	write(start.Add(time.Second), 501, 1)
	write(start.Add(-time.Second), 10, 1)
	active, err := service.Alerts(ctx, true)
	if err != nil || len(active) != 1 || active[0].OpenedValue != 500 {
		t.Fatalf("active = %+v; err = %v", active, err)
	}
	finish := start.Add(2 * time.Second)
	write(finish, 50, 1)

	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	service = monitor.New(reopened)
	active, err = service.Alerts(ctx, true)
	if err != nil || len(active) != 0 {
		t.Fatalf("active = %+v; err = %v", active, err)
	}
	alerts, err := service.Alerts(ctx, false)
	if err != nil || len(alerts) != 1 || alerts[0].ResolvedAt == nil || !alerts[0].ResolvedAt.Equal(finish) ||
		alerts[0].ResolvedValue == nil || *alerts[0].ResolvedValue != 50 {
		t.Fatalf("history of alerts = %+v; err = %v", alerts, err)
	}
	points, err := service.History(ctx, source, metric, start.Add(-2*time.Second), finish.Add(time.Second), 3)
	if err != nil || len(points) != 3 || points[0].Value != 500 || points[2].Value != 50 {
		t.Fatalf("history of points = %+v; err = %v", points, err)
	}
}
