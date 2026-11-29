package monitoragent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/bikojii/metrics-alerting/internal/monitor"
)

type Agent struct {
	Source     string
	Server     string
	Target     string
	Token      string
	Disk       string
	TargetOnly bool

	client *http.Client
	cpu    *cpuTicks
}

type cpuTicks struct{ total, idle uint64 }

func (a *Agent) Run(ctx context.Context, poll, report time.Duration) {
	a.client = &http.Client{Timeout: 3 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	queue := make(chan monitor.Batch, 120)
	done := make(chan struct{})
	go func() {
		defer close(done)
		a.upload(ctx, report, queue)
	}()
	defer func() { <-done }()
	tick := time.NewTicker(poll)
	defer tick.Stop()
	for ctx.Err() == nil {
		if batch := a.collect(ctx); len(batch.Samples) > 0 {
			select {
			case queue <- batch:
			default:
				log.Print("monitor queue full; measurement dropped")
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (a *Agent) collect(ctx context.Context) monitor.Batch {
	at := time.Now().UTC()
	var samples []monitor.Sample
	if !a.TargetOnly {
		samples = a.collectHost()
	}
	if a.Target != "" {
		values, err := a.application(ctx)
		if err != nil {
			log.Printf("application metrics: %v", err)
			samples = append(samples, monitor.Sample{Name: "app_up", Value: 0})
		} else {
			samples = append(samples, monitor.Sample{Name: "app_up", Value: 1})
			for name, value := range values {
				if name != "up" && monitor.ValidIdentifier("app_"+name) && len(samples) < monitor.BatchLimit {
					samples = append(samples, monitor.Sample{Name: "app_" + name, Value: value})
				}
			}
		}
	}
	return monitor.Batch{Source: a.Source, ObservedAt: at, Samples: samples}
}

func (a *Agent) collectHost() []monitor.Sample {
	samples, cpu := hostSamples(a.Disk)
	previous := a.cpu
	a.cpu = cpu
	if previous == nil || cpu == nil || cpu.total <= previous.total || cpu.idle < previous.idle {
		return samples
	}
	total := cpu.total - previous.total
	idle := cpu.idle - previous.idle
	if idle <= total {
		samples = append(samples, monitor.Sample{Name: "host_cpu_percent", Value: 100 * float64(total-idle) / float64(total)})
	}
	return samples
}

func (a *Agent) application(ctx context.Context) (map[string]float64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.Target, nil)
	if err != nil {
		return nil, err
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("target returned %s", resp.Status)
	}
	payload, err := io.ReadAll(io.LimitReader(resp.Body, 65<<10))
	if err != nil {
		return nil, err
	}
	if len(payload) > 64<<10 {
		return nil, fmt.Errorf("target response too large")
	}
	var values map[string]float64
	if err := json.Unmarshal(payload, &values); err != nil {
		return nil, err
	}
	if values == nil {
		return nil, fmt.Errorf("target response must be a JSON object")
	}
	return values, nil
}

func (a *Agent) upload(ctx context.Context, interval time.Duration, queue <-chan monitor.Batch) {
	tick := time.NewTicker(interval)
	defer tick.Stop()
	var pending monitor.Batch
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		for range cap(queue) {
			if pending.Source == "" {
				select {
				case pending = <-queue:
				default:
				}
			}
			if pending.Source == "" {
				break
			}
			retry, err := a.send(ctx, pending)
			if err != nil && ctx.Err() == nil {
				log.Printf("send monitoring batch: %v", err)
			}
			if retry {
				break
			}
			pending = monitor.Batch{}
		}
	}
}

func (a *Agent) send(ctx context.Context, batch monitor.Batch) (bool, error) {
	body, err := json.Marshal(batch)
	if err != nil {
		return false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.Server+"/api/v1/samples", bytes.NewReader(body))
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", "application/json")
	if a.Token != "" {
		req.Header.Set("Authorization", "Bearer "+a.Token)
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return true, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode != http.StatusOK {
		return resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests ||
				resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusNotFound,
			fmt.Errorf("monitor returned %s", resp.Status)
	}
	return false, nil
}
