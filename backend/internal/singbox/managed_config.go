package singbox

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/ztesfyfi/SingBox-Manager/backend/internal/node"
)

// BuildManagedConfig assembles every enabled managed inbound into one sing-box
// process configuration. Client entries become VLESS users on their referenced
// inbound; client-only endpoint fields are deliberately excluded.
func BuildManagedConfig(ctx context.Context, repo *node.Repository) ([]byte, error) {
	if repo == nil {
		return nil, fmt.Errorf("node repository is required")
	}
	inbounds, err := repo.ListInbounds(ctx)
	if err != nil {
		return nil, fmt.Errorf("list managed inbounds: %w", err)
	}
	entries, err := repo.ListEntries(ctx)
	if err != nil {
		return nil, fmt.Errorf("list client entries: %w", err)
	}

	entriesByInbound := make(map[string][]node.ClientEntry)
	for _, entry := range entries {
		if entry.Enabled {
			entriesByInbound[entry.InboundID] = append(entriesByInbound[entry.InboundID], entry)
		}
	}

	managed := make([]map[string]any, 0, len(inbounds))
	for _, inbound := range inbounds {
		if !inbound.Enabled {
			continue
		}
		if inbound.Protocol != "vless" || inbound.Transport != "tcp" || (inbound.Security != "reality" && inbound.Security != "tls") {
			return nil, fmt.Errorf("enabled inbound %q uses unsupported managed config combination: %s/%s/%s",
				inbound.ID, inbound.Protocol, inbound.Transport, inbound.Security)
		}
		linked := entriesByInbound[inbound.ID]
		if len(linked) == 0 {
			return nil, fmt.Errorf("enabled inbound %q has no enabled client entries", inbound.ID)
		}
		users := make([]VLESSUser, 0, len(linked))
		for _, entry := range linked {
			var entrySecret struct {
				UUID string `json:"uuid"`
			}
			if err := repo.GetEntrySecret(ctx, entry.ID, &entrySecret); err != nil {
				return nil, fmt.Errorf("load VLESS UUID for client entry %q: %w", entry.ID, err)
			}
			users = append(users, VLESSUser{Name: entry.Name, UUID: entrySecret.UUID})
		}

		var config map[string]any
		if inbound.Security == "reality" {
			var secret struct {
				PrivateKey string `json:"private_key"`
				PublicKey string `json:"public_key"`
				ShortID string `json:"short_id"`
				HandshakeServer string `json:"handshake_server"`
				HandshakePort uint16 `json:"handshake_port"`
			}
			if err := repo.GetInboundSecret(ctx, inbound.ID, &secret); err != nil {
				return nil, fmt.Errorf("load REALITY credentials for inbound %q: %w", inbound.ID, err)
			}
			config, err = BuildVLESSRealityInbound(RealityInboundOptions{
				Tag: "managed-" + inbound.ID, Listen: inbound.ListenAddress, ListenPort: inbound.ListenPort,
				HandshakeServer: secret.HandshakeServer, HandshakePort: secret.HandshakePort, Users: users,
				Credentials: RealityCredentials{PrivateKey: secret.PrivateKey, PublicKey: secret.PublicKey, ShortID: secret.ShortID},
			})
		} else {
			var secret TLSCertificate
			if err := repo.GetInboundSecret(ctx, inbound.ID, &secret); err != nil {
				return nil, fmt.Errorf("load TLS certificate for inbound %q: %w", inbound.ID, err)
			}
			config, err = BuildVLESSTLSInbound(TLSServerOptions{
				Tag: "managed-" + inbound.ID, Listen: inbound.ListenAddress, ListenPort: inbound.ListenPort,
				Users: users, Certificate: secret,
			})
		}
		if err != nil {
			return nil, fmt.Errorf("build inbound %q: %w", inbound.ID, err)
		}
		managed = append(managed, config)
	}
	if len(managed) == 0 {
		return nil, fmt.Errorf("no enabled managed inbounds are configured")
	}

	root := map[string]any{
		"log":      map[string]any{"level": "info"},
		"inbounds": managed,
		"outbounds": []map[string]any{
			{"type": "direct", "tag": "direct"},
		},
		"route": map[string]any{"final": "direct"},
	}
	encoded, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode managed sing-box config: %w", err)
	}
	return encoded, nil
}
