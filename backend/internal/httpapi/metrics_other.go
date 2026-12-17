//go:build !linux

package httpapi

import "runtime"

func linuxSystemMetrics() map[string]any {
	return map[string]any{
		"platform": runtime.GOOS,
		"architecture": runtime.GOARCH,
		"message": "Detailed host metrics are currently supported on Linux.",
	}
}
