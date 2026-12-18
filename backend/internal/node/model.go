package node

import (
	"fmt"
	"net/netip"
	"strings"
)

type Inbound struct {
	ID string `json:"id"`
	Name string `json:"name"`
	Protocol string `json:"protocol"`
	Transport string `json:"transport"`
	Security string `json:"security"`
	ListenAddress string `json:"listen_address"`
	ListenPort uint16 `json:"listen_port"`
	IPv6Only bool `json:"ipv6_only"`
	Enabled bool `json:"enabled"`
	ConfigVersion int64 `json:"config_version"`
}

type ClientEntry struct {
	ID string `json:"id"`
	InboundID string `json:"inbound_id"`
	Name string `json:"name"`
	EndpointHost string `json:"endpoint_host"`
	EndpointPort uint16 `json:"endpoint_port"`
	Protocol string `json:"protocol"`
	Transport string `json:"transport"`
	Security string `json:"security"`
	TemplateID string `json:"template_id"`
	Fingerprint string `json:"fingerprint"`
	Enabled bool `json:"enabled"`
	SortOrder int `json:"sort_order"`
	CategoryTags []string `json:"category_tags"`
}
func (i Inbound) Validate() error {
	if strings.TrimSpace(i.ID) == "" || strings.TrimSpace(i.Name) == "" {
		return fmt.Errorf("inbound id and name are required")
	}
	if i.ListenPort == 0 {
		return fmt.Errorf("listen port must be between 1 and 65535")
	}
	if _, err := netip.ParseAddr(i.ListenAddress); err != nil {
		return fmt.Errorf("listen address must be an IP address: %w", err)
	}
	if !supportedTransport(i.Transport) {
		return fmt.Errorf("unsupported transport %q", i.Transport)
	}
	if i.Protocol != "vless" {
		return fmt.Errorf("protocol %q is not supported in the initial release", i.Protocol)
	}
	if i.Transport != "tcp" {
		return fmt.Errorf("VLESS currently requires TCP transport")
	}
	if i.Security != "reality" && i.Security != "tls" {
		return fmt.Errorf("VLESS security must be reality or tls")
	}
	return nil
}

func (e ClientEntry) ValidateFor(i Inbound) error {
	if strings.TrimSpace(e.ID) == "" || strings.TrimSpace(e.Name) == "" || strings.TrimSpace(e.TemplateID) == "" {
		return fmt.Errorf("entry id, name and template are required")
	}
	if e.InboundID == "" || e.InboundID != i.ID {
		return fmt.Errorf("entry must reference its assigned inbound")
	}
	if strings.TrimSpace(e.EndpointHost) == "" || e.EndpointPort == 0 {
		return fmt.Errorf("entry endpoint host and valid port are required")
	}
	if e.Protocol != i.Protocol || e.Transport != i.Transport || e.Security != i.Security {
		return fmt.Errorf("client entry protocol/transport/security must match the referenced inbound template")
	}
	if e.Fingerprint == "" {
		return fmt.Errorf("entry fingerprint is required")
	}
	return nil
}

func supportedTransport(value string) bool {
	return value == "tcp"
}

// ListenerConflict reports whether two listeners may collide at the OS socket layer.
// It deliberately treats an IPv6 wildcard as dual-stack unless IPv6Only is explicitly set.
func ListenerConflict(a, b Inbound) bool {
	if !a.Enabled || !b.Enabled || a.ListenPort != b.ListenPort {
		return false
	}
	if socketProtocol(a.Transport) != socketProtocol(b.Transport) {
		return false
	}
	aa, errA := netip.ParseAddr(a.ListenAddress)
	bb, errB := netip.ParseAddr(b.ListenAddress)
	if errA != nil || errB != nil {
		return true // invalid listener data must fail closed
	}
	if aa == bb {
		return true
	}
	if aa.Is4() && bb.Is4() {
		return aa.IsUnspecified() || bb.IsUnspecified()
	}
	if aa.Is6() && bb.Is6() {
		if aa.IsUnspecified() || bb.IsUnspecified() {
			return true
		}
		return false
	}
	// IPv4 and IPv6 are distinct unless the IPv6 listener is a dual-stack wildcard.
	if aa.Is6() && aa.IsUnspecified() && !a.IPv6Only {
		return true
	}
	if bb.Is6() && bb.IsUnspecified() && !b.IPv6Only {
		return true
	}
	return false
}

func socketProtocol(transport string) string {
	switch transport {
	case "tcp":
		return "tcp"
	case "udp":
		return "udp"
	default:
		return transport
	}
}

func CheckPortConflicts(candidate Inbound, existing []Inbound) error {
	if err := candidate.Validate(); err != nil {
		return err
	}
	for _, current := range existing {
		if current.ID == candidate.ID {
			continue
		}
		if ListenerConflict(candidate, current) {
			return fmt.Errorf("listener conflict: %s:%d (%s) overlaps inbound %q at %s:%d (%s)",
				candidate.ListenAddress, candidate.ListenPort, candidate.Transport,
				current.Name, current.ListenAddress, current.ListenPort, current.Transport)
		}
	}
	return nil
}
