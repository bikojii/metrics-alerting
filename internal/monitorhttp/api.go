package monitorhttp

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/bikojii/metrics-alerting/internal/monitor"
	"github.com/go-chi/chi/v5"
)

type API struct {
	service *monitor.Service
	token   string
}

func Routes(service *monitor.Service, token string) http.Handler {
	a := API{service: service, token: token}
	r := chi.NewRouter()
	r.With(a.requireWriteToken).Post("/samples", a.ingest)
	r.Get("/series", a.series)
	r.With(a.requireWriteToken).Post("/rules", a.createRule)
	r.Get("/rules", a.rules)
	r.Get("/alerts", a.alerts)
	r.Get("/series/{source}/{name}/history", a.history)
	return r
}

func (a API) requireWriteToken(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a.token != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+a.token)) != 1 {
			w.Header().Set("WWW-Authenticate", "Bearer")
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid write token"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (a API) ingest(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Source     string    `json:"source"`
		ObservedAt time.Time `json:"observed_at"`
		Samples    []struct {
			Name  string   `json:"name"`
			Value *float64 `json:"value"`
		} `json:"samples"`
	}
	if err := decode(w, r, &input); err != nil {
		a.respond(w, nil, err)
		return
	}
	batch := monitor.Batch{Source: input.Source, ObservedAt: input.ObservedAt, Samples: make([]monitor.Sample, 0, len(input.Samples))}
	for _, sample := range input.Samples {
		if sample.Value == nil {
			a.respond(w, nil, monitor.ErrInvalid)
			return
		}
		batch.Samples = append(batch.Samples, monitor.Sample{Name: sample.Name, Value: *sample.Value})
	}
	inserted, err := a.service.Ingest(r.Context(), batch)
	a.respond(w, map[string]int{"inserted": inserted}, err)
}

func (a API) series(w http.ResponseWriter, r *http.Request) {
	series, err := a.service.Series(r.Context())
	a.respond(w, series, err)
}

func (a API) history(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	now := time.Now().UTC()
	from, to, limit := now.Add(-time.Hour), now, 500
	var err error
	if q.Has("from") {
		from, err = time.Parse(time.RFC3339Nano, q.Get("from"))
	}
	if err == nil && q.Has("to") {
		to, err = time.Parse(time.RFC3339Nano, q.Get("to"))
	}
	if err == nil && q.Has("limit") {
		limit, err = strconv.Atoi(q.Get("limit"))
	}
	if err != nil {
		a.respond(w, nil, monitor.ErrInvalid)
		return
	}
	points, err := a.service.History(r.Context(), chi.URLParam(r, "source"), chi.URLParam(r, "name"), from, to, limit)
	a.respond(w, points, err)
}

func decode(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return monitor.ErrInvalid
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return monitor.ErrInvalid
	}
	return nil
}

func (a API) respond(w http.ResponseWriter, value any, err error) {
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, value)
	case errors.Is(err, monitor.ErrInvalid):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	case errors.Is(err, monitor.ErrConflict):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	default:
		log.Printf("monitor API: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "monitoring operation failed"})
	}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
