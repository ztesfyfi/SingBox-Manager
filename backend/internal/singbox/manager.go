package singbox

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type Status struct {
	Installed bool   `json:"installed"`
	Binary    string `json:"binary,omitempty"`
	Version   string `json:"version,omitempty"`
	Service   string `json:"service"`
	Config    string `json:"config,omitempty"`
	Message   string `json:"message,omitempty"`
}

type Manager struct{}

func New() *Manager { return &Manager{} }

// Status performs read-only detection. It never starts, stops, installs, or modifies services.
func (m *Manager) Status(ctx context.Context) Status {
	out := Status{Service:"unknown"}
	binary, err := exec.LookPath("sing-box")
	if err != nil {
		out.Message = "PATH 中未找到 sing-box 可执行文件"
	} else {
		out.Installed = true
		out.Binary = binary
		versionCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		if output, runErr := exec.CommandContext(versionCtx, binary, "version").CombinedOutput(); runErr == nil {
			out.Version = strings.TrimSpace(string(output))
		} else {
			out.Message = "已找到 sing-box，但无法读取版本信息"
		}
	}

	serviceCtx, cancelService := context.WithTimeout(ctx, 3*time.Second)
	defer cancelService()
	if systemctl, err := exec.LookPath("systemctl"); err == nil {
		if output, runErr := exec.CommandContext(serviceCtx, systemctl, "is-active", "sing-box").CombinedOutput(); runErr == nil {
			out.Service = strings.TrimSpace(string(output))
		} else {
			state := strings.TrimSpace(string(output))
			if state == "" { state = "inactive" }
			out.Service = state
		}
	} else {
		out.Service = "systemd unavailable"
	}

	for _, candidate := range []string{"/etc/sing-box/config.json", "/usr/local/etc/sing-box/config.json"} {
		if info, statErr := os.Stat(candidate); statErr == nil && !info.IsDir() {
			out.Config = filepath.Clean(candidate)
			break
		}
	}
	if out.Config == "" && out.Installed && out.Message == "" {
		out.Message = "未在默认路径发现配置文件"
	}
	return out
}

// Check validates the detected configuration without changing files or service state.
func (m *Manager) Check(ctx context.Context) (string, error) {
	status := m.Status(ctx)
	if !status.Installed { return "sing-box 未安装", os.ErrNotExist }
	if status.Config == "" { return "未找到 sing-box 配置文件", os.ErrNotExist }
	checkCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	output, err := exec.CommandContext(checkCtx, status.Binary, "check", "-c", status.Config).CombinedOutput()
	return strings.TrimSpace(string(output)), err
}
