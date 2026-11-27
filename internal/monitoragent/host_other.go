//go:build !linux && !windows

package monitoragent

import "github.com/bikojii/metrics-alerting/internal/monitor"

func hostSamples(string) ([]monitor.Sample, *cpuTicks) { return nil, nil }
