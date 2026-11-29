package monitoragent

import (
	"os"
	"strconv"
	"strings"
	"syscall"

	"github.com/bikojii/metrics-alerting/internal/monitor"
)

func hostSamples(disk string) ([]monitor.Sample, *cpuTicks) {
	samples := []monitor.Sample{}
	if data, err := os.ReadFile("/proc/meminfo"); err == nil {
		values := map[string]float64{}
		for _, line := range strings.Split(string(data), "\n") {
			fields := strings.Fields(line)
			if len(fields) < 2 {
				continue
			}
			if n, err := strconv.ParseFloat(fields[1], 64); err == nil {
				values[fields[0]] = n
			}
		}
		if total, available := values["MemTotal:"], values["MemAvailable:"]; total > 0 && available > 0 && available <= total {
			samples = append(samples, monitor.Sample{Name: "host_memory_percent", Value: 100 * (total - available) / total})
		}
	}
	var fs syscall.Statfs_t
	if syscall.Statfs(disk, &fs) == nil && fs.Blocks > 0 && fs.Bfree <= fs.Blocks {
		samples = append(samples, monitor.Sample{Name: "host_disk_percent", Value: 100 * float64(fs.Blocks-fs.Bfree) / float64(fs.Blocks)})
	}
	data, err := os.ReadFile("/proc/stat")
	if err != nil {
		return samples, nil
	}
	line, _, _ := strings.Cut(string(data), "\n")
	values := strings.Fields(line)
	if len(values) < 9 || values[0] != "cpu" {
		return samples, nil
	}
	var cpu cpuTicks
	for i, field := range values[1:9] {
		ticks, err := strconv.ParseUint(field, 10, 64)
		if err != nil {
			return samples, nil
		}
		cpu.total += ticks
		if i == 3 || i == 4 {
			cpu.idle += ticks
		}
	}
	return samples, &cpu
}
