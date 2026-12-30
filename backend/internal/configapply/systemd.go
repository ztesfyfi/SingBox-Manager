package configapply

import (
	"context"
	"errors"
	"encoding/json"
	"net"
	"os"
	"strconv"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/ztesfyfi/SingBox-Manager/backend/internal/singbox"
)

const ManagedCoreUnit = "singbox-manager-core.service"

// SystemdRuntime deliberately controls only the manager-owned unit. It never
// targets sing-box.service, hiddify, or a caller-supplied unit name.
type SystemdRuntime struct {
	Binary string
	ConfigPath string
	Probe func(context.Context, string, string) error
}

func NewSystemdRuntime(configPath string) *SystemdRuntime {
	return &SystemdRuntime{Binary: "sing-box", ConfigPath: configPath}
}

func (s *SystemdRuntime) Validate(ctx context.Context, candidate []byte) error {
	manager := singbox.New()
	output, err := manager.CheckConfig(ctx, candidate)
	if err != nil {
		return fmt.Errorf("sing-box check failed: %w: %s", err, output)
	}
	return nil
}

func (s *SystemdRuntime) Activate(ctx context.Context) error {
	if err := s.systemctl(ctx, "restart"); err != nil {
		return fmt.Errorf("restart %s: %w", ManagedCoreUnit, err)
	}
	return nil
}

func (s *SystemdRuntime) Healthy(ctx context.Context) error {
	if err := s.systemctl(ctx, "is-active"); err != nil {
		return fmt.Errorf("%s is not active: %w", ManagedCoreUnit, err)
	}
	binary := s.Binary
	if strings.TrimSpace(binary) == "" { binary = "sing-box" }
	path, err := exec.LookPath(binary)
	if err != nil { return fmt.Errorf("locate sing-box binary: %w", err) }
	if strings.TrimSpace(s.ConfigPath) == "" { return errors.New("managed sing-box config path is required") }
	checkCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(checkCtx, path, "check", "-c", s.ConfigPath).CombinedOutput()
	if err != nil { return fmt.Errorf("active config health check: %w: %s", err, strings.TrimSpace(string(out))) }
	config, err := os.ReadFile(s.ConfigPath)
	if err != nil { return fmt.Errorf("read managed config for listener health: %w", err) }
	probe := s.Probe
	if probe == nil { dialer := &net.Dialer{Timeout: 2 * time.Second}; probe = func(ctx context.Context, network, address string) error { conn, err := dialer.DialContext(ctx, network, address); if err == nil { _ = conn.Close() }; return err } }
	if err := probeManagedListeners(checkCtx, config, probe); err != nil { return err }
	return nil
}

func (s *SystemdRuntime) systemctl(ctx context.Context, action string) error {
	if action != "restart" && action != "is-active" { return errors.New("unsupported systemd action") }
	systemctl, err := exec.LookPath("systemctl")
	if err != nil { return fmt.Errorf("systemctl unavailable: %w", err) }
	callCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	out, err := exec.CommandContext(callCtx, systemctl, action, ManagedCoreUnit).CombinedOutput()
	if err != nil { return fmt.Errorf("systemctl %s: %w: %s", action, err, strings.TrimSpace(string(out))) }
	return nil
}

func probeManagedListeners(ctx context.Context, config []byte, probe func(context.Context, string, string) error) error {
	var root struct { Inbounds []struct { Type string `json:"type"`; Listen string `json:"listen"`; ListenPort int `json:"listen_port"` } `json:"inbounds"` }
	if err := json.Unmarshal(config, &root); err != nil { return fmt.Errorf("decode managed listeners for health check: %w", err) }
	for _, inbound := range root.Inbounds {
		if inbound.Type != "vless" { continue }
		host := strings.TrimSpace(inbound.Listen)
		if ip := net.ParseIP(host); ip != nil && ip.IsUnspecified() {
			if ip.To4() != nil { host = "127.0.0.1" } else { host = "::1" }
		}
		if host == "" || inbound.ListenPort < 1 || inbound.ListenPort > 65535 { return fmt.Errorf("managed inbound has invalid listener %q:%d", host, inbound.ListenPort) }
		address := net.JoinHostPort(host, strconv.Itoa(inbound.ListenPort))
		var lastErr error
		for attempt := 0; attempt < 3; attempt++ {
			probeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
			lastErr = probe(probeCtx, "tcp", address)
			cancel()
			if lastErr == nil { break }
			if attempt < 2 {
				timer := time.NewTimer(250*time.Millisecond)
				select { case <-ctx.Done(): timer.Stop(); return ctx.Err(); case <-timer.C: }
			}
		}
		if lastErr != nil { return fmt.Errorf("managed inbound listener %s is not accepting TCP connections: %w", address, lastErr) }
	}
	return nil
}
