package main

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"time"
)

//go:embed studio
var studio embed.FS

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
		if r.Context().Err() != nil && result.status == 0 {
			return
		}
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

func (s *mediaStats) addTo(values map[string]float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	mean := 0.0
	if s.requests > 0 {
		mean = s.durationMS / float64(s.requests)
	}
	values["http_requests_total"] = float64(s.requests)
	values["http_errors_total"] = float64(s.errors)
	values["http_last_ms"] = s.lastMS
	values["http_mean_ms"] = mean
	values["media_bytes_total"] = float64(s.bytes)
	values["media_mb_total"] = float64(s.bytes) / mb
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}

func serveTrack(w http.ResponseWriter, r *http.Request, name string, started time.Time, audio []byte) {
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
	http.ServeContent(w, r, name, started, bytes.NewReader(audio))
}

func mediaHandler(containerMetrics bool, demo *demoLoad) http.Handler {
	stats := &mediaStats{}
	res := &resources{container: containerMetrics}
	res.read()
	page := template.Must(template.ParseFS(studio, "studio/index.html"))
	assets, err := fs.Sub(studio, "studio/assets")
	if err != nil {
		panic(err)
	}
	tracks := make(map[string][]byte, len(playlist))
	for _, track := range playlist {
		tracks[track.File] = makeTrack(track)
	}
	started := time.Now()
	router := http.NewServeMux()
	router.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := page.Execute(w, struct {
			Demo   bool
			Tracks []track
		}{demo != nil, playlist}); err != nil {
			log.Printf("render studio: %v", err)
		}
	})
	router.Handle("GET /studio/", http.StripPrefix("/studio/", http.FileServer(http.FS(assets))))
	router.HandleFunc("GET /telemetry", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		values := res.read()
		stats.addTo(values)
		if demo != nil {
			values["demo_disk_mb"] = float64(demo.snapshot().DiskMB)
		}
		writeJSON(w, values)
	})
	router.HandleFunc("GET /media/unavailable", stats.observe(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "demo media unavailable", http.StatusServiceUnavailable)
	}))
	router.HandleFunc("GET /media/{file}", stats.observe(func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("file")
		audio, exists := tracks[name]
		if !exists {
			http.NotFound(w, r)
			return
		}
		serveTrack(w, r, name, started, audio)
	}))
	if demo != nil {
		router.HandleFunc("GET /demo/load", demo.handle)
		router.HandleFunc("POST /demo/load", demo.handle)
	}
	return router
}

func main() {
	address := flag.String("a", "127.0.0.1:8081", "Demo media server address")
	containerMetrics := flag.Bool("container-metrics", false, "Read metrics from the container's private cgroup")
	enableDemo := flag.Bool("demo-load", false, "Enable bounded demo load controls")
	flag.Parse()
	var demo *demoLoad
	if *enableDemo {
		demo = &demoLoad{}
		defer func() {
			if err := demo.close(); err != nil {
				log.Printf("release demo load: %v", err)
			}
		}()
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	server := &http.Server{Addr: *address, Handler: mediaHandler(*containerMetrics, demo), ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 10 * time.Second}
	shutdown := make(chan struct{})
	go func() {
		defer close(shutdown)
		<-ctx.Done()
		timeout, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		if err := server.Shutdown(timeout); err != nil {
			_ = server.Close()
		}
	}()
	log.Printf("Media Studio on %s", *address)
	err := server.ListenAndServe()
	stop()
	<-shutdown
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Printf("media server: %v", err)
		if demo != nil {
			_ = demo.close()
		}
		os.Exit(1)
	}
}
