package configapply

import (
	"context"
	"errors"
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
