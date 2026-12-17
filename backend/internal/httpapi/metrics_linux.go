//go:build linux

package httpapi

import (
	"bufio"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type cpuTimes struct { total uint64; idle uint64 }

func readCPUTimes() (cpuTimes, error) {
	f, err := os.Open("/proc/stat")
	if err != nil { return cpuTimes{}, err }
	defer f.Close()
	scanner := bufio.NewScanner(f)
	if !scanner.Scan() { return cpuTimes{}, fmt.Errorf("CPU counters unavailable") }
	fields := strings.Fields(scanner.Text())
	if len(fields) < 5 || fields[0] != "cpu" { return cpuTimes{}, fmt.Errorf("invalid CPU counters") }
	var out cpuTimes
	for i, raw := range fields[1:] {
		if i >= 8 { continue } // guest time is already included in user/nice.
		n, err := strconv.ParseUint(raw, 10, 64)
		if err != nil { continue }
		out.total += n
		if i == 3 || i == 4 { out.idle += n }
	}
	return out, scanner.Err()
}

func linuxSystemMetrics() map[string]any {
	result := map[string]any{"platform":runtime.GOOS,"architecture":runtime.GOARCH}
	if hostname, err := os.Hostname(); err == nil { result["hostname"] = hostname }

	if first, err := readCPUTimes(); err == nil {
		time.Sleep(150 * time.Millisecond)
		if second, err := readCPUTimes(); err == nil && second.total > first.total {
			totalDelta := second.total - first.total
			idleDelta := second.idle - first.idle
			result["cpu_percent"] = roundPercent(float64(totalDelta-idleDelta)*100/float64(totalDelta))
		}
	}

	if mem, err := readMemory(); err == nil { result["memory"] = mem }
	if disk, err := readDisk(); err == nil { result["disk"] = disk }
	if network, err := readNetwork(); err == nil { result["network"] = network }
	if uptime, err := readUptime(); err == nil { result["uptime_seconds"] = uptime }
	if load, err := os.ReadFile("/proc/loadavg"); err == nil {
		fields := strings.Fields(string(load))
		if len(fields) >= 3 { result["load_average"] = fields[:3] }
	}
	return result
}

func readMemory() (map[string]any, error) {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil { return nil, err }
	values := map[string]uint64{}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 {
			if n, e := strconv.ParseUint(fields[1], 10, 64); e == nil { values[strings.TrimSuffix(fields[0], ":")] = n * 1024 }
		}
	}
	total, available := values["MemTotal"], values["MemAvailable"]
	if total == 0 { return nil, fmt.Errorf("memory counters unavailable") }
	used := total - available
	return map[string]any{"total_bytes":total,"used_bytes":used,"available_bytes":available,"used_percent":roundPercent(float64(used)*100/float64(total))}, nil
}

func readDisk() (map[string]any, error) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs("/", &stat); err != nil { return nil, err }
	total := stat.Blocks * uint64(stat.Bsize)
	available := stat.Bavail * uint64(stat.Bsize)
	used := total - stat.Bfree*uint64(stat.Bsize)
	percent := float64(0)
	if total > 0 { percent = float64(used)*100/float64(total) }
	return map[string]any{"mount":"/","total_bytes":total,"used_bytes":used,"available_bytes":available,"used_percent":roundPercent(percent)}, nil
}

func readNetwork() (map[string]any, error) {
	f, err := os.Open("/proc/net/dev")
	if err != nil { return nil, err }
	defer f.Close()
	var rx, tx uint64
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.Contains(line, ":") { continue }
		parts := strings.SplitN(line, ":", 2)
		name := strings.TrimSpace(parts[0])
		if name == "lo" { continue }
		fields := strings.Fields(parts[1])
		if len(fields) < 9 { continue }
		r, e1 := strconv.ParseUint(fields[0], 10, 64)
		t, e2 := strconv.ParseUint(fields[8], 10, 64)
		if e1 == nil { rx += r }
		if e2 == nil { tx += t }
	}
	if err := scanner.Err(); err != nil { return nil, err }
	return map[string]any{"rx_bytes_total":rx,"tx_bytes_total":tx,"scope":"host interfaces excluding loopback"}, nil
}

func readUptime() (float64, error) {
	data, err := os.ReadFile("/proc/uptime")
	if err != nil { return 0, err }
	fields := strings.Fields(string(data))
	if len(fields) == 0 { return 0, fmt.Errorf("uptime unavailable") }
	return strconv.ParseFloat(fields[0], 64)
}

func roundPercent(v float64) float64 { return float64(int(v*10+0.5))/10 }

