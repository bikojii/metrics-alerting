package monitorhttp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/bikojii/metrics-alerting/internal/monitor"
)

type batchStore struct {
	monitor.Store
	inserted monitor.Batch
}

func (s *batchStore) Insert(_ context.Context, batch monitor.Batch) (int, error) {
	s.inserted = batch
	return len(batch.Samples), nil
}

func TestIngestTokenAndValidation(t *testing.T) {
	store := &batchStore{}
	handler := Routes(monitor.New(store), "secret")
	batch := monitor.Batch{
		Source: "media-demo", ObservedAt: time.Now().UTC(),
		Samples: []monitor.Sample{{Name: "app_http_last_ms", Value: 15}},
	}
	valid, err := json.Marshal(batch)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, token string
		body        []byte
		status      int
	}{
		{"unauthorized", "", valid, http.StatusUnauthorized},
		{"invalid", "Bearer secret", []byte(`{"source":"demo","samples":[]}`), http.StatusBadRequest},
		{"trailing JSON", "Bearer secret", append(append([]byte{}, valid...), []byte(" {}")...), http.StatusBadRequest},
		{"accepted", "Bearer secret", valid, http.StatusOK},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/samples", bytes.NewReader(test.body))
			r.Header.Set("Authorization", test.token)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != test.status {
				t.Fatalf("status = %d, want %d; body %s", w.Code, test.status, w.Body)
			}
			if test.status == http.StatusOK && store.inserted.Source != batch.Source {
				t.Fatalf("stored batch = %+v", store.inserted)
			}
		})
	}
}

func TestDashboardFiles(t *testing.T) {
	handler := Dashboard()
	for _, path := range []string{"/", "/styles.css", "/dashboard.js"} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusOK || w.Body.Len() == 0 {
			t.Fatalf("%s: status %d, bytes %d", path, w.Code, w.Body.Len())
		}
	}
}
