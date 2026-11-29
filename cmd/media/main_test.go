package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func call(handler http.Handler, method, path, body string, demo bool) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if demo {
		req.Header.Set("X-Studio-Demo", "1")
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, req)
	return response
}

func TestMediaTelemetryAndControls(t *testing.T) {
	demo := &demoLoad{}
	t.Cleanup(func() { _ = demo.close() })
	handler := mediaHandler(false, demo)
	if got := call(handler, http.MethodGet, "/", "", false); got.Code != http.StatusOK || !strings.Contains(got.Body.String(), "Огни города") {
		t.Fatalf("studio page: status %d, body %s", got.Code, got.Body)
	}

	audio := call(handler, http.MethodGet, "/media/track.wav?delay_ms=10", "", false)
	if audio.Code != http.StatusOK || !strings.HasPrefix(audio.Body.String(), "RIFF") {
		t.Fatalf("track: status %d, bytes %d", audio.Code, audio.Body.Len())
	}
	if got := call(handler, http.MethodGet, "/media/unavailable", "", false); got.Code != http.StatusServiceUnavailable {
		t.Fatalf("error route: %d", got.Code)
	}

	action := func(name string) {
		t.Helper()
		got := call(handler, http.MethodPost, "/demo/load", `{"action":"`+name+`"}`, true)
		if got.Code != http.StatusOK {
			t.Fatalf("demo %s: status %d, body %s", name, got.Code, got.Body)
		}
	}
	if got := call(handler, http.MethodPost, "/demo/load", `{"action":"cpu"}`, false); got.Code != http.StatusForbidden {
		t.Fatalf("missing demo header: %d", got.Code)
	}
	action("cpu")
	action("memory")
	action("disk")
	if state := demo.snapshot(); !state.CPU || state.MemoryMB != 96 || state.DiskMB != 32 || state.Until == 0 {
		t.Fatalf("active demo state: %+v", state)
	}
	got := call(handler, http.MethodGet, "/telemetry", "", false)
	var metrics map[string]float64
	if err := json.Unmarshal(got.Body.Bytes(), &metrics); err != nil {
		t.Fatal(err)
	}
	if metrics["http_requests_total"] != 2 || metrics["http_errors_total"] != 1 ||
		metrics["demo_disk_mb"] != 32 || metrics["media_mb_total"] <= 1 {
		t.Fatalf("unexpected telemetry: %+v", metrics)
	}
	action("cpu-off")
	if state := demo.snapshot(); state.CPU || state.MemoryMB != 96 || state.DiskMB != 32 {
		t.Fatalf("CPU stop changed other loads: %+v", state)
	}
	action("stop")
	if state := demo.snapshot(); state != (demoState{}) {
		t.Fatalf("demo stopped: %+v", state)
	}
}

func TestLoadControlsDisabled(t *testing.T) {
	handler := mediaHandler(false, nil)
	if got := call(handler, http.MethodPost, "/demo/load", `{"action":"cpu"}`, true); got.Code != http.StatusNotFound {
		t.Fatalf("disabled route: %d", got.Code)
	}
}
