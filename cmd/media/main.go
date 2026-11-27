package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"flag"
	"log"
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"
)

type mediaStats struct {
	mu         sync.Mutex
	requests   int64
	errors     int64
	bytes      int64
	lastMS     float64
	durationMS float64
}

type responseStats struct {
	http.ResponseWriter
	status int
	bytes  int64
}

func (w *responseStats) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *responseStats) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	n, err := w.ResponseWriter.Write(p)
	w.bytes += int64(n)
	return n, err
}

func (s *mediaStats) observe(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		result := &responseStats{ResponseWriter: w}
		next(result, r)
		elapsed := float64(time.Since(start)) / float64(time.Millisecond)
		s.mu.Lock()
		defer s.mu.Unlock()
		s.requests++
		if result.status >= 400 {
			s.errors++
		}
		s.bytes += result.bytes
		s.lastMS = elapsed
		s.durationMS += elapsed
	}
}

func (s *mediaStats) snapshot(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	mean := 0.0
	if s.requests > 0 {
		mean = s.durationMS / float64(s.requests)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]float64{
		"http_requests_total": float64(s.requests), "http_errors_total": float64(s.errors),
		"http_last_ms": s.lastMS, "http_mean_ms": mean, "media_bytes_total": float64(s.bytes),
	})
}

func track() []byte {
	const rate, duration = 16000, 8
	const size = rate * duration * 2
	data := make([]byte, 44+size)
	copy(data, "RIFF")
	binary.LittleEndian.PutUint32(data[4:], 36+size)
	copy(data[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(data[16:], 16)
	binary.LittleEndian.PutUint16(data[20:], 1)
	binary.LittleEndian.PutUint16(data[22:], 1)
	binary.LittleEndian.PutUint32(data[24:], rate)
	binary.LittleEndian.PutUint32(data[28:], rate*2)
	binary.LittleEndian.PutUint16(data[32:], 2)
	binary.LittleEndian.PutUint16(data[34:], 16)
	copy(data[36:], "data")
	binary.LittleEndian.PutUint32(data[40:], size)
	for i := 0; i < rate*duration; i++ {
		t := float64(i) / rate
		envelope := math.Min(1, 4*math.Min(t, duration-t))
		sample := int16(2500 * envelope * (math.Sin(2*math.Pi*220*t) + 0.4*math.Sin(2*math.Pi*330*t)))
		binary.LittleEndian.PutUint16(data[44+i*2:], uint16(sample))
	}
	return data
}

func main() {
	address := flag.String("a", "127.0.0.1:8081", "Demo media server address")
	flag.Parse()
	stats := &mediaStats{}
	audio := track()
	started := time.Now()
	router := http.NewServeMux()
	router.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html lang="ru"><meta charset="utf-8">
<title>Демо медиасервера</title><h1>Тестовый аудиопоток</h1>
<audio controls preload="none" src="/media/track.wav"></audio></html>`))
	})
	router.HandleFunc("GET /telemetry", stats.snapshot)
	router.HandleFunc("GET /media/unavailable", stats.observe(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "demo media unavailable", http.StatusServiceUnavailable)
	}))
	router.HandleFunc("GET /media/track.wav", stats.observe(func(w http.ResponseWriter, r *http.Request) {
		if raw := r.URL.Query().Get("delay_ms"); raw != "" {
			delay, err := strconv.Atoi(raw)
			if err != nil || delay < 0 || delay > 1500 {
				http.Error(w, "delay_ms must be between 0 and 1500", http.StatusBadRequest)
				return
			}
			timer := time.NewTimer(time.Duration(delay) * time.Millisecond)
			defer timer.Stop()
			select {
			case <-timer.C:
			case <-r.Context().Done():
				return
			}
		}
		w.Header().Set("Content-Type", "audio/wav")
		http.ServeContent(w, r, "track.wav", started, bytes.NewReader(audio))
	}))
	server := &http.Server{Addr: *address, Handler: router, ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second}
	log.Printf("Demo media on %s", *address)
	log.Fatal(server.ListenAndServe())
}
