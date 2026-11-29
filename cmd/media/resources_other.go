//go:build !linux

package main

func cpuResources(bool) (float64, float64, bool) { return 0, 0, false }

func memoryResources(bool) (float64, float64, bool) { return 0, 0, false }

func filesystemResources(string) map[string]float64 { return make(map[string]float64) }
