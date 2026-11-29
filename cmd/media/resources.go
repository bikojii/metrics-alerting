package main

import (
	"math"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const mb = 1_000_000

type resources struct {
	mu        sync.Mutex
	container bool
	lastCPU   float64
	lastAt    time.Time
}

func fields(path string) []string {
	data, _ := os.ReadFile(path)
	return strings.Fields(string(data))
}

func readNumber(path string) (float64, bool) {
	values := fields(path)
	if len(values) != 1 {
		return 0, false
	}
	n, err := strconv.ParseUint(values[0], 10, 64)
	return float64(n), err == nil
}

func (r *resources) read() map[string]float64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	result := filesystemResources(os.TempDir())
	now := time.Now()
	usage, cores, cpuOK := cpuResources(r.container)
	if cpuOK && !r.lastAt.IsZero() && usage >= r.lastCPU {
		result["cpu_percent"] = math.Min(100, 100*(usage-r.lastCPU)/(now.Sub(r.lastAt).Seconds()*cores))
	}
	if cpuOK {
		r.lastCPU, r.lastAt = usage, now
	}
	if used, limit, ok := memoryResources(r.container); ok {
		result["memory_used_mb"] = used / mb
		if limit > 0 {
			result["memory_limit_mb"] = limit / mb
			result["memory_percent"] = 100 * used / limit
		}
	} else {
		var mem runtime.MemStats
		runtime.ReadMemStats(&mem)
		result["go_heap_mb"] = float64(mem.HeapAlloc) / mb
	}
	return result
}
