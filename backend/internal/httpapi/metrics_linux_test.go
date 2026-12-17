//go:build linux

package httpapi

import (
	"testing"
)

func TestLinuxSystemMetricsIncludesHostResources(t *testing.T) {
	got := linuxSystemMetrics()
	for _, key := range []string{"platform", "architecture", "cpu_percent", "memory", "disk", "network", "uptime_seconds", "load_average"} {
		if _, ok := got[key]; !ok {
			t.Errorf("metrics missing %q: %#v", key, got)
		}
	}
	if cpu, ok := got["cpu_percent"].(float64); !ok || cpu < 0 || cpu > 100 {
		t.Errorf("invalid cpu_percent: %#v", got["cpu_percent"])
	}
	for _, key := range []string{"memory", "disk", "network"} {
		if _, ok := got[key].(map[string]any); !ok {
			t.Errorf("%s has unexpected type %T", key, got[key])
		}
	}
}
