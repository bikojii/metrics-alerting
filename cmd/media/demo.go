package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"runtime/debug"
	"sync"
	"time"
)

const (
	memoryLoad = 96 * mb
	diskLoad   = 32 * mb
	loadLimit  = 90 * time.Second
)

type demoLoad struct {
	mu       sync.Mutex
	stopCPU  chan struct{}
	cpuDone  chan struct{}
	memory   []byte
	file     string
	deadline time.Time
	timer    *time.Timer
}

type demoState struct {
	CPU      bool  `json:"cpu"`
	MemoryMB int   `json:"memory_mb"`
	DiskMB   int   `json:"disk_mb"`
	Until    int64 `json:"until"`
}

func (d *demoLoad) snapshot() demoState {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.state()
}

func (d *demoLoad) state() demoState {
	s := demoState{CPU: d.stopCPU != nil, MemoryMB: len(d.memory) / mb}
	if d.file != "" {
		if info, err := os.Stat(d.file); err == nil {
			s.DiskMB = int(info.Size() / mb)
		}
	}
	if !d.deadline.IsZero() {
		s.Until = d.deadline.Unix()
	}
	return s
}

func (d *demoLoad) startCPU() {
	if d.stopCPU != nil {
		return
	}
	stop, done := make(chan struct{}), make(chan struct{})
	d.stopCPU, d.cpuDone = stop, done
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			default:
				// One busy worker consumes approximately one CPU core.
			}
		}
	}()
}

func (d *demoLoad) startDisk() error {
	if d.file != "" {
		return nil
	}
	file, err := os.CreateTemp("", "media-studio-load-*")
	if err != nil {
		return err
	}
	block := bytes.Repeat([]byte{0x5a}, mb)
	for written := 0; written < diskLoad && err == nil; written += len(block) {
		_, err = file.Write(block)
	}
	if err == nil {
		err = file.Sync()
	}
	err = errors.Join(err, file.Close())
	if err != nil {
		return errors.Join(err, os.Remove(file.Name()))
	}
	d.file = file.Name()
	return nil
}

func (d *demoLoad) releaseCPU() {
	if d.stopCPU != nil {
		close(d.stopCPU)
		<-d.cpuDone
		d.stopCPU, d.cpuDone = nil, nil
	}
}

func (d *demoLoad) releaseMemory() {
	if d.memory != nil {
		d.memory = nil
		debug.FreeOSMemory()
	}
}

func (d *demoLoad) releaseDisk() error {
	if d.file == "" {
		return nil
	}
	if err := os.Remove(d.file); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	d.file = ""
	return nil
}

func (d *demoLoad) clearTimer() {
	if d.timer != nil {
		d.timer.Stop()
		d.timer = nil
	}
	d.deadline = time.Time{}
}

func (d *demoLoad) stopLocked() error {
	d.clearTimer()
	d.releaseCPU()
	d.releaseMemory()
	return d.releaseDisk()
}

func (d *demoLoad) close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.stopLocked()
}

func (d *demoLoad) scheduleStop() {
	if d.timer != nil {
		d.timer.Stop()
	}
	deadline := time.Now().Add(loadLimit)
	d.deadline = deadline
	d.timer = time.AfterFunc(loadLimit, func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		if d.deadline == deadline {
			_ = d.stopLocked()
		}
	})
}

func (d *demoLoad) handle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodPost {
		if r.Header.Get("X-Studio-Demo") != "1" {
			http.Error(w, "demo header required", http.StatusForbidden)
			return
		}
		d.action(w, r)
		return
	}
	writeJSON(w, d.snapshot())
}

func (d *demoLoad) action(w http.ResponseWriter, r *http.Request) {
	var command struct{ Action string }
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256))
	if dec.Decode(&command) != nil || dec.Decode(new(any)) != io.EOF {
		http.Error(w, "invalid demo action", http.StatusBadRequest)
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	var err error
	switch command.Action {
	case "cpu":
		d.startCPU()
	case "cpu-off":
		d.releaseCPU()
	case "memory":
		if d.memory == nil {
			d.memory = make([]byte, memoryLoad)
			for i := 0; i < len(d.memory); i += os.Getpagesize() {
				d.memory[i] = 1
			}
		}
	case "memory-off":
		d.releaseMemory()
	case "disk":
		err = d.startDisk()
	case "disk-off":
		err = d.releaseDisk()
	case "stop":
		err = d.stopLocked()
	default:
		http.Error(w, "unknown demo action", http.StatusBadRequest)
		return
	}
	if err != nil {
		http.Error(w, "could not change demo load", http.StatusInternalServerError)
		return
	}
	switch command.Action {
	case "cpu", "memory", "disk":
		d.scheduleStop()
	default:
		if d.stopCPU == nil && d.memory == nil && d.file == "" {
			d.clearTimer()
		}
	}
	writeJSON(w, d.state())
}
