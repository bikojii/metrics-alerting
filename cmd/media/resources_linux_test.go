package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPrivateCgroupCounters(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"cpu.stat":       "usage_usec 1250000\nuser_usec 1000000\nsystem_usec 250000\n",
		"cpu.max":        "50000 100000\n",
		"memory.current": "96000000\n",
		"memory.max":     "268435456\n",
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if seconds, cores, ok := containerCPU(root); !ok || seconds != 1.25 || cores != .5 {
		t.Fatalf("CPU seconds=%v cores=%v ok=%v", seconds, cores, ok)
	}
	if used, limit, ok := containerMemory(root); !ok || used != 96*mb || limit != 268435456 {
		t.Fatalf("memory used=%v limit=%v ok=%v", used, limit, ok)
	}
}
