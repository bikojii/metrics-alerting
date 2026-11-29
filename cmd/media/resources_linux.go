package main

import (
	"os"
	"strconv"
	"syscall"
)

func cpuResources(container bool) (seconds, cores float64, ok bool) {
	if container {
		if usage, cores, ok := containerCPU("/sys/fs/cgroup"); ok {
			return usage, cores, true
		}
	}
	var usage syscall.Rusage
	if syscall.Getrusage(syscall.RUSAGE_SELF, &usage) != nil {
		return 0, 0, false
	}
	return float64(usage.Utime.Nano()+usage.Stime.Nano()) / 1e9, 1, true
}

func containerCPU(root string) (seconds, cores float64, ok bool) {
	stat := fields(root + "/cpu.stat")
	quota := fields(root + "/cpu.max")
	if len(quota) == 2 {
		limit, lerr := strconv.ParseUint(quota[0], 10, 64)
		period, perr := strconv.ParseUint(quota[1], 10, 64)
		for i := 0; i+1 < len(stat); i += 2 {
			if stat[i] == "usage_usec" && lerr == nil && perr == nil && limit > 0 && period > 0 {
				usage, err := strconv.ParseUint(stat[i+1], 10, 64)
				if err == nil {
					return float64(usage) / 1e6, float64(limit) / float64(period), true
				}
			}
		}
	}
	for _, dir := range []string{root + "/cpu,cpuacct", root + "/cpuacct,cpu", root + "/cpu"} {
		limit, lok := readNumber(dir + "/cpu.cfs_quota_us")
		period, pok := readNumber(dir + "/cpu.cfs_period_us")
		usage, uok := readNumber(dir + "/cpuacct.usage")
		if !uok {
			usage, uok = readNumber(root + "/cpuacct/cpuacct.usage")
		}
		if lok && pok && uok && limit > 0 && period > 0 {
			return usage / 1e9, limit / period, true
		}
	}
	return 0, 0, false
}

func memoryResources(container bool) (used, limit float64, ok bool) {
	if container {
		if used, limit, ok := containerMemory("/sys/fs/cgroup"); ok {
			return used, limit, true
		}
	}
	stats := fields("/proc/self/statm")
	if len(stats) < 2 {
		return 0, 0, false
	}
	pages, err := strconv.ParseUint(stats[1], 10, 64)
	return float64(pages) * float64(os.Getpagesize()), 0, err == nil
}

func containerMemory(root string) (used, limit float64, ok bool) {
	used, uok := readNumber(root + "/memory.current")
	limit, lok := readNumber(root + "/memory.max")
	if uok && lok {
		return used, limit, true
	}
	used, uok = readNumber(root + "/memory/memory.usage_in_bytes")
	limit, lok = readNumber(root + "/memory/memory.limit_in_bytes")
	if uok && lok && limit < 1<<60 {
		return used, limit, true
	}
	return 0, 0, false
}

func filesystemResources(path string) map[string]float64 {
	result := make(map[string]float64)
	var stat syscall.Statfs_t
	if syscall.Statfs(path, &stat) == nil && stat.Blocks > 0 && stat.Bfree <= stat.Blocks {
		result["disk_percent"] = 100 * float64(stat.Blocks-stat.Bfree) / float64(stat.Blocks)
		result["disk_used_mb"] = float64(stat.Blocks-stat.Bfree) * float64(stat.Bsize) / mb
	}
	return result
}
