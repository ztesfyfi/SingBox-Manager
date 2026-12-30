package configapply

import (
	"context"
	"errors"
	"testing"
)

func TestProbeManagedListenersUsesLoopbackForWildcardAndChecksEveryVLESSInbound(t *testing.T) {
	config := []byte(`{"inbounds":[{"type":"vless","listen":"0.0.0.0","listen_port":443},{"type":"vless","listen":"::","listen_port":8443}]}`)
	var got []string
	probe := func(_ context.Context, network, address string) error {
		if network != "tcp" { t.Fatalf("network=%q want tcp", network) }
		got = append(got, address)
		return nil
	}
	if err := probeManagedListeners(context.Background(), config, probe); err != nil { t.Fatal(err) }
	if len(got) != 2 || got[0] != "127.0.0.1:443" || got[1] != "[::1]:8443" {
		t.Fatalf("probed listeners=%v", got)
	}
}

func TestProbeManagedListenersFailsWhenListenerIsUnavailable(t *testing.T) {
	config := []byte(`{"inbounds":[{"type":"vless","listen":"127.0.0.1","listen_port":443}]}`)
	probe := func(context.Context, string, string) error { return errors.New("connection refused") }
	if err := probeManagedListeners(context.Background(), config, probe); err == nil {
		t.Fatal("expected unavailable listener to fail health check")
	}
}

func TestProbeManagedListenersRejectsMalformedConfig(t *testing.T) {
	if err := probeManagedListeners(context.Background(), []byte("{"), func(context.Context, string, string) error { return nil }); err == nil {
		t.Fatal("expected malformed config to fail")
	}
}
