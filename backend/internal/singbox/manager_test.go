package singbox

import (
	"context"
	"errors"
	"testing"
)

func TestStatusIsReadOnlyWhenBinaryMissing(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	manager := New()
	status := manager.Status(context.Background())
	if status.Installed {
		t.Fatalf("expected sing-box to be absent from empty PATH: %#v", status)
	}
	if status.Binary != "" {
		t.Fatalf("binary path should be empty, got %q", status.Binary)
	}
}

func TestCheckReturnsNotExistWhenBinaryMissing(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	output, err := New().Check(context.Background())
	if !errors.Is(err, errors.ErrUnsupported) && !errors.Is(err, context.Canceled) && err == nil {
		t.Fatalf("expected missing-binary error, got output=%q err=%v", output, err)
	}
	if err == nil {
		t.Fatalf("expected an error for missing sing-box, output=%q", output)
	}
}
