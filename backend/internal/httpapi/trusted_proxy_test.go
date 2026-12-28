package httpapi

import (
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestClientIPUsesForwardedChainOnlyFromTrustedProxy(t *testing.T) {
	auth := &authAPI{trustedProxies: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32"), netip.MustParsePrefix("10.0.0.0/8")}}
	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "127.0.0.1:8080"
	req.Header.Set("X-Forwarded-For", "198.51.100.24, 10.1.2.3")
	if got := auth.clientIP(req); got != "198.51.100.24" { t.Fatalf("client IP=%q want 198.51.100.24", got) }
}

func TestClientIPIgnoresForwardedHeaderFromUntrustedPeer(t *testing.T) {
	auth := &authAPI{trustedProxies: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}}
	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "203.0.113.9:443"
	req.Header.Set("X-Forwarded-For", "198.51.100.24")
	if got := auth.clientIP(req); got != "203.0.113.9" { t.Fatalf("spoofed client IP accepted: %q", got) }
}

func TestClientIPFailsClosedOnMalformedForwardedChain(t *testing.T) {
	auth := &authAPI{trustedProxies: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}}
	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "127.0.0.1:8080"
	req.Header.Set("X-Forwarded-For", "not-an-ip")
	if got := auth.clientIP(req); got != "127.0.0.1" { t.Fatalf("malformed forwarded header not ignored: %q", got) }
}

func TestForwardedProtoRequiresTrustedProxy(t *testing.T) {
	auth := &authAPI{trustedProxies: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}}
	trusted := httptest.NewRequest("GET", "/", nil)
	trusted.RemoteAddr = "127.0.0.1:8080"
	trusted.Header.Set("X-Forwarded-Proto", "https")
	if !auth.isSecure(trusted) { t.Fatal("trusted HTTPS proxy should mark cookie secure") }
	untrusted := httptest.NewRequest("GET", "/", nil)
	untrusted.RemoteAddr = "203.0.113.9:443"
	untrusted.Header.Set("X-Forwarded-Proto", "https")
	if auth.isSecure(untrusted) { t.Fatal("untrusted forwarded proto must not be trusted") }
}
